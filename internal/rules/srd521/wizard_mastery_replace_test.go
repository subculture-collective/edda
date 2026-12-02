package srd521

import (
	"slices"
	"testing"
)

// masteryWizard is a level 18 Wizard with Spell Mastery chosen, and the Action
// spells of levels 1 and 2 it can swap between, all in its book and none
// prepared.
func masteryWizard(t *testing.T) (g *featureBuild, one, one2, two, two2 string) {
	t.Helper()
	g = wizardAt(t, 18)
	b := g.build.Features.Spellbook
	var ones, twos []string
	for _, s := range WizardSpellList() {
		if s.CastingTime != "action" || s.Ritual {
			continue
		}
		switch {
		case s.Level == 1 && len(ones) < 2:
			ones = append(ones, s.ID)
		case s.Level == 2 && len(twos) < 2:
			twos = append(twos, s.ID)
		}
	}
	if len(ones) != 2 || len(twos) != 2 {
		t.Fatalf("the list lacks Action spells: %v %v", ones, twos)
	}
	for _, id := range append(slices.Clone(ones), twos...) {
		if !slices.Contains(b.Book, id) {
			b.Book = append(b.Book, id)
		}
	}
	b.Prepared = slices.DeleteFunc(b.Prepared, func(id string) bool { return slices.Contains(append(slices.Clone(ones), twos...), id) })
	if err := ChooseSpellMastery(&g.build, 18, ones[0], twos[0]); err != nil {
		t.Fatal(err)
	}
	return g, ones[0], ones[1], twos[0], twos[1]
}

func TestLongRestMasteryEntryParsesOnlyItsCanonicalSpelling(t *testing.T) {
	for entry, want := range map[string]LongRestChoices{
		"+mastery=a>b":                         {MasteryDrop: "a", MasteryAdd: "b"},
		"resumed-2+mastery=a>b":                {MasteryDrop: "a", MasteryAdd: "b"},
		"+prepare=x,y+cantrip=c>d+mastery=a>b": {Prepare: []string{"x", "y"}, Drop: "c", Add: "d", MasteryDrop: "a", MasteryAdd: "b"},
	} {
		if _, c, ok := ParseLongRestChoices(entry); !ok || !slices.Equal(c.Prepare, want.Prepare) || c.Drop != want.Drop || c.Add != want.Add || c.MasteryDrop != want.MasteryDrop || c.MasteryAdd != want.MasteryAdd || LongRestEntry("", c) != entry[len(entry)-len(LongRestEntry("", c)):] {
			t.Errorf("%q: %+v %v", entry, c, ok)
		}
	}
	// A second swap, a missing side, a wrong order and a stopped rest are not entries.
	for _, entry := range []string{"+mastery=a>b+mastery=c>d", "+mastery=a", "+mastery=>b", "+mastery=a>", "+mastery=a>b+cantrip=c>d", "+mastery=a>b+prepare=x", "stopped-after-4+mastery=a>b"} {
		if _, _, ok := ParseLongRestChoices(entry); ok {
			t.Errorf("%q parsed", entry)
		}
	}
}

// One Mastery spell is replaced by a different book spell of its own level.
func TestLongRestReplacesOneSpellMasterySpell(t *testing.T) {
	g, one, one2, two, two2 := masteryWizard(t)
	b := g.build.Features.Spellbook
	entry := LongRestEntry("", LongRestChoices{MasteryDrop: one, MasteryAdd: one2})
	if reason := LongRestChoiceReason(&g.build, g.sheet(), entry); reason != "" {
		t.Fatalf("preview: %s", reason)
	}
	if !slices.Equal(b.Mastery, []string{one, two}) {
		t.Fatal("the preview changed the Mastery spells")
	}
	r, err := longRest(t, g, entry, 100000)
	if err != nil || !slices.Equal(b.Mastery, []string{one2, two}) || r.Recharge == nil || r.Recharge.Event != LongRestCompleted || !slices.Contains(r.SourceIDs, wizardSpellcastingSource) {
		t.Fatalf("%v %v %+v", err, b.Mastery, r)
	}
	if err := validateWizardSpellbook(18, g.build.Features.Subclass, b); err != nil {
		t.Errorf("saved: %v", err)
	}
	// The level 2 spell swaps the same way, and the pair stays one of each level.
	h, _, _, two, two2 := func() (*featureBuild, string, string, string, string) { return masteryWizard(t) }()
	if _, err := longRest(t, h, LongRestEntry("", LongRestChoices{MasteryDrop: two, MasteryAdd: two2}), 100000); err != nil || h.build.Features.Spellbook.Mastery[1] != two2 {
		t.Fatalf("level 2 swap: %v %v", err, h.build.Features.Spellbook.Mastery)
	}
	_ = two2
}

func TestSpellMasteryReplacementNegatives(t *testing.T) {
	_, one, one2, two, two2 := masteryWizard(t)
	var bonus, outsider string
	for _, s := range WizardSpellList() {
		if s.Level == 1 && s.CastingTime == "bonus-action" && bonus == "" {
			bonus = s.ID
		}
		if s.Level == 1 && s.CastingTime == "action" && s.ID != one && s.ID != one2 && outsider == "" {
			outsider = s.ID
		}
	}
	for reason, c := range map[string]LongRestChoices{
		"a level 2 spell for the level 1 one": {MasteryDrop: one, MasteryAdd: two2},
		"a level 1 spell for the level 2 one": {MasteryDrop: two, MasteryAdd: one2},
		"a spell that is not Mastery":         {MasteryDrop: one2, MasteryAdd: one},
		"the same spell":                      {MasteryDrop: one, MasteryAdd: one},
		"a spell not in the book":             {MasteryDrop: one, MasteryAdd: outsider},
		"a Bonus Action spell":                {MasteryDrop: one, MasteryAdd: bonus},
		"a foreign list spell":                {MasteryDrop: one, MasteryAdd: "phantasmal-force"},
	} {
		g, _, _, _, _ := masteryWizard(t)
		b := g.build.Features.Spellbook
		// Only the book of this rest's wizard holds the spells it was given.
		for _, id := range []string{one, one2, two, two2} {
			if !slices.Contains(b.Book, id) {
				b.Book = append(b.Book, id)
			}
		}
		entry := LongRestEntry("", c)
		before, hd := slices.Clone(b.Mastery), g.build.HitDice
		if _, err := longRest(t, g, entry, 100000); err == nil || !slices.Equal(b.Mastery, before) || g.build.Features.LastLongRest != nil || g.build.HitDice != hd {
			t.Errorf("%s: %v mastery %v", reason, err, b.Mastery)
		}
		if LongRestChoiceReason(&g.build, g.sheet(), entry) == "" {
			t.Errorf("%s has no preview reason", reason)
		}
	}
	// A prepared spell can't also be Mastery.
	g, one, one2, _, _ := masteryWizard(t)
	g.build.Features.Spellbook.Prepared = append(g.build.Features.Spellbook.Prepared, one2)
	if _, err := longRest(t, g, LongRestEntry("", LongRestChoices{MasteryDrop: one, MasteryAdd: one2}), 100000); err == nil {
		t.Error("a prepared spell became Mastery")
	}
	// A Short Rest, a rest stopped early, a Wizard below 18 and no study at all
	// swap nothing.
	g, one, one2, _, _ = masteryWizard(t)
	if _, err := shortRest(t, g, "+mastery="+one+">"+one2); err == nil {
		t.Error("a Short Rest replaced Mastery")
	}
	if _, err := longRest(t, g, "stopped-after-4+mastery="+one+">"+one2, 100000); err == nil {
		t.Error("a stopped rest replaced Mastery")
	}
	low := wizardAt(t, 17)
	if err := ReplaceSpellMastery(&low.build, 17, one, one2); err == nil {
		t.Error("a level 17 Wizard replaced Mastery")
	}
	none := wizardAt(t, 18)
	if err := ReplaceSpellMastery(&none.build, 18, one, one2); err == nil {
		t.Error("replaced a Mastery spell never chosen")
	}
	if err := ReplaceSpellMastery(&sorcerer(t, 18, 10).build, 18, one, one2); err == nil {
		t.Error("a Sorcerer replaced Mastery")
	}
}
