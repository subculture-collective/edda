//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const (
	cutRoll    = "Subtract your Bardic Inspiration die from the roll with Cutting Words (Reaction)"
	cutHarm    = "Subtract your Bardic Inspiration die from the damage with Cutting Words (Reaction)"
	leaveRoll  = "Leave it as it is"
	leaveRolls = "Leave it and every later roll of others as it is"
)

// loreTable is a level 3 Lore Bard feet away from the Wolf that fights its friendly
// Wolf, Hound.
func loreTable(t *testing.T, feet int) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newBardTable(t, 3, 16)
	f.spend(map[string]any{"subclass": srd521.CollegeOfLore})
	hound := f.addNPC("Hound", 200)
	f.wolfFacts(f.target, 200, feet, "foe", hound)
	f.wolfFacts(hound, 200, feet, "ally")
	f.act(combat.EncounterStart, "", f.target, 18, 10, 1)
	return f, hound
}

// #519: a foe's hit on a companion waits for the Bard, who can lower the attack or its
// damage. Hound has Armor Class 12 and the foe's Bite +4 for 1d6 + 2.
func TestIntegrationCuttingWordsProtectsACompanion(t *testing.T) {
	f, hound := loreTable(t, 30)
	life := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, hound) }
	turn := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	f.rollsBack(turn, []int{11}, actionStages...)
	turn, held := f.races(turn, 11)
	f.replays(turn, held)
	f.waits("attack hits Hound.", cutRoll, cutHarm, leaveRoll, leaveRolls)
	if e := f.encounter(); !e.Active().Player || life() != 200 || f.ledger().InspirationSpent != 0 {
		t.Fatalf("something of the turn applied: %s", held.Narrative)
	}
	p := f.previewIntent(saveAnswer(srd521.NearbyCut))
	if !p.Available || len(p.Costs) != 2 || p.Costs[0].ResourceID != "reaction" || p.Costs[1].ResourceID != srd521.FeatureBardicInspiration {
		t.Fatalf("preview: %+v", p)
	}
	answer := f.request(p, uuid.Nil)
	f.rollsBack(answer, []int{4, 1}, actionStages...)
	// 15 becomes 11. Hound misses in its turn.
	answer, result := f.races(answer, 4, 1)
	f.replays(answer, result)
	has(t, result.Narrative, "Cutting Words subtracts 4 (1d6):", "attack roll now misses.")
	if life() != 200 || f.ledger().InspirationSpent != 1 || f.heldSaves() != 0 {
		t.Fatalf("lowered: %d left, %d spent: %s", life(), f.ledger().InspirationSpent, result.Narrative)
	}

	// The Reaction is back on the Bard's turn. The next hit does less damage.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 18)
	f.answers(f.waits("attack hits Hound.", cutHarm, leaveRoll, leaveRolls), []int{1}, 5, 3, 1)
	if life() != 200-(5+2-3) || f.ledger().InspirationSpent != 2 {
		t.Fatalf("less damage: %d left, %d spent", life(), f.ledger().InspirationSpent)
	}

	// Left alone, the hit lands and nothing is spent.
	f.standsAll()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 18)
	f.answers(f.waits("attack hits Hound.", cutHarm, leaveRoll, leaveRolls), []int{2}, 5, 1)
	if life() != 200-4-7 || f.ledger().InspirationSpent != 2 {
		t.Fatalf("left alone: %d left, %d spent", life(), f.ledger().InspirationSpent)
	}

	// Without a use or a Reaction, or from 61 feet, nothing is asked.
	f.standsAll()
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Reaction.Available = false; return nil })
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,inspiration_spent}','3') WHERE id=$1`, f.actor)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 18, 5, 1)
	f.waits("")
	if life() != 200-4-7-7 {
		t.Fatalf("nothing left to spend: %d left", life())
	}
	g, _ := loreTable(t, 61)
	g.act(combat.EncounterEndTurn, "", uuid.Nil, 18, 5, 1)
	g.waits("")
}

// standsAll has every creature of the fight on its feet.
func (f *featureTable) standsAll() {
	f.t.Helper()
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			e.Actors[i].Prone = false
		}
		return nil
	})
}

// #519: a foe's successful ability check waits too. Here it is the one with which it
// would see through the Bard's own Phantasmal Force.
func TestIntegrationCuttingWordsOnAFoesAbilityCheck(t *testing.T) {
	s := travelTable(t, "bard", phantasmalForce)
	s.here("Wight", 20, "Bram")
	s.against(20, map[string]string{"Bram": "wight"})
	has(t, s.asked(phantasmalForce, 2, cage("harmless", "studies"), 1, "Bram"), "takes the phantasm for real")
	dc := s.phantasm().DC
	uses := s.ledger().InspirationSpent
	s.ends(dc)
	w := s.featureTable.waits("Bram succeeds on its Intelligence check.", cutRoll, leaveRoll, leaveRolls)
	result := s.answers(w, []int{1}, 1)
	has(t, result.Narrative, "Cutting Words subtracts 1 (1d12): Bram’s Intelligence check now fails.", "still takes it for real")
	if s.phantasm() == nil || s.concentrationOf() == nil || s.ledger().InspirationSpent != uses+1 || strings.Contains(result.Narrative, "ends.") {
		t.Fatalf("the phantasm: %+v, %d uses spent: %s", s.phantasm(), s.ledger().InspirationSpent, result.Narrative)
	}
	// Left alone, the creature sees through it.
	s.ends(dc)
	has(t, s.answers(s.featureTable.waits("Bram succeeds on its Intelligence check.", cutRoll, leaveRoll, leaveRolls), []int{2}).Narrative, "knows it for an illusion")
	if s.phantasm() != nil || s.concentrationOf() != nil {
		t.Fatal("the phantasm goes on")
	}
}
