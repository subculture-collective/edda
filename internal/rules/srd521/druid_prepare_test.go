package srd521

import (
	"slices"
	"testing"
)

// #638: a Druid chooses its cantrips and prepared spells within its table's
// counts (2, 3 at level 4 and 4 at level 10 cantrips; 4 at level 1 to 22 at
// level 20 prepared spells). One cantrip may be replaced for each Druid level,
// and a completed Long Rest allows replacing any prepared spell. Circle spells
// are always prepared, outside both counts.
func TestDruidChoicesFollowTheCountsAndTheRest(t *testing.T) {
	g := druidCaster(resourceBuild(t, "druid", 3, 10), GuidanceSpell, ResistanceSpell, CureWoundsSpell, DetectMagicID)
	b := g.fresh()
	apply := ApplyDruidChoice

	// Two cantrips are the table's count at level 3: a third waits for level 4.
	if _, _, err := apply(&b, 3, "learn-druid-cantrip/produce-flame"); err == nil {
		t.Error("a third cantrip at level 3")
	}
	next, c, err := apply(&b, 4, "learn-druid-cantrip/produce-flame")
	if err != nil || !slices.Equal(c.Added, []string{"produce-flame"}) || len(next.Casting.SpellCohort.Spells) != 5 || len(b.Casting.SpellCohort.Spells) != 4 {
		t.Fatalf("learn-druid-cantrip: %+v %v", c, err)
	}
	// Prepared spells: 6 at level 3, each of a level with a slot (1 and 2).
	for entry, ok := range map[string]bool{
		"learn-druid-spell/" + AidSpell:             true,
		"learn-druid-spell/" + RevivifySpell:        false, // not on the list, and a level 3 slot
		"learn-druid-spell/" + FireballSpell:        false, // not a Druid spell
		"learn-druid-spell/" + SacredFlameSpell:     false, // not a Druid spell, a cantrip
		"learn-druid-spell/" + CureWoundsSpell:      false, // already prepared
		"learn-druid-spell/guidance":                false, // a cantrip
		"learn-druid-cantrip/" + CureWoundsSpell:    false, // not a cantrip
		"learn-druid-cantrip/" + GuidanceSpell:      false, // already prepared
		"learn-druid-cantrip/":                      false,
		"learn-druid-cantrip/a/b":                   false,
		"learn-cantrip/" + GuidanceSpell:            false, // the Cleric's verb
		"swap-druid-cantrip/" + GuidanceSpell:       false,
		"prepare-druid-spells/" + CureWoundsSpell:   false, // no Long Rest
		"swap-druid-cantrip/" + GuidanceSpell + "/": false,
	} {
		if _, _, err := apply(&b, 3, entry); (err == nil) != ok {
			t.Errorf("%s: %v", entry, err)
		}
	}
	// One cantrip may be replaced for each Druid level.
	swapped, c, err := apply(&b, 3, "swap-druid-cantrip/"+GuidanceSpell+"/produce-flame")
	if err != nil || !slices.Equal(c.Removed, []string{GuidanceSpell}) || !slices.Contains(swapped.Casting.SpellCohort.Spells, "produce-flame") || swapped.Features.DruidCantripReplacedAt != 3 {
		t.Fatalf("swap-druid-cantrip: %+v %v", c, err)
	}
	if _, _, err := apply(swapped, 3, "swap-druid-cantrip/"+ResistanceSpell+"/poison-spray"); err == nil {
		t.Error("a second replacement at the same level")
	}
	if _, _, err := apply(swapped, 4, "swap-druid-cantrip/"+ResistanceSpell+"/poison-spray"); err != nil {
		t.Errorf("a replacement at the next level: %v", err)
	}
	for _, entry := range []string{"swap-druid-cantrip/" + CureWoundsSpell + "/poison-spray", "swap-druid-cantrip/" + GuidanceSpell + "/" + GuidanceSpell, "swap-druid-cantrip/poison-spray/" + ResistanceSpell, "swap-druid-cantrip/" + GuidanceSpell + "/" + CureWoundsSpell} {
		if _, _, err := apply(&b, 3, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}

	// Replacing prepared spells needs a completed Long Rest after the last
	// replacement, replaces any number at once and keeps the cantrips.
	rest := 500
	g.build.Features.LastLongRest = &rest
	b = g.fresh()
	full := "prepare-druid-spells/" + AidSpell + "," + DetectMagicID + ",healing-word"
	prepared, c, err := apply(&b, 3, full)
	if err != nil || !slices.Equal(c.Added, []string{AidSpell, "healing-word"}) || !slices.Equal(c.Removed, []string{CureWoundsSpell}) || prepared.Features.DruidPreparedRest == nil || *prepared.Features.DruidPreparedRest != 500 {
		t.Fatalf("prepare-druid-spells: %+v %v", c, err)
	}
	if !slices.Contains(prepared.Casting.SpellCohort.Spells, GuidanceSpell) || slices.Contains(prepared.Casting.SpellCohort.Spells, CureWoundsSpell) {
		t.Fatalf("spells after: %v", prepared.Casting.SpellCohort.Spells)
	}
	// Once for the rest, and not again until another one completes.
	if _, _, err := apply(prepared, 3, "prepare-druid-spells/"+CureWoundsSpell); err == nil {
		t.Error("a second preparation for the same Long Rest")
	}
	later := 900
	prepared.Features.LastLongRest = &later
	if _, _, err := apply(prepared, 3, "prepare-druid-spells/"+CureWoundsSpell); err != nil {
		t.Errorf("a preparation after the next Long Rest: %v", err)
	}
	for _, entry := range []string{
		"prepare-druid-spells/" + AidSpell + "," + AidSpell,
		"prepare-druid-spells/" + RevivifySpell,
		"prepare-druid-spells/" + FireballSpell,
		"prepare-druid-spells/guidance",
		"prepare-druid-spells/" + CureWoundsSpell + "," + DetectMagicID + "," + AidSpell + ",healing-word,goodberry,entangle,faerie-fire",
		"prepare-druid-spells/" + CureWoundsSpell + "," + DetectMagicID, // no change in the leveled list
		"prepare-druid-spells/,",
	} {
		b = g.fresh()
		if _, _, err := apply(&b, 3, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}
	// A Circle spell is already prepared and outside both counts: it is never
	// learned.
	circle := druidCaster(resourceBuild(t, "druid", 5, 10), CureWoundsSpell)
	circle.build.Features.Subclass = CircleOfTheLand
	circle.build.Features.Land = "arid"
	cb := circle.fresh()
	if always := druidAlwaysPrepared(&cb, 5); len(always) == 0 {
		t.Fatal("the land gives spells")
	} else if _, _, err := apply(&cb, 5, "learn-druid-spell/"+always[0]); err == nil {
		t.Error("learned a Circle spell")
	}
	// Another class, an unentitled Druid or a missing level gets nothing.
	other := clericCaster(resourceBuild(t, "cleric", 3, 10), CureWoundsSpell)
	ob := other.fresh()
	if _, _, err := apply(&ob, 3, "learn-druid-spell/"+AidSpell); err == nil {
		t.Error("a Cleric chose a Druid spell")
	}
	if _, _, err := apply(&b, 0, "learn-druid-spell/"+AidSpell); err == nil {
		t.Error("level 0")
	}
}

// A saved replacement record is unreadable for a class that has none, or past
// what the Druid reached.
func TestDruidPreparationRecordsAreValidated(t *testing.T) {
	rest := 500
	for name, edit := range map[string]func(*featureBuild){
		"a replacement level past the Druid's": func(g *featureBuild) { g.build.Features.DruidCantripReplacedAt = 4 },
		"a negative replacement level":         func(g *featureBuild) { g.build.Features.DruidCantripReplacedAt = -1 },
		"a preparation with no Long Rest":      func(g *featureBuild) { g.build.Features.DruidPreparedRest = &rest },
		"a preparation after the last rest": func(g *featureBuild) {
			earlier := 100
			g.build.Features.LastLongRest, g.build.Features.DruidPreparedRest = &earlier, &rest
		},
	} {
		g := druidCaster(resourceBuild(t, "druid", 3, 10), GuidanceSpell)
		edit(g)
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	// Only a Druid has the record.
	g := resourceBuild(t, "fighter", 3, 10)
	g.build.Features.DruidCantripReplacedAt = 1
	if _, err := g.project(); err == nil {
		t.Error("a Fighter with a Druid replacement record projected")
	}
	g = druidCaster(resourceBuild(t, "druid", 3, 10), GuidanceSpell)
	g.build.Features.LastLongRest, g.build.Features.DruidCantripReplacedAt = &rest, 3
	if _, err := g.project(); err != nil {
		t.Errorf("a valid record: %v", err)
	}
}

// ResolveDruidChoice describes the choice without writing it.
func TestResolveDruidChoicePreview(t *testing.T) {
	g := druidCaster(resourceBuild(t, "druid", 4, 10), GuidanceSpell, ResistanceSpell, CureWoundsSpell)
	b := g.fresh()
	sheet := g.sheet()
	receipt, next, err := ResolveDruidChoice(&b, sheet, "learn-druid-cantrip/produce-flame")
	if err != nil || receipt.Kind != ChooseDruid || receipt.Class != "druid" || receipt.ClassLevel != 4 || receipt.Druid == nil || len(receipt.Druid.Added) != 1 || len(next.Casting.SpellCohort.Spells) != 4 || len(b.Casting.SpellCohort.Spells) != 3 {
		t.Fatalf("preview: %+v %v", receipt, err)
	}
	if !IsCreationChoice(ChooseDruid) {
		t.Fatal("the Druid choice is a creation choice")
	}
}
