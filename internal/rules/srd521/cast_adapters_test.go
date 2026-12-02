package srd521

import (
	"errors"
	"strings"
	"testing"
)

// TestResolveCastComponents covers #1447: each operand fails alone, and the
// item and scroll channels keep their own rules.
func TestResolveCastComponents(t *testing.T) {
	plain := ComponentNeed{Label: "Detect Poison and Disease", Verbal: true, Somatic: true, Material: "a yew leaf"}
	priced := ComponentNeed{Label: "Warding Bond", Verbal: true, Somatic: true, Material: "a pair of platinum rings worth 50+ GP each", Costly: true}
	consumed := ComponentNeed{Label: "Revivify", Verbal: true, Somatic: true, Material: "a diamond worth 300+ GP, consumed", Costly: true, Consumed: true}
	unpriced := ComponentNeed{Label: "Unpriced", Verbal: true, Somatic: true, Material: "a pinch of salt, consumed", Consumed: true}
	ready := ComponentAccess{Source: CastFromClass, Voice: true, FreeHand: true, Focus: true}
	with := func(f func(*ComponentAccess)) ComponentAccess {
		a := ready
		f(&a)
		return a
	}
	for name, c := range map[string]struct {
		need ComponentNeed
		a    ComponentAccess
		want string
	}{
		"focus replaces an unpriced material":   {plain, ready, ""},
		"no voice":                              {plain, with(func(a *ComponentAccess) { a.Voice = false }), "verbal"},
		"no free hand for gestures":             {plain, with(func(a *ComponentAccess) { a.FreeHand = false }), "somatic"},
		"no focus or material":                  {plain, with(func(a *ComponentAccess) { a.Focus = false }), "Spellcasting Focus"},
		"untrained armor":                       {plain, with(func(a *ComponentAccess) { a.UntrainedArmor = true }), "armor"},
		"focus can't replace a priced material": {priced, ready, "can't replace"},
		"owned priced material":                 {priced, with(func(a *ComponentAccess) { a.MaterialOwned = true }), ""},
		"focus can't replace a consumed one":    {consumed, ready, "can't replace"},
		"consumed without a price":              {unpriced, ready, "can't replace"},
		"material needs a hand":                 {ComponentNeed{Label: "Verbal and Material", Verbal: true, Material: "a feather"}, with(func(a *ComponentAccess) { a.FreeHand = false }), "free hand"},
		"item needs nothing it doesn't state":   {consumed, ComponentAccess{Source: CastFromItem}, ""},
		"item states a verbal component":        {consumed, ComponentAccess{Source: CastFromItem, ItemNeed: &ComponentNeed{Verbal: true}}, "Revivify requires a verbal"},
		"item cast in untrained armor":          {plain, ComponentAccess{Source: CastFromItem, UntrainedArmor: true}, "armor"},
		// A class cast never takes an item's exception, however it arrives.
		"class ignores an invented item exception": {plain, with(func(a *ComponentAccess) { a.Voice, a.ItemNeed = false, &ComponentNeed{} }), "verbal"},
		"scroll off the reader's list":             {plain, ComponentAccess{Source: CastFromScroll, Voice: true, FreeHand: true}, "unintelligible"},
		"scroll needs no material":                 {consumed, ComponentAccess{Source: CastFromScroll, ScrollOnList: true, Voice: true, FreeHand: true}, ""},
		"scroll still needs a voice":               {plain, ComponentAccess{Source: CastFromScroll, ScrollOnList: true, FreeHand: true}, "verbal"},
		"unknown source":                           {plain, with(func(a *ComponentAccess) { a.Source = "wish" }), "no supported casting source"},
	} {
		got := ResolveCastComponents(c.need, c.a)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// The cohort's own check runs through the adapter.
	revivify, _ := CohortSpellByID(RevivifySpell)
	if need := revivify.ComponentNeed(); !need.Consumed || !need.Costly || !need.Verbal {
		t.Fatalf("Revivify components: %+v", need)
	}
	if got := (&CastingBuild{Verbal: true, Somatic: true}).CohortComponents(revivify); got != "" {
		t.Fatalf("a priced material resolved by the cast was refused: %q", got)
	}
}

// TestCastCostPrivacy covers #1448: one slot per turn, and a private invalid
// target that spends the slot and shows only what a real outcome would.
func TestCastCostPrivacy(t *testing.T) {
	if OneSlotPerTurn(false) != "" || OneSlotPerTurn(true) == "" {
		t.Fatal("one slot per turn")
	}
	yes, no := true, false
	if StatedValidity(nil) != TargetUnverified || StatedValidity(&yes) != TargetValid || StatedValidity(&no) != TargetInvalid {
		t.Fatal("validity")
	}
	saved := "succeeds on the Wisdom save: it is not held"
	if got := InvalidTargetOutcome(saved, true); got != saved {
		t.Fatalf("apparent save: %q", got)
	}
	if got := InvalidTargetOutcome(saved, false); got == saved || strings.Contains(strings.ToLower(got), "humanoid") || strings.Contains(got, "invalid") {
		t.Fatalf("no-effect outcome: %q", got)
	}
}

// TestLongCastTiming covers #1449.
func TestLongCastTiming(t *testing.T) {
	// Comprehend Languages: an action Ritual is 10 minutes and an action.
	if c, err := ResolveCastTiming("Comprehend Languages", 6, true, true, true, 0); err != nil || c.Seconds != 606 || c.MagicActionTurns != 101 {
		t.Fatalf("Comprehend Languages Ritual: %+v %v", c, err)
	}
	if c, err := ResolveCastTiming("Comprehend Languages", 6, true, true, false, 1); err != nil || c.Seconds != 6 || c.MagicActionTurns != 0 {
		t.Fatalf("Comprehend Languages with a slot: %+v %v", c, err)
	}
	// Legend Lore: 10 minutes normally, a Magic action on each of 100 turns.
	legend, err := ResolveCastTiming("Legend Lore", 600, false, true, false, 5)
	if err != nil || legend.Seconds != 600 || legend.MagicActionTurns != 100 {
		t.Fatalf("Legend Lore: %+v %v", legend, err)
	}
	for name, c := range map[string]struct {
		tag, prepared bool
		slot          int
	}{
		"no Ritual tag":    {false, true, 0},
		"not prepared":     {true, false, 0},
		"Ritual slot":      {true, true, 1},
		"Ritual upcast":    {true, true, 3},
		"no casting time?": {true, true, 0},
	} {
		normal := 6
		if name == "no casting time?" {
			normal = 0
		}
		if _, err := ResolveCastTiming("Detect Magic", normal, c.tag, c.prepared, true, c.slot); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// One Magic action doesn't finish a longer casting; a lost turn or lost
	// Concentration fails it with no slot spent, and it starts over.
	l := LongCast{Timing: legend}
	if done, err := l.Turn(true, true); done || err != nil {
		t.Fatal("one action finished a 10-minute casting")
	}
	for name, turn := range map[string][2]bool{"no Magic action": {false, true}, "Concentration broken": {true, false}} {
		l.TurnsDone = 50
		if done, err := l.Turn(turn[0], turn[1]); done || !errors.Is(err, ErrLongCastInterrupted) || l.TurnsDone != 0 {
			t.Errorf("%s: %v %+v", name, err, l)
		}
	}
	l.Uninterrupted()
	if l.TurnsDone != 100 {
		t.Fatalf("uninterrupted: %+v", l)
	}

	// The cohort spends a Ritual's slot never, and a slot only after the
	// casting is complete.
	sheet, err := Project(cohortStats(5, "[4,3,2,0,0,0,0,0,0]"), 5, 38, 38, 6500)
	if err != nil {
		t.Fatal(err)
	}
	b := &Build{Class: "cleric", Casting: &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Spells: []string{DetectMagicID, DetectEvilGoodSpell}, Slots: [9]int{4, 3, 2}}}}
	r, err := BeginCohortCast(b, sheet, "detect-magic:ritual", 0, "ritual", 100)
	if err != nil || r.SlotsAfter != r.SlotsBefore || r.TimeAfter != 706 || !strings.Contains(r.Reason, "Magic action on each of 101 turns") {
		t.Fatalf("Ritual: %+v %v", r, err)
	}
	if _, err := BeginCohortCast(b, sheet, "detect-magic:ritual", 1, "ritual-slot", 800); err == nil {
		t.Fatal("a Ritual spent a slot")
	}
	if _, err := BeginCohortCast(b, sheet, "detect-evil-and-good:ritual", 0, "untagged", 800); err == nil {
		t.Fatal("an untagged spell cast as a Ritual")
	}
}

// TestEffectSpanStacking covers #1450.
func TestEffectSpanStacking(t *testing.T) {
	haste := func(cast, caster string, potency, start, end, order int) EffectSpan {
		return EffectSpan{CastID: cast, CasterID: caster, Spell: "haste", RecipientID: "fighter", Potency: potency, StartedAt: start, ExpiresAt: end, Order: order}
	}
	// Two independent Hastes: one +2 AC, never +4.
	spans := []EffectSpan{haste("a", "wizard", 2, 0, 60, 0), haste("b", "sorcerer", 2, 30, 90, 1)}
	g, ok := GoverningSpan(spans, "haste", "fighter", 40)
	if !ok || g.CastID != "b" || g.Potency != 2 {
		t.Fatalf("latest equal: %+v", g)
	}
	// The newer one is dismissed: the older resumes on its own clock.
	rest, err := DismissSpan(spans, "b", "sorcerer", false, 40)
	if err != nil || len(rest) != 1 || rest[0].CastID != "a" {
		t.Fatalf("dismissal: %+v %v", rest, err)
	}
	if g, _ := GoverningSpan(rest, "haste", "fighter", 50); g.CastID != "a" || g.ExpiresAt != 60 {
		t.Fatalf("older did not resume: %+v", g)
	}
	// An expired span never returns; the stronger one applies over a newer one.
	if _, ok := GoverningSpan(rest, "haste", "fighter", 60); ok {
		t.Fatal("an expired span returned")
	}
	strong := []EffectSpan{haste("a", "wizard", 3, 0, 60, 0), haste("b", "sorcerer", 2, 30, 90, 1)}
	if g, _ := GoverningSpan(strong, "haste", "fighter", 40); g.CastID != "a" {
		t.Fatalf("strongest: %+v", g)
	}
	// Same-second casts: persisted order decides.
	tie := []EffectSpan{haste("a", "wizard", 2, 10, 70, 1), haste("b", "sorcerer", 2, 10, 70, 0)}
	if g, _ := GoverningSpan(tie, "haste", "fighter", 20); g.CastID != "a" {
		t.Fatalf("order tie: %+v", g)
	}
	instant := append(spans, EffectSpan{CastID: "c", CasterID: "wizard", Spell: "fireball", Instantaneous: true})
	for name, c := range map[string]struct {
		cast, caster  string
		incapacitated bool
	}{
		"foreign caster":           {"a", "sorcerer", false},
		"Incapacitated caster":     {"a", "wizard", true},
		"Instantaneous":            {"c", "wizard", false},
		"unknown cast":             {"z", "wizard", false},
		"dismissal after it ended": {"a", "wizard", false},
	} {
		now := 40
		if name == "dismissal after it ended" {
			now = 61
		}
		if _, err := DismissSpan(instant, c.cast, c.caster, c.incapacitated, now); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// Dismissing one cast keeps every other recipient link.
	links := []EffectSpan{haste("a", "wizard", 2, 0, 60, 0), {CastID: "a", CasterID: "wizard", Spell: "haste", RecipientID: "rogue", Potency: 2, ExpiresAt: 60}, haste("b", "sorcerer", 2, 30, 90, 1)}
	if rest, _ := DismissSpan(links, "a", "wizard", false, 40); len(rest) != 1 || rest[0].CastID != "b" {
		t.Fatalf("links: %+v", rest)
	}
	// Warding Bond's dismissal runs through the adapter: no action, own caster.
	bond := &WardingBondLink{CastID: "bond", TargetID: "bram", StartedAt: 0, ExpiresAt: 3600}
	if WardingBondDismissal(bond, "mira", false, 10) != "" || !strings.Contains(WardingBondDismissal(bond, "mira", true, 10), "Incapacitated") || WardingBondDismissal(bond, "mira", false, 3600) != "No Warding Bond to dismiss." || WardingBondDismissal(nil, "mira", false, 10) == "" {
		t.Fatal("Warding Bond dismissal")
	}
}

// TestStackAid: Aid casts don't combine; the stored Aid is the governing one.
func TestStackAid(t *testing.T) {
	strong := AidEffect{CastID: "strong", CasterID: "mira", Bonus: 10, StartedAt: 0, ExpiresAt: 28800}
	first, gain := StackAid(nil, strong, "bram", 0)
	if gain != 10 || first.CastID != "strong" || first.Suppressed != nil {
		t.Fatalf("first: %+v %d", first, gain)
	}
	weak := AidEffect{CastID: "weak", CasterID: "mira", Bonus: 5, StartedAt: 60, ExpiresAt: 28860}
	next, gain := StackAid(&first, weak, "bram", 60)
	if gain != 0 || next.CastID != "strong" || len(next.Suppressed) != 1 || next.Suppressed[0].CastID != "weak" {
		t.Fatalf("weaker: %+v %d", next, gain)
	}
	equal := AidEffect{CastID: "equal", CasterID: "bram", Bonus: 10, StartedAt: 60, ExpiresAt: 28860}
	if latest, gain := StackAid(&next, equal, "bram", 60); gain != 0 || latest.CastID != "equal" || len(latest.Suppressed) != 2 {
		t.Fatalf("equal: %+v %d", latest, gain)
	}
	stronger := AidEffect{CastID: "stronger", CasterID: "mira", Bonus: 15, StartedAt: 60, ExpiresAt: 28860}
	if up, gain := StackAid(&next, stronger, "bram", 60); gain != 5 || up.CastID != "stronger" {
		t.Fatalf("stronger: %+v %d", up, gain)
	}
	raw := []byte(`{"srd521_aid":{"cast_id":"a","caster_id":"b","bonus":10,"expires_at":99,"suppressed":[{"cast_id":"c","caster_id":"b","bonus":5,"started_at":1,"expires_at":120}]}}`)
	if aid, err := DecodeAid(raw); err != nil || len(aid.Suppressed) != 1 {
		t.Fatalf("decode: %+v %v", aid, err)
	}
	nested := []byte(`{"srd521_aid":{"cast_id":"a","caster_id":"b","bonus":10,"expires_at":99,"suppressed":[{"cast_id":"c","caster_id":"b","bonus":5,"expires_at":120,"suppressed":[]}]}}`)
	if _, err := DecodeAid(nested); err == nil {
		t.Fatal("nested suppressed Aid accepted")
	}
}
