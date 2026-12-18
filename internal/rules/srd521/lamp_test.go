package srd521

import "testing"

func TestLampFuelCumulative(t *testing.T) {
	f := LampFuel{}
	if _, err := ChangeLampFuel(f, 0, true, false); err == nil {
		t.Fatal("free fuel")
	}
	f, err := ChangeLampFuel(f, 0, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if left, lit, err := f.At(7200); err != nil || !lit || left != 14400 {
		t.Fatal(left, lit, err)
	}
	f, err = ChangeLampFuel(f, 7200, false, false)
	if err != nil || f.Remaining != 14400 || f.LitAt != nil {
		t.Fatal(f, err)
	}
	if _, err = ChangeLampFuel(f, 86400, true, true); err == nil {
		t.Fatal("reset budget")
	}
	f, err = ChangeLampFuel(f, 86400, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if left, lit, err := f.At(100799); err != nil || !lit || left != 1 {
		t.Fatal(left, lit, err)
	}
	if left, lit, err := f.At(100800); err != nil || lit || left != 0 {
		t.Fatal(left, lit, err)
	}
	if _, err = ChangeLampFuel(f, 100800, true, false); err == nil {
		t.Fatal("burn after budget")
	}
	if _, err = ChangeLampFuel(f, 100800, false, false); err == nil {
		t.Fatal("extinguish unlit")
	}
	if LampBrightFeet+LampDimFeet != 45 {
		t.Fatal("outer dim radius")
	}
}
