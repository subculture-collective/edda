package srd521

import "testing"

func TestCommuneNatureBoundaries(t *testing.T) {
	d := 300
	cr := 10
	r := NatureRuling{Profile: CommuneNatureProfile, Location: "here", Terrain: "natural-underground", Facts: map[string][]NatureFact{"settlements": {{Text: "Hill gate", Distance: &d}}, "creature": {{Text: "Fey den", Distance: &d, CR: &cr, CreatureType: "fey"}}, "water": {}, "plant": {{Text: "Moss"}}}}
	if answers, err := r.Answers("here", "settlements,creature,water"); err != nil || len(answers) != 3 {
		t.Fatalf("%v %v", answers, err)
	}
	for _, choice := range []string{"ritual", "settlements,creature,water,plant", "settlements,plant,mineral", "creature,creature,water"} {
		if _, ok := NatureChoice(choice); ok {
			t.Fatalf("accepted %s", choice)
		}
	}
	d = 301
	if r.Validate("here") == nil {
		t.Fatal("range violated")
	}
	d = 300
	cr = 9
	if r.Validate("here") == nil {
		t.Fatal("CR violated")
	}
	cr = 10
	r.Terrain = "outdoors"
	d = 15840
	if r.Validate("here") != nil {
		t.Fatal("3 mile boundary")
	}
	d = 15841
	if r.Validate("here") == nil {
		t.Fatal("beyond 3 miles")
	}
	d = 300
	if _, err := r.Answers("elsewhere", "settlements,creature,water"); err == nil {
		t.Fatal("foreign scene")
	}
	if _, err := r.Answers("here", "settlements,creature,portals"); err == nil {
		t.Fatal("unruled category")
	}
	r.Terrain = "constructed"
	r.Facts = map[string][]NatureFact{}
	if a, err := r.Answers("here", "settlements,creature,water"); err != nil || len(a) != 1 {
		t.Fatal("constructed result")
	}
}
