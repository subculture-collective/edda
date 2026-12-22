package srd521

import "testing"

// #2062: Prone and Incapacitated ground a creature that can't hover, and a
// flight without a ruled height and landing starts no fall.
func TestFlightGrounds(t *testing.T) {
	f := Flight{FlySpeed: 60}
	for cause, c := range map[string]Conditions{
		"":              {},
		"Prone":         {Prone: true},
		"Incapacitated": {Incapacitated: true},
	} {
		if got := f.Grounds(c, 60); got != cause {
			t.Errorf("%+v: %q, want %q", c, got, cause)
		}
	}
	if got := f.Grounds(Conditions{Unconscious: true, Prone: true}, 60); got != "Incapacitated" {
		t.Errorf("Unconscious: %q", got)
	}
	height := 30
	if f.Known() || !(Flight{HeightFeet: &height, Landing: FallSolid, FlySpeed: 60}).Known() || (Flight{HeightFeet: &height, FlySpeed: 60}).Known() {
		t.Error("known facts")
	}
	for _, stats := range []string{`{"srd521_flight":{"fly_speed":0}}`, `{"srd521_flight":{"fly_speed":30,"altitude":3}}`, `{"srd521_flight":{"fly_speed":30,"height_feet":-1}}`} {
		if _, err := DecodeFlight([]byte(stats)); err == nil {
			t.Errorf("accepted %s", stats)
		}
	}
	if got, err := DecodeFlight([]byte(`{}`)); got != nil || err != nil {
		t.Error("not flying")
	}
}
