package srd521

import (
	"slices"
	"strings"
	"testing"
)

func barbarianSheet(t *testing.T, level, hp int, edit func(map[string]any)) (*CharacterSheet, error) {
	t.Helper()
	vitals := map[int]struct{ max, xp int }{4: {41, 2700}, 5: {50, 6500}}[level]
	stats := editFixture(t, "barbarian5_fast_movement.json", func(build map[string]any) {
		build["hit_dice"] = level
		if edit != nil {
			edit(build)
		}
	})
	if hp < 0 {
		hp = vitals.max
	}
	return Project(stats, level, hp, vitals.max, vitals.xp)
}

func inChainMail(build map[string]any) { build["armor"] = "chain-mail" }

const fastMovement = "srd-5.2.1:content/barbarian/fast-movement"

func TestFastMovement(t *testing.T) {
	for _, tc := range []struct {
		name         string
		level, hp    int
		edit         func(map[string]any)
		speed, bonus int
		terms        int
		playable     bool
	}{
		{"level 5 unarmored gains 10 feet", 5, -1, nil, 40, 10, 2, true},
		{"level 5 in Heavy armor gains nothing", 5, -1, inChainMail, 30, 0, 2, false},
		{"level 4 has not gained it", 4, -1, nil, 30, 0, 1, false},
		{"0 Hit Points is Unconscious: Speed 0", 5, 0, nil, 0, 10, 3, true},
	} {
		sheet, err := barbarianSheet(t, tc.level, tc.hp, tc.edit)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		bonus, count := 0, 0
		for _, term := range sheet.Speed.Derivation {
			if term.SourceID == fastMovement {
				bonus, count = bonus+term.Value, count+1
			}
		}
		// The bonus is one term: it is derived, so it never stacks.
		if sheet.Speed.Value != tc.speed || sheet.WalkingSpeed() != tc.speed || bonus != tc.bonus || count != min(1, tc.level-4) || len(sheet.Speed.Derivation) != tc.terms {
			t.Fatalf("%s: %+v", tc.name, sheet.Speed)
		}
		if playable := len(sheet.Capabilities) > 0 && sheet.Capabilities[0].ID == "fast-movement" && sheet.Capabilities[0].Playable; playable != tc.playable {
			t.Fatalf("%s capabilities: %+v", tc.name, sheet.Capabilities)
		}
	}
	// A saved Unconscious condition also sets Speed to 0.
	stats := []byte(strings.Replace(string(readFixture(t, "barbarian5_fast_movement.json")), `"srd521": {`, `"srd521_conditions":{"prone":true,"unconscious":true},"srd521": {`, 1))
	sheet, err := Project(stats, 5, 50, 50, 6500)
	if err != nil || sheet.Speed.Value != 0 {
		t.Fatalf("saved Unconscious: %v %+v", err, sheet)
	}
	// A condition the rules do not cover fails closed.
	if _, err := Project([]byte(strings.Replace(string(stats), `"unconscious":true`, `"restrained":true`, 1)), 5, 50, 50, 6500); err == nil {
		t.Fatal("unknown condition projected")
	}
}

func TestFastMovementArmorEffects(t *testing.T) {
	unarmored, err := barbarianSheet(t, 5, -1, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The unarmored Armor Class is derived: 10 + Dexterity 2 + Constitution 2.
	if ac := unarmored.Defenses["armor-class"]; ac.Value != 14 || len(ac.Derivation) != 3 || ac.Derivation[0].SourceID != barbarianUnarmoredDefenseSource || len(unarmored.ArmorPenalties) != 0 {
		t.Fatalf("unarmored: %+v %q", ac, unarmored.ArmorPenalties)
	}
	armored, err := barbarianSheet(t, 5, -1, inChainMail)
	if err != nil {
		t.Fatal(err)
	}
	if armored.Defenses["armor-class"].Value != 16 || len(armored.ArmorPenalties) != 2 {
		t.Fatalf("armored: %+v %q", armored.Defenses, armored.ArmorPenalties)
	}
	// Without Heavy armor training, every Strength or Dexterity test rolls two
	// d20s and keeps the lower.
	for _, check := range []Check{
		{Kind: AbilityCheck, Ability: "strength", Skill: "athletics"}, {Kind: SavingThrow, Ability: "dexterity"}, {Kind: SavingThrow, Ability: "strength"},
	} {
		for sheet, dice := range map[*CharacterSheet]int{armored: 2, unarmored: 1} {
			roller := &spellDice{value: 3}
			result, err := ResolveCheck(sheet, check, Difficulty{}, roller)
			if err != nil || roller.calls != dice || (dice == 2) != slices.Contains(result.receipt.DisadvantageFrom, "no training with Chain Mail") {
				t.Fatalf("%+v rolled %d dice: %+v %v", check, roller.calls, result, err)
			}
		}
	}
	if _, err := ResolveCheck(armored, Check{Kind: SavingThrow, Ability: "constitution"}, Difficulty{}, &spellDice{value: 3}); err != nil {
		t.Fatalf("Constitution save: %v", err)
	}
}

func TestBarbarianFixtureEquipmentChanges(t *testing.T) {
	build := func() *Build {
		return &Build{Class: "barbarian", Armor: "chain-mail", Abilities: map[string]int{"strength": 16}, Barbarian: &BarbarianFixture{Profile: BarbarianFixtureProfile, Entitled: true, UnarmoredArmorClass: 14}}
	}
	b := build()
	r, err := ChangeEquipment(b, EquipmentRemove, "chain-mail", true, 100)
	if err != nil || b.Armor != "none" || r.TimeAfter != 400 {
		t.Fatalf("doffing: %v %+v %+v", err, b, r)
	}
	// Donning anything is unavailable: no Heavy armor or Shield change.
	for _, item := range []string{"chain-mail", "shield"} {
		off := build()
		off.Armor = "none"
		if _, err := ChangeEquipment(off, EquipmentEquip, item, false, 100); err == nil || err.Error() != barbarianDonReason || off.Armor != "none" || off.Shield {
			t.Fatalf("donned %s: %v", item, err)
		}
	}
	forged := build()
	forged.Barbarian = nil
	if _, err := ChangeEquipment(forged, EquipmentRemove, "chain-mail", true, 100); err == nil {
		t.Fatal("unentitled Barbarian doffed")
	}
}

func TestBarbarianFixtureFailsClosed(t *testing.T) {
	fixture := func(b map[string]any) map[string]any { return b["barbarian"].(map[string]any) }
	for name, edit := range map[string]func(map[string]any){
		"no entitlement":       func(b map[string]any) { fixture(b)["isolated_entitlement"] = false },
		"unknown profile":      func(b map[string]any) { fixture(b)["profile"] = "barbarian-v2" },
		"another class":        func(b map[string]any) { b["class"] = "fighter" },
		"unsupported armor":    func(b map[string]any) { b["armor"] = "plate" },
		"weak in chain mail":   func(b map[string]any) { inChainMail(b); b["abilities"].(map[string]any)["strength"] = 12 },
		"expertise":            func(b map[string]any) { b["expertise"] = []string{"survival"} },
		"another class's data": func(b map[string]any) { b["second_wind"] = 1 },
	} {
		if sheet, err := barbarianSheet(t, 5, -1, edit); err == nil {
			t.Errorf("%s projected %+v", name, sheet)
		}
	}
	stats := readFixture(t, "barbarian5_fast_movement.json")
	for name, vitals := range map[string][4]int{"forged level": {6, 59, 59, 14000}, "forged maximum": {5, 50, 60, 6500}, "too little XP": {5, 50, 50, 6499}} {
		if _, err := Project(stats, vitals[0], vitals[1], vitals[2], vitals[3]); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	// Other sheets derive no Speed, so their encounters keep the default.
	if sheet := fighterPerception(t, 13, "perception"); sheet.Speed != nil || sheet.WalkingSpeed() != 0 {
		t.Fatalf("Fighter Speed: %+v", sheet.Speed)
	}
}
