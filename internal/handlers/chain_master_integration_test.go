//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// invested is a level 5 Warlock with Pact of the Chain, the invocations named,
// and a Sphinx of Wonder familiar in an encounter with a Bandit that is ruled
// 30 feet from the Warlock and within 5 feet of the familiar.
func invested(t *testing.T, invest bool) (*featureTable, uuid.UUID) {
	t.Helper()
	return chained(t, srd521.SphinxForm, invest)
}

// chained is invested for any form of Pact of the Chain.
func chained(t *testing.T, form string, invest bool) (*featureTable, uuid.UUID) {
	t.Helper()
	f, id := chainCaster(t, form, invest)
	_, version, err := srd521.BanditRecord()
	f.must(err)
	f.exec(`UPDATE npcs SET hp=40,properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"bandit-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none","bandit":{"version":"%s","action_id":"scimitar"}}}`, f.actor, version))
	f.act(combat.EncounterStart, "", f.target, 18, 1, 10)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		d := 30
		e.Space.DistanceFeet, e.Space.Near = &d, []uuid.UUID{id}
		return nil
	})
	return f, id
}

// chainCaster is a level 5 Warlock with Pact of the Chain whose familiar is 10 feet away,
// before a fight.
func chainCaster(t *testing.T, form string, invest bool) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newWarlockTable(t, 5, map[string]any{}, "eldritch-blast", "chill-touch", "hex")
	f.openFoe()
	entries := []string{srd521.FeaturePactOfTheChain}
	cast := srd521.FindFamiliarSpell + ":" + srd521.ChainCastPrefix + form
	if invest {
		entries = append(entries, srd521.FeatureInvestment)
		cast += "@" + srd521.InvestmentFly
	}
	for _, entry := range entries {
		f.roll(f.request(f.previewIntent(warlockChoice("invocation/"+entry)), uuid.Nil))
	}
	f.familiarSpace(10, true)
	f.incense(10)
	receipt := f.confirmCast(f.previewIntent(familiarIntent(cast, 0)))
	if invest != strings.Contains(receipt.Results[0].Outcome, "feet from Investment of the Chain Master") {
		t.Fatalf("cast: %+v", receipt.Results)
	}
	return f, f.familiarID()
}

func familiarCommand(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterCommandFamiliar, EntryID: entry}
}

// Investment of the Chain Master (#1546, #1548, #1550) and the Sphinx of
// Wonder's Rend (#1686, #1687): the familiar gains the chosen speed, attacks
// on a Bonus Action command with Radiant damage, and takes a hit at half
// damage for the Warlock's Reaction.
func TestIntegrationInvestmentOfTheChainMaster(t *testing.T) {
	f, id := invested(t, true)
	s := f.summonOf(id)
	m, err := s.Record()
	if err != nil || s.Investment != srd521.InvestmentFly || m.Speeds["fly"] != 40 || m.AC != 13 || m.HP.Average != 24 || s.CreatureType() != "celestial" {
		t.Fatalf("sphinx: %+v %+v %v", s, m, err)
	}
	f.refused(familiarCommand("attack-fire"), "choose the familiar's attack")
	f.refused(familiarCommand(srd521.SummonCommandDodge), "choose the familiar's attack")
	f.refused(game.ActionIntent{Kind: combat.EncounterFamiliarWard}, "No eligible reaction")

	// Nobody rules the Bandit beside the familiar. It flies 40 feet and gets within 5 feet
	// of a Bandit at 55 feet, not of one at 60.
	bandit := func(feet int, near ...uuid.UUID) {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Space.DistanceFeet, e.Space.Near = &feet, near
			return nil
		})
	}
	bandit(60)
	f.refused(familiarCommand(srd521.SummonCommandAttack), "Your familiar can't get to a foe in one turn")
	bandit(55)
	if p := f.previewIntent(familiarCommand(srd521.SummonCommandAttack)); !p.Available {
		t.Fatalf("at 55 feet: %s", p.Reason)
	}
	bandit(30, id)

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(familiarCommand(srd521.SummonCommandAttackRadiant))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("command preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	f.replays(request, result)
	if f.actor2(id).Foe.Summon.Command != srd521.SummonCommandAttackRadiant || f.encounter().Budget.BonusAction {
		t.Fatalf("command: %+v", f.actor2(id).Foe.Summon)
	}
	f.refused(familiarCommand(srd521.SummonCommandAttack), "bonus action already spent")

	// Rend: d20 15+5 hits, d4 4+3 Slashing made Radiant and 2d6 12 Radiant,
	// 19 in all. The Bandit then hits the familiar (d20 15, d6 6+1) and the hit
	// waits for the Reaction.
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 4, 6, 6, 15, 6)
	got := npcReceipts(t, result)
	if len(got) != 1 || got[0].Weapon != "Rend" || got[0].DamageType != "radiant" || got[0].Damage != 19 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 21 {
		t.Fatalf("rend: %+v %s", got, result.Narrative)
	}
	pending := f.encounter().Reaction.Pending
	if pending == nil || pending.FamiliarWard == nil || pending.FamiliarWard.Attack.Damage != 7 || f.number(`SELECT hp FROM npcs WHERE id=$1`, id) != 24 || !strings.Contains(result.Narrative, "Give your familiar Resistance") {
		t.Fatalf("window: %+v %s", pending, result.Narrative)
	}
	if f.actor2(id).Foe.Summon.Command != "" {
		t.Fatal("the command outlived its one Attack action")
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, "pending reaction")
	ward := f.previewIntent(game.ActionIntent{Kind: combat.EncounterFamiliarWard})
	if !ward.Available || !slices.Contains(ward.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) {
		t.Fatalf("ward preview: %+v", ward)
	}
	request = f.request(ward, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result = f.races(request)
	f.replays(request, result)
	if !strings.Contains(result.Narrative, "3 slashing damage") {
		t.Fatalf("halved: %s", result.Narrative)
	}
	if hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, id); hp != 21 || f.encounter().Reaction.Pending != nil || !f.encounter().Active().Player {
		t.Fatalf("ward: hp %d %+v %s", hp, f.encounter().Reaction, result.Narrative)
	}

	// The Reaction is back at the start of the Warlock's turn. Without a command the
	// familiar Dodges; declining costs nothing and the hit is whole.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 15, 6)
	if f.encounter().Reaction.Pending == nil {
		t.Fatalf("no second window: %+v", f.encounter().Reaction)
	}
	f.act(combat.EncounterDecline, "", uuid.Nil)
	if hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, id); hp != 14 || !f.encounter().Reaction.Available {
		t.Fatalf("decline: hp %d %+v", hp, f.encounter().Reaction)
	}
}

// A Pact of the Chain familiar without Investment never attacks and draws no
// Reaction window.
func TestIntegrationChainFamiliarWithoutInvestment(t *testing.T) {
	f, id := invested(t, false)
	f.refused(familiarCommand(srd521.SummonCommandAttack), "No familiar infused")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 15, 6)
	if f.encounter().Reaction.Pending != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, id) != 17 {
		t.Fatalf("plain familiar: %+v hp %d", f.encounter().Reaction, f.number(`SELECT hp FROM npcs WHERE id=$1`, id))
	}
}
