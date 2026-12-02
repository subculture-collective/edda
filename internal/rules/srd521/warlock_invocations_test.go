package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #1505, #1507, #1509, #1510, #1525, #1526, #1516: each invocation needs its
// level, its pact invocation and its choice, and no other.
func TestMoreInvocationPrerequisites(t *testing.T) {
	for _, c := range []struct {
		level       int
		invocations []string
		ok          bool
		note        string
	}{
		{1, []string{"eldritch-mind"}, true, "Eldritch Mind has no level"},
		{1, []string{"devils-sight"}, false, "Devil's Sight needs level 2"},
		{2, []string{"devils-sight"}, true, ""},
		{2, []string{"fiendish-vigor"}, true, ""},
		{2, []string{"eldritch-spear:chill-touch"}, true, ""},
		{2, []string{"eldritch-spear"}, false, "a cantrip is chosen"},
		{2, []string{"eldritch-spear:poison-spray"}, false, "a cantrip the Warlock doesn't know"},
		{2, []string{"eldritch-spear:charm-person"}, false, "a leveled spell"},
		{5, []string{"eldritch-spear:chill-touch", "eldritch-spear:eldritch-blast"}, true, "repeat with a different cantrip"},
		{5, []string{"eldritch-spear:chill-touch", "eldritch-spear:chill-touch"}, false, "the same cantrip twice"},
		{2, []string{"repelling-blast:eldritch-blast"}, true, ""},
		{2, []string{"eldritch-mind:chill-touch"}, false, "takes no choice"},
		{5, []string{"thirsting-blade"}, false, "needs Pact of the Blade"},
		{5, []string{"pact-of-the-blade", "thirsting-blade"}, true, ""},
		{3, []string{"pact-of-the-blade", "thirsting-blade"}, false, "Thirsting Blade needs level 5"},
		{9, []string{"pact-of-the-blade", "lifedrinker:necrotic"}, true, ""},
		{9, []string{"pact-of-the-blade", "lifedrinker:fire"}, false, "Lifedrinker's types"},
		{9, []string{"pact-of-the-blade", "lifedrinker"}, false, "a type is chosen"},
		{9, []string{"lifedrinker:psychic"}, false, "needs Pact of the Blade"},
		{5, []string{"pact-of-the-blade", "lifedrinker:radiant"}, false, "Lifedrinker needs level 9"},
	} {
		g := warlockCaster(resourceBuild(t, "warlock", c.level, 16), c.invocations, ChillTouchSpell, EldritchBlastSpell, CharmPersonSpell)
		_, err := g.project()
		if (err == nil) != c.ok {
			t.Errorf("level %d %v (%s): %v", c.level, c.invocations, c.note, err)
		}
	}
	// Fiendish Vigor needs Pact Magic: the cast entitlement.
	plain := resourceBuild(t, "warlock", 2, 16)
	plain.build.Features.Invocations = []string{"fiendish-vigor"}
	if _, err := plain.project(); err == nil {
		t.Fatal("Fiendish Vigor without Pact Magic")
	}
}

// #1509: Eldritch Spear adds 30 feet for each Warlock level to the cantrip it
// chose, when that cantrip's own range is 10 feet or more, and to no other.
func TestEldritchSpearAddsRangeByWarlockLevel(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"eldritch-spear:eldritch-blast"}, ChillTouchSpell, EldritchBlastSpell)
	sheet := g.sheet()
	blast, _ := CohortSpellByID(EldritchBlastSpell)
	touch, _ := CohortSpellByID(ChillTouchSpell)
	if got := EldritchSpearBonus(sheet, blast, 120); got != 150 {
		t.Fatalf("a Warlock 5 adds %d feet", got)
	}
	if EldritchSpearBonus(sheet, blast, 5) != 0 || EldritchSpearBonus(sheet, touch, 120) != 0 {
		t.Fatal("a shorter range or another cantrip gained range")
	}
	if leveled, _ := CohortSpellByID(CharmPersonSpell); EldritchSpearBonus(sheet, leveled, 30) != 0 {
		t.Fatal("a leveled spell gained range")
	}
	if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
		return c.ID == "eldritch-spear:eldritch-blast" && c.Playable && strings.Contains(c.Label, "Eldritch Blast")
	}) {
		t.Fatalf("capabilities %+v", sheet.Capabilities)
	}
	// The grant record names the chosen cantrip under the invocation's own source.
	var found bool
	for _, grant := range WarlockGrants(&g.build, 5) {
		if grant.Instance == "invocation/eldritch-spear:eldritch-blast" && grant.Kind == "cantrip-rider" && grant.ID == "eldritch-blast" {
			found = true
		}
	}
	if !found {
		t.Fatal("no grant")
	}
}

// #1507: Eldritch Mind gives Advantage on a Constitution saving throw to
// maintain Concentration, and on no other roll.
func TestEldritchMindAdvantageOnConcentrationSaves(t *testing.T) {
	with := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"eldritch-mind"}, HexSpell)
	without := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, HexSpell)
	save := func(g *featureBuild) *EffectReceipt {
		b := g.fresh()
		b.Casting.Concentration = &Concentration{ID: "c", Spell: HexSpell, StartedAt: 0, ExpiresAt: 3600, RecipientIDs: []string{"owl"}, Choice: "wisdom"}
		sheet := g.sheet()
		// Two d20s, 3 then 19: Advantage keeps the 19, an ordinary roll the 3.
		rs, err := ResolveConcentrationEvents(&b, sheet, []ConcentrationEvent{{Kind: ConcentrationDamageSource, SourceID: "hit", Damage: 20, HPAfter: sheet.HP.Value - 20}}, 100, &seqDice{faces: []int{3, 19}})
		if err != nil || len(rs) != 1 {
			t.Fatalf("%v %+v", err, rs)
		}
		return rs[0]
	}
	adv, plain := save(with), save(without)
	if adv.Check.Mode != "advantage" || !slices.Equal(adv.Check.AdvantageFrom, []string{EldritchMindAdvantage}) || adv.Check.Outcome != "success" || !slices.Contains(adv.Check.SourceIDs, eldritchMindSource) || adv.Reason != "Concentration maintained after damage." {
		t.Fatalf("with Eldritch Mind: %+v", adv.Check)
	}
	if plain.Check.Mode != "ordinary" || len(plain.Check.AdvantageFrom) != 0 || plain.Check.Outcome != "failure" {
		t.Fatalf("without: %+v", plain.Check)
	}
	// An ordinary Constitution save and another ability get nothing.
	sheet := with.sheet()
	for _, check := range []Check{{Kind: SavingThrow, Ability: "constitution"}, {Kind: SavingThrow, Ability: "wisdom", Concentration: true}, {Kind: AbilityCheck, Ability: "constitution", Concentration: true}} {
		if EldritchMindApplies(sheet, check) {
			t.Errorf("%+v", check)
		}
	}
}

// #1510: Fiendish Vigor casts False Life on yourself at level 1 without a slot.
func TestFiendishVigorCastsFalseLifeWithoutASlot(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"fiendish-vigor"}, CharmPersonSpell)
	sheet := g.sheet()
	s := spellNamed(sheet, FalseLifeSpell)
	if s == nil || s.Prepared || !slices.Equal(s.SlotLevels, []int{1}) || len(s.Choices) != 1 || s.Choices[0].ID != CohortVigor {
		t.Fatalf("False Life on the sheet: %+v", s)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, FalseLifeSpell+":"+CohortVigor, 1, "cast-1", 100)
	if err != nil || r.SlotLevel != 1 || r.SlotsAfter != r.SlotsBefore || b.Features.PactSlotsSpent != 0 || !slices.Contains(r.SourceIDs, fiendishVigorSource) {
		t.Fatalf("cast %+v %v", r, err)
	}
	for _, c := range []struct {
		entry string
		slot  int
	}{{FalseLifeSpell, 1}, {FalseLifeSpell, 3}, {FalseLifeSpell + ":" + CohortVigor, 3}, {MageArmorSpell + ":" + CohortVigor, 1}} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast-2", 100); err == nil {
			t.Fatalf("%s at %d", c.entry, c.slot)
		}
	}
}

// #1486: the menu offers each invocation the Warlock qualifies for, and the
// choice action learns one from its entry.
func TestMoreInvocationsAreChosenThroughTheMenu(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 9, 16), []string{"pact-of-the-blade"}, ChillTouchSpell, EldritchBlastSpell)
	offered := map[string]bool{}
	for _, c := range warlockOpenChoices(&g.build, 9) {
		offered[c.EntryID] = true
	}
	for _, want := range []string{"invocation/eldritch-mind", "invocation/devils-sight", "invocation/fiendish-vigor", "invocation/thirsting-blade", "invocation/lifedrinker:necrotic", "invocation/eldritch-spear:chill-touch", "invocation/repelling-blast:eldritch-blast"} {
		if !offered[want] {
			t.Errorf("%s is not offered: %v", want, offered)
		}
	}
	next, choice, err := ApplyWarlockChoice(&g.build, 9, "invocation/lifedrinker:psychic")
	if err != nil || !slices.Contains(next.Features.Invocations, "lifedrinker:psychic") || len(choice.Added) < 2 {
		t.Fatalf("lifedrinker: %+v %v", choice, err)
	}
	// Pact of the Blade can't be replaced while Lifedrinker needs it.
	if _, _, err := ApplyWarlockChoice(next, 9, "replace-invocation/pact-of-the-blade/armor-of-shadows"); err == nil {
		t.Fatal("replaced the pact Lifedrinker needs")
	}
}
