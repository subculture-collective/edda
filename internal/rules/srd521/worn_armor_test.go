package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// wornRecord is a feature record with no bound Armor Class. Strength 16,
// Dexterity 16, Constitution, Wisdom and Charisma 14.
func wornRecord(t *testing.T, class string, level int) Build {
	t.Helper()
	b := Build{Class: class, Armor: "none", HitDice: level, Skills: []string{"athletics", "perception"},
		Abilities: map[string]int{"strength": 16, "dexterity": 16, "constitution": 14, "intelligence": 10, "wisdom": 14, "charisma": 14},
		Features:  &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}}
	switch class {
	case "barbarian":
		b.Features.BarbarianChoices = &BarbarianChoices{Masteries: []string{"Greataxe", "Handaxe"}}
	case "fighter":
		b.Features.FighterChoices = &FighterChoices{Style: "defense", Masteries: []string{"Longsword", "Greatsword", "Handaxe"}}
	case "wizard":
		b.Features.Spellbook = &WizardSpellbook{Cantrips: []string{"acid-splash", "chill-touch", "dancing-lights"}, Book: []string{"magic-missile", "shield", "sleep"}, Prepared: []string{"magic-missile"}}
	}
	return b
}

func projectWorn(t *testing.T, b Build, level int) (*CharacterSheet, error) {
	t.Helper()
	row := featureFixtureLevels[b.Class][level]
	if b.Class == "barbarian" {
		row = barbarianLevelTable(level)
	}
	con := abilityModifier(b.Abilities["constitution"])
	hp := row.hitDie + con + (level-1)*(row.fixedHP+con)
	raw, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	return Project(raw, level, hp, hp, row.xp)
}

func TestWornArmorClass(t *testing.T) {
	// Each class's unarmored Armor Class and printed armor training.
	suits := map[string]struct {
		item string
		ac   int
	}{
		"light":  {"studded-leather-armor", 12 + 3},
		"medium": {"half-plate-armor", 15 + 2},
		"heavy":  {"splint-armor", 17},
	}
	for _, c := range []struct {
		name, class    string
		level          int
		divine, primal string
		unarmored      int
		trained        []string
		defense        int
	}{
		{name: "barbarian", class: "barbarian", level: 1, unarmored: 15, trained: []string{"light", "medium", "shields"}},
		{name: "bard", class: "bard", level: 1, unarmored: 13, trained: []string{"light"}},
		{name: "cleric", class: "cleric", level: 1, unarmored: 13, trained: []string{"light", "medium", "shields"}},
		{name: "cleric protector", class: "cleric", level: 1, divine: DivineOrderProtector, unarmored: 13, trained: []string{"light", "medium", "heavy", "shields"}},
		{name: "druid", class: "druid", level: 1, unarmored: 13, trained: []string{"light", "shields"}},
		{name: "druid warden", class: "druid", level: 1, primal: PrimalOrderWarden, unarmored: 13, trained: []string{"light", "medium", "shields"}},
		{name: "fighter", class: "fighter", level: 1, unarmored: 13, trained: []string{"light", "medium", "heavy", "shields"}, defense: DefenseBonus},
		{name: "monk", class: "monk", level: 7, unarmored: 15},
		{name: "paladin", class: "paladin", level: 1, unarmored: 13, trained: []string{"light", "medium", "heavy", "shields"}},
		{name: "ranger", class: "ranger", level: 1, unarmored: 13, trained: []string{"light", "medium", "shields"}},
		{name: "rogue", class: "rogue", level: 1, unarmored: 13, trained: []string{"light"}},
		{name: "sorcerer", class: "sorcerer", level: 1, unarmored: 13},
		{name: "warlock", class: "warlock", level: 1, unarmored: 13, trained: []string{"light"}},
		{name: "wizard", class: "wizard", level: 1, unarmored: 13},
	} {
		t.Run(c.name, func(t *testing.T) {
			record := func() Build {
				b := wornRecord(t, c.class, c.level)
				b.Features.DivineOrder, b.Features.PrimalOrder = c.divine, c.primal
				return b
			}
			check := func(b Build, want int) {
				t.Helper()
				sheet, err := projectWorn(t, b, c.level)
				if err != nil {
					t.Fatalf("%s shield %v: %v", b.Armor, b.Shield, err)
				}
				if got := sheet.Defenses["armor-class"]; got.Value != want {
					t.Fatalf("%s shield %v: %+v, want %d", b.Armor, b.Shield, got, want)
				}
			}
			check(record(), c.unarmored)
			for category, suit := range suits {
				b := record()
				_, err := ChangeEquipment(&b, EquipmentEquip, suit.item, false, 100)
				if !slices.Contains(c.trained, category) {
					if err == nil || !strings.Contains(err.Error(), "training") || b.Armor != "none" {
						t.Fatalf("%s: %v", suit.item, err)
					}
					b.Armor = suit.item
					if _, err := projectWorn(t, b, c.level); err == nil {
						t.Fatalf("untrained %s projected", suit.item)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s: %v", suit.item, err)
				}
				check(b, suit.ac+c.defense)
				if _, err := ChangeEquipment(&b, EquipmentRemove, suit.item, true, 100); err != nil {
					t.Fatalf("remove %s: %v", suit.item, err)
				}
				check(b, c.unarmored)
			}
			b := record()
			_, err := ChangeEquipment(&b, EquipmentEquip, "shield", false, 100)
			if !slices.Contains(c.trained, "shields") {
				if err == nil || b.Shield {
					t.Fatalf("untrained Shield: %v", err)
				}
				b.Shield = true
				if _, err := projectWorn(t, b, c.level); err == nil {
					t.Fatal("untrained Shield projected")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			check(b, c.unarmored+2)
		})
	}
}

func TestWornArmorClassFormulas(t *testing.T) {
	// A Dexterity increase follows into the derived value.
	rogue := wornRecord(t, "rogue", 1)
	rogue.Abilities["dexterity"] = 18
	rogue.Armor = "leather-armor"
	if sheet, err := projectWorn(t, rogue, 1); err != nil || sheet.Defenses["armor-class"].Value != 15 {
		t.Fatalf("rogue: %v", err)
	}
	// Draconic Resilience is 10 + Dexterity + Charisma.
	sorcerer := wornRecord(t, "sorcerer", 3)
	sorcerer.Features.Subclass = DraconicSorcery
	if sheet, err := projectWorn(t, sorcerer, 3); err != nil || sheet.Defenses["armor-class"].Value != 15 {
		t.Fatalf("draconic: %v", err)
	}
	// The Defense style adds 1 only while armor is worn.
	paladin := wornRecord(t, "paladin", 2)
	paladin.Features.PaladinStyle = "defense"
	for armor, want := range map[string]int{"none": 13, "plate-armor": 19} {
		paladin.Armor = armor
		if sheet, err := projectWorn(t, paladin, 2); err != nil || sheet.Defenses["armor-class"].Value != want {
			t.Fatalf("paladin %s: %v", armor, err)
		}
	}
	// Plate needs Strength 15; taking it off needs nothing.
	weak := wornRecord(t, "paladin", 1)
	weak.Abilities["strength"] = 14
	if _, err := ChangeEquipment(&weak, EquipmentEquip, "plate-armor", false, 0); err == nil || !strings.Contains(err.Error(), "Strength 15") {
		t.Fatalf("weak: %v", err)
	}
	weak.Armor = "plate-armor"
	if r, err := ChangeEquipment(&weak, EquipmentRemove, "plate-armor", true, 0); err != nil || r.TimeAfter != 300 || weak.Armor != "none" {
		t.Fatalf("doff: %v %+v", err, r)
	}
	// Printed don and doff times, one suit at a time.
	for item, minutes := range map[string][2]int{"leather-armor": {1, 1}, "scale-mail": {5, 1}, "chain-mail": {10, 5}} {
		b := wornRecord(t, "paladin", 1)
		on, err := ChangeEquipment(&b, EquipmentEquip, item, false, 0)
		if err != nil || on.TimeAfter != minutes[0]*60 {
			t.Fatalf("don %s: %v %+v", item, err, on)
		}
		if _, err := ChangeEquipment(&b, EquipmentEquip, "breastplate", false, 0); err == nil {
			t.Fatalf("second suit over %s", item)
		}
		off, err := ChangeEquipment(&b, EquipmentRemove, item, true, 0)
		if err != nil || off.TimeAfter != minutes[1]*60 {
			t.Fatalf("doff %s: %v %+v", item, err, off)
		}
	}
	// A bound Armor Class can't follow what is worn.
	bound := wornRecord(t, "paladin", 1)
	bound.Features.ArmorClass = 14
	if _, err := ChangeEquipment(&bound, EquipmentEquip, "chain-mail", false, 0); err == nil || bound.Armor != "none" {
		t.Fatalf("bound: %v", err)
	}
}
