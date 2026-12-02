package srd521

import (
	"slices"
	"strings"
	"testing"
)

func circleBuild(t *testing.T, level int, land string, forms ...string) *featureBuild {
	t.Helper()
	f := druidBuild(t, level, forms...)
	f.build.Features.Subclass, f.build.Features.Land = CircleOfTheLand, land
	return f
}

func TestCircleLandTablesAreExactAndCumulativeWithinTheLand(t *testing.T) {
	// The four tables of the pinned source (PDF p. 46), by Druid level.
	want := map[string][][]string{
		"arid":      {{"blur", "burning-hands", "fire-bolt"}, {"fireball"}, {"blight"}, {"wall-of-stone"}},
		"polar":     {{"fog-cloud", "hold-person", "ray-of-frost"}, {"sleet-storm"}, {"ice-storm"}, {"cone-of-cold"}},
		"temperate": {{"misty-step", "shocking-grasp", "sleep"}, {"lightning-bolt"}, {"freedom-of-movement"}, {"tree-stride"}},
		"tropical":  {{"acid-splash", "ray-of-sickness", "web"}, {"stinking-cloud"}, {"polymorph"}, {"insect-plague"}},
	}
	for land, rows := range want {
		var cumulative []string
		for i, level := range []int{3, 5, 7, 9} {
			cumulative = append(cumulative, rows[i]...)
			if got := CircleLandSpells(land, level); !slices.Equal(got, cumulative) {
				t.Errorf("%s %d: %v, want %v", land, level, got, cumulative)
			}
			// A level between two rows gives the earlier row's spells.
			if got := CircleLandSpells(land, level+1); level < 9 && !slices.Equal(got, cumulative) {
				t.Errorf("%s %d: %v, want %v", land, level+1, got, cumulative)
			}
		}
		if got := CircleLandSpells(land, 2); got != nil {
			t.Errorf("%s 2: %v", land, got)
		}
	}
	if got := CircleLandSpells("swamp", 20); got != nil {
		t.Errorf("an unknown land: %v", got)
	}
}

func TestCircleLandProjectsOnlyTheChosenLandsSpells(t *testing.T) {
	// No land chosen: the subclass features but no spells.
	none := circleBuild(t, 5, "").sheet()
	if slices.ContainsFunc(none.Capabilities, func(c Capability) bool { return strings.HasPrefix(c.ID, "circle-spell:") }) {
		t.Fatal("spells without a land")
	}
	if !slices.ContainsFunc(none.Capabilities, func(c Capability) bool { return c.ID == CircleOfTheLand }) {
		t.Fatalf("the subclass is not listed: %+v", none.Capabilities)
	}
	sheet := circleBuild(t, 5, "arid").sheet()
	var spells []string
	for _, c := range sheet.Capabilities {
		if id, ok := strings.CutPrefix(c.ID, "circle-spell:"); ok {
			spells = append(spells, id)
			if c.Playable {
				t.Errorf("%s is playable", id)
			}
		}
	}
	if !slices.Equal(spells, []string{"blur", "burning-hands", "fire-bolt", "fireball"}) {
		t.Errorf("arid level 5: %v", spells)
	}
	// Another land's spells are never mixed in.
	if slices.Contains(spells, "fog-cloud") || slices.Contains(spells, "web") {
		t.Errorf("mixed lands: %v", spells)
	}
	for name, f := range map[string]*featureBuild{
		"a land before level 3":   circleBuild(t, 2, "arid"),
		"an unknown land":         circleBuild(t, 5, "swamp"),
		"a land without a circle": func() *featureBuild { f := druidBuild(t, 5); f.build.Features.Land = "arid"; return f }(),
		"a Circle on a Cleric": func() *featureBuild {
			f := resourceBuild(t, "cleric", 5, 10)
			f.build.Features.Subclass = CircleOfTheLand
			return f
		}(),
	} {
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
}

func TestLongRestChoosesTheLandAndReplacesAKnownForm(t *testing.T) {
	f := circleBuild(t, 5, "", "wolf", RidingHorseForm)
	sheet := f.sheet()
	entry := "+form=wolf>brown-bear"
	// Brown Bear is Challenge Rating 1: a level 5 Druid knows 1/2 or lower.
	if reason := LongRestChoiceReason(&f.build, sheet, entry); !strings.Contains(reason, "Challenge Rating 1/2") {
		t.Fatalf("a too strong form: %q", reason)
	}
	f = circleBuild(t, 8, "", "wolf", RidingHorseForm)
	sheet = f.sheet()
	if reason := LongRestChoiceReason(&f.build, sheet, entry+longRestLand+"polar"); reason != "" {
		t.Fatalf("a level 8 swap: %q", reason)
	}
	// The preview changes nothing.
	if !slices.Equal(f.build.Features.KnownForms, []string{"wolf", RidingHorseForm}) || f.build.Features.Land != "" {
		t.Fatalf("a probe changed the build: %+v", f.build.Features)
	}
	r, err := FeatureLongRest(&f.build, sheet, entry+longRestLand+"polar", "long", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.build.Features.KnownForms, []string{"brown-bear", RidingHorseForm}) || f.build.Features.Land != "polar" || !strings.Contains(r.Reason, "wolf replaced by brown-bear") || !strings.Contains(r.Reason, "current land is polar") {
		t.Fatalf("rest: %+v %+v", f.build.Features, r)
	}
	if !slices.Contains(r.SourceIDs, wildShapeSource) || !slices.Contains(r.SourceIDs, circleLandSource) {
		t.Errorf("sources: %v", r.SourceIDs)
	}
	// A new land replaces the old one.
	next := f.sheet()
	f.build.Features.LastLongRest = nil
	if _, err := FeatureLongRest(&f.build, next, longRestLand+"tropical", "again", 100000); err != nil || f.build.Features.Land != "tropical" {
		t.Fatalf("a new land: %v %q", err, f.build.Features.Land)
	}
}

func TestLongRestDruidChoicesAreRefusedWhole(t *testing.T) {
	for name, c := range map[string]struct {
		level int
		entry string
		build func(*featureBuild)
	}{
		"a form not known":        {8, "+form=giant-eagle>wolf", nil},
		"an unknown new form":     {8, "+form=wolf>giant-eagle", nil},
		"a form already known":    {8, "+form=wolf>riding-horse", nil},
		"a form from nowhere":     {8, "+form=brown-bear>wolf", nil},
		"a land that is no land":  {8, "+land=swamp", nil},
		"a land without a circle": {8, "+land=arid", func(f *featureBuild) { f.build.Features.Subclass = "" }},
		"a rest stopped early":    {8, "stopped-after-2+land=arid", nil},
		"a misspelled land":       {8, "+land=Arid", nil},
		"land before form":        {8, "+land=arid+form=wolf>brown-bear", nil},
		"two forms":               {8, "+form=wolf>brown-bear+form=riding-horse>wolf", nil},
		"an empty land":           {8, "+land=", nil},
	} {
		f := circleBuild(t, c.level, "", "wolf", RidingHorseForm)
		if c.build != nil {
			c.build(f)
		}
		sheet := f.sheet()
		before := f.build.Features.clone()
		if _, err := FeatureLongRest(&f.build, sheet, c.entry, "long", 0); err == nil {
			t.Errorf("%s: the rest finished", name)
		}
		if !slices.Equal(f.build.Features.KnownForms, before.KnownForms) || f.build.Features.Land != before.Land || f.build.Features.LastLongRest != nil {
			t.Errorf("%s changed the build: %+v", name, f.build.Features)
		}
	}
	// A refused land after a valid form swap leaves the forms as they were.
	f := circleBuild(t, 8, "", "wolf", RidingHorseForm)
	f.build.Features.Subclass = ""
	if _, err := FeatureLongRest(&f.build, f.sheet(), "+form=wolf>brown-bear+land=arid", "long", 0); err == nil || !slices.Equal(f.build.Features.KnownForms, []string{"wolf", RidingHorseForm}) {
		t.Errorf("half applied: %v %v", err, f.build.Features.KnownForms)
	}
	// Another class has neither choice.
	cleric := resourceBuild(t, "cleric", 8, 10)
	if _, err := FeatureLongRest(&cleric.build, cleric.sheet(), "+land=arid", "long", 0); err == nil {
		t.Error("a Cleric chose a land")
	}
}

func TestReplacingTheFormInForceEndsIt(t *testing.T) {
	f := circleBuild(t, 8, "", "wolf", RidingHorseForm)
	if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, "wolf", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := FeatureLongRest(&f.build, f.sheet(), "+form=wolf>brown-bear", "long", 200); err != nil {
		t.Fatal(err)
	}
	if f.build.Features.WildShape != nil {
		t.Errorf("the replaced form stayed: %+v", f.build.Features.WildShape)
	}
	if _, err := f.project(); err != nil {
		t.Errorf("the rested Druid does not project: %v", err)
	}
	// A form that stays is kept.
	g := circleBuild(t, 8, "", "wolf", RidingHorseForm)
	if _, _, _, err := AssumeWildShape(&g.build, g.sheet(), nil, "wolf", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := FeatureLongRest(&g.build, g.sheet(), "+form=riding-horse>brown-bear", "long", 200); err != nil || g.build.Features.WildShape == nil {
		t.Errorf("the form in force was lost: %v", err)
	}
}
