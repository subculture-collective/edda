package srd521

import (
	"encoding/json"
	"testing"
)

func TestFighterAdvancement(t *testing.T) {
	for _, choice := range []string{"fixed", "roll"} {
		t.Run(choice, func(t *testing.T) {
			creation, err := SupportedBuildForConcept("Human Fighter", "Soldier")
			if err != nil {
				t.Fatal(err)
			}
			stats, err := creation.Stats()
			if err != nil {
				t.Fatal(err)
			}
			var envelope struct {
				Build Build `json:"srd521"`
			}
			if err := json.Unmarshal(stats, &envelope); err != nil {
				t.Fatal(err)
			}
			sheet, err := Project(stats, 1, 9, 12, 300)
			if err != nil {
				t.Fatal(err)
			}
			dice := &lifecycleDice{value: 4}
			r, err := AdvanceFighter(&envelope.Build, sheet, choice, dice)
			if err != nil {
				t.Fatal(err)
			}
			expected, calls := 20, 0
			if choice == "roll" {
				expected, calls = 19, 1
			}
			data, err := json.Marshal(envelope)
			if err != nil {
				t.Fatal(err)
			}
			after, err := Project(data, 2, 9, expected, 300)
			if err != nil {
				t.Fatal(err)
			}
			if r.MaxHPAfter != expected || after.MaxHP.Value != expected || after.HP.Value != 9 || after.Resources[1].Maximum != 2 || after.Resources[1].Current != 2 || after.Progression.NextLevelXP != 900 || dice.calls != calls {
				t.Fatalf("receipt=%+v sheet=%+v calls=%d", r, after, dice.calls)
			}
			if _, err := AdvanceFighter(&envelope.Build, after, choice, dice); err == nil {
				t.Fatal("advanced twice")
			}
			if _, err := Project(data, 3, 9, expected, 900); err == nil {
				t.Fatal("unsupported level accepted")
			}
		})
	}
}

func TestFighterAdvancementRejectsMissingChoicesAndXP(t *testing.T) {
	for _, tc := range []struct {
		choice string
		xp     int
	}{{"", 300}, {"invented", 300}, {"fixed", 299}} {
		t.Run(tc.choice, func(t *testing.T) {
			creation, err := SupportedBuildForConcept("Human Fighter", "Soldier")
			if err != nil {
				t.Fatal(err)
			}
			stats, err := creation.Stats()
			if err != nil {
				t.Fatal(err)
			}
			var envelope struct {
				Build Build `json:"srd521"`
			}
			if err := json.Unmarshal(stats, &envelope); err != nil {
				t.Fatal(err)
			}
			sheet, err := Project(stats, 1, 12, 12, tc.xp)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := AdvanceFighter(&envelope.Build, sheet, tc.choice, &lifecycleDice{}); err == nil {
				t.Fatal("invalid transition accepted")
			}
		})
	}
}

// barbarianLevel4 is the isolated level 4 Barbarian fixture and its build.
func barbarianLevel4(t *testing.T, xp int, edit func(map[string]any)) (*Build, *CharacterSheet) {
	t.Helper()
	stats := editFixture(t, "barbarian5_fast_movement.json", func(build map[string]any) {
		if edit != nil {
			edit(build)
		}
	})
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(stats, 4, 30, 41, xp)
	if err != nil {
		t.Fatal(err)
	}
	return &envelope.Build, sheet
}

func projectAdvanced(t *testing.T, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	return Project(data, level, hp, maxHP, xp)
}

func TestBarbarianAdvancement(t *testing.T) {
	// Level 4 maximum HP 41 = 12 + 2 + 3 x (7 + 2). The roll fixture's d12 is 5.
	for _, tc := range []struct {
		choice         string
		maxHP, calls   int
		conMaxHP, gain int
	}{{"fixed", 50, 0, 55, 9}, {"roll", 48, 1, 53, 7}} {
		t.Run(tc.choice, func(t *testing.T) {
			b, sheet := barbarianLevel4(t, 6500, nil)
			dice := &lifecycleDice{value: 4}
			r, err := Advance(b, sheet, 4, tc.choice, dice)
			if err != nil {
				t.Fatal(err)
			}
			if r.Class != "barbarian" || r.Label() != "Barbarian level 5" || r.LevelBefore != 4 || r.LevelAfter != 5 || r.HPGain != tc.gain || r.MaxHPBefore != 41 || r.MaxHPAfter != tc.maxHP || r.Level != 5 || b.HitDice != 5 || dice.calls != tc.calls {
				t.Fatalf("receipt=%+v build=%+v calls=%d", r, b, dice.calls)
			}
			after, err := projectAdvanced(t, b, 5, 30, tc.maxHP, 6500)
			if err != nil {
				t.Fatal(err)
			}
			// No healing; PB, Speed, Hit Dice and the next XP are derived again.
			if after.HP.Value != 30 || after.MaxHP.Value != tc.maxHP || after.Proficiency.Value != 3 || after.WalkingSpeed() != 40 || after.Resources[0].Maximum != 5 || after.Progression.NextLevelXP != 14000 {
				t.Fatalf("sheet=%+v", after)
			}
			// A higher Constitution modifier adds 1 for each of the 5 levels once.
			b.Abilities["constitution"] = 16
			if raised, err := projectAdvanced(t, b, 5, 30, tc.conMaxHP, 6500); err != nil || raised.MaxHP.Value != tc.conMaxHP {
				t.Fatalf("raised Constitution: %v %+v", err, raised)
			}
			b.Abilities["constitution"] = 14
			if _, err := Advance(b, after, 5, tc.choice, dice); err == nil {
				t.Fatal("advanced twice")
			}
			if _, err := projectAdvanced(t, b, 6, 30, tc.maxHP, 14000); err == nil {
				t.Fatal("unsupported level accepted")
			}
		})
	}
}

func TestBarbarianAdvancementRejectsUnsupported(t *testing.T) {
	for _, tc := range []struct {
		name   string
		xp     int
		level  int
		choice string
		dice   Dice
	}{
		{"missing XP", 6499, 4, "fixed", nil},
		{"no choice", 6500, 4, "", nil},
		{"invented choice", 6500, 4, "average", nil},
		{"roll without dice", 6500, 4, "roll", nil},
		{"forged level", 6500, 3, "fixed", nil},
	} {
		b, sheet := barbarianLevel4(t, tc.xp, nil)
		if _, err := Advance(b, sheet, tc.level, tc.choice, tc.dice); err == nil || b.Advancement != nil || b.HitDice != 4 {
			t.Fatalf("%s: advanced", tc.name)
		}
	}
	// The feature fixture and an unentitled Barbarian are not this fixture.
	features := editFixture(t, "barbarian2_features.json", func(map[string]any) {})
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(features, &envelope); err != nil {
		t.Fatal(err)
	}
	if _, ok := SupportedTransition(&envelope.Build, &CharacterSheet{Scope: "barbarian-2-class-features-isolated-fixture"}, 2); ok {
		t.Fatal("feature fixture advanced")
	}
	// Forged or invalid saved advancements fail closed.
	for name, a := range map[string]*Advancement{
		"forged level":     {Choice: "fixed", Die: 7, HPGain: 9, Level: 6},
		"fixed not 7":      {Choice: "fixed", Die: 12, HPGain: 14, Level: 5},
		"die above d12":    {Choice: "roll", Die: 13, HPGain: 15, Level: 5},
		"unknown choice":   {Choice: "average", Die: 7, HPGain: 9, Level: 5},
		"level 4 advanced": {Choice: "fixed", Die: 7, HPGain: 9, Level: 4},
	} {
		b, _ := barbarianLevel4(t, 6500, nil)
		b.Advancement, b.HitDice = a, 5
		level := 5
		if a.Level == 4 {
			level = 4
		}
		if _, err := projectAdvanced(t, b, level, 30, 50, 6500); err == nil {
			t.Fatalf("%s projected", name)
		}
	}
}
