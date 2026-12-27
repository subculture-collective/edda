package srd521

import (
	"slices"
	"strings"
	"testing"
)

const (
	newTome  = "mending,minor-illusion,message:identify,alarm"
	firstBit = "11111111-1111-1111-1111-111111111111"
	nextBit  = "22222222-2222-2222-2222-222222222222"
	thirdBit = "33333333-3333-3333-3333-333333333333"
)

// #1520, #1542, #1543, #1544, #1545: each invocation needs its level and its
// pact invocation, and takes no choice.
func TestBoonInvocationPrerequisites(t *testing.T) {
	for _, c := range []struct {
		level       int
		invocations []string
		ok          bool
		note        string
	}{
		{5, []string{"one-with-shadows"}, true, ""},
		{4, []string{"one-with-shadows"}, false, "One with Shadows needs level 5"},
		{5, []string{"one-with-shadows:chill-touch"}, false, "takes no choice"},
		{5, []string{"one-with-shadows", "one-with-shadows"}, false, "not repeatable"},
		{5, []string{"gift-of-the-depths"}, true, ""},
		{4, []string{"gift-of-the-depths"}, false, "Gift of the Depths needs level 5"},
		{9, []string{testTome, "gift-of-the-protectors"}, true, ""},
		{8, []string{testTome, "gift-of-the-protectors"}, false, "Gift of the Protectors needs level 9"},
		{9, []string{"gift-of-the-protectors"}, false, "needs Pact of the Tome"},
		{9, []string{testTome, "gift-of-the-protectors:x"}, false, "takes no choice"},
	} {
		g := warlockCaster(resourceBuild(t, "warlock", c.level, 16), c.invocations, ChillTouchSpell, EldritchBlastSpell, CharmPersonSpell)
		if _, err := g.project(); (err == nil) != c.ok {
			t.Errorf("level %d %v (%s): %v", c.level, c.invocations, c.note, err)
		}
	}
	// One with Shadows casts Invisibility: it needs the cast entitlement.
	plain := resourceBuild(t, "warlock", 5, 16)
	plain.build.Features.Invocations = []string{"one-with-shadows"}
	if _, err := plain.project(); err == nil {
		t.Fatal("One with Shadows without Pact Magic")
	}
}

// #1520: One with Shadows casts Invisibility on yourself at level 2 without a
// slot, only in a ruled Dim Light or Darkness.
func TestOneWithShadows(t *testing.T) {
	for _, c := range []struct {
		light string
		ruled bool
		ok    bool
	}{{"dim", true, true}, {"dark", true, true}, {"bright", true, false}, {"dim", false, false}, {"", false, false}} {
		if got := OneWithShadowsReason(c.light, c.ruled); (got == "") != c.ok {
			t.Errorf("%q ruled %t: %q", c.light, c.ruled, got)
		}
	}
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"one-with-shadows"}, ChillTouchSpell, CharmPersonSpell)
	sheet := g.sheet()
	spell := spellNamed(sheet, InvisibilitySpell)
	if spell == nil || spell.Prepared || !slices.Equal(spell.SlotLevels, []int{2}) || !spell.ChoiceRequired || !HasFeature(sheet, FeatureOneWithShadows) {
		t.Fatalf("Invisibility: %+v", spell)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, InvisibilitySpell+":"+CohortOneShadows, 2, "cast-1", 100)
	if err != nil || r.SlotLevel != 2 || b.Features.PactSlotsSpent != 0 || r.SlotsAfter != r.SlotsBefore || !slices.Contains(r.SourceIDs, oneWithShadowsSource) {
		t.Fatalf("free cast: %+v %v", r, err)
	}
	// No other level, no slot cast and no other spell.
	for _, entry := range []string{InvisibilitySpell + ":" + CohortOneShadows, InvisibilitySpell, MageArmorSpell + ":" + CohortOneShadows} {
		for _, slot := range []int{1, 3} {
			b = g.fresh()
			if _, err := BeginCohortCast(&b, sheet, entry, slot, "cast-2", 100); err == nil {
				t.Errorf("%s at level %d", entry, slot)
			}
		}
	}
	b = g.fresh()
	invisibility, _ := CohortSpellByID(InvisibilitySpell)
	if reason := CohortAccessReasonAt(&b, 5, invisibility, "", 3); !strings.Contains(reason, "One with Shadows casts Invisibility without a slot") {
		t.Fatalf("a Pact Magic slot for an unprepared Invisibility: %q", reason)
	}
	if _, err := BeginCohortCast(&b, sheet, InvisibilitySpell, 3, "cast-3", 100); err == nil {
		t.Fatal("a Pact Magic slot cast an unprepared Invisibility")
	}
	// Without the invocation the choice is refused.
	plain := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, ChillTouchSpell, InvisibilitySpell)
	b = plain.fresh()
	if _, err := BeginCohortCast(&b, plain.sheet(), InvisibilitySpell+":"+CohortOneShadows, 2, "cast-4", 100); err == nil {
		t.Fatal("One with Shadows without the invocation")
	}
	// A Warlock that has Invisibility prepared casts it either way.
	both := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"one-with-shadows"}, ChillTouchSpell, InvisibilitySpell)
	b = both.fresh()
	if r, err := BeginCohortCast(&b, both.sheet(), InvisibilitySpell, 3, "cast-5", 100); err != nil || b.Features.PactSlotsSpent != 1 || r.SlotLevel != 3 {
		t.Fatalf("a prepared Invisibility with a slot: %+v %v", r, err)
	}
}

// #1542: Gift of the Depths gives a Swim Speed equal to the Speed and lets the
// Warlock breathe underwater; nothing else gets a Swim Speed.
func TestGiftOfTheDepthsPassive(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"gift-of-the-depths"}, ChillTouchSpell)
	sheet := g.sheet()
	if sheet.Speed == nil || sheet.Speed.Value != 30 || sheet.SwimSpeed != 30 || !HasFeature(sheet, FeatureGiftOfTheDepths) {
		t.Fatalf("speed %+v swim %d", sheet.Speed, sheet.SwimSpeed)
	}
	if got := GiftOfTheDepthsSpeed(20); got != 20 {
		t.Fatalf("Speed 20 gives Swim %d", got)
	}
	label := ""
	for _, c := range sheet.Capabilities {
		if c.ID == FeatureGiftOfTheDepths {
			label = c.Label
		}
	}
	if !strings.Contains(label, "breathe underwater") {
		t.Fatalf("label %q", label)
	}
	// Without the invocation there is no Swim Speed.
	if plain := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, ChillTouchSpell).sheet(); plain.SwimSpeed != 0 || plain.Speed != nil {
		t.Fatalf("a Warlock without it: %+v %d", plain.Speed, plain.SwimSpeed)
	}
}

// #1543: Gift of the Depths casts Water Breathing at level 3 once without a
// slot; a Long Rest restores it and a Short Rest doesn't.
func TestGiftOfTheDepthsCastsWaterBreathingOnce(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"gift-of-the-depths"}, ChillTouchSpell)
	sheet := g.sheet()
	if uses, max := resourceUses(sheet, FeatureGiftOfTheDepths); uses != 1 || max != 1 {
		t.Fatalf("uses %d of %d", uses, max)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, WaterBreathingSpell+":"+CohortDepths, 3, "cast-1", 100)
	if err != nil || r.SlotLevel != 3 || b.Features.PactSlotsSpent != 0 || b.Features.DepthsSpent != 1 || !slices.Contains(r.SourceIDs, giftOfTheDepthsSource) {
		t.Fatalf("cast: %+v %v", r, err)
	}
	// The second use is refused.
	spent := b
	spent.Features = &FeatureFixture{}
	*spent.Features = b.Features.clone()
	again, err := (&featureBuild{t: t, name: g.name, level: g.level, hp: g.hp, xp: g.xp, build: spent}).project()
	if err != nil {
		t.Fatal(err)
	}
	if uses, _ := resourceUses(again, FeatureGiftOfTheDepths); uses != 0 {
		t.Fatalf("uses after the cast %d", uses)
	}
	water, _ := CohortSpellByID(WaterBreathingSpell)
	if reason := CohortAccessReasonAt(&spent, 5, water, CohortDepths, 3); !strings.Contains(reason, "since your last Long Rest") {
		t.Fatalf("second use: %q", reason)
	}
	if _, err := BeginCohortCast(&spent, again, WaterBreathingSpell+":"+CohortDepths, 3, "cast-2", 200); err == nil {
		t.Fatal("a second use")
	}
	// Another level, the plain spell and another spell don't spend the use.
	for _, c := range []struct {
		entry string
		slot  int
	}{{WaterBreathingSpell + ":" + CohortDepths, 4}, {WaterBreathingSpell, 3}, {MageArmorSpell + ":" + CohortDepths, 3}} {
		fresh := g.fresh()
		if _, err := BeginCohortCast(&fresh, sheet, c.entry, c.slot, "cast-3", 100); err == nil {
			t.Errorf("%s at level %d", c.entry, c.slot)
		}
	}
	// A Short Rest doesn't restore the use; a Long Rest does.
	short := spent
	short.Features = &FeatureFixture{}
	*short.Features = spent.Features.clone()
	RecoverClassResources(&short, again, &RechargeEvent{Event: RestCompleted, ActionID: "rest-1", CompletedAt: 300})
	if short.Features.DepthsSpent != 1 {
		t.Fatal("a Short Rest restored Gift of the Depths")
	}
	RecoverClassResources(&spent, again, &RechargeEvent{Event: LongRestCompleted, ActionID: "rest-2", CompletedAt: 400})
	if spent.Features.DepthsSpent != 0 {
		t.Fatal("a Long Rest did not restore Gift of the Depths")
	}
}

// #1537: a rest that finishes conjures a new Book of Shadows; the old book
// disappears with its page. A book that disappeared at death prepares nothing
// until another is conjured.
func TestConjureBookReplacesTheOldBook(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 9, 14), []string{testTome, "gift-of-the-protectors"}, ChillTouchSpell, CharmPersonSpell)
	g.build.Features.BookNames = []string{firstBit}
	b := g.fresh()
	if reason := RestBookReason(&b, restBook+newTome); reason != "" {
		t.Fatal(reason)
	}
	r, err := ConjureBook(&b, newTome)
	if err != nil || !slices.Equal(r.Before, []string{"fire-bolt", "guidance", "light", "detect-magic", "alarm"}) || !slices.Equal(r.After, []string{"mending", "minor-illusion", "message", "identify", "alarm"}) || r.NamesCleared != 1 || r.WasGone {
		t.Fatalf("receipt %+v %v", r, err)
	}
	if !slices.Equal(b.Features.Invocations, []string{"pact-of-the-tome:" + "mending,minor-illusion,message+identify,alarm", "gift-of-the-protectors"}) || b.Features.BookNames != nil {
		t.Fatalf("features %+v", b.Features)
	}
	sheet, err := (&featureBuild{t: t, name: g.name, level: g.level, hp: g.hp, xp: g.xp, build: b}).project()
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"mending": true, "alarm": true, "fire-bolt": false, "detect-magic": false} {
		if s := spellNamed(sheet, id); (s != nil && s.Prepared) != want {
			t.Errorf("%s prepared %t", id, !want)
		}
	}
	// The book disappears at death with its names; nothing is prepared from it.
	gone := g.fresh()
	gone.Features.BookGone, gone.Features.BookNames = 1, nil
	sheet, err = (&featureBuild{t: t, name: g.name, level: g.level, hp: g.hp, xp: g.xp, build: gone}).project()
	if err != nil {
		t.Fatal(err)
	}
	if s := spellNamed(sheet, "fire-bolt"); s != nil || BookPresent(&gone) || WarlockFocus(&gone) != "" {
		t.Fatalf("a book that disappeared: %+v", s)
	}
	// Conjuring another brings the book back.
	again, err := ConjureBook(&gone, newTome)
	if err != nil || !again.WasGone || gone.Features.BookGone != 0 || !BookPresent(&gone) {
		t.Fatalf("conjure after death: %+v %v", again, err)
	}
	// Refusals: no Pact of the Tome, bad spells, a spell already prepared, a
	// malformed choice.
	for _, spec := range []string{"mending,minor-illusion:identify,alarm", "mending,minor-illusion,message:identify", "mending,minor-illusion,message:identify,magic-missile", "mending,mending,message:identify,alarm", "chill-touch,minor-illusion,message:identify,alarm", "mending,minor-illusion,message:alarm,identify:x"} {
		b = g.fresh()
		if RestBookReason(&b, restBook+spec) == "" {
			t.Errorf("%s accepted", spec)
		}
	}
	plain := warlockCaster(resourceBuild(t, "warlock", 9, 14), nil, ChillTouchSpell)
	b = plain.fresh()
	if RestBookReason(&b, restBook+newTome) == "" {
		t.Fatal("a book without the Pact of the Tome")
	}
	if _, _, ok := SplitRestBook("hit-dice-1" + restBook + "a,b,c:d,e+f"); ok {
		t.Fatal("a choice with a plus sign was read")
	}
	if rest, spec, ok := SplitRestBook(RestBookEntry("hit-dice-1", newTome)); !ok || rest != "hit-dice-1" || spec != newTome {
		t.Fatalf("split %q %q %t", rest, spec, ok)
	}
}

// #1544: the page holds the Charisma modifier in names, at least one; a name
// is written once, a full page takes no more and only an erased name leaves.
func TestBookPage(t *testing.T) {
	for _, c := range []struct{ charisma, names int }{{14, 2}, {16, 3}, {8, 1}, {10, 1}} {
		g := warlockCaster(resourceBuild(t, "warlock", 9, c.charisma), []string{testTome, "gift-of-the-protectors"}, ChillTouchSpell)
		sheet := g.sheet()
		if BookCapacity(sheet) != c.names {
			t.Fatalf("Charisma %d: %d names", c.charisma, BookCapacity(sheet))
		}
	}
	g := warlockCaster(resourceBuild(t, "warlock", 9, 14), []string{testTome, "gift-of-the-protectors"}, ChillTouchSpell)
	sheet := g.sheet()
	b := g.fresh()
	r, err := ApplyBookPage(&b, sheet, "write/"+firstBit)
	if err != nil || r.Action != BookWrite || !slices.Equal(r.Names, []string{firstBit}) || r.Capacity != 2 {
		t.Fatalf("write: %+v %v", r, err)
	}
	// A plain "write" asks who does it, and takes no line of its own.
	if reason := BookPageReason(&b, sheet, "write"); reason != "" {
		t.Fatalf("an open page: %s", reason)
	}
	if _, err := ApplyBookPage(&b, sheet, "write"); err == nil || !strings.Contains(err.Error(), "nobody writes") {
		t.Fatalf("a page nobody writes on: %v", err)
	}
	if _, err := ApplyBookPage(&b, sheet, "write/"+nextBit); err != nil {
		t.Fatal(err)
	}
	for entry, want := range map[string]string{"write/" + thirdBit: "full", "write/" + firstBit: "already", "erase/" + thirdBit: "not on the page", "write": "full", "wipe/" + firstBit: "Choose", "write/": "Choose"} {
		if _, err := ApplyBookPage(&b, sheet, entry); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", entry, err)
		}
	}
	// Erasing frees a line, and only the named one goes.
	if r, err := ApplyBookPage(&b, sheet, "erase/"+firstBit); err != nil || !slices.Equal(r.Names, []string{nextBit}) {
		t.Fatalf("erase: %+v %v", r, err)
	}
	if _, err := ApplyBookPage(&b, sheet, "write/"+thirdBit); err != nil {
		t.Fatal(err)
	}
	// The saved names are part of the build: a sheet reads them, a copy keeps
	// them apart, and a build with a name but no page is unreadable.
	saved := &featureBuild{t: t, name: g.name, level: g.level, hp: g.hp, xp: g.xp, build: b}
	if _, err := saved.project(); err != nil {
		t.Fatal(err)
	}
	orphan := g.fresh()
	orphan.Features.Invocations = []string{testTome}
	orphan.Features.BookNames = []string{firstBit}
	if _, err := (&featureBuild{t: t, name: g.name, level: g.level, hp: g.hp, xp: g.xp, build: orphan}).project(); err == nil {
		t.Fatal("a name without Gift of the Protectors")
	}
	// Without the invocation or the book nothing is written.
	plain := warlockCaster(resourceBuild(t, "warlock", 9, 14), []string{testTome}, ChillTouchSpell)
	pb := plain.fresh()
	if _, err := ApplyBookPage(&pb, plain.sheet(), "write/"+firstBit); err == nil {
		t.Fatal("a name without Gift of the Protectors")
	}
	gone := g.fresh()
	gone.Features.BookGone = 1
	if _, err := ApplyBookPage(&gone, sheet, "write/"+firstBit); err == nil || !strings.Contains(err.Error(), "disappeared") {
		t.Fatalf("a name in a book that disappeared: %v", err)
	}
	// Replacing Gift of the Protectors takes the page with it.
	g.build.Features.BookNames = []string{firstBit}
	next, _, err := ApplyWarlockChoice(&g.build, 9, "replace-invocation/gift-of-the-protectors/"+FeaturePactOfTheBlade)
	if err != nil || next.Features.BookNames != nil || len(g.build.Features.BookNames) != 1 {
		t.Fatalf("replacement: %+v %v", next, err)
	}
}

// #1545: a named creature that drops to 0 Hit Points without dying outright
// drops to 1 instead, once until the Warlock's Long Rest, for any creature.
func TestProtectorsReason(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 9, 14), []string{testTome, "gift-of-the-protectors"}, ChillTouchSpell)
	g.build.Features.BookNames = []string{firstBit, nextBit}
	b := g.fresh()
	if reason := ProtectorsReason(&b, firstBit); reason != "" {
		t.Fatal(reason)
	}
	if reason := ProtectorsReason(&b, thirdBit); !strings.Contains(reason, "not on the page") {
		t.Fatalf("an unnamed creature: %q", reason)
	}
	b.Features.ProtectorsSpent = 1
	if reason := ProtectorsReason(&b, nextBit); !strings.Contains(reason, "already rescued") {
		t.Fatalf("a second name before the rest: %q", reason)
	}
	b.Features.ProtectorsSpent, b.Features.BookGone = 0, 1
	if ProtectorsReason(&b, firstBit) == "" {
		t.Fatal("a book that disappeared rescued")
	}
	if ProtectorsReason(nil, firstBit) == "" {
		t.Fatal("no build rescued")
	}
	// The receipt replaces the drop: 1 Hit Point, no death save, the page named.
	zero := &ZeroHPReceipt{Event: ZeroHPDropped, HPBefore: 20, HPAfter: 0, Before: DeathSaves{}, After: DeathSaves{}, SourceIDs: []string{"x"}}
	out := ProtectorsDrop(zero)
	if out.Event != ZeroHPProtectors || out.HPAfter != 1 || out.After != zero.Before || !slices.Contains(out.SourceIDs, giftOfTheProtectorsSource) || zero.Event != ZeroHPDropped || len(zero.SourceIDs) != 1 {
		t.Fatalf("drop %+v from %+v", out, zero)
	}
	// A Long Rest restores the use; a Short Rest doesn't.
	spent := g.fresh()
	spent.Features.ProtectorsSpent = 1
	sheet := g.sheet()
	short := spent
	short.Features = &FeatureFixture{}
	*short.Features = spent.Features.clone()
	RecoverClassResources(&short, sheet, &RechargeEvent{Event: RestCompleted, ActionID: "rest-1", CompletedAt: 300})
	if short.Features.ProtectorsSpent != 1 {
		t.Fatal("a Short Rest restored the page")
	}
	RecoverClassResources(&spent, sheet, &RechargeEvent{Event: LongRestCompleted, ActionID: "rest-2", CompletedAt: 400})
	if spent.Features.ProtectorsSpent != 0 {
		t.Fatal("a Long Rest did not restore the page")
	}
}

// #1545: only a drop that doesn't kill outright is a "dropped to 0" event the
// rescue replaces; damage that reaches the Hit Point maximum past 0 is not.
func TestProtectorsDoNotReplaceDeathOutright(t *testing.T) {
	_, dropped, err := ResolvePlayerDamage(10, 40, 15, false, DeathSaves{})
	if err != nil || dropped == nil || dropped.Event != ZeroHPDropped {
		t.Fatalf("an ordinary drop: %+v %v", dropped, err)
	}
	_, outright, err := ResolvePlayerDamage(10, 40, 60, false, DeathSaves{})
	if err != nil || outright == nil || outright.Event == ZeroHPDropped || !outright.After.Dead {
		t.Fatalf("massive damage: %+v %v", outright, err)
	}
	_, none, err := ResolvePlayerDamage(10, 40, 5, false, DeathSaves{})
	if err != nil || none != nil {
		t.Fatalf("damage that leaves Hit Points: %+v %v", none, err)
	}
}
