package srd521

import "testing"

func TestMissileWandExpenditure(t *testing.T) {
	r, ok := DecodeItemRecord("w", []byte(`{"srd521_id":"wand-of-magic-missiles"}`), true, true)
	if !ok || *r.Charges != 7 {
		t.Fatal("initial charges")
	}
	sheet := &CharacterSheet{}
	for _, x := range []struct{ before, cost, face, after int }{{7, 3, 0, 4}, {7, 1, 0, 6}, {3, 2, 0, 1}, {2, 2, 1, 0}, {2, 2, 2, 0}, {1, 1, 20, 0}} {
		r.Charges = &x.before
		d := zeroFaces{}
		if x.face > 0 {
			d = append(d, x.face)
		}
		got, err := SpendMissileWand(sheet, r.ItemFacts, x.cost, &d)
		if err != nil || len(d) != 0 || got.Remaining != x.after || got.LastRoll != x.face || got.Destroyed() != (x.face == 1) {
			t.Fatal(x, got, err)
		}
	}
	for _, x := range []struct{ before, cost int }{{0, 1}, {1, 2}, {7, 4}, {8, 1}, {7, 0}} {
		r.Charges = &x.before
		d := zeroFaces{1}
		if _, err := SpendMissileWand(sheet, r.ItemFacts, x.cost, &d); err == nil || len(d) != 1 {
			t.Fatal(x)
		}
	}
	n := 2
	r.Charges = &n
	d := zeroFaces{6}
	got, err := SpendMissileWand(thiefBuild(t, 13).sheet(), r.ItemFacts, 2, &d)
	if err != nil || !got.Charge.Conserved || got.Remaining != 2 || got.LastRoll != 0 {
		t.Fatal(got, err)
	}
	for _, change := range []func(*ItemFacts){func(f *ItemFacts) { f.Held = false }, func(f *ItemFacts) { f.Owned = false }, func(f *ItemFacts) { f.Attuned = true }, func(f *ItemFacts) { f.ID = WandOfMagicDetectionID }} {
		f := r.ItemFacts
		change(&f)
		if MissileWandReady(f, 1) {
			t.Fatal("unsupported channel")
		}
	}
}
