//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationMixedOpportunityIsOneHit(t *testing.T) {
	e := newCircleEnv(t, "Mixed-damage opportunity")
	e.entitle(srd521.DetectMagicID)
	// The spell is cast outside the encounter and remains active through
	// real initiative, so it imposes no attack-roll modifiers.
	e.cast(srd521.DetectMagicID, 1, e.mira)
	foe := e.startRoster("Cultist", srd521.FoeCultistFanatic, 44, 5)
	if e.concentrating() != srd521.DetectMagicID {
		t.Fatal("actual concentrating Detect Magic fixture missing")
	}
	hp := e.playerHP()
	before := campaignSnapshot(t, e.campaign)
	move := game.ActionIntent{Kind: combat.EncounterRetreat, ActorID: e.mira}
	p := e.prepare(move)
	if !p.Available || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("inert retreat preview %+v", p)
	}
	req := e.request(move)
	// Pact Blade: 18+4 hits, d8=8+2 Slashing, 2d6=6+6 Necrotic. The single
	// real Constitution roll shows 8+2=10: it succeeds vs the 10 Slashing
	// alone (DC 10), but fails vs the total 22 (DC 11).
	faces := []int{18, 8, 6, 6, 8}
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = slices.Clone(faces)
		_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before || e.actorOf(foe).ReactionSpent || e.playerHP() != hp || e.concentrating() != srd521.DetectMagicID {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}
	other := req
	other.ActionID = uuid.New()
	reqs := []engine.PreparedAction{req, other}
	result := make([]*engine.TurnResult, 2)
	failed := make([]error, 2)
	dice := []*fallFaces{{faces: slices.Clone(faces)}, {faces: slices.Clone(faces)}}
	var wg sync.WaitGroup
	for i, r := range reqs {
		en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice[i]))
		e.must(err)
		wg.Add(1)
		go func() { defer wg.Done(); result[i], failed[i] = en.ConfirmAction(t.Context(), e.campaign, r) }()
	}
	wg.Wait()
	win := -1
	for i, err := range failed {
		if err == nil {
			if win != -1 {
				t.Fatal("double commit")
			}
			win = i
		} else if !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if win < 0 {
		t.Fatal(failed)
	}
	turn := result[win]
	receipt := payloadOf(t, turn)
	hits := receipt.NPC
	saves := receipt.Concentration
	if len(hits) != 1 || hits[0].Weapon != "Pact Blade" || hits[0].DamageType != "slashing" || hits[0].Damage != 22 ||
		!slices.Equal(hits[0].DamageDice, []int{8}) || len(hits[0].FoeExtra) != 1 || hits[0].FoeExtra[0].DamageType != "necrotic" ||
		!slices.Equal(hits[0].FoeExtra[0].Dice, []int{6, 6}) || hits[0].FoeExtra[0].Damage != 12 ||
		!slices.Contains(hits[0].SourceIDs, combat.OpportunitySource) || e.playerHP() != hp-22 ||
		!e.actorOf(foe).ReactionSpent || e.encounter().DistanceTo(foe) != 10 || dice[win].calls != 5 {
		t.Fatalf("real Opportunity rolled both parts but settled the wrong hit: HP %d→%d, rolls %d, attacks %+v %s", hp, e.playerHP(), dice[win].calls, hits, turn.Narrative)
	}
	if len(saves) != 1 || saves[0].Check == nil || saves[0].Check.DC == nil || *saves[0].Check.DC != 11 || saves[0].Check.Total != 10 ||
		saves[0].Before == nil || saves[0].After != nil || e.concentrating() != "" {
		t.Fatalf("not one combined-source save at DC 11: %+v %s", saves, turn.Narrative)
	}
	var meta struct {
		After []int `json:"concentration_after_attack"`
	}
	e.must(json.Unmarshal(turn.AppliedToolCalls[0].Result, &meta))
	if !slices.Equal(meta.After, []int{1}) {
		t.Fatalf("wrong attack attribution %+v", meta)
	}
	calls := e.dice.calls
	if !jsonEqual(t, e.confirm(reqs[win]), turn) || e.dice.calls != calls || e.playerHP() != hp-22 {
		t.Fatal("replay changed grouped hit")
	}
}

func TestIntegrationMixedOpportunityResistsOnlySlashing(t *testing.T) {
	f := newFeatureTable(t, "barbarian2")
	f.openFoe()
	f.rosterFoe(srd521.FoeCultistFanatic)
	f.exec(`UPDATE npcs SET hp=44 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterRage, "", uuid.Nil)
	hp := f.hp()
	turn := f.act(combat.EncounterRetreat, "", uuid.Nil, 18, 8, 6, 6)
	hits := opportunityReceipts(t, turn)
	if len(hits) != 1 || hits[0].Damage != 17 || hits[0].Resistance == nil || hits[0].Resistance.Before != 22 || hits[0].Resistance.After != 17 || f.hp() != hp-17 {
		t.Fatalf("expected one mixed hit (10 Slashing→5, 12 Necrotic unchanged): %+v %s", hits, turn.Narrative)
	}
	parts := hits[0].Resistance.Applied
	if len(parts) != 1 || parts[0].DamageType != "slashing" || parts[0].Before != 10 || parts[0].After != 5 {
		t.Fatalf("wrong damage part resisted: %+v", parts)
	}
}
