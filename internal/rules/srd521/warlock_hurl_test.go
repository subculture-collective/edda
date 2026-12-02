package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #1551: Hurl Through Hell is a Fiend Patron feature of Warlock level 14 with
// one use that a Long Rest restores and a Short Rest doesn't; the save DC is
// the Warlock's spell save DC (Charisma 16, Proficiency Bonus 5: DC 16).
func TestHurlThroughHellUseAndRest(t *testing.T) {
	g := resourceBuild(t, "warlock", 13, 16)
	g.build.Features.Subclass = FiendPatron
	if sheet := g.sheet(); HasFeature(sheet, FeatureHurlThroughHell) || resourceMap(sheet)[FeatureHurlThroughHell] != "" {
		t.Fatal("Warlock 13 has Hurl Through Hell")
	}
	g = resourceBuild(t, "warlock", HurlThroughHellLevel, 16)
	if HasFeature(g.sheet(), FeatureHurlThroughHell) {
		t.Fatal("a Warlock without the Fiend Patron has Hurl Through Hell")
	}
	g.build.Features.Subclass = FiendPatron
	sheet := g.sheet()
	if got := resourceMap(sheet)[FeatureHurlThroughHell]; got != "1/1" {
		t.Fatalf("uses %q", got)
	}
	if c, ok := capability(sheet, FeatureHurlThroughHell); !ok || !c.Playable {
		t.Fatalf("capability %+v", c)
	}
	if HurlDC(sheet) != 16 {
		t.Fatalf("DC %d", HurlDC(sheet))
	}
	hit, miss := &AttackReceipt{Outcome: "hit"}, &AttackReceipt{Outcome: "miss"}
	for name, c := range map[string]struct {
		r             *AttackReceipt
		restore, used bool
		spent, slots  int
		want          string
	}{
		"hit":                    {r: hit, want: ""},
		"miss":                   {r: miss, want: "needs a hit"},
		"second use this turn":   {r: hit, used: true, want: "already used this turn"},
		"spent":                  {r: hit, spent: 1, want: "expended until you finish a Long Rest"},
		"slot restores":          {r: hit, spent: 1, restore: true, want: ""},
		"slot with an unspent":   {r: hit, restore: true, want: "not expended"},
		"slot with no slot left": {r: hit, spent: 1, slots: 3, restore: true, want: "none is left"},
	} {
		g.build.Features.HurlSpent, g.build.Features.PactSlotsSpent = c.spent, c.slots
		got := HurlReason(g.sheet(), c.r, c.restore, c.used)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	g.build.Features.HurlSpent, g.build.Features.PactSlotsSpent = 1, 0
	if _, err := Lifecycle(&g.build, g.sheet(), ShortRest, "", "short", 100, nil); err != nil || g.build.Features.HurlSpent != 1 {
		t.Fatalf("a Short Rest restored it: %v %+v", err, g.build.Features)
	}
	if _, err := Lifecycle(&g.build, g.sheet(), LongRest, "", "long", 100, nil); err != nil || g.build.Features.HurlSpent != 0 {
		t.Fatalf("a Long Rest didn't restore it: %v %+v", err, g.build.Features)
	}
	g.build.Features.HurlSpent = 2
	if _, err := g.project(); err == nil {
		t.Fatal("two spent uses accepted")
	}
}

// #1553: a failed save deals 8d10 Psychic damage (eight 10s are 80) unless the
// target is a Fiend, which is still transported; a success deals nothing.
func TestHurlThroughHellSaveAndPsychicDamage(t *testing.T) {
	g := resourceBuild(t, "warlock", HurlThroughHellLevel, 16)
	g.build.Features.Subclass = FiendPatron
	sheet := g.sheet()
	tens := func(save int) *zeroFaces {
		f := zeroFaces{save, 10, 10, 10, 10, 10, 10, 10, 10}
		return &f
	}
	// Charisma +2: d20 13 makes 15, under DC 16.
	r, err := ResolveHurl(sheet, 2, Conditions{}, "", false, tens(13))
	if err != nil || !r.Transported || r.Fiend || r.Psychic == nil || r.Psychic.Damage != 80 || len(r.Psychic.Dice) != HurlDice || r.Psychic.DamageType != "psychic" || r.DC != 16 {
		t.Fatalf("failed save %+v %v", r, err)
	}
	r, err = ResolveHurl(sheet, 2, Conditions{}, "", true, tens(13))
	if err != nil || !r.Transported || !r.Fiend || r.Psychic != nil {
		t.Fatalf("fiend %+v %v", r, err)
	}
	// d20 14 makes 16: a success, no transport, no damage.
	r, err = ResolveHurl(sheet, 2, Conditions{}, "", false, tens(14))
	if err != nil || r.Transported || r.Psychic != nil || r.Save.Outcome != "success" {
		t.Fatalf("success %+v %v", r, err)
	}
	r.RestoredWith(5)
	if !r.Restored || r.SlotLevel != 5 || !slices.Contains(r.SourceIDs, pactMagicSource) {
		t.Fatalf("restored %+v", r)
	}
}

func TestParseHurlOption(t *testing.T) {
	for entry, want := range map[string][2]bool{"sword+hurl-through-hell": {true, false}, "sword+hurl-through-hell-slot": {true, true}} {
		_, o, ok := ParseWeaponEntry(entry)
		if !ok || o.Hurl != want[0] || o.HurlSlot != want[1] {
			t.Errorf("%s: %+v %v", entry, o, ok)
		}
	}
	if _, _, ok := ParseWeaponEntry("sword+hurl-through-hell+hurl-through-hell-slot"); ok {
		t.Error("both options accepted")
	}
}
