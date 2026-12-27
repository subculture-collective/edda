//go:build integration

package handlers_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// waits reads what waits for the character as the terminal's /answer does, and
// checks that it says want, that the character's records show the same and that
// each listed answer can be given.
func (f *featureTable) waits(want string, answers ...string) *game.WaitingChoice {
	f.t.Helper()
	before := campaignSnapshot(f.t, f.campaign)
	w, err := f.featureEngine().WaitingChoice(f.t.Context(), f.campaign)
	f.must(err)
	records, err := f.featureEngine().PlayerRecords(f.t.Context(), f.campaign)
	f.must(err)
	if !reflect.DeepEqual(records.Character.Waiting, w) {
		f.t.Fatalf("records show %+v, not %+v", records.Character.Waiting, w)
	}
	if w == nil {
		if want != "" {
			f.t.Fatalf("nothing waits, want %q", want)
		}
		return nil
	}
	var labels []string
	for _, answer := range w.Answers {
		labels = append(labels, answer.Label)
		if p := f.previewIntent(game.ActionIntent{Kind: answer.Kind, EntryID: answer.EntryID}); !p.Available {
			f.t.Fatalf("%s: %s", answer.Label, p.Reason)
		}
	}
	if want == "" || !strings.Contains(w.Text, want) || !slices.Equal(labels, answers) {
		f.t.Fatalf("%q with %q", w.Text, labels)
	}
	if campaignSnapshot(f.t, f.campaign) != before {
		f.t.Fatal("reading what waits changed the campaign")
	}
	return w
}

// answers confirms the answer with these numbers.
func (f *featureTable) answers(w *game.WaitingChoice, numbers []int, faces ...int) *engine.TurnResult {
	f.t.Helper()
	answer, ok := w.Answer(numbers)
	if !ok {
		f.t.Fatalf("%v isn't offered", numbers)
	}
	p, err := f.featureEngine().PreviewFight(f.t.Context(), f.campaign, game.ActionIntent{Kind: answer.Kind, EntryID: answer.EntryID})
	f.must(err)
	return f.roll(f.request(p, uuid.Nil), faces...)
}

func TestIntegrationWaitingChoiceOfAFailedRoll(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	f.holdDie()
	f.heroic(true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.waits("")
	f.roll(f.request(f.previewIntent(attackIntent(dagger)), f.target), 2)
	w := f.waits("Your Dagger attack against "+f.foe().Name+" missed (total 8).", "Add your Bardic Inspiration die", "Reroll the d20 with Heroic Inspiration", "Accept the failure")
	if hit := receiptAs[srd521.AttackReceipt](t, f.answers(w, []int{1}, 8, 2)); hit.Outcome != "hit" || hit.Total != 16 {
		t.Fatalf("die: %+v", hit)
	}
	f.waits("")

	// A choice that is spent since is not offered again.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.roll(f.request(f.previewIntent(attackIntent(dagger)), f.target), 3)
	w = f.waits("missed (total 9)", "Reroll the d20 with Heroic Inspiration", "Accept the failure")
	if miss := receiptAs[srd521.AttackReceipt](t, f.answers(w, []int{2})); miss.Outcome != "miss" || !f.holdsHeroic() {
		t.Fatalf("accept: %+v", miss)
	}
	f.waits("")
}

func TestIntegrationWaitingChoiceOfSavageAttacker(t *testing.T) {
	f, strike := newSavageTable(t)
	f.roll(f.request(f.previewIntent(strike), f.target), 15, 1, 2, 6, 4)
	w := f.waits("and Savage Attacker rolled its damage dice twice", "Use the first roll: 3 + 3", "Use the second roll: 6 + 4")
	f.answers(w, []int{2})
	if hp := wolfHP(f); hp != 87 {
		t.Fatalf("%d Hit Points left after 6 + 4 + 3", hp)
	}
	f.waits("")
}

func TestIntegrationWaitingChoiceOfAlert(t *testing.T) {
	f := newFeatEncounter(t, []map[string]any{{"grant": "background", "feat": "alert"}}, nil)
	ally := f.addNPC("Hound", 30)
	f.wolfFacts(f.target, 100, 30, "foe", ally)
	f.wolfFacts(ally, 30, 10, "ally")
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), f.target), 7, 15, 1)
	w := f.waits("You rolled Initiative 10. Alert", "Swap with Hound (3)", "Keep the rolled order")
	// The foe bites the Hound, and the Hound bites back once the swap is made.
	f.answers(w, []int{1}, 15, 4, 15, 6)
	if e := f.encounter(); e.AlertSwap || !e.Active().Player || e.Active().Initiative != 3 {
		t.Fatalf("swap: %+v", e.Actors)
	}
	f.waits("")
}

func TestIntegrationWaitingChoiceOfEmpoweredSpell(t *testing.T) {
	f := newMetamagicTable(t, []string{"empowered-spell", "subtle-spell", "distant-spell", "quickened-spell"}, "ray-of-sickness")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,charisma}','14') WHERE id=$1`, f.actor)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.cast("ray-of-sickness+subtle-spell", 2), f.target), 18, 16, 8, 7, 3)
	w := f.waits("reroll up to 2 of its damage dice", "Reroll the d8 that shows 8", "Reroll the d8 that shows 7", "Reroll the d8 that shows 3", "Keep the damage")
	if _, ok := w.Answer([]int{1, 2, 3}); ok {
		t.Fatal("three dice with a Charisma modifier of 2")
	}
	r := receiptAs[engine.EmpoweredDecisionReceipt](t, f.answers(w, []int{3, 1}, 1, 2))
	if !slices.Equal(r.Reroll.After, []int{1, 7, 2}) || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 90 {
		t.Fatalf("reroll: %+v", r)
	}
	f.waits("")
}

func TestIntegrationWaitingChoiceOfSeekingSpell(t *testing.T) {
	f := newMetamagicTable(t, []string{"seeking-spell", "subtle-spell", "distant-spell", "quickened-spell"}, "fire-bolt")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.cast("fire-bolt", 0), f.target), 2, 18)
	w := f.waits("Your Fire Bolt attack against", "Reroll the first d20 with Seeking Spell (1 Sorcery Point)", "Reroll the second d20 with Seeking Spell (1 Sorcery Point)", "Accept the failure")
	f.answers(w, []int{3})
	f.waits("")
}

func TestIntegrationWaitingChoicesOutsideAFight(t *testing.T) {
	f := newFeatureTable(t, "barbarian2")
	f.waits("")
	f.giveHeroic()
	wisdom := game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "wisdom"}
	f.roll(f.request(f.previewIntent(wisdom), uuid.Nil), 17)
	reroll := []string{"Reroll it and use the new number, even if it is lower", "Keep the roll"}
	f.answers(f.waits("the d20 you just rolled (17)", reroll...), []int{2})
	f.waits("")
	if !f.holdsHeroic() {
		t.Fatal("keeping the roll spent Heroic Inspiration")
	}
	// Anything that happens after the roll ends the chance.
	f.roll(f.request(f.previewIntent(wisdom), uuid.Nil), 4)
	f.waits("the d20 you just rolled (4)", reroll...)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_heroic_window,turn}','1') WHERE id=$1`, f.actor)
	f.waits("")

	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_temp_hp":{"amount":5,"source":"srd-5.2.1:test","granted_at":0},"srd521_temp_hp_offer":{"amount":2,"source":"srd-5.2.1:test","granted_at":0}}' WHERE id=$1`, f.actor)
	f.answers(f.waits("2 Temporary Hit Points while you have 5", "Keep your 5", "Take the 2 new ones instead"), []int{2})
	f.waits("")
	if held := f.number(`SELECT (stats#>>'{srd521_temp_hp,amount}')::int FROM player_characters WHERE id=$1`, f.actor); held != 2 {
		t.Fatalf("%d Temporary Hit Points", held)
	}
}
