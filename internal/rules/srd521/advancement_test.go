package srd521

import (
	"encoding/json"
	"fmt"
	"strings"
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

// classAdvancer is an isolated Fighter, Bard, Cleric or Druid feature fixture,
// or a Monk fixture, at level with Constitution 14 (+2).
func classAdvancer(t *testing.T, class string, level int) *featureBuild {
	t.Helper()
	if class != "monk" {
		f := resourceBuild(t, class, level, 10)
		f.xp = clericLevelXP[min(level+1, 20)]
		return f
	}
	return &featureBuild{t: t, name: "monk", level: level, hp: resourceHP(class, level), xp: clericLevelXP[min(level+1, 20)], build: Build{
		Class: "monk", Armor: "none", HitDice: level, Skills: []string{"stealth"},
		Abilities: map[string]int{"strength": 13, "dexterity": 16, "constitution": 14, "intelligence": 10, "wisdom": 14, "charisma": 8},
		Monk:      &MonkFixture{Profile: MonkFixtureProfile, Entitled: true}}}
}

func TestClassFixtureAdvancement(t *testing.T) {
	// The roll fixture's die face is 3 (Intn returns 2). A fixed gain is the
	// fixed value + 2; a roll gains 3 + 2.
	for _, tc := range []struct {
		class        string
		level, die   int
		fixed, label string
	}{
		{"fighter", 4, 10, "6", "Fighter level 5"},
		{"bard", 1, 8, "5", "Bard level 2"},
		{"cleric", 4, 8, "5", "Cleric level 5"},
		{"druid", 1, 8, "5", "Druid level 2"},
		{"monk", 4, 8, "5", "Monk level 5"},
		{"druid", 19, 8, "5", "Druid level 20"},
	} {
		for _, choice := range []string{"fixed", "roll"} {
			t.Run(tc.class+"/"+choice, func(t *testing.T) {
				f := classAdvancer(t, tc.class, tc.level)
				sheet := f.sheet()
				transition, ok := SupportedTransition(&f.build, sheet, tc.level)
				if !ok || transition.Die != tc.die || transition.XP() != clericLevelXP[tc.level+1] {
					t.Fatalf("transition %+v %v", transition, ok)
				}
				dice := &lifecycleDice{value: 2}
				r, err := Advance(&f.build, sheet, tc.level, choice, dice)
				if err != nil {
					t.Fatal(err)
				}
				gain, calls := transition.Fixed+2, 0
				if choice == "roll" {
					gain, calls = 5, 1
				}
				if r.Class != tc.class || r.Label() != tc.label || r.Level != tc.level+1 || r.HPGain != gain || r.MaxHPBefore != f.hp || r.MaxHPAfter != f.hp+gain || f.build.HitDice != tc.level+1 || dice.calls != calls || fmt.Sprint(transition.Fixed) != tc.fixed {
					t.Fatalf("receipt=%+v calls=%d", r, dice.calls)
				}
				f.level, f.hp = tc.level+1, r.MaxHPAfter
				after := f.sheet()
				// No healing is needed for the projection; PB, Hit Dice and the
				// level's features come from the new level.
				if after.MaxHP.Value != r.MaxHPAfter || after.Proficiency.Value != ProficiencyBonus(tc.level+1) || after.Resources[0].Maximum != tc.level+1 || after.Scope != fmt.Sprintf("%s-%d%s", tc.class, tc.level+1, featureScopeSuffix) {
					t.Fatalf("sheet=%+v", after)
				}
				// A higher Constitution adds 1 for each level once.
				f.build.Abilities["constitution"] = 16
				f.hp += tc.level + 1
				if raised, err := f.project(); err != nil || raised.MaxHP.Value != f.hp {
					t.Fatalf("raised Constitution: %v %+v", err, raised)
				}
				f.build.Abilities["constitution"] = 14
				f.hp -= tc.level + 1
				if _, ok := SupportedTransition(&f.build, after, tc.level+1); ok {
					t.Fatal("advanced twice")
				}
				if _, err := Advance(&f.build, after, tc.level+1, choice, dice); err == nil {
					t.Fatal("advanced twice")
				}
			})
		}
	}
}

func TestClassFixtureAdvancementRejectsUnsupported(t *testing.T) {
	for name, tc := range map[string]struct {
		class  string
		level  int
		edit   func(*featureBuild)
		choice string
		dice   Dice
	}{
		"missing XP":        {"cleric", 3, func(f *featureBuild) { f.xp-- }, "fixed", nil},
		"no choice":         {"druid", 3, nil, "", nil},
		"average choice":    {"bard", 3, nil, "average", nil},
		"roll without dice": {"monk", 3, nil, "roll", nil},
		"level 20":          {"fighter", 20, func(f *featureBuild) { f.xp = clericLevelXP[20] }, "fixed", nil},
	} {
		f := classAdvancer(t, tc.class, tc.level)
		if tc.edit != nil {
			tc.edit(f)
		}
		sheet := f.sheet()
		if _, err := Advance(&f.build, sheet, tc.level, tc.choice, tc.dice); err == nil || f.build.Advancement != nil || f.build.HitDice != tc.level {
			t.Fatalf("%s: advanced", name)
		}
		// A forged level does not match the projected sheet.
		if _, ok := SupportedTransition(&f.build, sheet, tc.level+1); ok {
			t.Fatalf("%s: forged level accepted", name)
		}
	}
	// A Barbarian or Monk feature fixture does not advance this way.
	for _, name := range []string{"barbarian7", "monk7"} {
		f := newFeatureBuild(t, name)
		if _, ok := SupportedTransition(&f.build, f.sheet(), f.level); ok {
			t.Fatalf("%s advanced", name)
		}
	}
	// Forged saved advancements fail closed: a wrong level, a fixed value or
	// die beyond the class's, and a Barbarian feature fixture with one.
	for name, a := range map[string]*Advancement{
		"forged level":  {Choice: "fixed", Die: 5, HPGain: 7, Level: 4},
		"fixed not 5":   {Choice: "fixed", Die: 6, HPGain: 8, Level: 5},
		"die above d8":  {Choice: "roll", Die: 9, HPGain: 11, Level: 5},
		"no level":      {Choice: "fixed", Die: 5, HPGain: 7},
		"unknown":       {Choice: "average", Die: 5, HPGain: 7, Level: 5},
		"monk level 4":  {Choice: "fixed", Die: 5, HPGain: 7, Level: 4},
		"monk above d8": {Choice: "roll", Die: 10, HPGain: 12, Level: 5},
	} {
		class := "cleric"
		if strings.HasPrefix(name, "monk") {
			class = "monk"
		}
		f := classAdvancer(t, class, 5)
		f.build.Advancement = a
		if _, err := f.project(); err == nil {
			t.Fatalf("%s projected", name)
		}
	}
	barbarian := newFeatureBuild(t, "barbarian7")
	barbarian.build.Advancement = &Advancement{Choice: "fixed", Die: 7, HPGain: 9, Level: 7}
	if _, err := barbarian.project(); err == nil {
		t.Fatal("Barbarian feature fixture carried an advancement")
	}
}
