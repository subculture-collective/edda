package srd521

import (
	"slices"
	"testing"
)

func loreSheet(t *testing.T, level int) *CharacterSheet {
	t.Helper()
	f := resourceBuild(t, "bard", level, 16)
	f.build.Features.Subclass = CollegeOfLore
	return f.sheet()
}

func TestRollOptionsFollowEachFeature(t *testing.T) {
	held := &HeldInspiration{Die: 8, GivenBy: "bard-1", GivenAt: 0, ExpiresAt: BardicInspirationSeconds}
	check := FailedRoll{Kind: RollCheck, Die: 5, Single: true, Total: 7}
	attack := FailedRoll{Kind: RollAttack, Die: 5, Single: true, Total: 10}
	for name, tc := range map[string]struct {
		sheet *CharacterSheet
		roll  FailedRoll
		facts RollFacts
		want  []string
	}{
		"plain character":            {resourceBuild(t, "fighter", 1, 10).sheet(), check, RollFacts{}, nil},
		"held die":                   {resourceBuild(t, "fighter", 1, 10).sheet(), attack, RollFacts{Held: held, Now: 10}, []string{RollInspiration, RollAccept}},
		"expired die":                {resourceBuild(t, "fighter", 1, 10).sheet(), attack, RollFacts{Held: held, Now: BardicInspirationSeconds}, nil},
		"tactical mind on a check":   {resourceBuild(t, "fighter", 2, 10).sheet(), check, RollFacts{}, []string{RollTactical, RollAccept}},
		"no tactical mind on attack": {resourceBuild(t, "fighter", 2, 10).sheet(), attack, RollFacts{}, nil},
		"peerless skill at 14":       {loreSheet(t, 14), attack, RollFacts{}, []string{RollPeerless, RollAccept}},
		"no peerless skill at 13":    {loreSheet(t, 13), check, RollFacts{}, nil},
		"stroke of luck":             {resourceBuild(t, "rogue", 20, 10).sheet(), check, RollFacts{}, []string{RollLuck, RollAccept}},
		"heroic needs one d20":       {resourceBuild(t, "fighter", 1, 10).sheet(), FailedRoll{Kind: RollCheck, Die: 5, Total: 7}, RollFacts{Heroic: true}, nil},
		"heroic":                     {resourceBuild(t, "fighter", 1, 10).sheet(), check, RollFacts{Heroic: true}, []string{RollHeroic, RollAccept}},
		// A natural 1 attack roll misses whatever is added.
		"natural 1 attack": {loreSheet(t, 14), FailedRoll{Kind: RollAttack, Die: 1, Single: true, Total: 6}, RollFacts{Held: held, Heroic: true}, []string{RollHeroic, RollAccept}},
	} {
		if got := RollOptions(tc.sheet, tc.roll, tc.facts); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestPeerlessSkillSpendsOnlyOnSuccess(t *testing.T) {
	sheet := loreSheet(t, 14)
	attack := FailedRoll{Kind: RollAttack, Die: 7, Single: true, Total: 12}
	// The level 14 Bard's own d10: 12 + 4 against AC 15 hits and spends a use.
	r, err := ResolveRollChoice(sheet, attack, 15, RollPeerless, RollFacts{}, &zeroFaces{4})
	if err != nil || !r.Success || !r.Spent || r.After != 16 || r.Die != 10 || r.Critical {
		t.Fatalf("hit: %+v %v", r, err)
	}
	// Against AC 20 it still misses: nothing is spent.
	if r, err = ResolveRollChoice(sheet, attack, 20, RollPeerless, RollFacts{}, &zeroFaces{4}); err != nil || r.Success || r.Spent {
		t.Fatalf("miss: %+v %v", r, err)
	}
	// Without a use left there is no choice.
	f := resourceBuild(t, "bard", 14, 1)
	f.build.Features.Subclass, f.build.Features.InspirationSpent = CollegeOfLore, 1
	if _, err := ResolveRollChoice(f.sheet(), attack, 15, RollPeerless, RollFacts{}, &zeroFaces{4}); err == nil {
		t.Fatal("no use left")
	}
}

func TestStrokeOfLuckAndHeroicReplaceTheD20(t *testing.T) {
	rogue := resourceBuild(t, "rogue", 20, 10).sheet()
	// An attack roll's 20 is a Critical Hit, whatever the total.
	r, err := ResolveRollChoice(rogue, FailedRoll{Kind: RollAttack, Die: 2, Single: true, Total: 11}, 40, RollLuck, RollFacts{}, nil)
	if err != nil || !r.Success || !r.Critical || r.NewDie != 20 || r.After != 29 || !r.Spent {
		t.Fatalf("attack: %+v %v", r, err)
	}
	// A check's 20 is only its total.
	if r, err = ResolveRollChoice(rogue, FailedRoll{Kind: RollCheck, Die: 2, Single: true, Total: 5}, 25, RollLuck, RollFacts{}, nil); err != nil || r.Success || r.Critical || r.After != 23 {
		t.Fatalf("check: %+v %v", r, err)
	}
	// Heroic Inspiration keeps the new roll even when it is lower, and a
	// natural 1 attack roll misses.
	fighter := resourceBuild(t, "fighter", 1, 10).sheet()
	if r, err = ResolveRollChoice(fighter, FailedRoll{Kind: RollAttack, Die: 9, Single: true, Total: 14}, 3, RollHeroic, RollFacts{Heroic: true}, &zeroFaces{1}); err != nil || r.Success || r.NewDie != 1 || r.After != 6 || !r.Spent {
		t.Fatalf("heroic: %+v %v", r, err)
	}
}

func TestTacticalMindAndAccept(t *testing.T) {
	fighter := resourceBuild(t, "fighter", 2, 10).sheet()
	check := FailedRoll{Kind: RollCheck, Die: 5, Single: true, Total: 7}
	if r, err := ResolveRollChoice(fighter, check, 15, RollTactical, RollFacts{}, &zeroFaces{2}); err != nil || r.Success || r.Spent || r.After != 9 {
		t.Fatalf("short: %+v %v", r, err)
	}
	if r, err := ResolveRollChoice(fighter, check, 15, RollTactical, RollFacts{}, &zeroFaces{8}); err != nil || !r.Success || !r.Spent || r.After != 15 {
		t.Fatalf("success: %+v %v", r, err)
	}
	// Accepting rolls and spends nothing; a missing feature is refused.
	if r, err := ResolveRollChoice(fighter, check, 15, RollAccept, RollFacts{}, nil); err != nil || r.Success || r.Spent || r.After != 7 {
		t.Fatalf("accept: %+v %v", r, err)
	}
	if _, err := ResolveRollChoice(fighter, check, 15, RollLuck, RollFacts{}, nil); err == nil {
		t.Fatal("Stroke of Luck without the feature")
	}
}

func TestFailedCheckRollNeedsOneKnownD20(t *testing.T) {
	failed := CheckReceipt{Kind: AbilityCheck, Outcome: "failure", Total: 7, Dice: []CheckDie{{20, 5, true}}}
	if r, ok := FailedCheckRoll(failed); !ok || r.Die != 5 || !r.Single {
		t.Fatalf("plain: %+v", r)
	}
	for name, c := range map[string]CheckReceipt{
		"success":         {Kind: AbilityCheck, Outcome: "success", Dice: []CheckDie{{20, 5, true}}},
		"unknown":         {Kind: AbilityCheck, Outcome: "unknown", Dice: []CheckDie{{20, 5, true}}},
		"saving throw":    {Kind: SavingThrow, Outcome: "failure", Dice: []CheckDie{{20, 5, true}}},
		"automatic":       {Kind: AbilityCheck, Outcome: "failure", AutomaticFailure: "blinded"},
		"reliable talent": {Kind: AbilityCheck, Outcome: "failure", Dice: []CheckDie{{20, 5, true}}, ReliableTalent: &ReplacedDie{}},
	} {
		if _, ok := FailedCheckRoll(c); ok {
			t.Errorf("%s opened", name)
		}
	}
	twoDice := CheckReceipt{Kind: AbilityCheck, Outcome: "failure", Dice: []CheckDie{{20, 5, true}, {20, 3, false}}}
	if r, ok := FailedCheckRoll(twoDice); !ok || r.Single || r.Die != 5 {
		t.Fatalf("advantage: %+v", r)
	}
}
