package srd521

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

const testCurseID = "11111111-1111-4111-8111-111111111111"

func statsWith(t *testing.T, file string, keys map[string]any) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var stats map[string]json.RawMessage
	if err := json.Unmarshal(raw, &stats); err != nil {
		t.Fatal(err)
	}
	for key, value := range keys {
		if stats[key], err = json.Marshal(value); err != nil {
			t.Fatal(err)
		}
	}
	out, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// #625, #937: only a source whose text places a curse makes a curse record. An
// ordinary spell, a client's claim and an unnamed instance do not.
func TestCurseRecords(t *testing.T) {
	fist := Curse{ID: testCurseID, Source: RottingFistSource, StartedAt: 100}
	stored, added, err := AddCurse(nil, fist)
	if err != nil || !added || len(stored) != 1 || stored[0].Name() != "Rotting Fist" {
		t.Fatalf("%+v %v", stored, err)
	}
	// The same instance and a second one from the same effect add nothing.
	for _, again := range []Curse{fist, {ID: "another", Source: RottingFistSource, StartedAt: 200}} {
		if out, added, err := AddCurse(stored, again); err != nil || added || !reflect.DeepEqual(out, stored) {
			t.Fatalf("%+v: %+v %v", again, out, err)
		}
	}
	stored, added, err = AddCurse(stored, Curse{ID: "touch", Source: CursedTouchSource, StartedAt: 100})
	if err != nil || !added || len(stored) != 2 || stored[1].Name() != "Cursed Touch" {
		t.Fatalf("%+v %v", stored, err)
	}
	for name, bad := range map[string]Curse{
		"ordinary spell": {ID: "x", Source: SourceID(HoldPersonSpell)},
		"client":         {ID: "x", Source: "client:curse"},
		"no ID":          {Source: RottingFistSource},
		"before time":    {ID: "x", Source: RottingFistSource, StartedAt: -1},
	} {
		if _, added, err := AddCurse(stored, bad); err == nil || added {
			t.Fatalf("%s accepted", name)
		}
	}
	if got, err := DecodeCurses(statsWith(t, "fighter1.json", map[string]any{CursesKey: stored})); err != nil || !reflect.DeepEqual(got, stored) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := DecodeCurses(statsWith(t, "fighter1.json", nil)); err != nil || got != nil {
		t.Fatalf("missing: %+v %v", got, err)
	}
	for name, bad := range map[string]any{
		"unknown field": []map[string]any{{"id": "x", "source": RottingFistSource, "started_at": 0, "note": "cursed"}},
		"foreign":       []Curse{{ID: "x", Source: "srd-5.2.1:content/spells/bane"}},
		"duplicate":     []Curse{fist, fist},
	} {
		if _, err := DecodeCurses(statsWith(t, "fighter1.json", map[string]any{CursesKey: bad})); err == nil {
			t.Fatalf("%s loaded", name)
		}
	}
}

// #626: a reduction lowers one score and what derives from it, and removing it
// returns exactly the sheet the build had, other reductions still in place.
func TestAbilityReductionProjection(t *testing.T) {
	source := prefix + "monsters/shadow"
	plain, err := Project(statsWith(t, "fighter1.json", nil), 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	var stored []AbilityReduction
	for _, r := range []AbilityReduction{{ID: "a", Source: source, Ability: "strength", Amount: 2}, {ID: "b", Source: source, Ability: "strength", Amount: 3}, {ID: "c", Source: source, Ability: "wisdom", Amount: 1}} {
		receipt, err := ResolveAbilityReduction(plain, 1, 0, stored, r)
		if err != nil {
			t.Fatal(err)
		}
		stored = append(stored, receipt.Reduction)
	}
	weak, err := Project(statsWith(t, "fighter1.json", map[string]any{AbilityReductionsKey: stored}), 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Strength 16 (+3) falls to 11 (+0); Wisdom 13 (+1) to 12 (+1).
	if a := weak.Abilities["strength"]; a.Score != 11 || a.Modifier.Value != 0 {
		t.Fatalf("Strength: %+v", a)
	}
	if a := weak.Abilities["wisdom"]; a.Score != 12 || a.Modifier.Value != 1 || weak.PassivePerception.Value.Value != plain.PassivePerception.Value.Value {
		t.Fatalf("Wisdom: %+v", a)
	}
	if weak.Saves["strength"].Value != plain.Saves["strength"].Value-3 || weak.Skills["athletics"].Value != plain.Skills["athletics"].Value-3 {
		t.Fatalf("derived: %+v %+v", weak.Saves["strength"], weak.Skills["athletics"])
	}
	for _, name := range []string{"dexterity", "constitution", "intelligence", "charisma"} {
		if !reflect.DeepEqual(weak.Abilities[name], plain.Abilities[name]) || !reflect.DeepEqual(weak.Saves[name], plain.Saves[name]) {
			t.Fatalf("%s changed", name)
		}
	}
	removed, kept, lost := SplitAbilityReductions(stored, "strength")
	if len(removed) != 2 || len(kept) != 1 || lost != 0 || AbilityReductionTotal(removed, "strength") != 5 {
		t.Fatalf("%+v %+v %d", removed, kept, lost)
	}
	after, err := Project(statsWith(t, "fighter1.json", map[string]any{AbilityReductionsKey: kept}), 1, 12, 12, 0)
	if err != nil || !reflect.DeepEqual(after.Abilities["strength"], plain.Abilities["strength"]) || !reflect.DeepEqual(after.Skills["athletics"], plain.Skills["athletics"]) || after.Abilities["wisdom"].Score != 12 {
		t.Fatalf("restored: %+v %v", after, err)
	}
}

// #626: a lower Constitution takes its modifier from the Hit Point maximum for
// each level, and a replayed, untrusted or fatal reduction is refused.
func TestAbilityReductionConstitutionAndRefusals(t *testing.T) {
	source := prefix + "monsters/shadow"
	plain, err := Project(statsWith(t, "fighter1.json", nil), 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ResolveAbilityReduction(plain, 1, 0, nil, AbilityReduction{ID: "a", Source: source, Ability: "constitution", Amount: 4})
	if err != nil || r.ScoreBefore != 14 || r.ScoreAfter != 10 || r.Reduction.HPMaximum != 2 || r.MaxHPAfter != 10 || r.HPAfter != 10 {
		t.Fatalf("%+v %v", r, err)
	}
	stats := statsWith(t, "fighter1.json", map[string]any{AbilityReductionsKey: []AbilityReduction{r.Reduction}})
	sheet, err := Project(stats, 1, 10, 10, 0)
	if err != nil || sheet.MaxHP.Value != 10 || sheet.Abilities["constitution"].Score != 10 || !ConstitutionReduced(stats) {
		t.Fatalf("%+v %v", sheet, err)
	}
	for name, bad := range map[string]AbilityReduction{
		"replay":    r.Reduction,
		"untrusted": {ID: "x", Source: "client:claim", Ability: "strength", Amount: 1},
		"no score":  {ID: "x", Source: source, Ability: "luck", Amount: 1},
		"nothing":   {ID: "x", Source: source, Ability: "strength"},
		"to zero":   {ID: "x", Source: source, Ability: "strength", Amount: 16},
	} {
		if _, err := ResolveAbilityReduction(sheet, 1, 0, []AbilityReduction{r.Reduction}, bad); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	// The caller's own Hit Point figure is not used.
	if r, err := ResolveAbilityReduction(plain, 1, 0, nil, AbilityReduction{ID: "b", Source: source, Ability: "strength", Amount: 1, HPMaximum: 9}); err != nil || r.Reduction.HPMaximum != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}

// #626: the armor's Dexterity term moves with the score up to its maximum.
func TestArmorTermAfterReduction(t *testing.T) {
	for _, tc := range []struct {
		label         string
		value, mod, w int
	}{
		{"dexterity", 3, 1, 1},
		{"dexterity (maximum 2)", 2, 1, 1},
		{"dexterity (maximum 2)", 2, 3, 2},
		{"Shield", 2, 0, 2},
		{"dexterityish", 4, 0, 4},
	} {
		if got := armorTermAfter(Term{Label: tc.label, Value: tc.value}, "dexterity", tc.mod); got != tc.w {
			t.Fatalf("%s: %d, want %d", tc.label, got, tc.w)
		}
	}
}
