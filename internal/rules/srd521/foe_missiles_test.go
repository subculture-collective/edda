package srd521

import (
	"slices"
	"strings"
	"testing"
)

// Of the source's stat blocks only the Night Hag casts Magic Missile, as a level 4 spell
// and at will.
func TestMissileLevel(t *testing.T) {
	blocks, err := StatBlocks()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range blocks {
		want := 0
		if b.Slug == "night-hag" {
			want = 4
		}
		if got := b.Monster.MissileLevel(); got != want {
			t.Errorf("%s casts Magic Missile at level %d", b.Slug, got)
		}
	}
	var none *FoeStatBlock
	if none.MissileLevel() != 0 {
		t.Error("no stat block casts nothing")
	}
}

func TestFoeMissiles(t *testing.T) {
	hag := foeProfile(t, "night-hag")
	cast := func(shielded string, dc int, faces ...int) *FoeSpellReceipt {
		t.Helper()
		dice := &attackDice{values: faces}
		r, err := ResolveFoeMissiles(hag, "Hag", "id", "Mira", "mira", shielded, dc, dice)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// A level 4 casting makes six darts of 1d4 + 1 each.
	r := cast("", 0, 0, 1, 2, 3, 0, 1)
	if r.Kind != FoeMissiles || r.Darts != 6 || r.Damage != 19 || r.DamageType != "force" || r.Save != nil ||
		r.Note() != " Hag casts Magic Missile at Mira (Action): 6 darts. Mira takes 19 Force damage (6d4 [1 2 3 4 1 2] + 6)." {
		t.Errorf("%+v: %s", r, r.Note())
	}
	// Against a Shield no dart is rolled.
	if r = cast("Shield", 0); r.Damage != 0 || len(r.Dice) != 0 || !strings.HasSuffix(r.Note(), " Mira takes no damage from them (Shield).") {
		t.Errorf("%+v: %s", r, r.Note())
	}
	// Magic Resistance gives the save against a Counterspell Advantage.
	if r = cast("", 16, 3, 9); !r.Countered || r.Save.Die != 10 || r.Save.Lower != 4 || r.Save.From != MagicResistanceAdvantage || r.Damage != 0 ||
		!strings.Contains(r.Note(), "(d20 10 +3 = 13 against DC 16; the other d20 was 4, "+MagicResistanceAdvantage+"). The spell dissipates with no effect; its Action is wasted.") {
		t.Errorf("%+v: %s", r, r.Note())
	}
	if r = cast("", 16, 12, 1, 0, 0, 0, 0, 0, 0); r.Countered || r.Save.Total != 16 || r.Damage != 12 {
		t.Errorf("%+v: %s", r, r.Note())
	}
	// What the target took replaces what was rolled.
	r.Hurt(6, nil, nil, nil)
	if !strings.Contains(r.Note(), "Mira takes 6 Force damage") {
		t.Error(r.Note())
	}
	if _, err := ResolveFoeMissiles(foeProfile(t, FoeGhoul), "Ghoul", "id", "Mira", "mira", "", 0, &attackDice{}); err == nil {
		t.Error("a Ghoul casts nothing")
	}
}

// A Night Hag that a player commands or becomes still says what Edda leaves out.
func TestNightHagLeavesOut(t *testing.T) {
	f, err := CreatureFormRecord("night-hag")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Unplayed(); !slices.Contains(got, "Spellcasting other than Magic Missile") {
		t.Errorf("a foe leaves out %q", got)
	}
	if got := f.unplayedShape(); !slices.Contains(got, "Spellcasting") {
		t.Errorf("a shape leaves out %q", got)
	}
}
