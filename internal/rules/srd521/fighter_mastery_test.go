package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestExactFighterMasteryClassLevelsAndConsumption(t *testing.T) {
	records := catalogueRecords(t, "character-fighter.json")
	if _, ok := records[FighterMasterySource]; !ok {
		t.Fatalf("missing pinned source %s", FighterMasterySource)
	}
	weapons := []string{"Dagger", "Longsword", "Sickle", "Warhammer", "Greataxe", "Rapier"}
	for level, want := range map[int]int{1: 3, 3: 3, 4: 4, 9: 4, 10: 5, 15: 5, 16: 6, 20: 6} {
		b := Build{Class: "fighter", Armor: "none", HitDice: level, Abilities: map[string]int{"strength": 16, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 10}, Skills: []string{"athletics", "arcana"}, Features: &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: 14}}
		max := 12 + 8*(level-1)
		stats, err := json.Marshal(map[string]any{"srd521": b, "srd521_creation": map[string]any{"weapon_mastery": weapons[:want]}})
		if err != nil {
			t.Fatal(err)
		}
		s, err := Project(stats, level, max, max, experienceByLevel[level-1])
		if err != nil || FighterMasteryCount(s) != want {
			t.Fatalf("level%d: %+v %v", level, s, err)
		}
		known, err := WeaponMastery(s, stats, "dagger")
		if err != nil || known != MasteryNick {
			t.Fatalf("chosen kind: %q %v", known, err)
		}
		unknown, err := WeaponMastery(s, stats, "greatsword")
		if err != nil || unknown != "" {
			t.Fatalf("unselected Graze: %q %v", unknown, err)
		}
		bogus := []byte(`{"srd521_creation":{"weapon_mastery":["Dagger","Dagger","Longsword"]}}`)
		if property, err := WeaponMastery(s, bogus, "dagger"); err != nil || property != "" {
			t.Fatalf("corrupt choice granted: %q %v", property, err)
		}
		next, source, err := SelectMastery(s, weapons[:want], "", "Dagger>Greatsword", true)
		if err != nil || source != FighterMasterySource || next[0] != "Greatsword" || !slices.Equal(next[1:], weapons[1:want]) {
			t.Fatalf("replacement: %+v %s %v", next, source, err)
		}
	}
}
