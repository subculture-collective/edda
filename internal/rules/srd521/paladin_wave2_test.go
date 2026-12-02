package srd521

import (
	"slices"
	"testing"
)

func frightenedBy(id, creator string) ConditionInstance {
	return ConditionInstance{ID: id, Condition: ConditionFrightened, Source: prefix + "spells/fear", Creator: creator}
}

func charmedBy(id, creator string) ConditionInstance {
	return ConditionInstance{ID: id, Condition: ConditionCharmed, Source: prefix + "spells/charm-person", Creator: creator}
}

func instanceIDs(c Conditions) []string {
	out := []string{}
	for _, i := range c.Instances {
		out = append(out, i.ID)
	}
	return out
}

// #875: from Paladin level 18 the Emanation is 30 feet, in place of the 10
// feet, never both and never a second aura.
func TestAuraRadiusReplacesTheProtectionRadiusAtLevelEighteen(t *testing.T) {
	for level, want := range map[int]int{6: 10, 17: 10, 18: 30, 20: 30} {
		if AuraRadius(level) != want {
			t.Errorf("level %d radius %d, want %d", level, AuraRadius(level), want)
		}
	}
	for _, tc := range []struct {
		level, feet int
		reaches     bool
	}{
		{18, 30, true}, {18, 31, false}, {18, 40, false}, {17, 10, true}, {17, 11, false}, {17, 30, false}, {20, 30, true}, {20, 31, false},
	} {
		got, err := ChooseAura([]AuraSource{inAura("p", tc.level, 3, tc.feet)}, "")
		if err != nil || (got != nil) != tc.reaches {
			t.Errorf("level %d at %d feet: %v %+v", tc.level, tc.feet, err, got)
		}
	}
	// The expanded aura is one aura: a second Paladin's 10-foot aura and the
	// 18th-level one are two to choose between, never stacked 30 + 10.
	two := []AuraSource{inAura("a", 18, 3, 25), inAura("b", 6, 2, 5)}
	if _, err := ChooseAura(two, ""); err == nil {
		t.Error("two auras need a choice")
	}
	// An Incapacitated source leaves no active aura, expanded or not.
	down := inAura("a", 18, 3, 25)
	down.Incapacitated = true
	if got, err := ChooseAura([]AuraSource{down}, ""); err != nil || got != nil {
		t.Errorf("an Incapacitated level 18 aura: %v %+v", err, got)
	}
	// The expansion lists as a capability from level 18 only.
	for level, want := range map[int]bool{17: false, 18: true} {
		if _, ok := capability(paladinBuild(t, level, 16).sheet(), FeatureAuraExpansion); ok != want {
			t.Errorf("level %d Aura Expansion row %v", level, ok)
		}
	}
}

// #872: Aura of Courage.
func TestAuraOfCourageNeedsAnActiveLevelTenAuraThatReaches(t *testing.T) {
	enemy := inAura("e", 10, 3, 5)
	enemy.Ally = false
	down := inAura("d", 10, 3, 5)
	down.Incapacitated = true
	for name, tc := range map[string]struct {
		sources []AuraSource
		want    bool
	}{
		"the Paladin itself":             {[]AuraSource{inAura("p", 10, 3, 0)}, true},
		"an ally at 10 feet":             {[]AuraSource{inAura("p", 10, 3, 10)}, true},
		"an ally at 11 feet":             {[]AuraSource{inAura("p", 10, 3, 11)}, false},
		"an ally at 30 feet, level 18":   {[]AuraSource{inAura("p", 18, 3, 30)}, true},
		"an ally at 31 feet, level 18":   {[]AuraSource{inAura("p", 18, 3, 31)}, false},
		"an ally at 30 feet, level 17":   {[]AuraSource{inAura("p", 17, 3, 30)}, false},
		"an enemy":                       {[]AuraSource{enemy}, false},
		"an Incapacitated Paladin":       {[]AuraSource{down}, false},
		"level 9":                        {[]AuraSource{inAura("p", 9, 3, 0)}, false},
		"an unknown distance":            {[]AuraSource{{ID: "p", Level: 10, Ally: true}}, false},
		"no Paladin":                     {nil, false},
		"one reaching of two":            {[]AuraSource{inAura("p", 10, 3, 50), inAura("q", 12, 3, 5)}, true},
		"a level 6 aura beside a far 10": {[]AuraSource{inAura("p", 6, 3, 0), inAura("q", 10, 3, 40)}, false},
	} {
		if got := CourageImmune(tc.sources); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestFrightenedIsSuppressedInTheAuraNotDeleted(t *testing.T) {
	held := Conditions{Incapacitated: false, Instances: []ConditionInstance{frightenedBy("f1", "foe"), charmedBy("c1", "foe"), poisoned("p1", prefix+"spells/ray-of-sickness")}}
	inside := SuppressFrightened(held)
	if !slices.Equal(instanceIDs(inside), []string{"c1", "p1"}) || inside.Has(ConditionFrightened) {
		t.Fatalf("inside: %v", instanceIDs(inside))
	}
	// The stored conditions keep the original, so leaving the aura restores it.
	if !slices.Equal(instanceIDs(held), []string{"f1", "c1", "p1"}) {
		t.Fatalf("the original changed: %v", instanceIDs(held))
	}
	if out := SuppressFrightened(Conditions{}); out.Has(ConditionFrightened) {
		t.Error("nothing to suppress")
	}
}

func TestPaladinCourageOnTheSheetAndInChecks(t *testing.T) {
	scared := Conditions{Instances: []ConditionInstance{frightenedBy("f1", "foe")}}
	sees := func(observer, creature string) (bool, bool) { return true, true }
	roll := func(level int, c *Conditions) *CheckResolution {
		t.Helper()
		sheet := paladinBuild(t, level, 16).sheet()
		r, err := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "strength", Conditions: c, Roller: "self", Sees: sees}, Difficulty{Value: 10}, &lifecycleDice{value: 9})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if got := roll(9, &scared).receipt.DisadvantageFrom; len(got) != 1 {
		t.Errorf("level 9 is Frightened: %v", got)
	}
	if r := roll(10, &scared); len(r.receipt.DisadvantageFrom) != 0 || !slices.Contains(r.receipt.SourceIDs, auraOfCourageSource) {
		t.Errorf("level 10 in its own aura: %+v", r.receipt)
	}
	// Incapacitated, the aura is inactive and the original Frightened applies again.
	down := Conditions{Incapacitated: true, Instances: scared.Instances}
	if got := roll(10, &down).receipt.DisadvantageFrom; len(got) != 1 {
		t.Errorf("an Incapacitated Paladin: %v", got)
	}
	// Unknown conditions give nothing to suppress.
	sheet := paladinBuild(t, 10, 16).sheet()
	if SelfCourage(sheet, nil) || !SelfCourage(sheet, &scared) || SelfCourage(sheet, &down) {
		t.Error("SelfCourage ignores what it should not")
	}
	if SelfCourage(paladinBuild(t, 9, 16).sheet(), &scared) || SelfCourage(resourceBuild(t, "fighter", 10, 16).sheet(), &scared) {
		t.Error("another level or class has Aura of Courage")
	}
	if _, ok := capability(sheet, FeatureAuraOfCourage); !ok {
		t.Error("no Aura of Courage row")
	}
}

// #874: Restoring Touch ends one or more of six named conditions through Lay On
// Hands, 5 pool points each, in one receipt, and heals nothing for them.
func restoringTarget(conditions ...ConditionInstance) LayOnHandsTarget {
	return LayOnHandsTarget{ID: "self", Self: true, HP: 40, MaxHP: 60, Conditions: Conditions{Instances: conditions}}
}

func TestRestoringTouchEndsTwoConditionsInOneReceipt(t *testing.T) {
	f := paladinBuild(t, 14, 16)
	target := restoringTarget(blinded("b1", prefix+"spells/color-spray"), blinded("b2", prefix+"spells/blindness-deafness"), charmedBy("c1", "foe"), poisoned("p1", prefix+"spells/ray-of-sickness"))
	plan := LayOnHandsPlan{Healing: 4, Ends: []string{"b1", "c1"}}
	if err := CheckLayOnHandsPlan(&f.build, f.sheet(), target, plan); err != nil || f.build.Features.LayOnHandsSpent != 0 {
		t.Fatalf("check: %v spent %d", err, f.build.Features.LayOnHandsSpent)
	}
	r, err := ResolveLayOnHandsPlan(&f.build, f.sheet(), target, plan)
	if err != nil {
		t.Fatal(err)
	}
	// 4 healing and two removals at 5 each: 14 points, healing only the 4.
	if r.Spent != 14 || r.PoolBefore != 70 || r.PoolAfter != 56 || r.Healing != 4 || r.HPAfter != 44 || len(r.RestoringEnded) != 2 || f.build.Features.LayOnHandsSpent != 14 {
		t.Fatalf("%+v", r)
	}
	// Only the two named instances ended; the other Blinded source and the poison stay.
	if !slices.Equal(instanceIDs(r.ConditionsPost), []string{"b2", "p1"}) || !r.ConditionsPost.Has(ConditionBlinded) {
		t.Fatalf("after: %v", instanceIDs(r.ConditionsPost))
	}
	if !slices.Contains(r.SourceIDs, restoringTouchSource) || !slices.Contains(r.SourceIDs, prefix+"rules-glossary/charmed") {
		t.Errorf("sources %v", r.SourceIDs)
	}
	// The caller's conditions are unchanged.
	if len(target.Conditions.Instances) != 4 {
		t.Fatal("the input changed")
	}
	// A condition removal alone heals nothing.
	f = paladinBuild(t, 14, 16)
	r, err = ResolveLayOnHandsPlan(&f.build, f.sheet(), target, LayOnHandsPlan{Ends: []string{"b1", "b2"}})
	if err != nil || r.Spent != 10 || r.HPAfter != 40 || r.ConditionsPost.Has(ConditionBlinded) {
		t.Fatalf("%v %+v", err, r)
	}
	// Poison, healing and a removal together.
	f = paladinBuild(t, 14, 16)
	r, err = ResolveLayOnHandsPlan(&f.build, f.sheet(), target, LayOnHandsPlan{Healing: 1, Poison: true, Ends: []string{"c1"}})
	if err != nil || r.Spent != 11 || len(r.ConditionsPost.Instances) != 2 || r.ConditionsPost.Has(ConditionPoisoned) {
		t.Fatalf("%v %+v", err, r)
	}
}

func TestRestoringTouchRefusals(t *testing.T) {
	everything := []ConditionInstance{
		blinded("b1", prefix+"spells/color-spray"), charmedBy("c1", "foe"), deafened("d1", prefix+"spells/thunderwave"), frightenedBy("f1", "foe"),
		{ID: "pa1", Condition: ConditionParalyzed, Source: prefix + "spells/hold-person"}, {ID: "s1", Condition: ConditionStunned, Source: prefix + "monsters/stun"},
		{ID: "r1", Condition: ConditionRestrained, Source: prefix + "spells/web"}, poisoned("p1", prefix+"spells/ray-of-sickness"),
	}
	for name, tc := range map[string]struct {
		level int
		spent int
		plan  LayOnHandsPlan
	}{
		"Restrained":               {14, 0, LayOnHandsPlan{Ends: []string{"r1"}}},
		"Poisoned by name":         {14, 0, LayOnHandsPlan{Ends: []string{"p1"}}},
		"Exhaustion":               {14, 0, LayOnHandsPlan{Ends: []string{"exhaustion"}}},
		"a missing instance":       {14, 0, LayOnHandsPlan{Ends: []string{"nope"}}},
		"the same instance twice":  {14, 0, LayOnHandsPlan{Ends: []string{"b1", "b1"}}},
		"a pool short by one":      {14, 66, LayOnHandsPlan{Healing: 1, Ends: []string{"b1"}}},
		"before level 14":          {13, 0, LayOnHandsPlan{Ends: []string{"b1"}}},
		"healing past the maximum": {14, 0, LayOnHandsPlan{Healing: 21, Ends: []string{"b1"}}},
	} {
		f := paladinBuild(t, tc.level, 16)
		f.build.Features.LayOnHandsSpent = tc.spent
		before := f.build.Features.LayOnHandsSpent
		if r, err := ResolveLayOnHandsPlan(&f.build, f.sheet(), restoringTarget(everything...), tc.plan); err == nil {
			t.Errorf("%s: resolved %+v", name, r)
		}
		if f.build.Features.LayOnHandsSpent != before {
			t.Errorf("%s: the pool changed", name)
		}
	}
	// Each of the six, one at a time, ends exactly that instance.
	for _, id := range []string{"b1", "c1", "d1", "f1", "pa1", "s1"} {
		f := paladinBuild(t, 14, 16)
		r, err := ResolveLayOnHandsPlan(&f.build, f.sheet(), restoringTarget(everything...), LayOnHandsPlan{Ends: []string{id}})
		if err != nil || r.Spent != 5 || len(r.ConditionsPost.Instances) != len(everything)-1 || slices.Contains(instanceIDs(r.ConditionsPost), id) {
			t.Errorf("%s: %v %+v", id, err, r)
		}
	}
	// The earlier single-condition API is unchanged.
	f := paladinBuild(t, 14, 16)
	if _, err := ResolveLayOnHands(&f.build, f.sheet(), restoringTarget(everything...), 0, false); err == nil {
		t.Error("nothing chosen")
	}
}

func TestRestoringTouchEntries(t *testing.T) {
	for entry, want := range map[string]LayOnHandsEntry{
		"end:b1":                 {EndIDs: []string{"b1"}},
		"heal-3+end:b1+end:c1":   {Healing: 3, EndIDs: []string{"b1", "c1"}},
		"heal-max+poison+end:b1": {HealMax: true, Poison: true, EndIDs: []string{"b1"}},
		"poison+end:b1":          {Poison: true, EndIDs: []string{"b1"}},
		"heal-4":                 {Healing: 4},
		"end:00000000-0000-4000-8000-000000000001": {EndIDs: []string{"00000000-0000-4000-8000-000000000001"}},
	} {
		got, ok := ParseLayOnHandsRestoring(entry)
		if !ok || got.Healing != want.Healing || got.HealMax != want.HealMax || got.Poison != want.Poison || !slices.Equal(got.EndIDs, want.EndIDs) {
			t.Errorf("%q: %v %+v", entry, ok, got)
		}
	}
	for _, entry := range []string{"", "end:", "end:b1+end:b1", "heal-3+heal-4", "poison+poison", "heal-0", "heal-03", "heal-3+", "+poison", "end:b1+heal-3", "restore:b1", "heal-3+end:"} {
		if got, ok := ParseLayOnHandsRestoring(entry); ok {
			t.Errorf("%q parsed as %+v", entry, got)
		}
	}
	f := paladinBuild(t, 14, 16)
	target := restoringTarget(blinded("b1", prefix+"spells/color-spray"))
	plan, err := LayOnHandsPlanOf(f.sheet(), target, "heal-max+end:b1")
	if err != nil || plan.Healing != 20 || plan.Cost() != 25 {
		t.Fatalf("%v %+v", err, plan)
	}
	f.build.Features.LayOnHandsSpent = 60
	if plan, _ := LayOnHandsPlanOf(f.sheet(), target, "heal-max+end:b1"); plan.Healing != 5 {
		t.Errorf("heal-max keeps the removal's points: %+v", plan)
	}
}
