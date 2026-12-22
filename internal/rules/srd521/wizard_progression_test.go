package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func completeProgressionWizard(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "wizard", level, 10)
	f.build.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: ArcaneCastProfile, Entitled: true}}
	if level >= scholarLevelMin {
		f.build.Expertise = []string{"arcana"}
	}
	if level >= subclassLevel {
		f.build.Features.Subclass = Evoker
		for _, spell := range WizardSpellList() {
			if spell.School != "evocation" || spell.Level < 1 || spell.Level > highestSlotLevel(level) || slices.Contains(f.build.Features.Spellbook.Book, spell.ID) {
				continue
			}
			f.build.Features.Spellbook.Book = append(f.build.Features.Spellbook.Book, spell.ID)
			f.build.Features.Spellbook.Savant = append(f.build.Features.Spellbook.Savant, spell.ID)
			if len(f.build.Features.Spellbook.Savant) == evocationSavantCount(level) {
				break
			}
		}
	}
	book := f.build.Features.Spellbook
	pick := func(spellLevel, count int, action bool) []string {
		for _, spell := range WizardSpellList() {
			if spell.Level == spellLevel && !slices.Contains(book.Book, spell.ID) {
				book.Book = append(book.Book, spell.ID)
			}
		}
		return unpreparedBookSpells(book, nil, spellLevel, action)[:count]
	}
	if level >= MasteryLevelMin {
		book.Mastery = append(pick(1, 1, true), pick(2, 1, true)...)
	}
	if level >= SignatureLevelMin {
		book.Signature = pick(SignatureSpellLevel, 2, false)
	}
	if !completeWizardRow(&f.build, level) {
		t.Fatalf("incomplete constructed Wizard %d: %+v", level, f.build)
	}
	return f
}

func wizardEntries(groups []CasterLevelChoice) string {
	var entries []string
	learned, prepared := map[string]bool{}, map[string]bool{}
	for _, group := range groups {
		for _, id := range group.Options {
			keeps := group.Verb == "prepare-wizard-spell" || strings.HasPrefix(group.Verb, "mastery-level-") || group.Verb == "signature-spell"
			if learned[id] || keeps && prepared[id] {
				continue
			}
			entries = append(entries, group.Verb+"/"+id)
			if group.Verb == "learn-wizard-spell" || group.Verb == "learn-savant" || group.Verb == "learn-wizard-cantrip" {
				learned[id] = true
			}
			if keeps {
				prepared[id] = true
			}
			if len(entriesForVerb(entries, group.Verb)) == group.Count {
				break
			}
		}
	}
	return strings.Join(entries, "+")
}

func entriesForVerb(entries []string, verb string) []string {
	return slices.DeleteFunc(slices.Clone(entries), func(entry string) bool { return !strings.HasPrefix(entry, verb+"/") })
}

func TestWizardProgressionRows(t *testing.T) {
	for from := 1; from < 20; from++ {
		t.Run(fmt.Sprintf("from level %d", from), func(t *testing.T) {
			f := completeProgressionWizard(t, from)
			f.xp = clericLevelXP[from+1]
			groups := wizardLevelChoices(&f.build, from+1)
			entry := wizardEntries(groups)
			if err := bindWizardStep(&f.build, from, strings.Split(entry, "+")); err != nil {
				t.Fatal(err)
			}
			next := f.build.casterStep.after
			if !completeWizardRow(next, from+1) || len(next.Features.Spellbook.Prepared) != WizardPreparedCount(from+1) {
				t.Fatalf("incomplete proposed Wizard %d: %+v", from+1, next)
			}
			if from+1 == 5 && len(next.Features.Spellbook.Savant) != 3 {
				t.Fatalf("level 5 Savant records = %d, want 3", len(next.Features.Spellbook.Savant))
			}
			if from+1 == 4 && !strings.Contains(f.build.CasterSummary(), chooseFeatAfter) {
				t.Fatal("level 4 summary must say a feat follows")
			}
		})
	}
}

func TestWizardProgressionAllowsPreparingNewlyLearnedSpell(t *testing.T) {
	f := completeProgressionWizard(t, 1)
	groups := wizardLevelChoices(&f.build, 2)
	learn := groups[0].Options[0]
	entries := []string{"learn-wizard-spell/" + learn, "learn-wizard-spell/" + groups[0].Options[1], "prepare-wizard-spell/" + learn, "scholar/arcana"}
	if err := bindWizardStep(&f.build, 1, entries); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.build.casterStep.after.Features.Spellbook.Prepared, learn) {
		t.Fatal("newly learned spell was not prepared")
	}
}

func TestEvocationSavantAppendsOneAtANewWizardSlotLevel(t *testing.T) {
	g := wizardAt(t, 5)
	g.build.Features.Subclass = Evoker
	book := g.build.Features.Spellbook
	var eligible []string
	for _, spell := range WizardSpellList() {
		if spell.School == "evocation" && spell.Level > 0 && spell.Level <= 3 && !slices.Contains(book.Book, spell.ID) {
			eligible = append(eligible, spell.ID)
		}
	}
	book.Savant = append(book.Savant, eligible[:2]...)
	book.Book = append(book.Book, eligible[:2]...)
	if err := ChooseEvocationSavant(&g.build, 5, eligible[2:3]); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(book.Savant, eligible[:3]) || !slices.Contains(book.Book, eligible[2]) {
		t.Fatalf("Savant records %v, book %v", book.Savant, book.Book)
	}
	if err := ChooseEvocationSavant(&g.build, 6, []string{eligible[3]}); err == nil {
		t.Fatal("accepted Savant spell without a new Wizard slot level")
	}
}
