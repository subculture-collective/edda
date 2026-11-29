package srd521

import (
	"slices"
	"strconv"
	"testing"
)

func resistance(id, damageType string) ResistanceSource {
	return ResistanceSource{ID: id, DamageType: damageType, Name: "Source " + id, Origin: "test:origin/" + id, Ends: "when its owner ends it"}
}

func TestResistanceHalvesOnceAndRoundsDown(t *testing.T) {
	fire := []ResistanceSource{resistance("a", "fire")}
	two := []ResistanceSource{resistance("a", "fire"), resistance("b", "fire")}
	for _, tc := range []struct {
		name    string
		sources []ResistanceSource
		parts   []DamagePart
		want    int
		applied []string
	}{
		{"9 Fire is 4", fire, []DamagePart{{"fire", 9}}, 4, []string{"fire:9:4:a"}},
		{"two sources still halve once", two, []DamagePart{{"fire", 9}}, 4, []string{"fire:9:4:a"}},
		{"1 becomes 0", fire, []DamagePart{{"fire", 1}}, 0, []string{"fire:1:0:a"}},
		// The source's own example without its Vulnerability step: 28 reduced
		// by 5 first, then halved.
		{"after a reduction", fire, []DamagePart{{"fire", 28 - 5}}, 11, []string{"fire:23:11:a"}},
		{"only the resisted part", fire, []DamagePart{{"fire", 6}, {"slashing", 5}}, 8, []string{"fire:6:3:a"}},
		{"one type split over parts", fire, []DamagePart{{"fire", 3}, {"fire", 3}}, 3, []string{"fire:6:3:a"}},
		{"a failed save for 11", fire, []DamagePart{{"fire", SaveForHalfDamage("dexterity", 11, false, false)}}, 5, []string{"fire:11:5:a"}},
		{"a successful save for 5", fire, []DamagePart{{"fire", SaveForHalfDamage("dexterity", 11, true, false)}}, 2, []string{"fire:5:2:a"}},
		{"unresisted type", fire, []DamagePart{{"cold", 9}}, 9, nil},
		{"no sources", nil, []DamagePart{{"fire", 9}}, 9, nil},
		{"a miss", fire, []DamagePart{{"fire", 0}}, 0, nil},
	} {
		got, receipt, err := ApplyResistance(tc.sources, tc.parts...)
		if err != nil || got != tc.want {
			t.Fatalf("%s: %d %v", tc.name, got, err)
		}
		var applied []string
		if receipt != nil {
			before := 0
			for _, p := range tc.parts {
				before += p.Amount
			}
			if receipt.Before != before || receipt.After != tc.want || receipt.Reason == "" || len(receipt.SourceIDs) == 0 {
				t.Fatalf("%s: receipt %+v", tc.name, receipt)
			}
			for _, a := range receipt.Applied {
				applied = append(applied, a.DamageType+":"+strconv.Itoa(a.Before)+":"+strconv.Itoa(a.After)+":"+a.SourceID)
			}
		}
		if !slices.Equal(applied, tc.applied) {
			t.Fatalf("%s: applied %v", tc.name, applied)
		}
	}
	for name, parts := range map[string][]DamagePart{
		"negative (healing)": {{"fire", -1}},
		"untyped":            {{"", 4}},
		"temporary HP":       {{"temporary-hit-points", 4}},
	} {
		if _, _, err := ApplyResistance(fire, parts...); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestResistanceSourcesAreNamedAndEndOneAtATime(t *testing.T) {
	a, b := resistance("a", "fire"), resistance("b", "fire")
	list, err := ChangeResistances(nil, ResistanceChange{Source: a})
	if err != nil {
		t.Fatal(err)
	}
	if list, err = ChangeResistances(list, ResistanceChange{Source: b}); err != nil || len(list) != 2 {
		t.Fatalf("%v %v", list, err)
	}
	// Registering the same source again changes nothing.
	if again, err := ChangeResistances(list, ResistanceChange{Source: a}); err != nil || !slices.Equal(again, list) {
		t.Fatalf("%v %v", again, err)
	}
	changed := a
	changed.DamageType = "cold"
	if _, err := ChangeResistances(list, ResistanceChange{Source: changed}); err == nil {
		t.Fatal("another source took a used ID")
	}
	one, err := ChangeResistances(list, ResistanceChange{Source: ResistanceSource{ID: "a"}, Remove: true})
	if err != nil || len(one) != 1 || len(list) != 2 || list[0] != a {
		t.Fatalf("%v %v %v", one, list, err)
	}
	if got, r, _ := ApplyResistance(one, DamagePart{"fire", 9}); got != 4 || r.Applied[0].SourceID != "b" {
		t.Fatalf("after removing one: %d %+v", got, r)
	}
	none, err := ChangeResistances(one, ResistanceChange{Source: ResistanceSource{ID: "b"}, Remove: true})
	if err != nil || len(none) != 0 {
		t.Fatalf("%v %v", none, err)
	}
	if got, r, _ := ApplyResistance(none, DamagePart{"fire", 9}); got != 9 || r != nil {
		t.Fatalf("after removing both: %d %+v", got, r)
	}
	for name, mutate := range map[string]func(*ResistanceSource){
		"no ID":     func(s *ResistanceSource) { s.ID = "" },
		"no name":   func(s *ResistanceSource) { s.Name = "" },
		"no origin": func(s *ResistanceSource) { s.Origin = "" },
		"no ending": func(s *ResistanceSource) { s.Ends = "" },
		"bad type":  func(s *ResistanceSource) { s.DamageType = "all" },
	} {
		source := a
		mutate(&source)
		if _, err := ChangeResistances(nil, ResistanceChange{Source: source}); err == nil {
			t.Errorf("%s registered", name)
		}
	}
}

func TestStoredResistancesFailClosed(t *testing.T) {
	valid := `{"id":"a","damage_type":"fire","name":"A","origin":"o","ends":"e"}`
	got, err := CharacterResistances([]byte(`{"srd521_resistances":[` + valid + `]}`))
	if err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	for name, stored := range map[string]string{
		"vulnerability":  `[{"id":"a","damage_type":"fire","name":"A","origin":"o","ends":"e","kind":"vulnerability"}]`,
		"halved amount":  `[{"id":"a","damage_type":"fire","name":"A","origin":"o","ends":"e","halved_amount":1}]`,
		"no origin":      `[{"id":"a","damage_type":"fire","name":"A","ends":"e"}]`,
		"duplicate IDs":  `[` + valid + `,` + valid + `]`,
		"not a list":     `{}`,
		"a second shape": `["fire"]`,
	} {
		if sources, err := CharacterResistances([]byte(`{"srd521_resistances":` + stored + `}`)); err == nil {
			t.Errorf("%s read as %v", name, sources)
		}
	}
	// A sheet with an unreadable store has no sheet at all, so no action uses it.
	f := newFeatureBuild(t, "monk7")
	if _, err := Project(f.stats(map[string]any{ResistancesKey: []any{"fire"}}), f.level, f.hp, f.hp, f.xp); err == nil {
		t.Fatal("projected unreadable resistances")
	}
	sheet, err := Project(f.stats(map[string]any{ResistancesKey: []ResistanceSource{resistance("a", "fire")}}), f.level, f.hp, f.hp, f.xp)
	if err != nil || len(sheet.Resistances) != 1 {
		t.Fatalf("%+v %v", sheet, err)
	}
}

func TestFallAppliesResistanceAfterTheWaterHalving(t *testing.T) {
	sources := []ResistanceSource{resistance("a", "bludgeoning")}
	faces := zeroFaces{6, 5}
	r, err := ResolveFall(Fall{HeightFeet: 20, Landing: FallWater, Halved: true, HP: 20, Resistances: sources}, &faces)
	if err != nil || r.Damage != 2 || r.BeforeResistance() != 5 || r.HPAfter != 18 || !r.ProneAfter {
		t.Fatalf("%+v %v", r, err)
	}
	// Resisted to nothing: the faller is not Prone.
	faces = zeroFaces{1}
	r, err = ResolveFall(Fall{HeightFeet: 10, Landing: FallSolid, HP: 20, Resistances: sources}, &faces)
	if err != nil || r.Damage != 0 || r.BeforeResistance() != 1 || r.HPAfter != 20 || r.ProneAfter {
		t.Fatalf("%+v %v", r, err)
	}
}
