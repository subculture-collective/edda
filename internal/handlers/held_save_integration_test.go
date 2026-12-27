//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const survivorAnswer = "Reroll it with Disciplined Survivor (1 Focus Point)"

// heldSaves is 1 while an action waits for the choice on a failed save.
func (f *featureTable) heldSaves() int {
	return f.number(`SELECT (stats ? 'srd521_held_save')::int FROM player_characters WHERE id=$1`, f.actor)
}

// saveAnswer is one choice on the waiting failed save.
func saveAnswer(choice string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: choice}
}

// #797 and #812: a Mummy's glare that a Monk fails to resist holds the whole
// turn, and the choice goes on with the same dice.
func TestIntegrationHeldSaveInAFight(t *testing.T) {
	for _, reroll := range []bool{true, false} {
		// Level 14: Wisdom +1 and proficiency +5 make the save +6 against DC 11.
		f := newMonkTable(t, 14, experienceFor(14))
		f.facesFoe(srd521.FoeMummy, "", 58, 60)
		request := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
		f.rollsBack(request, []int{3}, actionStages...)
		request, held := f.races(request, 3)
		f.replays(request, held)
		if e := f.encounter(); !e.Active().Player || e.Round != 1 || f.frightenedBy(srd521.MummyGlareSource) || f.monkField("focus_spent") != 0 || f.heldSaves() != 1 {
			t.Fatalf("something of the turn applied: %s", held.Narrative)
		}
		total := f.sheet().FailedSave.Total
		if held.Narrative != "Your Wisdom saving throw against "+f.foe().Name+" failed: total "+strconv.Itoa(total)+". Choose what you do about it. Everything else that is happening waits for that." || total >= 11 || f.sheet().FailedSave.DC != nil {
			t.Fatalf("held: %s", held.Narrative)
		}
		// The dice and the action stay on the server.
		shown := encodeJSON(t, f.sheet().FailedSave) + encodeJSON(t, held)
		for _, secret := range []string{"sides", "face", "expected_revision", "srd521_held_save"} {
			if strings.Contains(shown, secret) {
				t.Fatalf("%q is shown: %s", secret, shown)
			}
		}
		w := f.waits("Your Wisdom saving throw against "+f.foe().Name+" failed", survivorAnswer, "Accept the failure")
		f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, game.HeldSaveReason)
		f.refused(saveAnswer(srd521.FailedSaveIndomitable), "not available")

		if !reroll {
			accepted := f.answers(w, []int{2})
			if e := f.encounter(); !e.Active().Player || e.Round != 2 || !f.frightenedBy(srd521.MummyGlareSource) || f.monkField("focus_spent") != 0 || f.heldSaves() != 0 {
				t.Fatalf("accepted: %s", accepted.Narrative)
			}
			has(t, accepted.Narrative, "Failure: Frightened until the end of the Mummy’s next turn.")
			f.waits("")
			continue
		}
		before := campaignSnapshot(t, f.campaign)
		p := f.previewIntent(saveAnswer(srd521.FailedSaveSurvivor))
		if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureMonksFocus, Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("preview: %+v", p)
		}
		answer := f.request(p, uuid.Nil)
		f.rollsBack(answer, []int{12}, actionStages...)
		answer, result := f.races(answer, 12)
		f.replays(answer, result)
		f.replays(request, held)
		if e := f.encounter(); !e.Active().Player || e.Round != 2 || f.frightenedBy(srd521.MummyGlareSource) || !f.glareImmune() || f.monkField("focus_spent") != 1 || f.heldSaves() != 0 {
			t.Fatalf("rerolled: %s", result.Narrative)
		}
		has(t, result.Narrative, "Disciplined Survivor: the failed Wisdom saving throw (total "+strconv.Itoa(total)+") is rolled again; the new roll (total "+strconv.Itoa(total+9)+") succeeds.")
		f.waits("")
		// The next turn is an ordinary one.
		f.act(combat.EncounterEndTurn, "", uuid.Nil)
	}
}

// Two failed saves in one turn are two choices: the first is kept while the
// second waits.
func TestIntegrationTwoHeldSavesInOneTurn(t *testing.T) {
	f := newResourceTable(t, "fighter", 13, 10)
	f.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, f.actor)
	f.facesFoe("ghast", "", 36, 30)
	hp := f.hp()
	turn := game.ActionIntent{Kind: combat.EncounterEndTurn}
	f.roll(f.request(f.previewIntent(turn), uuid.Nil), 15, 2, 3, 2)
	first := f.waits("Your Constitution saving throw against "+f.foe().Name+" failed", "Reroll it with Indomitable", "Accept the failure")
	if f.hp() != hp || f.ledger().IndomitableSpent != 0 {
		t.Fatal("the claw applied while its save waits")
	}
	// Indomitable answers the claw; then the Fighter's own turn starts in the
	// Ghast's stench and fails that save too.
	second := f.answers(first, []int{1}, 12, 1)
	has(t, second.Narrative, "Indomitable: the failed Constitution saving throw", "Your Constitution saving throw against "+f.foe().Name+" failed")
	if f.hp() != hp || f.ledger().IndomitableSpent != 0 || f.heldSaves() != 1 {
		t.Fatalf("applied early: %s", second.Narrative)
	}
	last := f.answers(f.waits("Your Constitution saving throw against "+f.foe().Name+" failed", "Reroll it with Indomitable", "Accept the failure"), []int{1}, 15)
	if strings.Count(last.Narrative, "Indomitable: ") != 1 || f.ledger().IndomitableSpent != 2 || f.hp() >= hp || f.heldSaves() != 0 {
		t.Fatalf("both answered: %s ledger %+v hp %d of %d", last.Narrative, f.ledger(), f.hp(), hp)
	}
	if player := f.playerActor(); player.Conditions.Has(srd521.ConditionParalyzed) || player.Conditions.Has(srd521.ConditionPoisoned) {
		t.Fatalf("a save that succeeded still took hold: %+v", player.Conditions)
	}
}

// A Warlock answers the save that would end its Concentration; the use stays
// spent although losing Concentration saves the character afterwards.
func TestIntegrationHeldConcentrationSave(t *testing.T) {
	for _, tc := range []struct {
		die  int
		kept bool
	}{{8, true}, {1, false}} {
		f := newWarlockTable(t, 9, map[string]any{"subclass": "fiend-patron"}, "expeditious-retreat")
		f.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, f.actor)
		f.facesFoe("ogre", "", 68, 5)
		f.roll(f.request(f.cast("expeditious-retreat", 5), f.actor))
		f.act(combat.EncounterEndTurn, "", uuid.Nil, 18, 4, 4, 2)
		w := f.waits("Your Constitution saving throw against losing your Concentration failed: total 4 against DC 10.", "Add 1d10 with Dark One’s Own Luck", "Accept the failure")
		result := f.answers(w, []int{1}, tc.die)
		if concentrating := f.concentrationOf() != nil; concentrating != tc.kept || f.ledger().OwnLuckSpent != 1 {
			t.Fatalf("die %d: concentrating %t, ledger %+v: %s", tc.die, concentrating, f.ledger(), result.Narrative)
		}
	}
}

// A Death Saving Throw is a saving throw: the choice comes before the failure
// counts.
func TestIntegrationHeldDeathSave(t *testing.T) {
	f := newResourceTable(t, "fighter", 9, 10)
	f.exec(`UPDATE player_characters SET hp=0,stats=stats||'{"srd521_conditions":{"unconscious":true,"prone":true},"srd521_death_saves":{"failures":2}}'::jsonb WHERE id=$1`, f.actor)
	f.act(srd521.DeathSave, "", uuid.Nil, 4)
	w := f.waits("Your Death Saving Throw failed: total 4 against DC 10.", "Reroll it with Indomitable", "Accept the failure")
	// A story turn waits for it.
	var refused engine.PlayerCannotActError
	if _, err := f.featureEngine().ProcessTurn(t.Context(), f.campaign, "I crawl away."); !errors.As(err, &refused) || refused.Reason != game.HeldSaveReason {
		t.Fatalf("story turn: %v", err)
	}
	// 3 and the Fighter level 9 reach 12.
	result := f.answers(w, []int{1}, 3)
	var stats struct {
		Saves srd521.DeathSaves `json:"srd521_death_saves"`
	}
	var saved []byte
	f.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&saved))
	f.must(json.Unmarshal(saved, &stats))
	if stats.Saves != (srd521.DeathSaves{Successes: 1, Failures: 2}) || f.ledger().IndomitableSpent != 1 {
		t.Fatalf("saves %+v: %s", stats.Saves, result.Narrative)
	}
	// With no use left the next failure kills at once.
	f.act(srd521.DeathSave, "", uuid.Nil, 4)
	if f.number(`SELECT (stats#>>'{srd521_death_saves,dead}')::boolean::int FROM player_characters WHERE id=$1`, f.actor) != 1 || f.heldSaves() != 0 {
		t.Fatal("the third failure didn't count")
	}
}

// When the held action can't go on any more, nothing of it happens and nothing
// is spent.
func TestIntegrationHeldActionIsDropped(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"subclass": "fiend-patron"}, srd521.ContactOtherPlaneSpell)
	yes := true
	question := srd521.ContactQuestionRuling{ID: uuid.New(), Question: "Is it open?", Answer: "Yes"}
	ruling := srd521.ContactRuling{Profile: srd521.ContactRulingProfile, EntityID: uuid.New(), EntityKind: "knowledgeable-entity", OtherPlane: &yes, Questions: []srd521.ContactQuestionRuling{question}}
	f.must(f.featureEngine().SetContactRuling(t.Context(), f.campaign, testUserID, f.actor, ruling))
	cast := func() *game.WaitingChoice {
		f.roll(f.request(f.previewIntent(castIntent("contact-other-plane", 5)), f.actor), 2)
		return f.waits("Your Intelligence saving throw against Contact Other Plane failed", "Add 1d10 with Dark One’s Own Luck", "Accept the failure")
	}
	w := cast()
	if f.ledger().PactSlotsSpent != 0 {
		t.Fatal("the slot was spent while the save waits")
	}
	f.spend(map[string]any{"pact_slots_spent": 2})
	dropped := f.answers(w, []int{1})
	has(t, dropped.Narrative, "can't go on any more")
	if ledger := f.ledger(); ledger.OwnLuckSpent != 0 || ledger.PactSlotsSpent != 2 || f.heldSaves() != 0 {
		t.Fatalf("dropped: %+v", ledger)
	}
	f.waits("")

	// The same cast goes through once it can.
	f.spend(map[string]any{"pact_slots_spent": 0})
	done := f.answers(cast(), []int{1}, 10, 1, 1, 1, 1, 1, 1)
	if ledger := f.ledger(); ledger.OwnLuckSpent != 1 || ledger.PactSlotsSpent != 1 {
		t.Fatalf("cast: %+v %s", ledger, done.Narrative)
	}
}
