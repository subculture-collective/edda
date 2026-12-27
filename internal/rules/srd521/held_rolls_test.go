package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #395, #397, #398: a missed attack roll of the character's own takes the same
// features wherever it is rolled, and the attack goes on with what they made of it.
func TestAMissedAttackIsAnswered(t *testing.T) {
	prowess := mustFeatSheet(t, fateBuild(t, FeatBoonOfCombatProwess), 19)
	fate := mustFeatSheet(t, fateBuild(t, FeatBoonOfFate), 19)
	hero := Roller{ID: "hero", Name: "Mira"}
	bonus := UnarmedModifier(fate, "strength").Value
	damage := 1 + fate.Abilities["strength"].Modifier.Value
	for name, tc := range map[string]struct {
		sheet   *CharacterSheet
		answer  TestAnswer
		faces   []int
		outcome string
		die     int
		total   int
		note    string
	}{
		"peerless aim":           {prowess, TestAnswer{Option: RollProwess, Facts: RollFacts{Aims: true}}, []int{5}, "hit", 5, 5 + bonus, "Peerless Aim turns the missed attack roll"},
		"peerless aim and a 1":   {prowess, TestAnswer{Option: RollProwess, Facts: RollFacts{Aims: true}}, []int{1}, "hit", 1, 1 + bonus, "Peerless Aim turns"},
		"improve fate":           {fate, TestAnswer{Option: RollFate}, []int{5, 4, 4}, "hit", 5, 13 + bonus, "it hits"},
		"improve fate, not much": {fate, TestAnswer{Option: RollFate}, []int{5, 1, 1}, "miss", 5, 7 + bonus, "still misses"},
		"held die":               {fate, TestAnswer{Option: RollInspiration, Facts: RollFacts{Held: &HeldInspiration{Die: 8, ExpiresAt: 100}}}, []int{5, 8}, "hit", 5, 13 + bonus, "it hits"},
		"heroic":                 {fate, TestAnswer{Option: RollHeroic, Facts: RollFacts{Heroic: true}}, []int{5, 14}, "hit", 14, 14 + bonus, "it hits"},
		"a new natural 20":       {fate, TestAnswer{Option: RollHeroic, Facts: RollFacts{Heroic: true}}, []int{5, 20}, "critical-hit", 20, 20 + bonus, "it is a Critical Hit"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.answer.Sheet = tc.sheet
			dice := &answering{zeroFaces: slices.Clone(tc.faces), miss: &tc.answer}
			r, err := ResolveUnarmedStrike(tc.sheet, 12+bonus, IncomingAttack{By: hero}, UnarmedDamage, dice)
			if err != nil {
				t.Fatal(err)
			}
			if r.Outcome != tc.outcome || r.Die != tc.die || r.Total != tc.total || len(dice.zeroFaces) != 0 || (r.Damage == damage) != (tc.outcome != "miss") {
				t.Errorf("attack: %+v, %d faces left", r, len(dice.zeroFaces))
			}
			if len(dice.missed) != 1 || dice.missed[0].By != "hero" || dice.missed[0].Roll.Total != tc.faces[0]+bonus || len(dice.spent) != 1 || !dice.spent[0].Spent || r.Answered != dice.spent[0] || !strings.Contains(r.RollNote(), tc.note) {
				t.Errorf("answered: %+v %+v %q", dice.missed, dice.spent, r.RollNote())
			}
			if len(dice.tests) != 0 && dice.tests[0].ID != "hero" {
				t.Errorf("nearby: %+v", dice.tests)
			}
		})
	}
	// Without a name, or with a hit, nothing is asked.
	dice := &answering{zeroFaces: zeroFaces{5}, miss: &TestAnswer{Option: RollFate, Sheet: fate}}
	if r, err := ResolveUnarmedStrike(fate, 12+bonus, IncomingAttack{}, UnarmedDamage, dice); err != nil || r.Outcome != "miss" || len(dice.missed) != 0 {
		t.Errorf("unnamed: %+v %v", r, err)
	}
	dice = &answering{zeroFaces: zeroFaces{12}, miss: &TestAnswer{Option: RollFate, Sheet: fate}}
	if r, err := ResolveUnarmedStrike(fate, 12+bonus, IncomingAttack{By: hero}, UnarmedDamage, dice); err != nil || r.Outcome != "hit" || r.Answered != nil || len(dice.missed) != 0 {
		t.Errorf("a hit: %+v %v", r, err)
	}
	// An accepted miss stays one.
	dice = &answering{zeroFaces: zeroFaces{5}}
	if r, err := ResolveUnarmedStrike(fate, 12+bonus, IncomingAttack{By: hero}, UnarmedDamage, dice); err != nil || r.Outcome != "miss" || r.Answered != nil || len(dice.missed) != 1 {
		t.Errorf("accepted: %+v %v", r, err)
	}
}

// #397: Improve Fate adds 2d4 to another creature's failure and takes them off
// its success. It is asked only when they can change the outcome.
func TestImproveFateOnOtherCreatures(t *testing.T) {
	wolf := Roller{ID: "wolf", Name: "Wolf"}
	for name, tc := range map[string]struct {
		faces   []int
		success bool
		asked   bool
		note    string
	}{
		"a success lowered":             {[]int{15, 1, 2}, false, true, " Improve Fate subtracts 1 + 2 (2d4): Wolf’s Wisdom saving throw now fails."},
		"a success that stands":         {[]int{16, 1, 1}, true, true, "still succeeds"},
		"a failure raised":              {[]int{9, 2, 3}, true, true, " Improve Fate adds 2 + 3 (2d4): Wolf’s Wisdom saving throw now succeeds."},
		"a failure that stands":         {[]int{6, 1, 1}, false, true, "still fails"},
		"a failure that is out of hand": {[]int{5}, false, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dice := &answering{zeroFaces: slices.Clone(tc.faces), nearby: FailedSaveFate}
			r, err := AreaSave{DC: 14, Creature: wolf, Ability: "wisdom"}.Roll(dice)
			if err != nil || r.Success != tc.success || len(dice.zeroFaces) != 0 || (len(dice.tests) == 1) != tc.asked || r.Answered != nil {
				t.Fatalf("%v %+v, %d faces left, asked %+v", err, r, len(dice.zeroFaces), dice.tests)
			}
			if tc.asked && (dice.tests[0] != NearbyTest{Roller: wolf, Test: "Wisdom saving throw", Success: tc.faces[0] >= 14, Needs: max(14-tc.faces[0], tc.faces[0]-13), Save: true} || len(dice.records) != 1 || !strings.Contains(dice.records[0].Note(), tc.note) || dice.records[0].Before != 0 || dice.records[0].After != 0) {
				t.Errorf("asked %+v, recorded %+v %q", dice.tests, dice.records, dice.records[0].Note())
			}
		})
	}
	// 22 against 14 succeeds whatever is taken off.
	sure := &answering{zeroFaces: zeroFaces{20}, nearby: FailedSaveFate}
	if r, err := (AreaSave{DC: 14, Modifier: 2, Creature: wolf, Ability: "wisdom"}).Roll(sure); err != nil || !r.Success || len(sure.tests) != 0 {
		t.Errorf("a sure success: %+v %+v %v", r, sure.tests, err)
	}
	// A check names itself, and a save a condition decides isn't asked about.
	dice := &answering{zeroFaces: zeroFaces{15}}
	if _, err := (AreaSave{DC: 14, Creature: wolf, Test: "Strength (Athletics) check"}).Roll(dice); err != nil || len(dice.tests) != 1 || dice.tests[0].Test != "Strength (Athletics) check" {
		t.Errorf("a check: %+v %v", dice.tests, err)
	}
	dice = &answering{}
	if r, err := (AreaSave{DC: 14, Creature: wolf, AutoFail: true}).Roll(dice); err != nil || r.Success || len(dice.tests) != 0 {
		t.Errorf("an automatic failure: %+v %v", dice.tests, err)
	}

	// A save against a strike, whose dice name the creature.
	for faces, outcome := range map[[3]int]string{{15, 1, 2}: "failure", {9, 2, 3}: "success"} {
		dice := &answering{zeroFaces: slices.Clone(faces[:]), nearby: FailedSaveFate}
		save, err := ResolveTargetSaveOf("constitution", 0, Conditions{}, "", 14, SavedBy(dice, wolf.ID, wolf.Name))
		if err != nil || save.Outcome != outcome || len(dice.zeroFaces) != 0 || len(dice.tests) != 1 || dice.tests[0].Test != "Constitution saving throw" {
			t.Errorf("a strike's save: %+v %v %+v", save, err, dice.tests)
		}
	}
	if dice := (&zeroFaces{3}); SavedBy(dice, "wolf", "Wolf") != Dice(dice) {
		t.Error("dice without a window were wrapped")
	}

	// A creature's attack: a hit lowered, a miss raised, and a natural 20 or 1 that
	// no total changes.
	for _, tc := range []struct {
		faces   []int
		outcome string
		asked   bool
	}{{[]int{14, 1, 2}, "miss", true}, {[]int{9, 2, 2, 5}, "hit", true}, {[]int{20, 5, 5}, "critical-hit", false}, {[]int{1}, "miss", false}} {
		dice := &answering{zeroFaces: slices.Clone(tc.faces), nearby: FailedSaveFate}
		r, err := resolveAttackRoll("srd-5.2.1", "Bite", derived(), 0, 6, "piercing", 13, IncomingAttack{By: wolf}, dice)
		if err != nil || r.Outcome != tc.outcome || len(dice.zeroFaces) != 0 || (len(dice.records) == 1) != tc.asked {
			t.Errorf("%v: %+v %v, %d faces left", tc.faces, r, err, len(dice.zeroFaces))
		}
		if tc.asked && !strings.Contains(dice.records[0].Note(), map[string]string{"miss": "Wolf’s attack roll now misses.", "hit": "Wolf’s attack roll now hits."}[tc.outcome]) {
			t.Errorf("%v: %q", tc.faces, dice.records[0].Note())
		}
	}
}

// #519: Cutting Words subtracts a Bardic Inspiration die from a foe's successful
// attack roll or ability check, or from the damage of its attack, and never from a
// saving throw.
func TestCuttingWordsOnOtherCreaturesRolls(t *testing.T) {
	bard := loreSheet(t, 3)
	wolf := Roller{ID: "wolf", Name: "Wolf", Target: "Mara"}
	for name, tc := range map[string]struct {
		choice  string
		faces   []int
		outcome string
		damage  int
		asked   bool
		note    string
	}{
		"the attack misses":     {NearbyCut, []int{14, 4}, "miss", 0, true, " Cutting Words subtracts 4 (1d6): Wolf’s attack roll now misses."},
		"the attack still hits": {NearbyCut, []int{18, 5, 3}, "hit", 3, true, "Wolf’s attack roll still hits."},
		"less damage":           {NearbyCutDamage, []int{18, 5, 3}, "hit", 2, true, " Cutting Words subtracts 3 (1d6) from Wolf’s damage roll."},
		"no damage at all":      {NearbyCutDamage, []int{18, 2, 6}, "hit", 0, true, "subtracts 6 (1d6)"},
		"a Critical Hit's roll": {NearbyCut, []int{20, 5, 4}, "critical-hit", 9, true, ""},
		"its damage":            {NearbyCutDamage, []int{20, 5, 4, 6}, "critical-hit", 3, true, "subtracts 6 (1d6) from Wolf’s damage roll."},
		"a miss":                {NearbyCut, []int{9}, "miss", 0, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dice := &answering{zeroFaces: slices.Clone(tc.faces), nearby: tc.choice, bard: bard}
			r, err := resolveAttackRoll("srd-5.2.1", "Bite", derived(), 0, 6, "piercing", 13, IncomingAttack{By: wolf}, dice)
			if err != nil || r.Outcome != tc.outcome || r.Damage != tc.damage || len(dice.zeroFaces) != 0 || (len(dice.tests) == 1) != tc.asked || (len(dice.records) == 1) != (tc.note != "") {
				t.Fatalf("%+v %v, %d faces left, asked %+v, recorded %+v", r, err, len(dice.zeroFaces), dice.tests, dice.records)
			}
			if tc.note != "" && (!strings.Contains(dice.records[0].Note(), tc.note) || !slices.Equal(dice.records[0].SourceIDs, []string{cuttingWordsSource})) {
				t.Errorf("recorded %+v %q", dice.records[0], dice.records[0].Note())
			}
		})
	}

	// A check can be lowered below its DC; a saving throw can't be touched.
	check := AreaSave{DC: 14, Creature: wolf, Test: "Strength (Athletics) check"}
	dice := &answering{zeroFaces: zeroFaces{16, 3}, nearby: NearbyCut, bard: bard}
	if r, err := check.Roll(dice); err != nil || r.Success || r.Total != 13 || !strings.Contains(dice.records[0].Note(), "Wolf’s Strength (Athletics) check now fails.") {
		t.Errorf("a check: %+v %v", r, err)
	}
	dice = &answering{zeroFaces: zeroFaces{20}, nearby: NearbyCut, bard: bard}
	if r, err := check.Roll(dice); err != nil || !r.Success || len(dice.tests) != 0 {
		t.Errorf("a check that a d6 can't lower: %+v %v", r, err)
	}
	dice = &answering{zeroFaces: zeroFaces{14}, nearby: NearbyCut, bard: bard}
	if r, err := (AreaSave{DC: 14, Creature: wolf, Ability: "wisdom"}).Roll(dice); err != nil || !r.Success || len(dice.tests) != 0 {
		t.Errorf("a saving throw: %+v %v", r, err)
	}

	// The die grows with the Bard, and none is left without a use or the feature.
	spent := resourceBuild(t, "bard", 3, 16)
	spent.build.Features.Subclass, spent.build.Features.InspirationSpent = CollegeOfLore, 3
	for want, sheet := range map[int]*CharacterSheet{6: bard, 8: loreSheet(t, 5), 12: loreSheet(t, 15), 0: spent.sheet()} {
		if got := CuttingWordsDie(sheet); got != want {
			t.Errorf("die: d%d, want d%d", got, want)
		}
	}
	if got := CuttingWordsDie(resourceBuild(t, "bard", 2, 16).sheet()); got != 0 {
		t.Errorf("a level 2 Bard: d%d", got)
	}
	// Both features are offered together, and only those that can matter.
	hit := NearbyTest{Success: true, Needs: 5, Damage: true}
	if got := NearbyOptions(hit, true, 6); !slices.Equal(got, []string{FailedSaveFate, NearbyCut, NearbyCutDamage, FailedSaveAccept, FateIgnore}) {
		t.Errorf("options: %q", got)
	}
	if got := NearbyOptions(NearbyTest{Success: false, Needs: 5}, false, 6); got != nil {
		t.Errorf("a failure: %q", got)
	}
}

// Other rolls of creatures that Improve Fate reaches: a Zombie that would stay up
// and a caster that shakes a Counterspell off.
func TestImproveFateOnTraitsAndCounterspell(t *testing.T) {
	zombie, _, err := FoeRecord("zombie")
	if err != nil {
		t.Fatal(err)
	}
	dice := &answering{zeroFaces: zeroFaces{14, 4, 4}, nearby: FailedSaveFate}
	r, err := RollUndeadFortitude(zombie, 5, 5, "slashing", false, SavedBy(dice, "z", "Zombie"))
	if err != nil || r.Survived || r.Fate != -8 || r.Total != 14+zombie.Abilities["con"].Save-8 || !strings.Contains(r.Note(), "-8 from Improve Fate") {
		t.Errorf("Undead Fortitude: %+v %v", r, err)
	}
	caster, _, err := FoeRecord("cultist-fanatic")
	if err != nil {
		t.Fatal(err)
	}
	spell := &FoeSpellReceipt{Caster: "Fanatic", CasterID: "f"}
	dice = &answering{zeroFaces: zeroFaces{15, 4, 4}, nearby: FailedSaveFate}
	if err := spell.counter(caster, 15, dice); err != nil || !spell.Countered || spell.Save.Fate != -8 || dice.tests[0].Name != "Fanatic" || !strings.Contains(spell.Save.note(), "-8 from Improve Fate") {
		t.Errorf("Counterspell: %+v %+v %v", spell, spell.Save, err)
	}
}

// What waits is described without the other creature's total, and only one kind of
// roll is held at a time.
func TestHeldRollsAreWorded(t *testing.T) {
	miss := HoldTest(FailedTest{What: "Unarmed Strike", Roll: FailedRoll{Kind: RollAttack, Total: 11}}, []string{RollProwess, RollLuck, RollAccept})
	if miss.Failed() != "Your Unarmed Strike attack missed: total 11." {
		t.Errorf("miss: %q", miss.Failed())
	}
	labels := func(h HeldSave) (out []string) {
		for _, c := range h.Waiting().Choices {
			out = append(out, c.EntryID+": "+c.Label)
		}
		return out
	}
	if got := labels(miss); !slices.Equal(got, []string{"boon-of-combat-prowess: Hit instead with Peerless Aim", "stroke-of-luck: Turn its d20 into a 20 with Stroke of Luck", "accept: Accept the miss"}) {
		t.Errorf("miss choices: %q", got)
	}
	fated := []string{FailedSaveFate, FailedSaveAccept, FateIgnore}
	lowered := HoldNearby(NearbyTest{Roller: Roller{Name: "Wolf"}, Test: "Wisdom saving throw", Success: true}, fated)
	raised := HoldNearby(NearbyTest{Roller: Roller{Name: "Mara"}, Test: AttackRollTest}, fated)
	if lowered.Failed() != "Wolf succeeds on its Wisdom saving throw." || raised.Failed() != "Mara’s attack misses." {
		t.Errorf("nearby: %q, %q", lowered.Failed(), raised.Failed())
	}
	if got := labels(lowered); got[0] != "boon-of-fate: Subtract 2d4 with Improve Fate" || got[1] != "accept: Leave it as it is" || got[2] != "accept-all: Leave it and every later roll of others as it is" {
		t.Errorf("nearby choices: %q", got)
	}
	if got := labels(raised); got[0] != "boon-of-fate: Add 2d4 with Improve Fate" {
		t.Errorf("nearby choices: %q", got)
	}
	cut := HoldNearby(NearbyTest{Roller: Roller{Name: "Wolf", Target: "Mara"}, Test: AttackRollTest, Success: true}, []string{NearbyCut, NearbyCutDamage, FailedSaveAccept, FateIgnore})
	if got := labels(cut); cut.Failed() != "Wolf’s attack hits Mara." || got[0] != "cutting-words: Subtract your Bardic Inspiration die from the roll with Cutting Words (Reaction)" || got[1] != "cutting-words-damage: Subtract your Bardic Inspiration die from the damage with Cutting Words (Reaction)" {
		t.Errorf("Cutting Words: %q %q", cut.Failed(), got)
	}
	for state, ok := range map[string]bool{
		`{"roll":"attack","text":"Your Bite attack missed: total 9.","total":9,"options":["accept"],"rolls":[],"answers":[],"request":{}}`: true,
		`{"ability":"wisdom","total":9,"options":["accept"],"rolls":[],"answers":[],"request":{}}`:                                         true,
		`{"roll":"attack","total":9,"options":["accept"],"rolls":[],"answers":[],"request":{}}`:                                            false,
		`{"total":9,"options":["accept"],"rolls":[],"answers":[],"request":{}}`:                                                            false,
		`{"ability":"wisdom","roll":"attack","text":"x","options":["accept"],"rolls":[],"answers":[],"request":{}}`:                        false,
	} {
		if h, err := DecodeHeldSave([]byte(`{"srd521_held_save":` + state + `}`)); (err == nil && h != nil) != ok {
			t.Errorf("%s: %+v %v", state, h, err)
		}
	}
}

// #398: a 20 on the d20 of any attack roll adds the increased score; no option
// asks for it, and a hit with another face or a miss gets nothing.
func TestOverwhelmingStrike(t *testing.T) {
	sheet := mustFeatSheet(t, featBuild(t, "fighter", func(b *Build) {
		b.FeatSelection.Background, b.FeatSelection.Species = "", ""
		b.FeatSelection.Feats = []SelectedFeat{{Grant: "level-19", Feat: FeatBoonOfIrresistibleOffense, Increases: map[string]int{"strength": 1}}}
	}), 19)
	score := sheet.Abilities["strength"].Score
	for _, tc := range []struct {
		die     int
		outcome string
		applies bool
	}{{20, "critical-hit", true}, {20, "hit", true}, {19, "critical-hit", false}, {20, "miss", false}} {
		r := &AttackReceipt{Die: tc.die, Outcome: tc.outcome, Damage: 5, DamageType: "bludgeoning"}
		got := ApplyOverwhelming(sheet, r)
		if (got != nil) != tc.applies || r.Overwhelming != got || r.Damage != 5 || got != nil && (got.Damage != score || got.DamageType != "bludgeoning" || !slices.Contains(r.SourceIDs, IrresistibleSource)) {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
	if ApplyOverwhelming(mustFeatSheet(t, fateBuild(t, FeatBoonOfFate), 19), &AttackReceipt{Die: 20, Outcome: "critical-hit"}) != nil {
		t.Error("another boon has it too")
	}
}
