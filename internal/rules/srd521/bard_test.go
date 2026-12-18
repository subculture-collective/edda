package srd521

import (
	"slices"
	"strings"
	"testing"
)

// bardSheet projects the isolated Bard at a fixture level with its edits.
func bardSheet(t *testing.T, level int, edit func(map[string]any)) (*CharacterSheet, error) {
	t.Helper()
	vitals := map[int]struct{ hp, xp int }{1: {10, 0}, 2: {17, 300}, 5: {38, 6500}, 9: {66, 48000}}[level]
	stats := editFixture(t, "bard5_jack_of_all_trades.json", func(build map[string]any) {
		build["hit_dice"] = level
		if level < 2 {
			build["expertise"] = []string{}
		}
		if edit != nil {
			edit(build)
		}
	})
	return Project(stats, level, vitals.hp, vitals.hp, vitals.xp)
}

const jackSource = "srd-5.2.1:content/bard/jack-of-all-trades"

func jackTerms(value Value) (bonus, count int) {
	for _, term := range value.Derivation {
		if term.SourceID == jackSource {
			bonus, count = bonus+term.Value, count+1
		}
	}
	return bonus, count
}

func TestJackOfAllTradesAddsHalfProficiencyRoundedDown(t *testing.T) {
	// Proficiency Bonus +2, +3 and +4 add 1, 1 and 2.
	for level, want := range map[int]int{2: 1, 5: 1, 9: 2} {
		sheet, err := bardSheet(t, level, nil)
		if err != nil {
			t.Fatalf("level %d: %v", level, err)
		}
		if bonus, count := jackTerms(sheet.Skills["athletics"]); bonus != want || count != 1 || sheet.Skills["athletics"].Value != want {
			t.Fatalf("level %d Athletics: %+v", level, sheet.Skills["athletics"])
		}
		modifier, sources, err := CheckModifier(sheet, Check{Kind: AbilityCheck, Ability: "strength", Skill: "athletics"})
		if err != nil || modifier.Value != want || !slices.Contains(sources, jackSource) {
			t.Fatalf("level %d check: %v %+v %v", level, err, modifier, sources)
		}
		result, err := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "strength", Skill: "athletics"}, Difficulty{}, &spellDice{value: 11})
		if err != nil || result.PlayerReceipt().Total != 12+want || !slices.Contains(result.PlayerReceipt().SourceIDs, jackSource) {
			t.Fatalf("level %d roll: %v %+v", level, err, result)
		}
		// Countercharm joins at level 7 as a playable Reaction capability.
		wantCapabilities := 1
		if level >= countercharmLevel {
			wantCapabilities = 2
		}
		if len(sheet.Capabilities) != wantCapabilities || sheet.Capabilities[0].ID != "jack-of-all-trades" || !sheet.Capabilities[0].Playable {
			t.Fatalf("level %d capabilities: %+v", level, sheet.Capabilities)
		}
		// Perception lacks proficiency here, so Passive Perception includes it.
		if sheet.PassivePerception.Value.Value != 10+1+want {
			t.Fatalf("level %d passive: %+v", level, sheet.PassivePerception)
		}
	}
}

func TestJackOfAllTradesRejectsEverythingElse(t *testing.T) {
	sheet, err := bardSheet(t, 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A proficient skill and an Expertise skill already use the bonus.
	for skill, want := range map[string]int{"persuasion": 3 + 3, "insight": 1 + 3, "performance": 3 + 6} {
		if _, count := jackTerms(sheet.Skills[skill]); count != 0 || sheet.Skills[skill].Value != want {
			t.Fatalf("%s: %+v", skill, sheet.Skills[skill])
		}
	}
	// No save, no check without a skill and not plain Initiative.
	for _, check := range []Check{
		{Kind: SavingThrow, Ability: "strength"}, {Kind: SavingThrow, Ability: "wisdom"},
		{Kind: AbilityCheck, Ability: "strength"}, {Kind: AbilityCheck, Ability: "dexterity"},
	} {
		modifier, sources, err := CheckModifier(sheet, check)
		if err != nil || slices.Contains(sources, jackSource) {
			t.Fatalf("%+v: %v %+v %v", check, err, modifier, sources)
		}
		if _, count := jackTerms(modifier); count != 0 {
			t.Fatalf("%+v: %+v", check, modifier)
		}
	}
	for name, value := range map[string]Value{"initiative": sheet.Defenses["initiative"], "armor class": sheet.Defenses["armor-class"]} {
		if _, count := jackTerms(value); count != 0 || value.Value != 2+map[string]int{"armor class": 10}[name] {
			t.Fatalf("%s: %+v", name, value)
		}
	}
	// A weapon attack has no supported Bard path.
	if !IsClassFixture(sheet) {
		t.Fatal("Bard not marked as a class fixture")
	}
	// Level 1 has not gained the feature.
	first, err := bardSheet(t, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, count := jackTerms(first.Skills["athletics"]); count != 0 || first.Skills["athletics"].Value != 0 || len(first.Capabilities) != 0 || first.PassivePerception.Value.Value != 11 {
		t.Fatalf("level 1: %+v", first.Skills["athletics"])
	}
}

func TestBardFixtureFailsClosed(t *testing.T) {
	fixture := func(b map[string]any) map[string]any { return b["bard"].(map[string]any) }
	for name, edit := range map[string]func(map[string]any){
		"no entitlement":  func(b map[string]any) { fixture(b)["isolated_entitlement"] = false },
		"unknown profile": func(b map[string]any) { fixture(b)["profile"] = "bard-v2" },
		"another class":   func(b map[string]any) { b["class"] = "fighter" },
		"armor":           func(b map[string]any) { b["armor"] = "chain-mail" },
		"shield":          func(b map[string]any) { b["shield"] = true },
		"spellcasting":    func(b map[string]any) { b["casting"] = map[string]any{"slots": 2} },
		"two entitlements": func(b map[string]any) {
			b["barbarian"] = map[string]any{"profile": BarbarianFixtureProfile, "isolated_entitlement": true, "unarmored_armor_class": 14}
		},
		"expertise without proficiency": func(b map[string]any) { b["expertise"] = []string{"athletics"} },
	} {
		if sheet, err := bardSheet(t, 5, edit); err == nil {
			t.Errorf("%s projected %+v", name, sheet)
		}
	}
	// A forged level, forged vitals, too little XP and a plain Bard build fail.
	stats := readFixture(t, "bard5_jack_of_all_trades.json")
	for name, vitals := range map[string][4]int{"unsupported level": {3, 24, 24, 900}, "forged level": {9, 38, 38, 48000}, "forged maximum": {5, 38, 40, 6500}, "too little XP": {5, 38, 38, 6499}} {
		if _, err := Project(stats, vitals[0], vitals[1], vitals[2], vitals[3]); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	plain := editFixture(t, "bard5_jack_of_all_trades.json", func(b map[string]any) { delete(b, "bard") })
	if _, err := Project(plain, 5, 38, 38, 6500); err == nil || !strings.Contains(err.Error(), "supported projection") {
		t.Errorf("plain Bard: %v", err)
	}
	// A Bard level 1 cannot hold Expertise, which it has not gained.
	if _, err := bardSheet(t, 1, func(b map[string]any) { b["expertise"] = []string{"performance"} }); err == nil {
		t.Error("level 1 Expertise accepted")
	}
}
