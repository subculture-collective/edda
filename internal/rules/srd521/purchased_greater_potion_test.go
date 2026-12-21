package srd521

import "testing"

type greaterFaces struct {
	faces []int
	sides []int
}

func (d *greaterFaces) Intn(n int) int {
	d.sides = append(d.sides, n)
	i := len(d.sides) - 1
	if i >= len(d.faces) {
		return -1
	}
	return d.faces[i]
}

func TestGreaterPotionSelf(t *testing.T) {
	for _, c := range []struct {
		hp, max       int
		faces         []int
		rolled, after int
	}{
		{1, 30, []int{0, 0, 0, 0}, 8, 9},
		{2, 30, []int{3, 3, 3, 3}, 20, 22},
		{18, 20, []int{0, 1, 2, 3}, 14, 20},
	} {
		d := &greaterFaces{faces: c.faces}
		r, err := ResolveGreaterPotionSelf(c.hp, c.max, d)
		if err != nil || r.Rolled != c.rolled || r.After != c.after || r.Healing != c.after-c.hp || len(d.sides) != 4 {
			t.Fatalf("receipt %+v, sides %v, err %v", r, d.sides, err)
		}
		for _, n := range d.sides {
			if n != 4 {
				t.Fatalf("wrong die d%d", n)
			}
		}
	}
	for _, hp := range []int{-1, 0, 10, 11} {
		d := &greaterFaces{}
		if r, err := ResolveGreaterPotionSelf(hp, 10, d); r != nil || err == nil || len(d.sides) != 0 {
			t.Fatalf("refused HP %d rolled: %+v %v", hp, r, err)
		}
	}
	if r, err := ResolveGreaterPotionSelf(1, 10, &greaterFaces{faces: []int{0, 4, 0, 0}}); r != nil || err == nil {
		t.Fatalf("invalid die accepted: %+v", r)
	}
}
