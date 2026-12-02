package srd521

import "testing"

func TestShadowyFormResistsEveryTypeButPsychicAndRadiant(t *testing.T) {
	got := map[string]bool{}
	for _, s := range ShadowyFormResistances() {
		if err := s.Validate(); err != nil {
			t.Fatal(err)
		}
		got[s.DamageType] = true
	}
	if len(got) != 11 || got["psychic"] || got["radiant"] || !got["fire"] || !got["bludgeoning"] || !got["force"] {
		t.Fatalf("types %v", got)
	}
	// Dim Light and Darkness only; unknown light is not one.
	for light, want := range map[string]bool{"dim": true, "dark": true, "bright": false, "": false} {
		if InShadow(light) != want {
			t.Errorf("%q: %v", light, !want)
		}
	}
}
