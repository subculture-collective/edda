package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #2357 I28: a ring works for whoever wears it and is attuned to it, and Free
// Action gives less than the spell Freedom of Movement.
func TestWornRing(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	action := func(attuned bool) []byte {
		return f.wearingStats(magicRecord(t, RingOfFreeActionID, "standard", "", attuned))
	}
	if id, name := WornRing(action(true), RingOfFreeActionID, 0); id != "item-0" || name != "Ring of Free Action" {
		t.Errorf("worn: %q %q", id, name)
	}
	if id, _ := WornRing(action(false), RingOfFreeActionID, 0); id != "" {
		t.Error("a ring nobody is attuned to works")
	}
	if id, _ := WornRing(action(true), RingOfWarmthID, 0); id != "" {
		t.Error("one ring works as another")
	}
	if free, ring := Unhindered(action(true), 0); !free || !ring {
		t.Errorf("the ring: %v %v", free, ring)
	}
	if free, _ := Unhindered(action(false), 0); free {
		t.Error("free without attunement")
	}
	spell := []byte(`{"srd521_freedom_of_movement":{"cast_id":"c","caster_id":"x","started_at":0,"expires_at":3600}}`)
	if free, ring := Unhindered(spell, 10); !free || ring {
		t.Errorf("the spell: %v %v", free, ring)
	}
	if free, _ := Unhindered(spell, 3600); free {
		t.Error("the spell outlived its hour")
	}
}

func TestWarmCold(t *testing.T) {
	parts := []DamagePart{{"slashing", 4}, {"cold", 5}, {"cold", 6}}
	warmed, err := WarmCold("Ring of Warmth", parts, &zeroFaces{4, 3})
	if err != nil || warmed.Before != 11 || warmed.After != 4 || !slices.Equal(parts, []DamagePart{{"slashing", 4}, {"cold", 0}, {"cold", 4}}) {
		t.Fatalf("%+v %v %v", warmed, parts, err)
	}
	r := WithWarmth(nil, warmed, 8)
	if r.Before != 15 || r.After != 8 || !strings.HasPrefix(r.Reason, "Ring of Warmth takes 7 (2d8) from Cold damage, 11 to 4.") {
		t.Fatalf("receipt: %+v", r)
	}
	low := []DamagePart{{"cold", 3}}
	if warmed, err = WarmCold("Ring of Warmth", low, &zeroFaces{8, 8}); err != nil || warmed.After != 0 || low[0].Amount != 0 {
		t.Fatalf("more than the damage: %+v %v", warmed, low)
	}
	// Nothing is rolled without Cold damage or without the ring.
	for ring, part := range map[string]DamagePart{"": {"cold", 9}, "Ring of Warmth": {"fire", 9}} {
		if got, err := WarmCold(ring, []DamagePart{part}, &zeroFaces{}); got != nil || err != nil || WithWarmth(nil, got, 9) != nil {
			t.Errorf("%q against %v: %+v %v", ring, part, got, err)
		}
	}
}

func TestRegenerators(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	worn := func(attuned bool) map[string]Regenerator {
		return Regenerators(f.wearingStats(magicRecord(t, RingOfRegenerationID, "standard", "", attuned), magicRecord(t, IounStoneID, "regeneration", "", attuned), magicRecord(t, IounStoneID, "strength", "", attuned)), 0)
	}
	both := worn(true)
	ring, stone := both["item-0"], both["item-1"]
	if len(both) != 2 || ring.Name != "Ring of Regeneration" || len(worn(false)) != 0 {
		t.Fatalf("%+v", both)
	}
	// 15 at the end of each hour, with no dice.
	for _, tc := range []struct{ now, hp, paid, after, hours int }{{3599, 5, 0, 0, 0}, {3600, 5, 3600, 20, 1}, {3 * 3600, 5, 3 * 3600, 35, 2}, {3 * 3600, 0, 3 * 3600, 0, 0}} {
		paid, r, err := stone.Pay(0, tc.now, tc.hp, 35, false, nil)
		if err != nil || paid != tc.paid || (r != nil) != (tc.after > 0) || r != nil && (r.HPAfter != tc.after || r.Hours != tc.hours || len(r.Dice) != 0) {
			t.Errorf("%+v: paid to %d, %+v, %v", tc, paid, r, err)
		}
	}
	for name, tc := range map[string]struct {
		since, now, hp int
		blocked        bool
		faces          []int
		paid, after    int
	}{
		"9 minutes 59":     {since: 100, now: 699, hp: 5, paid: 100},
		"10 minutes":       {since: 100, now: 700, hp: 5, faces: []int{6}, paid: 700, after: 11},
		"25 minutes":       {since: 0, now: 1500, hp: 5, faces: []int{1, 2}, paid: 1200, after: 8},
		"to the maximum":   {since: 0, now: 36000, hp: 17, faces: []int{2, 6}, paid: 36000, after: 20},
		"unhurt":           {since: 0, now: 1500, hp: 20, paid: 1200},
		"at 0":             {since: 0, now: 1500, hp: 0, paid: 1200},
		"no healing":       {since: 0, now: 1500, hp: 5, blocked: true, paid: 1200},
		"a clock set back": {since: 900, now: 100, hp: 5, paid: 100},
	} {
		faces := zeroFaces(tc.faces)
		paid, r, err := ring.Pay(tc.since, tc.now, tc.hp, 20, tc.blocked, &faces)
		if err != nil || paid != tc.paid || (r != nil) != (tc.after > 0) || r != nil && (r.HPAfter != tc.after || len(r.Dice) != len(tc.faces)) || len(faces) != 0 {
			t.Errorf("%s: paid to %d, %+v, %v", name, paid, r, err)
		}
	}
}

// A Ring of Evasion answers a failed Dexterity save only, and a Thief's Use
// Magic Device can keep its charge.
func TestRingOfEvasionOnAFailedSave(t *testing.T) {
	effect := SaveDamage{Ability: "dexterity", DC: 20, DCKnown: true, DamageType: "fire", DiceCount: 2, DieSides: 6}
	sheet, ring := resourceBuild(t, "bard", 3, 10).sheet(), &EvasionRing{ItemID: "i", Name: "Ring of Evasion", Charges: 1}
	r, err := ResolveSaveDamage(sheet, effect, &zeroFaces{6, 5, 8})
	if err != nil {
		t.Fatal(err)
	}
	options := FailedSaveOptions(sheet, SaveFacts{Ring: ring})
	if !slices.Equal(options, []string{FailedSaveRing, FailedSaveAccept}) || FailedSaveOptions(sheet, SaveFacts{Ring: &EvasionRing{}}) != nil {
		t.Fatalf("options: %v", options)
	}
	w, ok := OpenFailedSave(r, "c1", "s1", options)
	if !ok {
		t.Fatal("no window")
	}
	got, err := ResolveFailedSave(sheet, *w, FailedSaveRing, Conditions{}, "", SaveFacts{Ring: ring}, &zeroFaces{})
	if err != nil || got.Outcome != "success" || got.Check.Total != r.Check.Total || got.SaveDamage != 5 || got.Ring.Before != 1 || got.Ring.After != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ResolveFailedSave(sheet, *w, FailedSaveRing, Conditions{}, "", SaveFacts{}, &zeroFaces{}); err == nil {
		t.Error("answered without a ring")
	}
	wisdom := *w
	wisdom.Receipt.Ability = "wisdom"
	if _, err := ResolveFailedSave(sheet, wisdom, FailedSaveRing, Conditions{}, "", SaveFacts{Ring: ring}, &zeroFaces{}); err == nil {
		t.Error("answered a Wisdom save")
	}
	kept := RingSave{Item: "Ring of Evasion", Charge: ChargeSpend{Roll: 6, Conserved: true}, Before: 1, After: 1}
	if note := kept.Note(9); !strings.Contains(note, "spends no charge (Use Magic Device: a 6 on the d6) and has 1 left") {
		t.Error(note)
	}
}

// A Scarab of Protection with a charge left is offered on a failed save, but not used on a
// declared effect, which names no Undead creature and no spell.
func TestScarabOnAFailedSave(t *testing.T) {
	effect := SaveDamage{Ability: "wisdom", DC: 25, DCKnown: true, DamageType: "necrotic", DiceCount: 2, DieSides: 6}
	sheet, scarab := resourceBuild(t, "bard", 3, 10).sheet(), &EvasionRing{ItemID: "i", Name: "Scarab of Protection", Charges: 1}
	r, err := ResolveSaveDamage(sheet, effect, &zeroFaces{6, 5, 8})
	if err != nil {
		t.Fatal(err)
	}
	options := FailedSaveOptions(sheet, SaveFacts{Scarab: scarab})
	if !slices.Equal(options, []string{FailedSaveScarab, FailedSaveAccept}) || FailedSaveOptions(sheet, SaveFacts{Scarab: &EvasionRing{}}) != nil {
		t.Fatalf("options: %v", options)
	}
	w, ok := OpenFailedSave(r, "c1", "s1", options)
	if !ok {
		t.Fatal("no window")
	}
	if got, err := ResolveFailedSave(sheet, *w, FailedSaveScarab, Conditions{}, "", SaveFacts{Scarab: scarab}, &zeroFaces{}); err == nil {
		t.Errorf("answered a declared effect: %+v", got)
	}
}

// The ring lands its wearer from any height without a die.
func TestRingOfFeatherFallingFall(t *testing.T) {
	r, err := ResolveFall(Fall{HeightFeet: 5000, Landing: FallSolid, HP: 7, Ring: "Ring of Feather Falling"}, &zeroFaces{})
	if err != nil || r.Damage != 0 || r.HPAfter != 7 || r.ProneAfter || r.FeatherFall || r.Ring == "" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := ResolveFall(Fall{HeightFeet: 50, Landing: FallSolid, HP: 7, Ring: "Ring of Feather Falling", SlowFall: 10}, &zeroFaces{}); err == nil {
		t.Error("a Reaction beside the ring")
	}
}
