package srd521

import (
	"slices"
	"strings"
	"testing"
)

func druidBuild(t *testing.T, level int, forms ...string) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "druid", level, 10)
	f.build.Features.KnownForms = forms
	return f
}

func TestWildShapeKnownFormsFollowTheBeastShapesTable(t *testing.T) {
	for _, want := range []struct{ level, forms, num, den int }{{2, 4, 1, 4}, {3, 4, 1, 4}, {4, 6, 1, 2}, {7, 6, 1, 2}, {8, 8, 1, 1}, {20, 8, 1, 1}} {
		forms, num, den, fly := WildShapeLimits(want.level)
		if forms != want.forms || num != want.num || den != want.den || fly != (want.level >= 8) {
			t.Errorf("level %d: %d %d/%d fly %t", want.level, forms, num, den, fly)
		}
	}
	// A Druid with no known form keeps the capacity-only row.
	sheet := resourceBuild(t, "druid", 2, 10).sheet()
	if HasFeature(sheet, FeatureWildShape) {
		t.Fatal("Wild Shape is playable without a known form")
	}
	sheet = druidBuild(t, 2, "wolf", RidingHorseForm).sheet()
	if !HasFeature(sheet, FeatureWildShape) || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "wild-shape-form:wolf" && c.Playable }) {
		t.Fatalf("capabilities: %+v", sheet.Capabilities)
	}
	if !HasFeature(druidBuild(t, 8, "brown-bear").sheet(), FeatureWildShape) {
		t.Fatal("a level 8 Druid knows a Brown Bear")
	}
	for name, f := range map[string]*featureBuild{
		"a Brown Bear before level 8": druidBuild(t, 4, "brown-bear"),
		"an unknown Beast":            druidBuild(t, 8, "giant-eagle"),
		"a duplicate form":            druidBuild(t, 2, "wolf", "wolf"),
		"another class": func() *featureBuild {
			f := resourceBuild(t, "cleric", 2, 10)
			f.build.Features.KnownForms = []string{"wolf"}
			return f
		}(),
		"a level 1 Druid": druidBuild(t, 1, "wolf"),
	} {
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	// A saved form must be a known one with a duration and an equipment choice.
	f := druidBuild(t, 2, "wolf")
	f.build.Features.WildShape = &WildShapeState{Form: RidingHorseForm, StartedAt: 0, Until: 3600, Equipment: EquipmentMerge}
	if _, err := f.project(); err == nil {
		t.Fatal("an unknown saved form projected")
	}
	f.build.Features.WildShape = &WildShapeState{Form: "wolf", StartedAt: 0, Until: 3600, Equipment: "wear"}
	if _, err := f.project(); err == nil {
		t.Fatal("worn equipment projected")
	}
}

func TestWildShapeAssumeReplaceAndLeave(t *testing.T) {
	f := druidBuild(t, 5, "wolf", RidingHorseForm)
	sheet := f.sheet()
	pool, offer, r, err := AssumeWildShape(&f.build, sheet, nil, "wolf", 100)
	if err != nil {
		t.Fatal(err)
	}
	// Level 5: 2 hours, 5 Temporary Hit Points, one of two uses spent.
	if r.Mode != "assume" || r.EndsAt != 100+2*3600 || r.UsesBefore != 2 || r.UsesAfter != 1 || r.ArmorClass != 12 || r.SpeedFeet != 40 || r.Equipment != EquipmentMerge || offer != nil || pool == nil || pool.Amount != 5 || pool.Source != wildShapeSource {
		t.Fatalf("assume: %+v pool %+v offer %+v", r, pool, offer)
	}
	if f.build.Features.WildShapeSpent != 1 || ActiveWildShape(&f.build, 100) == nil || ActiveWildShape(&f.build, 100+2*3600) != nil {
		t.Fatalf("saved: %+v", f.build.Features)
	}
	// The form's Armor Class, Speed and attack replace the Druid's.
	sheet = f.sheet()
	ApplyWildShape(&f.build, sheet, 200)
	if sheet.Defenses["armor-class"].Value != 12 || sheet.WalkingSpeed() != 40 || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "wild-shape-attack:bite" }) || sheet.HP.Value != f.hp {
		t.Fatalf("shaped sheet: %+v %+v", sheet.Defenses, sheet.Capabilities)
	}
	// An expired form projects nothing.
	expired := f.sheet()
	ApplyWildShape(&f.build, expired, 100+2*3600)
	if expired.Defenses["armor-class"].Value != 14 {
		t.Fatal("an expired form still applied")
	}

	sheet = f.sheet()
	if reason := WildShapeReason(&f.build, sheet, "wolf", 200); !strings.Contains(reason, "already in that form") {
		t.Fatalf("same form: %q", reason)
	}
	// A second use replaces the form; the held pool waits for a choice.
	_, offer, r, err = AssumeWildShape(&f.build, sheet, pool, RidingHorseForm+":fall", 200)
	if err != nil || r.Mode != "replace" || r.PriorForm != "wolf" || r.Equipment != EquipmentFall || offer == nil || offer.Amount != 5 || r.TempHP.Kept != KeptPending {
		t.Fatalf("replace: %+v offer %+v %v", r, offer, err)
	}
	sheet = f.sheet()
	if reason := WildShapeReason(&f.build, sheet, "wolf", 300); reason != "No Wild Shape use remains." {
		t.Fatalf("no use: %q", reason)
	}
	left, err := LeaveWildShape(&f.build, 300)
	if err != nil || left.Mode != "end" || left.FormName != "Riding Horse" || f.build.Features.WildShape != nil || f.build.Features.WildShapeSpent != 2 {
		t.Fatalf("leave: %+v %v", left, err)
	}
	if _, err := LeaveWildShape(&f.build, 300); err == nil {
		t.Fatal("left twice")
	}
}

func TestWildShapeRefusals(t *testing.T) {
	f := druidBuild(t, 2, "wolf")
	sheet := f.sheet()
	for entry, want := range map[string]string{
		"riding-horse":   "don't know",
		"giant-eagle":    "known Beast forms",
		"wolf:wear":      "GM's ruling",
		"wolf:merge":     "known Beast forms",
		"wolf:somewhere": "known Beast forms",
	} {
		if reason := WildShapeReason(&f.build, sheet, entry, 0); !strings.Contains(reason, want) {
			t.Errorf("%s: %q", entry, reason)
		}
		before := *f.build.Features
		if _, _, _, err := AssumeWildShape(&f.build, sheet, nil, entry, 0); err == nil || f.build.Features.WildShapeSpent != before.WildShapeSpent || f.build.Features.WildShape != nil {
			t.Errorf("%s changed the fixture", entry)
		}
	}
	if reason := WildShapeReason(&resourceBuild(t, "druid", 2, 10).build, resourceBuild(t, "druid", 2, 10).sheet(), "wolf", 0); !strings.Contains(reason, "known form") {
		t.Errorf("no known form: %q", reason)
	}
}

func TestWildShapeAttacksUseTheStatBlock(t *testing.T) {
	f := druidBuild(t, 8, "wolf", "brown-bear", RidingHorseForm)
	_, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, "brown-bear", 0)
	if err != nil {
		t.Fatal(err)
	}
	s := f.build.Features.WildShape
	action, attacks, err := WildShapeAttacks(s, "multiattack")
	if err != nil || action.ID != "multiattack" || len(attacks) != 2 || attacks[0].ID != "bite" || attacks[1].ID != "claw" {
		t.Fatalf("bear: %+v %+v %v", action, attacks, err)
	}
	if _, _, err := WildShapeAttacks(s, "bite"); err == nil {
		t.Fatal("a Brown Bear attacked outside its Multiattack")
	}
	// The printed bite: a 15 + 5 hits AC 12 for 1d8 + 3.
	r, err := ResolveWildShapeAttack(s, "multiattack", "bite", "medium", 12, IncomingAttack{}, false, &faceDice{[]int{15, 6}})
	if err != nil || r.Outcome != "hit" || r.Damage != 9 || r.Condition != "" || !slices.Contains(r.SourceIDs, wildShapeSource) {
		t.Fatalf("bite: %+v %v", r, err)
	}
	// The claw knocks a Large or smaller creature Prone, but not one already Prone.
	if r, err = ResolveWildShapeAttack(s, "multiattack", "claw", "medium", 12, IncomingAttack{}, false, &faceDice{[]int{15, 3}}); err != nil || r.Condition != "prone-applied" {
		t.Fatalf("claw: %+v %v", r, err)
	}
	if r, err = ResolveWildShapeAttack(s, "multiattack", "claw", "medium", 12, IncomingAttack{}, true, &faceDice{[]int{15, 3}}); err != nil || r.Condition != "already-prone" {
		t.Fatalf("claw on a Prone target: %+v %v", r, err)
	}
	if _, err := ResolveWildShapeAttack(s, "multiattack", "claw", "", 12, IncomingAttack{}, false, &faceDice{[]int{15, 6}}); err == nil {
		t.Fatal("an unknown target size rolled")
	}
	stale := *s
	stale.Revision = "brown-bear-v1:stale"
	if _, err := ResolveWildShapeAttack(&stale, "multiattack", "bite", "medium", 12, IncomingAttack{}, false, &faceDice{[]int{15, 6}}); err == nil {
		t.Fatal("a stale revision rolled")
	}
	// The Riding Horse's Hooves need no target size.
	if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, RidingHorseForm, 10); err != nil {
		t.Fatal(err)
	}
	r, err = ResolveWildShapeAttack(f.build.Features.WildShape, "hooves", "hooves", "", 11, IncomingAttack{}, false, &faceDice{[]int{6, 8}})
	if err != nil || r.Outcome != "hit" || r.Damage != 11 || r.DamageType != "bludgeoning" {
		t.Fatalf("hooves: %+v %v", r, err)
	}
}
