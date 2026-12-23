package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

type featureBuild struct {
	t     *testing.T
	name  string
	build Build
	level int
	hp    int
	xp    int
}

var featureVitals = map[string]struct{ level, hp, xp int }{
	"barbarian2":  {2, 23, 300},
	"barbarian7":  {7, 68, 23000},
	"monk7":       {7, 52, 23000},
	"barbarian18": {18, 185, 265000},
}

func newFeatureBuild(t *testing.T, name string) *featureBuild {
	t.Helper()
	raw, err := os.ReadFile(fmt.Sprintf("testdata/%s_features.json", name))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	vitals := featureVitals[name]
	return &featureBuild{t: t, name: name, build: envelope.Build, level: vitals.level, hp: vitals.hp, xp: vitals.xp}
}

func (f *featureBuild) stats(extra map[string]any) []byte {
	f.t.Helper()
	stats := map[string]any{"srd521": f.build}
	for key, value := range extra {
		stats[key] = value
	}
	raw, err := json.Marshal(stats)
	if err != nil {
		f.t.Fatal(err)
	}
	return raw
}

func (f *featureBuild) project() (*CharacterSheet, error) {
	return Project(f.stats(nil), f.level, f.hp, f.hp, f.xp)
}

func (f *featureBuild) sheet() *CharacterSheet {
	f.t.Helper()
	sheet, err := f.project()
	if err != nil {
		f.t.Fatal(err)
	}
	return sheet
}

func TestClassFeatureFixturesProjectOnlyTheirLevelFeatures(t *testing.T) {
	for name, want := range map[string]struct {
		scope            string
		proficiency      int
		dexterity, other string
		saves            map[string]int
		features         []string
		hitDice, rage    string
	}{
		"barbarian2":  {scope: "barbarian-2-features-isolated-fixture", proficiency: 2, saves: map[string]int{"strength": 5, "constitution": 4, "dexterity": 2}, features: []string{FeatureRage, FeatureDangerSense, FeatureRecklessAttack}, hitDice: "hit-dice:2/2:Hit Dice (d12)", rage: "rage:2/2:Rage"},
		"barbarian7":  {scope: "barbarian-7-features-isolated-fixture", proficiency: 3, saves: map[string]int{"strength": 6, "constitution": 5, "dexterity": 2}, features: []string{FeatureRage, FeatureDangerSense, FeatureRecklessAttack, FeaturePrimalKnowledge, FeatureExtraAttack, FeatureFeralInstinct, FeatureInstinctivePounce}, hitDice: "hit-dice:7/7:Hit Dice (d12)", rage: "rage:4/4:Rage"},
		"barbarian18": {scope: "barbarian-18-features-isolated-fixture", proficiency: 6, saves: map[string]int{"strength": 11, "constitution": 9, "dexterity": 2}, features: []string{FeatureRage, FeatureDangerSense, FeatureRecklessAttack, FeaturePrimalKnowledge, FeatureExtraAttack, FeatureFeralInstinct, FeatureInstinctivePounce, FeatureBrutalStrike, FeatureRelentlessRage, FeatureImprovedBrutalStrike, FeatureImprovedBrutalStrike17, FeaturePersistentRage, FeatureIndomitableMight}, hitDice: "hit-dice:18/18:Hit Dice (d12)", rage: "rage:6/6:Rage"},
		"monk7":       {scope: "monk-7-features-isolated-fixture", proficiency: 3, saves: map[string]int{"strength": 3, "dexterity": 6, "constitution": 2}, features: []string{FeatureEvasion}, hitDice: "hit-dice:7/7:Hit Dice (d8)"},
	} {
		sheet := newFeatureBuild(t, name).sheet()
		if sheet.Scope != want.scope || !IsClassFeatureFixture(sheet) || sheet.Proficiency.Value != want.proficiency || sheet.Spellcasting != nil {
			t.Fatalf("%s sheet: %+v", name, sheet)
		}
		for ability, modifier := range want.saves {
			if sheet.Saves[ability].Value != modifier {
				t.Fatalf("%s %s save = %d, want %d", name, ability, sheet.Saves[ability].Value, modifier)
			}
		}
		var features []string
		for _, c := range sheet.Capabilities {
			if !c.Playable || !HasFeature(sheet, c.ID) {
				t.Fatalf("%s capability %+v", name, c)
			}
			features = append(features, c.ID)
		}
		var resources []string
		for _, r := range sheet.Resources {
			resources = append(resources, fmt.Sprintf("%s:%d/%d:%s", r.ID, r.Current, r.Maximum, r.Label))
		}
		if !slices.Equal(features, want.features) || !slices.Equal(resources, slices.DeleteFunc([]string{want.hitDice, want.rage}, func(s string) bool { return s == "" })) {
			t.Fatalf("%s features %v resources %+v", name, features, sheet.Resources)
		}
		// A Barbarian's Armor Class is derived (Unarmored Defense: 10 + Dexterity
		// + Constitution); the Monk's is bound by the entitlement.
		ac := sheet.Defenses["armor-class"]
		if strings.HasPrefix(name, "barbarian") && (ac.Value != 10+sheet.Abilities["dexterity"].Modifier.Value+sheet.Abilities["constitution"].Modifier.Value || len(ac.Derivation) != 3 || ac.Derivation[0].SourceID != barbarianUnarmoredDefenseSource) {
			t.Fatalf("%s armor class %+v", name, ac)
		}
		if name == "monk7" && (ac.Derivation[0].SourceID != IsolatedArmorClassSource || len(ac.Derivation) != 1) {
			t.Fatalf("%s armor class %+v", name, ac)
		}
	}
}

func TestClassFeatureFixtureNeedsItsExplicitEntitlement(t *testing.T) {
	for _, name := range []string{"barbarian2", "barbarian7", "barbarian18", "monk7"} {
		for reason, mutate := range map[string]func(*featureBuild){
			"not entitled":    func(f *featureBuild) { f.build.Features.Entitled = false },
			"other profile":   func(f *featureBuild) { f.build.Features.Profile = "imported" },
			"no entitlement":  func(f *featureBuild) { f.build.Features = nil },
			"forged level":    func(f *featureBuild) { f.level = 8 },
			"level six":       func(f *featureBuild) { f.level = 6 },
			"level one":       func(f *featureBuild) { f.level = 1 },
			"other class":     func(f *featureBuild) { f.build.Class = "paladin" },
			"fighter":         func(f *featureBuild) { f.build.Class = "fighter" },
			"casting":         func(f *featureBuild) { f.build.Casting = &CastingBuild{} },
			"fighting style":  func(f *featureBuild) { f.build.FightingStyle = "defense" },
			"armored":         func(f *featureBuild) { f.build.Armor = "chain-mail" },
			"shield":          func(f *featureBuild) { f.build.Shield = true },
			"second wind":     func(f *featureBuild) { f.build.SecondWind = 1 },
			"expertise":       func(f *featureBuild) { f.build.Expertise = f.build.Skills[:1] },
			"low armor class": func(f *featureBuild) { f.build.Features.ArmorClass = 9 },
			"too little XP":   func(f *featureBuild) { f.xp = 299 },
			"forged HP":       func(f *featureBuild) { f.hp++ },
			"extra hit dice":  func(f *featureBuild) { f.build.HitDice++ },
			"forged rages":    func(f *featureBuild) { f.build.Features.RageSpent = 7 },
			"negative rages":  func(f *featureBuild) { f.build.Features.RageSpent = -1 },
		} {
			// A Barbarian derives its Armor Class, so it may wear armor and
			// carry a Shield.
			if strings.HasPrefix(name, "barbarian") && (reason == "low armor class" || reason == "shield" || reason == "armored") {
				continue
			}
			f := newFeatureBuild(t, name)
			mutate(f)
			if sheet, err := f.project(); err == nil {
				t.Errorf("%s %s projected %+v", name, reason, sheet)
			}
		}
	}
	// A Monk below level 7 has no supported fixture, and a level 2 Barbarian
	// has no Feral Instinct.
	if HasFeature(newFeatureBuild(t, "barbarian2").sheet(), FeatureFeralInstinct) {
		t.Fatal("level 2 Barbarian has Feral Instinct")
	}
	// A capability on any other sheet grants nothing.
	forged := &CharacterSheet{Scope: "fighter-1-chain-mail-defense-read-only", Capabilities: []Capability{{ID: FeatureEvasion, Playable: true}}}
	if HasFeature(forged, FeatureEvasion) {
		t.Fatal("a capability outside the fixture grants Evasion")
	}
}

func TestDangerSenseAdvantageOnDexteritySaves(t *testing.T) {
	barbarian := newFeatureBuild(t, "barbarian2").sheet()
	monk := newFeatureBuild(t, "monk7").sheet()
	ready := &Conditions{}
	for _, tc := range []struct {
		name        string
		sheet       *CharacterSheet
		check       Check
		faces       zeroFaces
		mode        string
		total       int
		dangerSense bool
	}{
		{"advantage keeps the higher die", barbarian, Check{Kind: SavingThrow, Ability: "dexterity", Conditions: ready}, zeroFaces{4, 17}, "advantage", 19, true},
		{"a Prone barbarian keeps it", barbarian, Check{Kind: SavingThrow, Ability: "dexterity", Conditions: &Conditions{Prone: true}}, zeroFaces{17, 4}, "advantage", 19, true},
		{"never a third die", barbarian, Check{Kind: SavingThrow, Ability: "dexterity", Advantage: true, Conditions: ready}, zeroFaces{4, 17}, "advantage", 19, true},
		{"disadvantage cancels it", barbarian, Check{Kind: SavingThrow, Ability: "dexterity", Disadvantage: true, Conditions: ready}, zeroFaces{9}, "ordinary", 11, true},
		{"incapacitated", barbarian, Check{Kind: SavingThrow, Ability: "dexterity", Conditions: &Conditions{Incapacitated: true}}, zeroFaces{9}, "ordinary", 11, false},
		// Unconscious fails a Dexterity save without a die.
		{"unconscious", barbarian, Check{Kind: SavingThrow, Ability: "dexterity", Conditions: &Conditions{Prone: true, Unconscious: true}}, zeroFaces{}, "ordinary", 0, false},
		{"unknown conditions", barbarian, Check{Kind: SavingThrow, Ability: "dexterity"}, zeroFaces{9}, "ordinary", 11, false},
		{"another save", barbarian, Check{Kind: SavingThrow, Ability: "constitution", Conditions: ready}, zeroFaces{9}, "ordinary", 13, false},
		{"a Dexterity check", barbarian, Check{Kind: AbilityCheck, Ability: "dexterity", Conditions: ready}, zeroFaces{9}, "ordinary", 11, false},
		{"another class", monk, Check{Kind: SavingThrow, Ability: "dexterity", Conditions: ready}, zeroFaces{9}, "ordinary", 15, false},
	} {
		faces := slices.Clone(tc.faces)
		resolution, err := ResolveCheck(tc.sheet, tc.check, Difficulty{}, &faces)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		r := resolution.PlayerReceipt()
		if len(faces) != 0 || r.Mode != tc.mode || r.Total != tc.total || len(r.Dice) != len(tc.faces) {
			t.Errorf("%s: %+v, unused dice %v", tc.name, r, faces)
		}
		if got := slices.Contains(r.AdvantageFrom, DangerSenseAdvantage); got != tc.dangerSense || slices.Contains(r.SourceIDs, dangerSenseSource) != tc.dangerSense {
			t.Errorf("%s: advantage from %v, sources %v", tc.name, r.AdvantageFrom, r.SourceIDs)
		}
	}
}

func TestFeralInstinctInitiativeAdvantageAndCancellation(t *testing.T) {
	seven := newFeatureBuild(t, "barbarian7").sheet()
	two := newFeatureBuild(t, "barbarian2").sheet()
	for _, tc := range []struct {
		name       string
		sheet      *CharacterSheet
		conditions Conditions
		faces      zeroFaces
		mode       string
		die        int
	}{
		{"advantage", seven, Conditions{}, zeroFaces{3, 18}, "advantage", 18},
		{"advantage keeps the first die", seven, Conditions{}, zeroFaces{18, 3}, "advantage", 18},
		{"incapacitated cancels", seven, Conditions{Incapacitated: true}, zeroFaces{3}, "ordinary", 3},
		{"level 2 is ordinary", two, Conditions{}, zeroFaces{3}, "", 3},
		{"level 2 incapacitated", two, Conditions{Incapacitated: true}, zeroFaces{18, 3}, "disadvantage", 3},
	} {
		advantage, disadvantage := InitiativeCircumstances(tc.sheet, tc.conditions)
		faces := slices.Clone(tc.faces)
		die, roll, err := RollInitiativeDie(advantage, disadvantage, false, &faces)
		if err != nil || len(faces) != 0 || die != tc.die {
			t.Fatalf("%s: die %d, unused %v, err %v", tc.name, die, faces, err)
		}
		if tc.mode == "" {
			if roll != nil {
				t.Fatalf("%s: receipt %+v", tc.name, roll)
			}
			continue
		}
		kept := 0
		for _, d := range roll.Dice {
			if d.Kept {
				kept++
				if d.Value != die {
					t.Fatalf("%s: kept %d, die %d", tc.name, d.Value, die)
				}
			}
		}
		if roll.Mode != tc.mode || kept != 1 || len(roll.Dice) != len(tc.faces) {
			t.Fatalf("%s: %+v", tc.name, roll)
		}
	}
	// Feral Instinct changes no modifier.
	if seven.Defenses["initiative"].Value != 2 || len(seven.Defenses["initiative"].Derivation) != 1 {
		t.Fatalf("initiative: %+v", seven.Defenses["initiative"])
	}
	bad := zeroFaces{21, 3}
	if _, _, err := RollInitiativeDie([]string{FeralInstinctAdvantage}, nil, false, &bad); err == nil {
		t.Fatal("accepted a d20 above 20")
	}
}
