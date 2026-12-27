//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// charmTable is a Bard in a fight with one roster creature, on the Bard's turn. The
// Bard's Wisdom saves add 1.
func charmTable(t *testing.T, level int, slug, tactic string, hp, distance int) *featureTable {
	t.Helper()
	f := newBardTable(t, level, 16)
	f.facesFoe(slug, tactic, hp, distance)
	return f
}

// facesFoe starts a fight with one roster creature, on the character's turn.
func (f *featureTable) facesFoe(slug, tactic string, hp, distance int) {
	t := f.t
	t.Helper()
	var facts map[string]any
	f.must(json.Unmarshal([]byte(rosterRuling(t, f.actor, slug, distance)), &facts))
	if tactic != "" {
		facts["tactic"] = tactic
	}
	if slug == srd521.FoeMummy {
		facts["foe"].(map[string]any)["size"] = "medium"
	}
	raw, err := json.Marshal(map[string]any{"srd521_target": facts})
	f.must(err)
	f.exec(`UPDATE npcs SET properties=$2::jsonb,hp=$3 WHERE id=$1`, f.target, raw, hp)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if !f.encounter().Active().Player {
		t.Fatal("the creature went first")
	}
}

func (f *featureTable) frightenedBy(source string) bool {
	f.t.Helper()
	return slices.ContainsFunc(f.encounter().Actors, func(a combat.EncounterActor) bool {
		return a.Player && a.Conditions.HasFromSource(srd521.ConditionFrightened, source)
	})
}

func (f *featureTable) glareImmune() bool {
	f.t.Helper()
	return f.number(`SELECT count(*) FROM srd521_mummy_glare_immunities WHERE campaign_id=$1 AND source_id=$2 AND recipient_id=$3`, f.campaign, f.target, f.actor) == 1
}

// waitsForBard ends the Bard's turn with the faces and requires that the failed save waits.
func (f *featureTable) waitsForBard(effect string, faces ...int) *engine.TurnResult {
	f.t.Helper()
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, faces...)
	e := f.encounter()
	if !e.CharmPending() || e.Active().Player || !e.Reaction.Available || e.Reaction.Pending.Charm.Effect != effect {
		f.t.Fatalf("nothing waits: %+v %s", e.Reaction, turn.Narrative)
	}
	has(f.t, turn.Narrative, "You failed the save, and "+effect+" would give you the Frightened condition. Use Countercharm")
	if strings.Contains(turn.Narrative, "immune") || strings.Contains(turn.Narrative, "until the end") {
		f.t.Fatalf("the effect took hold: %s", turn.Narrative)
	}
	return turn
}

func TestIntegrationCountercharmAnswersDreadfulGlare(t *testing.T) {
	for _, saved := range []bool{true, false} {
		t.Run(map[bool]string{true: "second save succeeds", false: "second save fails"}[saved], func(t *testing.T) {
			f := charmTable(t, 7, srd521.FoeMummy, "", 58, 60)
			f.waitsForBard("Dreadful Glare", 3)
			if f.frightenedBy(srd521.MummyGlareSource) || f.glareImmune() || len(f.encounter().Timed) != 0 {
				t.Fatal("the glare took hold before the Bard answered")
			}
			f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, "Choose or decline the pending reaction")
			f.refused(game.ActionIntent{Kind: combat.EncounterDash}, "Choose or decline the pending reaction")
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(game.ActionIntent{Kind: srd521.CountercharmAction})
			if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "reaction" || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview: %+v", p)
			}
			has(t, strings.Join(p.Options, " "), "Dreadful Glare (total 4)", "the Frightened condition", "two new d20s")
			req, faces := f.request(p, uuid.Nil), []int{2, 18}
			if !saved {
				faces = []int{4, 2}
			}
			f.rollsBack(req, faces, actionStages[1:]...)
			req, result := f.races(req, faces...)
			f.replays(req, result)
			receipt := receiptAs[srd521.CountercharmReceipt](t, result)
			if receipt.Success != saved || receipt.ConditionApplied == saved || !slices.Equal(receipt.Dice, faces) || receipt.Die != slices.Max(faces) || receipt.Total != slices.Max(faces)+1 {
				t.Fatalf("receipt: %+v", receipt)
			}
			e := f.encounter()
			if !e.Active().Player || e.Round != 2 || e.Reaction.Pending != nil || f.savedBuild().Features.InspirationSpent != 0 {
				t.Fatalf("the Mummy's turn didn't end: %s", result.Narrative)
			}
			if f.frightenedBy(srd521.MummyGlareSource) == saved || f.glareImmune() != saved {
				t.Fatalf("saved %t: %s", saved, result.Narrative)
			}
			if saved {
				has(t, result.Narrative, "keeping 18 for a total of 19", "Success: immune to this Mummy’s Dreadful Glare for 24 hours.")
				return
			}
			has(t, result.Narrative, "keeping 4 for a total of 5", "Failure: Frightened until the end of the Mummy’s next turn.")
			// Its own turn, the one it glared on, doesn't end it.
			if timed := e.Timed; len(timed) != 1 || timed[0].EndsOn != f.target {
				t.Fatalf("timing: %+v", timed)
			}
		})
	}
}

func TestIntegrationCountercharmDeclined(t *testing.T) {
	f := charmTable(t, 7, srd521.FoeMummy, "", 58, 60)
	f.waitsForBard("Dreadful Glare", 3)
	declined := f.act(combat.EncounterDecline, "", uuid.Nil)
	has(t, declined.Narrative, "Countercharm declined. No reaction spent. Dreadful Glare: Failure: Frightened until the end of the Mummy’s next turn.")
	if e := f.encounter(); !e.Active().Player || !e.Reaction.Available || e.Reaction.Pending != nil || !f.frightenedBy(srd521.MummyGlareSource) || f.glareImmune() {
		t.Fatalf("declined: %s", declined.Narrative)
	}
}

// After both Rotting Fists, the glare is the last thing the Mummy does.
func TestIntegrationCountercharmAfterMultiattack(t *testing.T) {
	f := charmTable(t, 7, srd521.FoeMummy, "", 58, 5)
	turn := f.waitsForBard("Dreadful Glare", 2, 2, 3)
	has(t, turn.Narrative, "Rotting Fist: miss")
	f.act(srd521.CountercharmAction, "", uuid.Nil, 12, 1)
	if e := f.encounter(); !e.Active().Player || e.Round != 2 || !f.glareImmune() {
		t.Fatal("the turn didn't end after the answer")
	}
}

func TestIntegrationCountercharmAnswersScare(t *testing.T) {
	for _, saved := range []bool{true, false} {
		f := charmTable(t, 7, "quasit", srd521.FoeTacticScare, 25, 10)
		f.waitsForBard("Scare", 3)
		if f.frightenedBy(srd521.QuasitScareSource) {
			t.Fatal("Scare took hold before the Bard answered")
		}
		faces := []int{2, 3}
		if saved {
			faces = []int{2, 15}
		}
		result := f.act(srd521.CountercharmAction, "", uuid.Nil, faces...)
		if e := f.encounter(); !e.Active().Player || e.Reaction.Pending != nil || f.frightenedBy(srd521.QuasitScareSource) == saved {
			t.Fatalf("saved %t: %s", saved, result.Narrative)
		}
	}
}

func TestIntegrationCountercharmNotOffered(t *testing.T) {
	change := func(set func(e *combat.Encounter)) func(f *featureTable) {
		return func(f *featureTable) {
			f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { set(e); return nil })
		}
	}
	for name, tc := range map[string]struct {
		level   int
		prepare func(f *featureTable)
		immune  bool
	}{
		"below level 7":  {level: 6, prepare: func(*featureTable) {}},
		"Reaction spent": {level: 7, prepare: change(func(e *combat.Encounter) { e.Reaction.Available = false })},
		"already immune": {level: 7, immune: true, prepare: change(func(e *combat.Encounter) { e.Active().Courage = true })},
	} {
		t.Run(name, func(t *testing.T) {
			f := charmTable(t, tc.level, srd521.FoeMummy, "", 58, 60)
			tc.prepare(f)
			turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
			if e := f.encounter(); !e.Active().Player || e.Reaction.Pending != nil || f.frightenedBy(srd521.MummyGlareSource) == tc.immune {
				t.Fatalf("%s", turn.Narrative)
			}
			f.refused(game.ActionIntent{Kind: srd521.CountercharmAction}, "No eligible reaction is pending.")
		})
	}
}
