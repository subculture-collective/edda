package srd521

import (
	"strings"
	"testing"
)

// A failed ability check of the character whose outcome the player is told
// offers the features that act on it, and the answer changes the check (#738).
func TestAFailedAbilityCheckIsAnswered(t *testing.T) {
	fighter := resourceBuild(t, "fighter", 7, 10).sheet()
	rogue := rogueBuild(t, 20).sheet()
	barbarian := newFeatureBuild(t, "barbarian18").sheet()
	arcana := Check{Kind: AbilityCheck, Ability: "intelligence", Skill: "arcana", Tester: "hero"}
	athletics := Check{Kind: AbilityCheck, Ability: "strength", Skill: "athletics", Tester: "hero"}
	heroic := RollFacts{Heroic: true}
	for name, tc := range map[string]struct {
		sheet  *CharacterSheet
		check  Check
		dc     int
		answer TestAnswer
		faces  []int
		// after is the total that counts, without the check's modifier.
		after          int
		success, spent bool
		note           string
	}{
		"tactical mind":             {fighter, arcana, 14, TestAnswer{Option: RollTactical}, []int{6, 9}, 15, true, true, "Tactical Mind on the failed check: 9 (1d10) added"},
		"tactical mind, not enough": {fighter, arcana, 19, TestAnswer{Option: RollTactical}, []int{6, 2}, 8, false, false, "Nothing is spent."},
		"stroke of luck":            {rogue, arcana, 15, TestAnswer{Option: RollLuck}, []int{3}, 20, true, true, "the d20 3 becomes 20"},
		// Reliable Talent counted the 3 as a 10, so the 20 adds ten, not seventeen.
		"stroke of luck over reliable talent": {rogue, athletics, 25, TestAnswer{Option: RollLuck}, []int{3}, 20, true, true, "the d20 3 becomes 20"},
		// The new d20 counts as 10 as well.
		"heroic with reliable talent": {rogue, athletics, 29, TestAnswer{Option: RollHeroic, Facts: heroic}, []int{12, 4}, 10, false, true, "the d20 12 becomes 4 (counts as 10)"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.answer.Sheet = tc.sheet
			dice := &answering{zeroFaces: zeroFaces(tc.faces), miss: &tc.answer}
			r, err := ResolveCheck(tc.sheet, tc.check, Difficulty{Value: tc.dc, OutcomeKnown: true}, dice)
			if err != nil {
				t.Fatal(err)
			}
			got := r.PlayerReceipt()
			want := map[bool]string{true: "success", false: "failure"}[tc.success]
			if len(dice.zeroFaces) != 0 || len(dice.spent) != 1 || got.RollChoice != dice.spent[0] || got.RollChoice.Spent != tc.spent || got.Total != tc.after+got.Modifier.Value || got.Outcome != want || r.Success() != tc.success {
				t.Fatalf("%+v choice %+v", got, got.RollChoice)
			}
			if note := got.RollChoice.Note(); !strings.Contains(note, tc.note) {
				t.Errorf("note %q", note)
			}
		})
	}

	// Indomitable Might: an added number counts from the rolled total, and the
	// Strength score stays the least.
	score := barbarian.Abilities["strength"].Score
	die := TestAnswer{Option: RollInspiration, Sheet: barbarian, Facts: RollFacts{Held: &HeldInspiration{Die: 8, GivenBy: "bard", ExpiresAt: 3600}}}
	dice := &answering{zeroFaces: zeroFaces{2, 5}, miss: &die}
	r, err := ResolveCheck(barbarian, athletics, Difficulty{Value: score + 5}, dice)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.PlayerReceipt(); got.Total != score || got.IndomitableMight == nil || got.Outcome != "unknown" || got.RollChoice == nil || r.Success() {
		t.Fatalf("might: %+v", got)
	}
}

func TestAnAbilityCheckAsksOnlyItsTester(t *testing.T) {
	fighter := resourceBuild(t, "fighter", 7, 10).sheet()
	check := Check{Kind: AbilityCheck, Ability: "intelligence", Tester: "hero"}
	dice := &answering{zeroFaces: zeroFaces{2}}
	r, err := ResolveCheck(fighter, check, Difficulty{Value: 15, OutcomeKnown: true}, dice)
	if err != nil || len(dice.missed) != 1 || dice.missed[0].By != "hero" || dice.missed[0].DC != nil || r.PlayerReceipt().RollChoice != nil {
		t.Fatalf("asked %+v %v", dice.missed, err)
	}
	if h := HoldTest(dice.missed[0], []string{RollTactical, RollAccept}); h.Text != "Your Intelligence check failed: total 2." || h.answers()[1].Label != "Accept the failure" || !strings.Contains(h.answers()[0].Label, "Tactical Mind") {
		t.Fatalf("held %+v", h)
	}
	known := *dice
	known.zeroFaces, known.missed = zeroFaces{2}, nil
	if _, err := ResolveCheck(fighter, check, Difficulty{Value: 15, PlayerKnown: true, OutcomeKnown: true}, &known); err != nil || HoldTest(known.missed[0], nil).Text != "Your Intelligence check failed: total 2 against DC 15." {
		t.Fatalf("known %+v %v", known.missed, err)
	}
	// A success, a check nobody may answer and a saving throw ask nothing.
	for name, c := range map[string]struct {
		check Check
		face  int
	}{
		"success":      {check, 18},
		"no tester":    {Check{Kind: AbilityCheck, Ability: "intelligence"}, 2},
		"saving throw": {Check{Kind: SavingThrow, Ability: "intelligence", Tester: "hero"}, 2},
	} {
		dice := &answering{zeroFaces: zeroFaces{c.face}}
		if _, err := ResolveCheck(fighter, c.check, Difficulty{Value: 15, OutcomeKnown: true}, dice); err != nil || len(dice.missed) != 0 {
			t.Errorf("%s asked %+v %v", name, dice.missed, err)
		}
	}
}

func TestDarkOnesOwnLuckActsOnAFailedCheck(t *testing.T) {
	b := resourceBuild(t, "warlock", 6, 16)
	b.build.Features.Subclass = FiendPatron
	warlock := b.sheet()
	check := FailedRoll{Kind: RollCheck, Die: 5, Single: true, Total: 7}
	if options := RollOptions(warlock, check, RollFacts{}); len(options) != 2 || options[0] != RollOwnLuck {
		t.Fatalf("options %v", options)
	}
	if options := RollOptions(warlock, FailedRoll{Kind: RollAttack, Die: 5, Single: true, Total: 7}, RollFacts{}); options != nil {
		t.Fatalf("attack options %v", options)
	}
	r, err := ResolveRollChoice(warlock, check, 15, RollOwnLuck, RollFacts{}, &zeroFaces{3})
	if err != nil || r.Success || !r.Spent || r.After != 10 || !strings.Contains(r.Note(), "Dark One’s Own Luck") {
		t.Fatalf("%+v %v", r, err)
	}
}
