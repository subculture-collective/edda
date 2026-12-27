package srd521

import (
	"slices"
	"strings"
	"testing"
)

func halflingSheet(t *testing.T, class string) *CharacterSheet {
	t.Helper()
	build, stats := speciesCharacter(t, "halfling", "", class)
	hp := build.StartingHP()
	sheet, err := Project(stats, 1, hp, hp, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{TraitHalflingLuck, TraitHalflingNimbleness, TraitNaturallyStealthy} {
		if !HasSpeciesTrait(sheet, id) {
			t.Fatalf("a Halfling has no %s", id)
		}
	}
	return sheet
}

// notedDice records the Luck rerolls made with them.
type notedDice struct {
	attackDice
	notes []LuckReroll
}

func (d *notedDice) NoteLuck(r LuckReroll) { d.notes = append(d.notes, r) }

// Luck rerolls one die that shows a 1, once, for a lucky roller only.
func TestLuckRerollsOneNaturalOne(t *testing.T) {
	for name, tc := range map[string]struct {
		count     int
		lucky     bool
		rolls     []int
		want      []int
		rerolled  int
		diceTaken int
	}{
		"a 1 becomes 14":                {1, true, []int{1, 14}, []int{14}, 14, 2},
		"a second 1 stands":             {1, true, []int{1, 1}, []int{1}, 1, 2},
		"a 2 is not rerolled":           {1, true, []int{2}, []int{2}, 0, 1},
		"one of two dice":               {2, true, []int{1, 9, 17}, []int{17, 9}, 17, 3},
		"only one of two 1s":            {2, true, []int{1, 1, 12}, []int{12, 1}, 12, 3},
		"another creature keeps its 1":  {1, false, []int{1}, []int{1}, 0, 1},
		"another creature's Advantage ": {2, false, []int{1, 9}, []int{1, 9}, 0, 2},
	} {
		dice := &notedDice{}
		for _, face := range tc.rolls {
			dice.values = append(dice.values, face-1)
		}
		faces, luck, err := rollD20s(tc.count, roller{lucky: tc.lucky}, dice)
		if err != nil || !slices.Equal(faces, tc.want) || dice.calls != tc.diceTaken {
			t.Errorf("%s: %v after %d dice, %v", name, faces, dice.calls, err)
		}
		if (luck != nil) != (tc.rerolled > 0) || luck != nil && (luck.Rolled != 1 || luck.New != tc.rerolled) || len(dice.notes) != min(tc.rerolled, 1) {
			t.Errorf("%s: %+v, noted %v", name, luck, dice.notes)
		}
	}
	if note := (&LuckReroll{Rolled: 1, New: 14}).Note(); note != "Luck: 1 rerolled to 14." {
		t.Error(note)
	}
	if note := (*LuckReroll)(nil).Note(); note != "" {
		t.Error(note)
	}
}

func TestLuckOnEachKindOfRoll(t *testing.T) {
	halfling := halflingSheet(t, "fighter")
	build, stats := speciesCharacter(t, "human", "", "fighter")
	human, err := Project(stats, 1, build.StartingHP(), build.StartingHP(), 0)
	if err != nil {
		t.Fatal(err)
	}

	dex := Check{Kind: AbilityCheck, Ability: "dexterity"}
	check, err := ResolveCheck(halfling, dex, Difficulty{Value: 10, PlayerKnown: true, OutcomeKnown: true}, &attackDice{values: []int{0, 13}})
	if err != nil {
		t.Fatal(err)
	}
	if r := check.PlayerReceipt(); r.Luck == nil || r.Luck.New != 14 || r.Dice[0].Value != 14 || r.Outcome != "success" || !slices.Contains(r.SourceIDs, HalflingSource) {
		t.Fatalf("check: %+v", r)
	}
	// With Advantage the rerolled die competes with the other one.
	dex.Advantage = true
	check, err = ResolveCheck(halfling, dex, Difficulty{Value: 10}, &attackDice{values: []int{0, 8, 16}})
	if err != nil {
		t.Fatal(err)
	}
	if r := check.PlayerReceipt(); r.Dice[0].Value != 17 || !r.Dice[0].Kept || r.Dice[1].Value != 9 || r.Dice[1].Kept {
		t.Fatalf("Advantage: %+v", r.Dice)
	}
	// Brave is only for Frightened, and Luck is only for the Halfling.
	check, err = ResolveCheck(human, Check{Kind: SavingThrow, Ability: "wisdom"}, Difficulty{Value: 10}, &attackDice{values: []int{0}})
	if err != nil {
		t.Fatal(err)
	}
	if r := check.PlayerReceipt(); r.Luck != nil || r.Dice[0].Value != 1 {
		t.Fatalf("human: %+v", r)
	}
	check, err = ResolveCheck(halfling, Check{Kind: SavingThrow, Ability: "wisdom"}, Difficulty{Value: 10}, &attackDice{values: []int{9}})
	if err != nil {
		t.Fatal(err)
	}
	if r := check.PlayerReceipt(); len(r.Dice) != 1 || r.Mode != "ordinary" {
		t.Fatalf("a save against no Frightened condition: %+v", r)
	}

	// A natural 1 is a sure miss; the reroll of 20 is a Critical Hit. A 1 on
	// a damage die stays.
	attack, err := ResolveWeaponAttack(halfling, mustWeapon(t, "longsword"), 10, IncomingAttack{}, &attackDice{values: []int{0, 19, 0, 0}})
	if err != nil {
		t.Fatal(err)
	}
	if attack.Luck == nil || attack.Die != 20 || attack.Outcome != "critical-hit" || !slices.Equal(attack.DamageDice, []int{1, 1}) {
		t.Fatalf("attack: %+v", attack)
	}

	save, err := AreaSave{DC: 12, Lucky: "Pip"}.Roll(&attackDice{values: []int{0, 13}})
	if err != nil || save.Luck == nil || save.Luck.Creature != "Pip" || !save.Success {
		t.Fatalf("area save: %+v %v", save, err)
	}
	if save, err = (AreaSave{DC: 12}).Roll(&attackDice{values: []int{0}}); err != nil || save.Luck != nil || save.Success {
		t.Fatalf("a foe's area save: %+v %v", save, err)
	}

	// A natural 1 would be two failures; rerolled to a 20 it is 1 HP.
	death, err := ResolveChampionDeathSave(halfling, DeathSaves{}, 12, "", "", &attackDice{values: []int{0, 19}})
	if err != nil || death.Luck == nil || death.HPAfter != 1 {
		t.Fatalf("death save: %+v %v", death, err)
	}

	die, roll, err := RollInitiativeDie(nil, nil, true, &attackDice{values: []int{0, 11}})
	if err != nil || die != 12 || roll == nil || roll.Luck == nil || roll.Mode != "ordinary" {
		t.Fatalf("Initiative: %d %+v %v", die, roll, err)
	}
	if die, roll, err = RollInitiativeDie(nil, nil, false, &attackDice{values: []int{0}}); err != nil || die != 1 || roll != nil {
		t.Fatalf("a foe's Initiative: %d %+v %v", die, roll, err)
	}
}

func TestLargerCreatureSizes(t *testing.T) {
	for _, tc := range []struct {
		own, other string
		larger     bool
		space      int
	}{
		{"small", "medium", true, 5}, {"small", "small", false, 5}, {"small", "tiny", false, 5}, {"small", "gargantuan", true, 20},
		{"medium", "medium", false, 5}, {"medium", "large", true, 10}, {"small", "", false, 0}, {"", "large", false, 10},
	} {
		if reason := LargerReason("Ogre", tc.own, tc.other); (reason == "") != tc.larger {
			t.Errorf("%s behind %s: %q", tc.own, tc.other, reason)
		}
		if got := CreatureSpaceFeet(tc.other); got != tc.space {
			t.Errorf("%s space %d", tc.other, got)
		}
	}
}

// A Druid keeps its class features in a Beast form, but not its species traits.
func TestHalflingTraitsWaitOutWildShape(t *testing.T) {
	build, stats := speciesCharacter(t, "halfling", "", "druid")
	hp := build.StartingHP()
	sheet, err := Project(stats, 1, hp, hp, 0)
	if err != nil {
		t.Fatal(err)
	}
	shaped := druidBuild(t, 5, "wolf")
	if _, _, _, err := AssumeWildShape(&shaped.build, shaped.sheet(), nil, "wolf", 100); err != nil {
		t.Fatal(err)
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{ID: FeatureWildShape, Playable: true})
	if err := applyWildShape(sheet, shaped.stats(nil)); err != nil {
		t.Fatal(err)
	}
	if name, _ := SpeciesSaveAdvantage(sheet, "wisdom", ConditionFrightened); HasLuck(sheet) || name != "" {
		t.Fatal("species traits work in a Beast form")
	}
	if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
		return c.ID == TraitHalflingLuck && strings.Contains(c.Label, "not in a Wild Shape form")
	}) {
		t.Fatalf("no reason shown: %+v", sheet.Capabilities)
	}
}
