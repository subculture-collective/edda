package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSaveForHalfDamageWithAndWithoutEvasion(t *testing.T) {
	for _, tc := range []struct {
		ability          string
		success, evasion bool
		want             int
	}{
		{"dexterity", false, false, 11},
		{"dexterity", true, false, 5},
		{"dexterity", false, true, 5},
		{"dexterity", true, true, 0},
		{"constitution", false, true, 11},
		{"constitution", true, true, 5},
		{"wisdom", false, true, 11},
	} {
		if got := SaveForHalfDamage(tc.ability, 11, tc.success, tc.evasion); got != tc.want {
			t.Errorf("%+v: %d", tc, got)
		}
	}
}

func TestResolveSaveDamageEvasionAndNegatives(t *testing.T) {
	monk := newFeatureBuild(t, "monk7").sheet()
	barbarian := newFeatureBuild(t, "barbarian7").sheet()
	// 2d6 rolled as 6 and 5 is 11 damage; DC 14. The Monk's Dexterity save is
	// +6 and the Barbarian's +2.
	effect := SaveDamage{Ability: "dexterity", DC: 14, DCKnown: true, DamageType: "fire", DiceCount: 2, DieSides: 6}
	for _, tc := range []struct {
		name       string
		sheet      *CharacterSheet
		ability    string
		conditions Conditions
		faces      zeroFaces
		outcome    string
		evasion    bool
		damage     int
		mode       string
	}{
		{"Evasion failure takes half", monk, "dexterity", Conditions{}, zeroFaces{6, 5, 7}, "failure", true, 5, "ordinary"},
		{"Evasion success takes none", monk, "dexterity", Conditions{}, zeroFaces{6, 5, 8}, "success", true, 0, "ordinary"},
		{"Constitution failure", monk, "constitution", Conditions{}, zeroFaces{6, 5, 2}, "failure", false, 11, "ordinary"},
		{"Constitution success", monk, "constitution", Conditions{}, zeroFaces{6, 5, 20}, "success", false, 5, "ordinary"},
		{"Incapacitated failure", monk, "dexterity", Conditions{Incapacitated: true}, zeroFaces{6, 5, 7}, "failure", false, 11, "ordinary"},
		{"Incapacitated success", monk, "dexterity", Conditions{Incapacitated: true}, zeroFaces{6, 5, 8}, "success", false, 5, "ordinary"},
		{"Unconscious rolls no d20", monk, "dexterity", Conditions{Prone: true, Unconscious: true}, zeroFaces{6, 5}, "failure", false, 11, ""},
		{"Danger Sense rolls twice", barbarian, "dexterity", Conditions{}, zeroFaces{6, 5, 2, 12}, "success", false, 5, "advantage"},
		{"Danger Sense while Incapacitated", barbarian, "dexterity", Conditions{Incapacitated: true}, zeroFaces{6, 5, 2}, "failure", false, 11, "ordinary"},
	} {
		e := effect
		e.Ability, e.Conditions = tc.ability, tc.conditions
		faces := slices.Clone(tc.faces)
		r, err := ResolveSaveDamage(tc.sheet, e, &faces)
		if err != nil || len(faces) != 0 {
			t.Fatalf("%s: unused %v, err %v", tc.name, faces, err)
		}
		if r.Rolled != 11 || r.Outcome != tc.outcome || r.Evasion != tc.evasion || r.SaveDamage != tc.damage || r.Damage != tc.damage || r.DC == nil || *r.DC != 14 {
			t.Errorf("%s: %+v", tc.name, r)
		}
		if tc.mode == "" {
			if r.Check != nil || r.AutoFail != "Unconscious" {
				t.Errorf("%s: %+v", tc.name, r)
			}
		} else if r.Check == nil || r.Check.Mode != tc.mode || r.AutoFail != "" {
			t.Errorf("%s: check %+v", tc.name, r.Check)
		}
		if slices.Contains(r.SourceIDs, evasionSource) != tc.evasion {
			t.Errorf("%s: sources %v", tc.name, r.SourceIDs)
		}
	}
}

func TestResolveSaveDamageKeepsAnUnknownDCPrivate(t *testing.T) {
	faces := zeroFaces{6, 5, 8}
	r, err := ResolveSaveDamage(newFeatureBuild(t, "monk7").sheet(), SaveDamage{Ability: "dexterity", DC: 14, DamageType: "fire", DiceCount: 2, DieSides: 6}, &faces)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if r.DC != nil || r.Check.DC != nil || strings.Contains(string(encoded), `"dc"`) || strings.Contains(r.Narrative("Mira"), "DC ") {
		t.Fatalf("unknown DC disclosed: %s / %s", encoded, r.Narrative("Mira"))
	}
}

func TestResolveSaveDamageRejectsUnsupportedEffects(t *testing.T) {
	sheet := newFeatureBuild(t, "monk7").sheet()
	valid := SaveDamage{Ability: "dexterity", DC: 14, DamageType: "fire", DiceCount: 2, DieSides: 6}
	for name, mutate := range map[string]func(*SaveDamage){
		"ability":    func(e *SaveDamage) { e.Ability = "luck" },
		"no DC":      func(e *SaveDamage) { e.DC = 0 },
		"DC 31":      func(e *SaveDamage) { e.DC = 31 },
		"type":       func(e *SaveDamage) { e.DamageType = "sonic" },
		"no dice":    func(e *SaveDamage) { e.DiceCount = 0 },
		"41 dice":    func(e *SaveDamage) { e.DiceCount = 41 },
		"d7":         func(e *SaveDamage) { e.DieSides = 7 },
		"conditions": func(e *SaveDamage) { e.Conditions = Conditions{Unconscious: true} },
	} {
		effect := valid
		mutate(&effect)
		faces := zeroFaces{}
		if r, err := ResolveSaveDamage(sheet, effect, &faces); err == nil {
			t.Errorf("%s resolved %+v", name, r)
		}
	}
}
