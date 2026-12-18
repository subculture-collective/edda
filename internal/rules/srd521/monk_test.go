package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

type monkCase struct {
	level, xp int
	armor     string
	shield    bool
}

func monkSheet(t *testing.T, c monkCase) *CharacterSheet {
	t.Helper()
	// Dexterity 16 (+3) and Wisdom 14 (+2).
	build := Build{Class: "monk", Armor: c.armor, Shield: c.shield, HitDice: 1, Skills: []string{"stealth"},
		Abilities: map[string]int{"strength": 13, "dexterity": 16, "constitution": 14, "intelligence": 10, "wisdom": 14, "charisma": 8},
		Monk:      &MonkFixture{Profile: MonkFixtureProfile, Entitled: true}}
	data, err := json.Marshal(map[string]any{"srd521": build})
	if err != nil {
		t.Fatal(err)
	}
	hp := 10 + (c.level-1)*7
	sheet, err := Project(data, c.level, hp, hp, c.xp)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func playable(sheet *CharacterSheet) []string {
	out := []string{}
	for _, c := range sheet.Capabilities {
		if c.Playable {
			out = append(out, c.ID)
		}
	}
	return out
}

func TestMonkUnarmoredDefenseAndMovement(t *testing.T) {
	for name, tc := range map[string]struct {
		monk      monkCase
		ac, speed int
	}{
		"level 1 has no movement":    {monkCase{1, 0, "none", false}, 15, 30},
		"level 2":                    {monkCase{2, 300, "none", false}, 15, 40},
		"level 6":                    {monkCase{6, 14000, "none", false}, 15, 45},
		"level 20 (Body and Mind)":   {monkCase{20, 355000, "none", false}, 19, 60},
		"a Shield adds nothing":      {monkCase{6, 14000, "none", true}, 13, 30},
		"armor replaces the formula": {monkCase{6, 14000, "chain-mail", false}, 16, 30},
	} {
		sheet := monkSheet(t, tc.monk)
		if ac := sheet.Defenses["armor-class"].Value; ac != tc.ac || sheet.WalkingSpeed() != tc.speed {
			t.Errorf("%s: AC %d speed %d, want %d and %d", name, ac, sheet.WalkingSpeed(), tc.ac, tc.speed)
		}
		withheld := tc.monk.shield || tc.monk.armor != "none"
		if slices.Contains(playable(sheet), FeatureUnarmoredDefense) == withheld {
			t.Errorf("%s: %v", name, playable(sheet))
		}
	}
	want := map[int]int{1: 0, 2: 10, 5: 10, 6: 15, 9: 15, 10: 20, 13: 20, 14: 25, 17: 25, 18: 30, 20: 30, 21: 0}
	for level, feet := range want {
		if got := UnarmoredMovementFeet(level); got != feet {
			t.Errorf("movement at %d: %d, want %d", level, got, feet)
		}
	}
}

func TestMonkFeaturesStartAtTheirLevelsAndExtraAttackNeverStacks(t *testing.T) {
	// The SRD Monk table: Martial Arts and Unarmored Defense at 1; Monk's
	// Focus (with Flurry of Blows), Unarmored Movement and Uncanny Metabolism
	// at 2; Deflect Attacks at 3; Slow Fall at 4; Extra Attack and Stunning
	// Strike at 5; Empowered Strikes at 6; Evasion at 7; Acrobatic Movement
	// at 9; Heightened Focus and Self-Restoration at 10.
	level2 := []string{FeatureMartialArts, FeatureUnarmoredDefense, "unarmored-movement", "monks-focus", "flurry-of-blows", "uncanny-metabolism"}
	level3 := []string{FeatureMartialArts, FeatureUnarmoredDefense, "unarmored-movement", "deflect-attacks", "monks-focus", "flurry-of-blows", "uncanny-metabolism"}
	level4 := []string{FeatureMartialArts, FeatureUnarmoredDefense, "unarmored-movement", "deflect-attacks", "slow-fall", "monks-focus", "flurry-of-blows", "uncanny-metabolism"}
	level5 := []string{FeatureMartialArts, FeatureUnarmoredDefense, "unarmored-movement", "deflect-attacks", "slow-fall", FeatureExtraAttack, "monks-focus", "flurry-of-blows", "uncanny-metabolism", "stunning-strike"}
	level11 := []string{FeatureMartialArts, FeatureUnarmoredDefense, "unarmored-movement", "deflect-attacks", "slow-fall", FeatureExtraAttack, "empowered-strikes", "evasion", "acrobatic-movement", "monks-focus", "heightened-focus", "self-restoration", "flurry-of-blows", "uncanny-metabolism", "stunning-strike"}
	for _, tc := range []struct {
		level, xp, attacks, slowFall int
		features                     []string
	}{{1, 0, 1, 0, []string{FeatureMartialArts, FeatureUnarmoredDefense}}, {2, 300, 1, 0, level2}, {3, 900, 1, 0, level3}, {4, 2700, 1, 20, level4}, {5, 6500, 2, 25, level5}, {11, 85000, 2, 55, level11}} {
		sheet := monkSheet(t, monkCase{tc.level, tc.xp, "none", false})
		if sheet.AttacksPerAction() != tc.attacks || SlowFallReduction(sheet) != tc.slowFall || !slices.Equal(playable(sheet), tc.features) {
			t.Errorf("level %d: attacks %d slow fall %d %v", tc.level, sheet.AttacksPerAction(), SlowFallReduction(sheet), playable(sheet))
		}
	}
	// A second source of Extra Attack on the same sheet adds nothing, and a
	// capability outside the fixture grants nothing.
	sheet := monkSheet(t, monkCase{5, 6500, "none", false})
	sheet.Capabilities = append(sheet.Capabilities, Capability{ID: FeatureExtraAttack, Playable: true})
	forged := &CharacterSheet{Scope: "fighter-1-chain-mail-defense-read-only", Capabilities: sheet.Capabilities}
	if sheet.AttacksPerAction() != 2 || forged.AttacksPerAction() != 1 {
		t.Fatalf("stacked %d forged %d", sheet.AttacksPerAction(), forged.AttacksPerAction())
	}
}

func TestDeflectOnlyAnswersPhysicalAttackHits(t *testing.T) {
	sheet := monkSheet(t, monkCase{3, 900, "none", false})
	for name, tc := range map[string]struct {
		attack AttackReceipt
		want   bool
	}{
		"slashing hit": {AttackReceipt{Outcome: "hit", DamageType: "slashing", Damage: 7}, true},
		"fire hit":     {AttackReceipt{Outcome: "hit", DamageType: "fire", Damage: 7}, false},
		"miss":         {AttackReceipt{Outcome: "miss", DamageType: "slashing"}, false},
	} {
		if CanDeflect(sheet, &tc.attack) != tc.want {
			t.Errorf("%s", name)
		}
	}
	if CanDeflect(monkSheet(t, monkCase{2, 300, "none", false}), &AttackReceipt{Outcome: "hit", DamageType: "slashing", Damage: 7}) {
		t.Error("level 2 deflected")
	}
	attack := &AttackReceipt{Outcome: "hit", DamageType: "piercing", Damage: 20}
	r, err := ResolveDeflect(sheet, attack, &zeroFaces{10})
	if err != nil || r.Reduction != 10+3+3 || attack.Damage != 4 || attack.Deflect != r {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestUnarmedStrikeTargetSaveAndSizes(t *testing.T) {
	modifiers := map[string]int{"strength": 1, "dexterity": 3}
	save, err := ResolveTargetSave(modifiers, Conditions{}, "", 13, &zeroFaces{10})
	if err != nil || save.Ability != "dexterity" || save.Outcome != "success" {
		t.Fatalf("higher save: %+v %v", save, err)
	}
	// Restrained gives Disadvantage on Dexterity, so it chooses Strength.
	restrained := Conditions{Instances: []ConditionInstance{{ID: "r", Condition: ConditionRestrained, Source: "srd-5.2.1:test"}}}
	if save, err = ResolveTargetSave(modifiers, restrained, "", 13, &zeroFaces{10}); err != nil || save.Ability != "strength" || save.Outcome != "failure" || save.Mode != "ordinary" {
		t.Fatalf("restrained: %+v %v", save, err)
	}
	if _, err := ResolveTargetSave(map[string]int{"strength": 1}, Conditions{}, "", 13, &zeroFaces{10}); err == nil {
		t.Fatal("rolled with an unknown save")
	}
	for _, tc := range []struct {
		attacker, target string
		allowed, known   bool
	}{{"medium", "large", true, true}, {"medium", "huge", false, true}, {"small", "large", false, true}, {"", "medium", false, false}} {
		allowed, err := UnarmedSizeAllows(tc.attacker, tc.target)
		if allowed != tc.allowed || (err == nil) != tc.known {
			t.Errorf("%s vs %s: %t %v", tc.attacker, tc.target, allowed, err)
		}
	}
}

// Paralyzed, Poisoned, Restrained and Stunned keep independent sources, and
// immunity is read at each application (#727, #777).
func TestConditionAdmissionProjections(t *testing.T) {
	instance := func(id, condition string) ConditionInstance {
		return ConditionInstance{ID: id, Condition: condition, Source: "srd-5.2.1:content/spells/test-source"}
	}
	r, events, err := ResolveInstanceApply(Conditions{}, instance("s", ConditionStunned), nil)
	if err != nil || !r.Applied || len(events) != 1 {
		t.Fatalf("%+v %v %v", r, events, err)
	}
	effects := r.After.Effects()
	if !effects.NoActions || effects.SpeedZero || effects.CriticalWithinFeet != 0 || !effects.AttackedAdvantage || r.After.AutoFailCondition("strength") != "Stunned" || r.After.AutoFailsSave("constitution") {
		t.Fatalf("stunned: %+v", effects)
	}
	if r.After.UnavailableReason(false) == "" || r.After.UnavailableReason(true) != "" {
		t.Fatal("Stunned must block actions but not movement")
	}
	// A second source of Incapacitated survives the first one's expiry.
	both, events, err := ResolveInstanceApply(r.After, instance("p", ConditionParalyzed), nil)
	if err != nil || len(events) != 0 {
		t.Fatalf("%+v %v %v", both, events, err)
	}
	expired, err := ResolveInstanceExpiry(both.After, "s", "srd-5.2.1:content/spells/test-source")
	if err != nil || !expired.After.IsIncapacitated() || expired.After.Has(ConditionStunned) {
		t.Fatalf("%+v %v", expired, err)
	}
	immune, events, err := ResolveInstanceApply(Conditions{}, instance("x", ConditionPoisoned), []string{"Poisoned"})
	if err != nil || immune.Applied || !immune.Immune || len(events) != 0 || !immune.After.IsZero() {
		t.Fatalf("immune: %+v %v", immune, err)
	}
	if _, _, err := ResolveInstanceApply(Conditions{}, ConditionInstance{ID: "c", Condition: ConditionPoisoned, Source: "client"}, nil); err == nil {
		t.Fatal("accepted an untrusted source")
	}
	web, _, err := ResolveInstanceApply(Conditions{}, instance("w", ConditionRestrained), nil)
	if err != nil || !web.After.Effects().SpeedZero || web.After.AutoFailsSave("dexterity") || web.After.SaveDisadvantage("dexterity") == "" || web.After.IsIncapacitated() {
		t.Fatalf("restrained: %+v %v", web, err)
	}
	facts, err := ConditionAttack(Combatant{ID: "a", Conditions: web.After}, Combatant{ID: "b", Conditions: web.After}, true, nil)
	if err != nil || !slices.Equal(facts.Advantage, []string{TargetRestrained}) || !slices.Equal(facts.Disadvantage, []string{AttackerRestrained}) {
		t.Fatalf("restrained attack: %+v %v", facts, err)
	}
}
