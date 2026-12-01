package srd521

import (
	"slices"
	"testing"
)

func circle(t *testing.T, id string) CohortSpell {
	t.Helper()
	s, ok := CohortSpellByID(id)
	if !ok {
		t.Fatalf("no spell %q", id)
	}
	return s
}

func TestCircleSpellsAreEntitledCohortSpells(t *testing.T) {
	for _, id := range []string{AcidSplashSpell, BlightSpell, BlurSpell, BurningHandsSpell, ConeOfColdSpell, FireBoltSpell, FireballSpell, FogCloudSpell, IceStormSpell, InsectPlagueSpell, LightningBoltSpell, MistyStepSpell, RayOfFrostSpell, ShockingGraspSpell, SleepSpell, SleetStormSpell, LesserRestoration} {
		if !IsCircleSpell(id) {
			t.Errorf("%s is not a Circle spell", id)
		}
	}
	// Source casting contracts: levels, times, components and durations.
	for id, want := range map[string]struct {
		level         int
		casting       string
		concentration int
		somatic       bool
		material      string
	}{
		BlurSpell:          {2, CastingAction, 60, false, ""},
		MistyStepSpell:     {2, CastingBonusAction, 0, false, ""},
		LesserRestoration:  {2, CastingBonusAction, 0, true, ""},
		FogCloudSpell:      {1, CastingAction, 3600, true, ""},
		SleepSpell:         {1, CastingAction, 60, true, "a pinch of sand or rose petals"},
		SleetStormSpell:    {3, CastingAction, 60, true, "a miniature umbrella"},
		InsectPlagueSpell:  {5, CastingAction, 600, true, "a locust"},
		FireballSpell:      {3, CastingAction, 0, true, "a ball of bat guano and sulfur"},
		FireBoltSpell:      {0, CastingAction, 0, true, ""},
		BlightSpell:        {4, CastingAction, 0, true, ""},
		IceStormSpell:      {4, CastingAction, 0, true, "a mitten"},
		ConeOfColdSpell:    {5, CastingAction, 0, true, "a small crystal or glass cone"},
		LightningBoltSpell: {3, CastingAction, 0, true, "a bit of fur and a crystal rod"},
	} {
		s := circle(t, id)
		if s.Level != want.level || s.Casting != want.casting || s.Concentration != want.concentration || s.Somatic != want.somatic || s.MaterialText != want.material || s.Costly {
			t.Errorf("%s: %+v", id, s)
		}
	}
	for id, want := range map[string]int{FireBoltSpell: 120, FireballSpell: 150, BlightSpell: 30, FogCloudSpell: 120, RayOfFrostSpell: 60, SleetStormSpell: 150, IceStormSpell: 300, ShockingGraspSpell: 5, SleepSpell: 60, AcidSplashSpell: 60, InsectPlagueSpell: 300} {
		if got := circle(t, id).RangeFeet; got != want {
			t.Errorf("%s range %d, want %d", id, got, want)
		}
	}
	if !circle(t, LesserRestoration).ChoiceRequired() || circle(t, BlurSpell).ChoiceRequired() {
		t.Error("Lesser Restoration needs its one condition; Blur takes no choice")
	}
	for _, entry := range []string{"lesser-restoration:poisoned", "blight:plant", "sleep:shake", "fog-cloud:disperse"} {
		if _, _, ok := ParseCohortEntry(entry); !ok {
			t.Errorf("%s refused", entry)
		}
	}
	for _, entry := range []string{"lesser-restoration:stunned", "lesser-restoration:charmed", "blur:shake", "fireball:plant", "fog-cloud:shake"} {
		if _, _, ok := ParseCohortEntry(entry); ok {
			t.Errorf("%s accepted", entry)
		}
	}
}

func TestAreaDamageScalesBySourceRules(t *testing.T) {
	for _, c := range []struct {
		spell       string
		level, slot int
		dice        []int
	}{
		{FireballSpell, 11, 3, []int{8}},
		{FireballSpell, 11, 4, []int{9}},
		{BurningHandsSpell, 11, 1, []int{3}},
		{BurningHandsSpell, 11, 3, []int{5}},
		{ConeOfColdSpell, 11, 6, []int{9}},
		{LightningBoltSpell, 11, 4, []int{9}},
		{InsectPlagueSpell, 11, 6, []int{5}},
		{BlightSpell, 11, 4, []int{8}},
		// Ice Storm raises the Bludgeoning dice only.
		{IceStormSpell, 11, 4, []int{2, 4}},
		{IceStormSpell, 11, 5, []int{3, 4}},
		// Acid Splash gains a die at total levels 5, 11 and 17.
		{AcidSplashSpell, 4, 0, []int{1}},
		{AcidSplashSpell, 5, 0, []int{2}},
		{AcidSplashSpell, 11, 0, []int{3}},
		{AcidSplashSpell, 17, 0, []int{4}},
	} {
		rolls, err := RollAreaDamage(circle(t, c.spell), c.level, c.slot, cohortFace(1))
		if err != nil {
			t.Fatalf("%s: %v", c.spell, err)
		}
		var got []int
		for _, r := range rolls {
			got = append(got, len(r.Dice))
		}
		if !slices.Equal(got, c.dice) {
			t.Errorf("%s level %d slot %d rolls %v, want %v", c.spell, c.level, c.slot, got, c.dice)
		}
	}
	// 8d6 of sixes is 48.
	rolls, _ := RollAreaDamage(circle(t, FireballSpell), 11, 3, cohortFace(6))
	if rolls[0].Total != 48 || rolls[0].Type != "fire" {
		t.Fatalf("Fireball: %+v", rolls)
	}
	for _, bad := range []struct {
		spell       string
		level, slot int
	}{{FireballSpell, 11, 2}, {FireballSpell, 11, 0}, {AcidSplashSpell, 11, 1}, {FireballSpell, 11, 10}, {BlurSpell, 11, 2}} {
		if _, err := RollAreaDamage(circle(t, bad.spell), bad.level, bad.slot, cohortFace(1)); err == nil {
			t.Errorf("%s slot %d accepted", bad.spell, bad.slot)
		}
	}
	// A failed save takes it all, a success half (rounded down), and Acid
	// Splash's success nothing.
	fire, _ := AreaSpellByID(FireballSpell)
	acid, _ := AreaSpellByID(AcidSplashSpell)
	if fire.SaveDamage(28, false) != 28 || fire.SaveDamage(28, true) != 14 || fire.SaveDamage(11, true) != 5 || acid.SaveDamage(4, false) != 4 || acid.SaveDamage(4, true) != 0 {
		t.Fatal("save damage")
	}
}

func TestAreaSizesAndShapes(t *testing.T) {
	fog, _ := AreaSpellByID(FogCloudSpell)
	if fog.SizeAt(1, 1) != 20 || fog.SizeAt(1, 2) != 40 || fog.SizeAt(1, 3) != 60 {
		t.Fatalf("Fog Cloud radius %d %d", fog.SizeAt(1, 1), fog.SizeAt(1, 2))
	}
	fire, _ := AreaSpellByID(FireballSpell)
	if fire.SizeAt(3, 3) != 20 || fire.SizeAt(3, 5) != 20 {
		t.Fatal("Fireball size must not grow with the slot")
	}
	for id, want := range map[string]struct {
		shape string
		size  int
		self  bool
	}{BurningHandsSpell: {"cone", 15, true}, ConeOfColdSpell: {"cone", 60, true}, LightningBoltSpell: {"line", 100, true}, IceStormSpell: {"cylinder", 20, false}, SleetStormSpell: {"cylinder", 20, false}, SleepSpell: {"sphere", 5, false}, AcidSplashSpell: {"sphere", 5, false}, InsectPlagueSpell: {"sphere", 20, false}} {
		a, _ := AreaSpellByID(id)
		if a.Shape != want.shape || a.SizeFeet != want.size || a.FromCaster != want.self {
			t.Errorf("%s: %+v", id, a)
		}
	}
}

func TestCoverAddsToDexteritySavesOnly(t *testing.T) {
	for _, c := range []struct {
		ability, cover string
		want           int
	}{{"dexterity", "half", 2}, {"dexterity", "three-quarters", 5}, {"dexterity", "none", 0}, {"constitution", "half", 0}, {"wisdom", "three-quarters", 0}} {
		if got := CoverSaveBonus(c.ability, c.cover); got != c.want {
			t.Errorf("%s %s = %d", c.ability, c.cover, got)
		}
	}
	if ok, _ := (AreaSave{DC: 15, Modifier: 4}).Resolve(cohortFace(11)); !ok {
		t.Error("11 + 4 meets DC 15")
	}
	if ok, _ := (AreaSave{DC: 15, Modifier: 3}).Resolve(cohortFace(11)); ok {
		t.Error("11 + 3 misses DC 15")
	}
	// Automatic results roll nothing.
	if ok, err := (AreaSave{DC: 30, AutoSucceed: true}).Resolve(nil); err != nil || !ok {
		t.Error("automatic success")
	}
	if ok, err := (AreaSave{DC: 1, AutoFail: true}).Resolve(nil); err != nil || ok {
		t.Error("automatic failure")
	}
}

func TestSpellAttackCantrips(t *testing.T) {
	sheet, err := Project(cohortStats(5, "[4,3,2,0,0,0,0,0,0]"), 5, 38, 38, 6500)
	if err != nil {
		t.Fatal(err)
	}
	bolt := circle(t, FireBoltSpell)
	// Proficiency 3 + Wisdom 3: d20 12 + 6 = 18 hits AC 18 for 2d10 (10 each) at level 5.
	hit, err := ResolveSpellAttack(sheet, bolt, 5, 18, IncomingAttack{}, cohortFace(12))
	if err != nil || hit.Outcome != "hit" || hit.Total != 18 || len(hit.DamageDice) != 2 || hit.Damage != 20 || hit.DamageType != "fire" {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	miss, _ := ResolveSpellAttack(sheet, bolt, 5, 19, IncomingAttack{}, cohortFace(12))
	if miss.Outcome != "miss" || miss.Damage != 0 || len(miss.DamageDice) != 0 {
		t.Fatalf("miss: %+v", miss)
	}
	crit, _ := ResolveSpellAttack(sheet, bolt, 5, 30, IncomingAttack{}, cohortFace(20))
	if crit.Outcome != "critical-hit" || len(crit.DamageDice) != 4 {
		t.Fatalf("critical: %+v", crit)
	}
	if one, _ := ResolveSpellAttack(sheet, bolt, 5, 1, IncomingAttack{}, cohortFace(1)); one.Outcome != "miss" {
		t.Fatal("a natural 1 misses")
	}
	for id, want := range map[string]string{RayOfFrostSpell: "cold", ShockingGraspSpell: "lightning"} {
		a, err := ResolveSpellAttack(sheet, circle(t, id), 1, 10, IncomingAttack{}, cohortFace(15))
		if err != nil || a.DamageType != want || len(a.DamageDice) != 1 {
			t.Errorf("%s: %+v %v", id, a, err)
		}
	}
	if _, err := ResolveSpellAttack(sheet, circle(t, FireballSpell), 5, 10, IncomingAttack{}, cohortFace(10)); err == nil {
		t.Error("Fireball is not an attack")
	}
}

func TestBlurPerceptionBypass(t *testing.T) {
	for _, c := range []struct {
		name                      string
		blindsight, truesight, at int
		sight                     bool
		cover                     string
		sees                      bool
	}{
		{"ordinary", 0, 0, 5, true, "none", false},
		{"blindsight in range", 30, 0, 30, false, "none", true},
		{"blindsight too short", 30, 0, 35, true, "none", false},
		{"blindsight behind total cover", 30, 0, 10, true, "total", false},
		{"truesight with sight", 0, 60, 60, true, "none", true},
		{"truesight without a line of sight", 0, 60, 10, false, "none", false},
		{"truesight too short", 0, 10, 15, true, "none", false},
	} {
		if got := SeesThroughBlur(c.blindsight, c.truesight, c.at, c.sight, c.cover); got != c.sees {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestLesserRestorationEndsExactlyOneInstance(t *testing.T) {
	const lesser = "srd-5.2.1:content/spells/lesser-restoration"
	first, second := inst("venom-a", ConditionPoisoned, ""), inst("venom-b", ConditionPoisoned, "")
	before := with(t, first, second, inst("dark", ConditionBlinded, ""))
	before.Incapacitated = true
	r, err := ResolveConditionEnd(before, ConditionEndEvent{Source: lesser, Conditions: []string{ConditionPoisoned}, InstanceID: "venom-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Ended) != 1 || r.Ended[0].ID != "venom-a" || !r.After.Has(ConditionPoisoned) || !r.After.Has(ConditionBlinded) || !r.After.Incapacitated {
		t.Fatalf("ended: %+v", r)
	}
	r, err = ResolveConditionEnd(r.After, ConditionEndEvent{Source: lesser, Conditions: []string{ConditionPoisoned}, InstanceID: "venom-b"})
	if err != nil || r.After.Has(ConditionPoisoned) {
		t.Fatalf("second: %+v %v", r, err)
	}
	for name, event := range map[string]ConditionEndEvent{
		"no instance":             {Source: lesser, Conditions: []string{ConditionPoisoned}},
		"two conditions":          {Source: lesser, Conditions: []string{ConditionPoisoned, ConditionBlinded}, InstanceID: "venom-a"},
		"not a Lesser condition":  {Source: lesser, Conditions: []string{ConditionStunned}, InstanceID: "venom-a"},
		"Charmed":                 {Source: lesser, Conditions: []string{ConditionCharmed}, InstanceID: "venom-a"},
		"wrong instance":          {Source: lesser, Conditions: []string{ConditionBlinded}, InstanceID: "venom-a"},
		"missing instance":        {Source: lesser, Conditions: []string{ConditionPoisoned}, InstanceID: "gone"},
		"another source one only": {Source: testHeal, Conditions: []string{ConditionPoisoned}, InstanceID: "venom-a"},
	} {
		if _, err := ResolveConditionEnd(before, event); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestSleepInstancesAreSourceBound(t *testing.T) {
	sleeping := Conditions{Prone: true, Instances: []ConditionInstance{{ID: "sleep:a", Condition: ConditionUnconscious, Source: SleepSource}}}
	if err := sleeping.Validate(); err != nil {
		t.Fatal(err)
	}
	if !sleeping.IsUnconscious() || !sleeping.IsIncapacitated() || !sleeping.AutoFailsSave("dexterity") || sleeping.Effects().CriticalWithinFeet != 5 || sleeping.UnavailableReason(false) == "" {
		t.Fatalf("effects: %+v", sleeping.Effects())
	}
	if (Conditions{Instances: sleeping.Instances}).Validate() == nil {
		t.Error("an Unconscious instance without Prone accepted")
	}
	// The creature is also Unconscious from another source: removing Sleep's
	// instance leaves that one.
	both := sleeping
	both.Unconscious = true
	after, ended := both.Without(func(i ConditionInstance) bool { return i.Source == SleepSource })
	if len(ended) != 1 || !after.Unconscious || !after.IsIncapacitated() {
		t.Fatalf("other Unconscious cleared: %+v", after)
	}
	facts, err := ConditionAttack(Combatant{ID: player}, Combatant{ID: foe, Conditions: sleeping}, true, seesAll)
	if err != nil || len(facts.Advantage) == 0 || facts.CriticalOnHit == "" {
		t.Fatalf("attack on a sleeper: %+v %v", facts, err)
	}
	incapacitated := Conditions{Instances: []ConditionInstance{{ID: "sleep:a", Condition: ConditionIncapacitated, Source: SleepSource}}}
	if err := incapacitated.Validate(); err != nil || !incapacitated.IsIncapacitated() || incapacitated.IsUnconscious() || incapacitated.UnavailableReason(false) == "" || incapacitated.UnavailableReason(true) != "" {
		t.Fatalf("Incapacitated instance: %v", err)
	}
}

func TestFollowUpChoicesCostNothing(t *testing.T) {
	stats := cohortStats(5, "[4,3,2,0,0,0,0,0,0]")
	sheet, err := Project(stats, 5, 38, 38, 6500)
	if err != nil {
		t.Fatal(err)
	}
	build := func() *Build {
		return &Build{Class: "cleric", Casting: &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Spells: []string{FogCloudSpell, SleepSpell, BlurSpell}, Slots: [9]int{4, 3, 2}}}}
	}
	b := build()
	r, err := BeginCohortCast(b, sheet, "fog-cloud", 2, "fog", 100)
	if err != nil || b.Casting.Concentration == nil || b.Casting.SpellCohort.Area == nil || b.Casting.SpellCohort.Area.CastID != "fog" || b.Casting.SpellCohort.Area.SlotLevel != 2 || r.SlotLevel != 2 {
		t.Fatalf("Fog Cloud: %+v %v", r, err)
	}
	if _, err := BeginCohortCast(b, sheet, "fog-cloud:disperse", 1, "wind", 120); err == nil {
		t.Error("a slot spent on a dispersal")
	}
	if r, err = BeginCohortCast(b, sheet, "fog-cloud:disperse", 0, "wind", 120); err != nil || b.Casting.Concentration != nil || b.Casting.SpellCohort.Area != nil || r.SlotsAfter != r.SlotsBefore {
		t.Fatalf("dispersal: %+v %v", r, err)
	}
	if _, err := BeginCohortCast(b, sheet, "fog-cloud:disperse", 0, "wind", 120); err == nil {
		t.Error("dispersal without a fog")
	}
	b = build()
	if _, err := BeginCohortCast(b, sheet, "blur", 2, "blur", 100); err != nil || b.Casting.Concentration.Spell != BlurSpell || b.Casting.SpellCohort.Area != nil {
		t.Fatalf("Blur: %v", err)
	}
	// Casting another concentration spell replaces the Blur and its record.
	if _, err := BeginCohortCast(b, sheet, "sleep", 1, "sleep", 101); err != nil || b.Casting.Concentration.Spell != SleepSpell || b.Casting.SpellCohort.Area == nil {
		t.Fatalf("Sleep: %v", err)
	}
	if _, err := BeginCohortCast(b, sheet, "sleep:shake", 0, "shake", 102); err != nil || b.Casting.Concentration == nil {
		t.Fatalf("shake keeps the concentration: %v", err)
	}
	if _, err := BeginCohortCast(b, sheet, "blur", 2, "blur-2", 103); err != nil || b.Casting.SpellCohort.Area != nil {
		t.Fatalf("Blur after Sleep: %v", err)
	}
	if _, err := BeginCohortCast(b, sheet, "sleep:shake", 0, "shake", 104); err == nil {
		t.Error("shaking with no Sleep")
	}
}
