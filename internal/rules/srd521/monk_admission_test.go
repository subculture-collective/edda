package srd521

import (
	"slices"
	"testing"
)

func monkOrigin() ClassOrigin {
	return ClassOrigin{Class: "monk", Species: "human", Background: "acolyte", SpeciesSkill: "perception", ClassSkills: []string{"acrobatics", "athletics"}, Tool: "lute"}
}

func newMonkAdmissionState() MonkAdmissionState {
	return MonkAdmissionState{Revision: "r1", ExpectedRevision: "r1"}
}

// The one legal row: Monk level 1 of a new character.
func TestAdmitMonkLevelOne(t *testing.T) {
	a, err := AdmitMonk(monkOrigin(), 14, newMonkAdmissionState())
	if err != nil {
		t.Fatal(err)
	}
	if a.ClassLevel != 1 || a.CharacterLevel != 1 || a.HitDie != 8 || a.MaxHP != 10 || a.ProficiencyBonus != 2 || a.XP != 0 || a.NextLevelXP != 300 ||
		a.MartialArtsDie != 6 || a.FocusPoints != 0 || a.MovementFeet != 0 || a.Provenance == nil || a.Provenance.Class != "monk" {
		t.Fatalf("row 1: %+v", a)
	}
	// Each source feature is granted once, and none from a later level.
	ids := []string{}
	for _, f := range a.Features {
		ids = append(ids, f.ID)
	}
	if !slices.Equal(ids, []string{FeatureMartialArts, FeatureUnarmoredDefense}) {
		t.Fatalf("features: %v", ids)
	}
	// Constitution 8 (-1): the Hit Die maximum plus the modifier.
	if low, err := AdmitMonk(monkOrigin(), 8, newMonkAdmissionState()); err != nil || low.MaxHP != 7 {
		t.Fatalf("low Constitution: %v %+v", err, low)
	}
	// A preview is read-only: the same state gives the same row.
	again, _ := AdmitMonk(monkOrigin(), 14, newMonkAdmissionState())
	if again.MaxHP != a.MaxHP || len(again.Features) != len(a.Features) {
		t.Fatal("preview changed")
	}
}

func TestAdmitMonkNegatives(t *testing.T) {
	for name, tc := range map[string]struct {
		origin func(*ClassOrigin)
		state  func(*MonkAdmissionState)
		con    int
	}{
		"stale revision":         {state: func(s *MonkAdmissionState) { s.Revision = "r2" }},
		"no expected revision":   {state: func(s *MonkAdmissionState) { s.ExpectedRevision = "" }},
		"skipped level":          {state: func(s *MonkAdmissionState) { s.Classes = []ClassLevel{{"monk", 1}} }},
		"multiclass entry":       {state: func(s *MonkAdmissionState) { s.Classes = []ClassLevel{{"fighter", 1}} }},
		"another class":          {origin: func(o *ClassOrigin) { o.Class = "fighter" }},
		"insufficient XP":        {state: func(s *MonkAdmissionState) { s.XP = -1 }},
		"unknown species":        {origin: func(o *ClassOrigin) { o.Species = "kobold" }},
		"unknown background":     {origin: func(o *ClassOrigin) { o.Background = "noble" }},
		"no tool":                {origin: func(o *ClassOrigin) { o.Tool = "" }},
		"one class skill":        {origin: func(o *ClassOrigin) { o.ClassSkills = o.ClassSkills[:1] }},
		"duplicate skill":        {origin: func(o *ClassOrigin) { o.ClassSkills = []string{"insight", "athletics"} }},
		"duplicated grant":       {state: func(s *MonkAdmissionState) { s.Granted = []string{FeatureMartialArts} }},
		"unknown Constitution":   {con: 0},
		"a Cleric order on Monk": {origin: func(o *ClassOrigin) { o.Order = "protector" }},
	} {
		origin, state, con := monkOrigin(), newMonkAdmissionState(), 14
		if tc.con != 0 || name == "unknown Constitution" {
			con = tc.con
		}
		if tc.origin != nil {
			tc.origin(&origin)
		}
		if tc.state != nil {
			tc.state(&state)
		}
		if a, err := AdmitMonk(origin, con, state); err == nil {
			t.Errorf("%s admitted %+v", name, a)
		}
	}
}

// The Proficiency Bonus and XP come from the total-level table, not the Monk
// table's own column, and no Monk level 2 or later feature is granted.
func TestAdmitMonkUsesTheTotalLevelRow(t *testing.T) {
	a, err := AdmitMonk(monkOrigin(), 10, newMonkAdmissionState())
	if err != nil {
		t.Fatal(err)
	}
	if a.ProficiencyBonus != ProficiencyBonus(a.CharacterLevel) || a.NextLevelXP != clericLevelXP[a.CharacterLevel+1] {
		t.Fatalf("%+v", a)
	}
	for _, f := range a.Features {
		for _, later := range monkFeatures {
			if later.level > 1 && later.id == f.ID {
				t.Errorf("granted %s early", f.ID)
			}
		}
	}
}
