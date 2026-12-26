package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #577: from level 20 Divine Intervention casts Wish, with no slot and the caster's own
// values, and duplicates what any Wish does.
func TestGreaterInterventionCastsWish(t *testing.T) {
	g := clericCaster(resourceBuild(t, "cleric", 20, 10), CureWoundsSpell)
	sheet := g.sheet()
	i := slices.IndexFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.ID == WishSpell })
	if i < 0 {
		t.Fatal("the sheet doesn't list Wish")
	}
	listed := sheet.Spellcasting.Spells[i]
	if !listed.GrantedAction || !listed.ChoiceRequired || len(listed.SlotLevels) != 0 || slices.ContainsFunc(listed.Choices, func(c SpellChoice) bool { return !c.Slotless }) || listed.SourceID != greaterInterventionSource {
		t.Errorf("listed: %+v", listed)
	}
	if slot, intervention := CastsWish(&g.build, 20); slot || !intervention {
		t.Errorf("slot %v, intervention %v", slot, intervention)
	}
	wish, _ := CohortSpellByID(WishSpell)
	fireball, _ := CohortSpellByID(FireballSpell)
	for entry, spell := range map[string]CohortSpell{WishSpell + ":" + WishResistance + "fire": wish, FireballSpell: fireball} {
		b := g.fresh()
		own := g.sheetFor(t, &b)
		c := InterventionCasting(own, spell)
		if !c.Own() || c.PaidSlot != 0 || c.Wish != (spell.ID != WishSpell) || c.Source != greaterInterventionSource {
			t.Errorf("%s: %+v", entry, c)
		}
		BindItemCasting(&b, own, entry, c)
		r, err := BeginCohortCast(&b, own, entry, spell.Level, "cast", 100)
		if err != nil || r.SlotLevel != spell.Level || r.SlotsAfter != r.SlotsBefore || r.TimeAfter != 100 || b.Features.SlotsSpent != nil {
			t.Fatalf("%s: %v %+v", entry, err, r)
		}
		lock, err := LockIntervention(&b, c, &wishDice{values: []int{2, 3}})
		if err != nil || lock.Rests != 7 || b.Features.DivineInterventionSpent != 1 || b.Features.InterventionRests != 7 || lock.Note() != " Divine Intervention comes back after 2d4 (3, 4) = 7 Long Rests." {
			t.Fatalf("%s: %v %+v %+v", entry, err, lock, b.Features)
		}
		if _, err := LockIntervention(&b, c, &wishDice{values: []int{0, 0}}); err == nil {
			t.Errorf("%s: spent twice", entry)
		}
	}
	// Any other casting leaves the feature alone.
	b := g.fresh()
	if lock, err := LockIntervention(&b, WishCasting(sheet, fireball, 0), nil); lock != nil || err != nil || lock.Note() != "" || b.Features.DivineInterventionSpent != 0 {
		t.Errorf("a scroll's Wish: %+v %v", lock, err)
	}
	nineteen := clericCaster(resourceBuild(t, "cleric", 19, 10), CureWoundsSpell)
	if _, intervention := CastsWish(&nineteen.build, 19); intervention || slices.ContainsFunc(nineteen.sheet().Spellcasting.Spells, func(s Spell) bool { return s.ID == WishSpell }) || GreaterInterventionReason(&nineteen.build, 19) == "" {
		t.Error("a level 19 Cleric casts Wish")
	}
}

// #575: the lock counts completed Long Rests, and the use comes back with the last one.
func TestInterventionComesBackAfterItsLongRests(t *testing.T) {
	g := clericCaster(resourceBuild(t, "cleric", 20, 10), CureWoundsSpell)
	f := g.build.Features
	f.DivineInterventionSpent, f.InterventionRests = 1, 2
	hold, _ := CohortSpellByID(HoldPersonSpell)
	for _, want := range []string{"back after 2 more Long Rests", ""} {
		if want != "" && (!strings.Contains(GreaterInterventionReason(&g.build, 20), "after 2 more Long Rests") || !strings.Contains(DivineInterventionReason(&g.build, 20, hold, 2), "after 2 more Long Rests")) {
			t.Errorf("%q, %q", GreaterInterventionReason(&g.build, 20), DivineInterventionReason(&g.build, 20, hold, 2))
		}
		sheet := g.sheet()
		i := slices.IndexFunc(sheet.Resources, func(r Resource) bool { return r.ID == ResourceDivineIntervention })
		if got := sheet.Resources[i]; got.Current != 0 || strings.Contains(got.Label, "more Long Rests") != (want != "") || !strings.Contains(got.Label, want) {
			t.Errorf("%+v, want %q", got, want)
		}
		if RecoverClassResources(&g.build, sheet, &RechargeEvent{Event: RestCompleted}); f.DivineInterventionSpent != 1 {
			t.Fatal("a Short Rest gave it back")
		}
		changes := RecoverClassResources(&g.build, sheet, &RechargeEvent{Event: LongRestCompleted})
		if back := slices.ContainsFunc(changes, func(c ResourceChange) bool { return c.ID == ResourceDivineIntervention }); back != (want == "") {
			t.Errorf("%q: %+v", want, changes)
		}
	}
	if f.DivineInterventionSpent != 0 || f.InterventionRests != 0 || GreaterInterventionReason(&g.build, 20) != "" {
		t.Errorf("%+v", f)
	}

	for name, change := range map[string]func(*featureBuild){
		"more rests than 2d4": func(g *featureBuild) { g.build.Features.InterventionRests = 9 },
		"fewer than none":     func(g *featureBuild) { g.build.Features.InterventionRests = -1 },
		"with the use left":   func(g *featureBuild) { g.build.Features.DivineInterventionSpent = 0 },
	} {
		bad := clericCaster(resourceBuild(t, "cleric", 20, 10), CureWoundsSpell)
		bad.build.Features.DivineInterventionSpent, bad.build.Features.InterventionRests = 1, 3
		if _, err := bad.project(); err != nil {
			t.Fatal(err)
		}
		change(bad)
		if _, err := bad.project(); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	early := clericCaster(resourceBuild(t, "cleric", 19, 10), CureWoundsSpell)
	early.build.Features.DivineInterventionSpent, early.build.Features.InterventionRests = 1, 1
	if _, err := early.project(); err == nil {
		t.Error("a level 19 Cleric cast Wish")
	}
}

// #2357 I30: the ring casts Wish or what a Wish duplicates for one charge each, and is an
// ordinary ring after the third.
func TestRingOfThreeWishes(t *testing.T) {
	ring := ownedItem(RingOfThreeWishesID)
	ring.Worn, ring.Charges = true, intp(2)
	wish, _ := CohortSpellByID(WishSpell)
	fireball, _ := CohortSpellByID(FireballSpell)
	shield, _ := CohortSpellByID(ShieldSpell)
	fighter := resourceBuild(t, "fighter", 5, 10).sheet()
	for _, tc := range []struct {
		spell  CohortSpell
		level  int
		reason string
	}{
		{wish, 0, ""}, {wish, 9, ""}, {fireball, 0, ""}, {fireball, 3, ""},
		{fireball, 9, "The Ring of Three Wishes does not cast Fireball at that level."},
		{shield, 0, "A Wish can't duplicate Shield in Edda."},
	} {
		c, reason := SpellItemCasting(ring, tc.spell, tc.level)
		if reason != tc.reason || c != nil && (c.Charges != 1 || c.Level != tc.spell.Level || c.Wish != (tc.spell.ID != WishSpell)) {
			t.Errorf("%s at %d: %q %+v", tc.spell.Label, tc.level, reason, c)
		}
	}
	for left, line := range map[int]string{
		2: " The Ring of Three Wishes spends 1 charge.",
		1: " The Ring of Three Wishes spends 1 charge. That was the last: the Ring of Three Wishes loses its magic and is an ordinary ring.",
	} {
		ring.Charges = intp(left)
		c, reason := SpellItemCasting(ring, fireball, 0)
		if reason != "" {
			t.Fatal(reason)
		}
		// No die decides what the last charge does.
		use, err := UseSpellItem(fighter, ring, c, &zeroFaces{})
		if err != nil || use.After != left-1 || use.Plain != (left == 1) || use.Destroyed() || use.Line() != line {
			t.Errorf("%d left: %v %+v %q", left, err, use, use.Line())
		}
	}
	ring.Charges = intp(0)
	if _, reason := SpellItemCasting(ring, fireball, 0); reason != "The Ring of Three Wishes has too few charges left for this." {
		t.Error(reason)
	}
	if slices.Contains(ClockItems(), RingOfThreeWishesID) {
		t.Error("a dawn recharges the ring")
	}
	if gives := spellItems[RingOfThreeWishesID].gives(); !strings.Contains(gives, "it holds 3 charges and regains none, and after the last one it loses its magic and is an ordinary ring") {
		t.Error(gives)
	}
}
