package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #1178 and #1220: a later-class Sorcerer is a bounded, source-backed
// projection. It uses the total character row for XP/PB and its own class row
// for choices, Hit Die and slots.
func TestSorcererMulticlassEntryRecordsOwnChoices(t *testing.T) {
	b := multiclassBuild("sorcerer", ClassLevel{"fighter", 4})
	sheet, err := projectMulticlass(b, 4, 36, 6500)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Advance(&b, sheet, 4, "fixed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Entered != "sorcerer" || r.ClassLevel != 1 || r.HPGain != 6 || r.LevelAfter != 5 || !strings.Contains(r.SorcererChoices, "Fire Bolt") {
		t.Fatalf("entry receipt=%+v", r)
	}
	after, err := projectMulticlass(b, 5, 42, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if after.Proficiency.Value != 3 || !slices.Equal(slotsOf(after), []int{2}) || resourceMax(after, "hit-dice-d6") != 1 {
		t.Fatalf("entry projection=%+v", after)
	}
	for _, id := range slices.Concat(b.Multiclass.Enter.SorcererCantrips, b.Multiclass.Enter.SorcererSpells) {
		if cap, ok := capability(after, "prepared-spell-sorcerer-"+id); !ok || cap.Playable {
			t.Fatalf("entry choice %s=%+v", id, cap)
		}
	}
}

// #1221 raises Fighter 4/Sorcerer 1 exactly once. The new Sorcerer row has
// four prepared spells and the two distinct Metamagic choices it introduces.
func TestSorcererMulticlassLevelTwoUsesOwnRow(t *testing.T) {
	b := multiclassBuild("sorcerer", ClassLevel{"fighter", 4}, ClassLevel{"sorcerer", 1})
	b.HitDice = 5
	b.Multiclass.Enter.SorcererCantrips = []string{"fire-bolt", "chill-touch", "acid-splash", "ray-of-frost"}
	b.Multiclass.Enter.SorcererSpells = []string{"burning-hands", "magic-missile", "shield", "sleep"}
	b.Multiclass.Enter.Metamagic = []string{"careful-spell", "subtle-spell"}
	sheet, err := projectMulticlass(b, 5, 42, 14000)
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := SupportedTransition(&b, sheet, 5)
	if !ok || !tr.Raise || tr.Entry || tr.ClassLevel != 2 || tr.XP() != 14000 || !slices.Contains(tr.SourceIDs(), metamagicSource) {
		t.Fatalf("transition=%+v available=%v", tr, ok)
	}
	r, err := Advance(&b, sheet, 5, "fixed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Raised != "sorcerer" || r.ClassLevel != 2 || r.HPGain != 6 || r.LevelAfter != 6 || !strings.Contains(r.SorcererChoices, "subtle-spell") {
		t.Fatalf("raise receipt=%+v", r)
	}
	after, err := projectMulticlass(b, 6, 48, 14000)
	if err != nil {
		t.Fatal(err)
	}
	if after.Proficiency.Value != 3 || !slices.Equal(slotsOf(after), []int{3}) {
		t.Fatalf("raise projection=%+v", after)
	}
	if cap, ok := capability(after, FeatureMetamagic); !ok || cap.Playable || !strings.Contains(cap.Label, "careful-spell") {
		t.Fatalf("Metamagic=%+v", cap)
	}
	if _, ok := SupportedTransition(&b, after, 6); ok {
		t.Fatal("raised twice")
	}
}

func TestSorcererMulticlassEntryRejectsIncompleteOrForgedChoices(t *testing.T) {
	for name, mutate := range map[string]func(*MulticlassEntry){
		"three cantrips":   func(e *MulticlassEntry) { e.SorcererCantrips = e.SorcererCantrips[:3] },
		"off-list spell":   func(e *MulticlassEntry) { e.SorcererSpells[1] = BlessSpell },
		"cantrip as spell": func(e *MulticlassEntry) { e.SorcererSpells[1] = "fire-bolt" },
		"Metamagic at one": func(e *MulticlassEntry) { e.Metamagic = []string{"subtle-spell"} },
	} {
		t.Run(name, func(t *testing.T) {
			b := multiclassBuild("sorcerer", ClassLevel{"fighter", 4})
			mutate(&b.Multiclass.Enter)
			if _, err := projectMulticlass(b, 4, 36, 6500); err == nil {
				t.Fatal("forged choices projected")
			}
		})
	}

	b := multiclassBuild("sorcerer", ClassLevel{"fighter", 4}, ClassLevel{"sorcerer", 1})
	b.HitDice = 5
	b.Multiclass.Enter.SorcererCantrips = []string{"fire-bolt", "chill-touch", "acid-splash", "ray-of-frost"}
	b.Multiclass.Enter.SorcererSpells = []string{"burning-hands", "magic-missile", "shield", "sleep"}
	b.Multiclass.Enter.Metamagic = []string{"subtle-spell", "subtle-spell"}
	if _, err := projectMulticlass(b, 5, 42, 14000); err == nil {
		t.Fatal("duplicate Metamagic projected")
	}
}

func TestSorcererMulticlassRequiresCompleteChoicesBeforeAdvancing(t *testing.T) {
	b := multiclassBuild("sorcerer", ClassLevel{"fighter", 4}, ClassLevel{"sorcerer", 1})
	sheet, err := projectMulticlass(b, 5, 42, 14000)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := SupportedTransition(&b, sheet, 5); ok {
		t.Fatal("raised Sorcerer without a selection record")
	}
	e := &b.Multiclass.Enter
	e.SorcererCantrips = []string{"fire-bolt", "chill-touch", "acid-splash", "ray-of-frost"}
	e.SorcererSpells = []string{"burning-hands", "magic-missile", "shield", "sleep"}
	if _, err := projectMulticlass(b, 5, 42, 14000); err == nil {
		t.Fatal("missing both Metamagic options")
	}
	e.Metamagic = []string{"subtle-spell", "careful-spell"}
	e.Skill = "perception"
	if _, err := projectMulticlass(b, 5, 42, 14000); err == nil {
		t.Fatal("later entry granted a skill")
	}
	e.Skill = ""
	e.SorcererSpells[2] = "fireball"
	if _, err := projectMulticlass(b, 5, 42, 14000); err == nil {
		t.Fatal("used total level for preparation")
	}
}
