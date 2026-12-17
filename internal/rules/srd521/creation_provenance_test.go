package srd521

import (
	"slices"
	"testing"
)

func TestOriginFixedSources(t *testing.T) {
	b := creationBuild("barbarian")
	v := creationFixtureVitals(b.Class, 1)
	f := b.CreationChoices
	for _, source := range []string{"species", "background", "class", "feat"} {
		for _, pair := range [][2]string{{"skill", "perception"}, {"tool", "calligraphers-supplies"}} {
			f.PendingGrants = append(f.PendingGrants, CreationGrant{pair[0], pair[1], source, "isolated/" + source + "/1"})
		}
	}
	want := slices.Clone(f.PendingGrants)
	check := func(bonus int) {
		t.Helper()
		sheet, err := projectCreation(b, v)
		if err != nil || sheet.Skills["perception"].Value != bonus {
			t.Fatalf("want Perception %d, got %+v, %v", bonus, sheet, err)
		}
	}
	check(0)
	sheet, err := projectCreation(b, v)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := ResolveCreationChoice(sheet, b.Class, 1, ChooseStartingEquipment, "b")
	if err != nil {
		t.Fatal(err)
	}
	receipt.Apply(f)
	receipt.Apply(f)
	if !slices.Equal(f.Grants, want) {
		t.Fatal("lost or repeated source")
	}
	check(2)
	for i := 0; i < len(want); i += 2 {
		f.Grants = f.WithoutSource(want[i].SourceID)
		if !slices.Equal(f.Grants, want[i+2:]) {
			t.Fatal("wrong source removed")
		}
		if len(f.Grants) > 0 {
			check(2)
		}
	}
	check(0)
	b.Skills = append(b.Skills, "perception")
	f.Grants = want
	check(2)
	f.Grants = nil
	check(2)
}

func TestOriginRejectsInvalidFacts(t *testing.T) {
	valid := CreationGrant{"skill", "perception", "species", "isolated/species/1"}
	for name, facts := range map[string][]CreationGrant{
		"duplicate":          {valid, valid},
		"missing instance":   {{"skill", "perception", "species", ""}},
		"unknown species":    {{"skill", "perception", "species", "isolated/species/unknown"}},
		"unknown background": {{"skill", "perception", "background", "isolated/background/unknown"}},
		"wrong source":       {{"skill", "perception", "species", "isolated/background/1"}},
		"unknown grant":      {{"skill", "unknown", "species", "isolated/species/1"}},
	} {
		b := creationBuild("barbarian")
		f := b.CreationChoices
		for _, confirmed := range []bool{false, true} {
			if confirmed {
				f.EquipmentPackage = "b"
				f.PendingGrants = nil
				f.Grants = facts
			} else {
				f.PendingGrants = facts
			}
			if _, err := projectCreation(b, creationFixtureVitals(b.Class, 1)); err == nil {
				t.Errorf("%s accepted (confirmed=%v)", name, confirmed)
			}
		}
	}
}
