//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/google/uuid"
)

// answer takes one choice on the roll that waits.
func (f *storyFixture) answer(choice string, faces ...int) *engine.TurnResult {
	f.t.Helper()
	c, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	a, err := game.PrepareStoredAction(f.t.Context(), testPool, c, pc, game.ActionIntent{ActorID: f.actor, Kind: srd521.FailedSaveChoice, EntryID: choice}, false)
	f.must(err)
	if !a.Preview.Available {
		f.t.Fatalf("%s: %s", choice, a.Preview.Reason)
	}
	f.faces.faces, f.faces.calls = faces, 0
	result, err := f.storyEngine().ConfirmAction(f.t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: a.Preview.ExpectedRevision, Intent: a.Preview.Intent})
	f.must(err)
	return result
}

func (f *storyFixture) keeps(key string) (kept bool) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), `SELECT stats ? $2 FROM player_characters WHERE id=$1`, f.actor, key).Scan(&kept))
	return kept
}

// A check the story asked for, which the player sees fail, waits for the
// features that act on it. The answer decides what the storyteller hears (#738).
func TestIntegrationStoryCheckWaitsForAFeature(t *testing.T) {
	helped := func(t *testing.T) *storyFixture {
		f := newStoryFixture(t)
		f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true,"srd521_bardic_inspiration":{"die":8,"given_by":"bard-1","given_at":28800,"expires_at":32400}}'::jsonb WHERE id=$1`, f.actor)
		return f
	}
	athletics := map[string]any{"kind": "ability-check", "skill": "athletics"}

	t.Run("a feature makes it a success", func(t *testing.T) {
		f := helped(t)
		f.asks(athletics)
		held := f.roll(srd521.AbilityCheck, "", "athletics", 3)
		has(t, held.Narrative, "Your Strength (Athletics) check failed: total 8.", "Choose what you do about it.")
		if strings.Contains(held.Narrative, "12") || !f.keeps(srd521.HeldSaveKey) || f.asked().Rolled || f.shown(t).Status != api.AskedCheckWaiting {
			t.Fatalf("held: %s, %+v", held.Narrative, f.asked())
		}
		if _, err := f.storyEngine().ProcessTurn(t.Context(), f.campaign, "I go on."); err == nil || !strings.Contains(err.Error(), game.HeldSaveReason) {
			t.Fatalf("the story went on: %v", err)
		}
		result := f.answer(srd521.RollInspiration, 5)
		has(t, result.Narrative, "This is the roll the story asked for", "Bardic Inspiration on the failed check: 5 (1d8) added, total 8 to 13; it succeeds.")
		if a := f.asked(); !a.Rolled || !a.Success || a.Total != 13 || f.keeps(srd521.HeldInspirationKey) || f.keeps("srd521_heroic_window") {
			t.Fatalf("answered: %+v", a)
		}
		f.say("I go on.", tells("You are over."))
		has(t, f.model.systems[0], "The player rolled 13: success.")
	})

	t.Run("accepted", func(t *testing.T) {
		f := helped(t)
		f.asks(athletics)
		f.roll(srd521.AbilityCheck, "", "athletics", 3)
		f.answer(srd521.RollAccept)
		// Heroic Inspiration was one of the choices, so it isn't offered again.
		if a := f.asked(); !a.Rolled || a.Success || a.Total != 8 || !f.keeps(srd521.HeldInspirationKey) || f.keeps("srd521_heroic_window") {
			t.Fatalf("accepted: %+v", a)
		}
	})

	t.Run("nobody asked for it", func(t *testing.T) {
		f := helped(t)
		if plain := f.roll(srd521.AbilityCheck, "", "athletics", 2); !strings.Contains(plain.Narrative, "recorded") || f.keeps(srd521.HeldSaveKey) || !f.keeps("srd521_heroic_window") {
			t.Fatalf("plain roll: %s", plain.Narrative)
		}
	})

	t.Run("a success asks nothing", func(t *testing.T) {
		f := helped(t)
		f.asks(athletics)
		if rolled := f.roll(srd521.AbilityCheck, "", "athletics", 15); f.keeps(srd521.HeldSaveKey) || !f.keeps("srd521_heroic_window") || !f.asked().Success {
			t.Fatalf("success: %s", rolled.Narrative)
		}
	})

	// A level 2 Fighter still has the first Fighter record, which counts the
	// Second Winds that are left.
	t.Run("Tactical Mind at level 2", func(t *testing.T) {
		for die, spent := range map[int]int{1: 0, 9: 1} {
			f := newStoryFixture(t)
			f.exec(`UPDATE player_characters SET level=2,experience=300,max_hp=20,stats=jsonb_set(stats,'{srd521}',(stats->'srd521')||'{"second_wind":2,"hit_dice":2,"advancement":{"choice":"fixed","die":6,"hp_gain":8}}'::jsonb) WHERE id=$1`, f.actor)
			f.asks(athletics)
			f.roll(srd521.AbilityCheck, "", "athletics", 3)
			result := f.answer(srd521.RollTactical, die)
			var left int
			f.must(testPool.QueryRow(t.Context(), `SELECT (stats#>>'{srd521,second_wind}')::int FROM player_characters WHERE id=$1`, f.actor).Scan(&left))
			if a := f.asked(); a.Success != (spent == 1) || a.Total != 8+die || left != 2-spent {
				t.Fatalf("%s: %+v, %d Second Winds left", result.Narrative, a, left)
			}
		}
	})

	t.Run("a saving throw", func(t *testing.T) {
		f := helped(t)
		f.asks(map[string]any{"kind": "saving-throw", "ability": "wisdom"})
		held := f.roll(srd521.SavingThrow, "wisdom", "", 3)
		has(t, held.Narrative, "Your Wisdom saving throw failed: total ")
		if result := f.answer(srd521.FailedSaveHeroic, 19); !f.asked().Success || !strings.Contains(result.Narrative, "Heroic Inspiration: the d20 of the failed Wisdom saving throw") {
			t.Fatalf("reroll: %s, %+v", result.Narrative, f.asked())
		}
	})
}

// Checks outside a fight hold their whole action: here ten hours, the coins and
// the scroll that copying a spell costs.
func TestIntegrationACopyWaitsForAFeature(t *testing.T) {
	for _, accept := range []bool{false, true} {
		f := newWizardCastTable(t)
		f.pouch(30000)
		f.holdDie()
		scroll := f.scrollOf("cone-of-cold", 5)
		now := f.clock()
		request := f.request(f.previewIntent(copyIntent(scroll)), uuid.Nil)
		f.rollsBack(request, []int{3}, actionStages...)
		request, held := f.races(request, 3)
		f.replays(request, held)
		has(t, held.Narrative, "Your Intelligence (Arcana) check failed: total ", " against DC 15.")
		if f.heldSaves() != 1 || f.quantity(scroll) != 1 || f.copper() != 30000 || f.clock() != now || !f.holdsDie() {
			t.Fatalf("something applied: %s", held.Narrative)
		}
		f.refused(copyIntent(scroll), game.HeldSaveReason)
		w := f.waits("Your Intelligence (Arcana) check failed", "Add your Bardic Inspiration die", "Accept the failure")
		if accept {
			f.answers(w, []int{2})
			if slices.Contains(f.book(), "cone-of-cold") || f.quantity(scroll) != 0 || !f.holdsDie() || f.heldSaves() != 0 {
				t.Fatal("accepting didn't let the failure stand")
			}
			continue
		}
		answer := f.request(f.previewIntent(saveAnswer(srd521.RollInspiration)), uuid.Nil)
		f.rollsBack(answer, []int{8}, copyStages...)
		answer, result := f.races(answer, 8)
		f.replays(answer, result)
		has(t, result.Narrative, "Bardic Inspiration on the failed check: 8 (1d8) added", "it succeeds.")
		if !slices.Contains(f.book(), "cone-of-cold") || f.quantity(scroll) != 0 || f.copper() != 5000 || f.clock() != now+10*3600 || f.holdsDie() || f.heldSaves() != 0 {
			t.Fatalf("copied: book %v, %d CP, clock %d", f.book(), f.copper(), f.clock())
		}
	}
}

// Dark One's Own Luck acts on a failed check, not only on a save (#1499).
func TestIntegrationDarkOnesOwnLuckOnAFailedCheck(t *testing.T) {
	f := newWarlockTable(t, 6, map[string]any{"subclass": srd521.FiendPatron})
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.behind("total", false)
	f.act(combat.EncounterHide, "", uuid.Nil, 4)
	w := f.waits("Your Hide check failed", "Add 1d10 with Dark One’s Own Luck", "Accept the failure")
	left, _ := srd521.DarkOnesOwnLuckUses(f.sheet())
	result := f.answers(w, []int{1}, 10)
	has(t, result.Narrative, "Dark One’s Own Luck on the failed check: 10 (1d10) added")
	if now, _ := srd521.DarkOnesOwnLuckUses(f.sheet()); now != left-1 {
		t.Fatalf("%d uses left of %d", now, left)
	}
}
