package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestWizardFeatGrantsAtClassLevels(t *testing.T) {
	b := featBuild(t, "wizard", func(b *Build) { b.FeatSelection.Background = ""; b.FeatSelection.Species = "" })
	for _, level := range []int{4, 8, 12, 16} {
		if len(entries(mustFeatSheet(t, b, level-1))) > 0 {
			t.Fatalf("early feat grant at %d", level-1)
		}
		offered := entries(mustFeatSheet(t, b, level))
		prefix := fmt.Sprintf("level-%d/", level)
		for _, choice := range []string{"ability-score-improvement/intelligence+2", "grappler/strength+1"} {
			if !slices.Contains(offered, prefix+choice) {
				t.Fatalf("missing %s%s", prefix, choice)
			}
		}
		if slices.Contains(offered, prefix+"archery") {
			t.Fatal("Fighting Style without training")
		}
		selectFeat(t, b, level, prefix+"ability-score-improvement/intelligence+2")
	}
	if got := mustFeatSheet(t, b, 16).Abilities["intelligence"].Score; got != 18 {
		t.Fatalf("Intelligence %d", got)
	}
}

func TestWizardIncompleteOrForeignChoices(t *testing.T) {
	f := completeProgressionWizard(t, 1)
	groups := wizardLevelChoices(&f.build, 2)
	a, b := groups[0].Options[0], groups[0].Options[1]
	good := "fixed+learn-wizard-spell/" + a + "+learn-wizard-spell/" + b + "+prepare-wizard-spell/" + a + "+scholar/arcana"
	for _, entry := range []string{
		"fixed", good + "+learn-wizard-spell/" + groups[0].Options[2],
		strings.Replace(good, "/"+b+"+", "/"+a+"+", 1),
		strings.Replace(good, "/"+b+"+", "/fireball+", 1),
		strings.Replace(good, "scholar/arcana", "subclass/evoker", 1),
		strings.Replace(good, "prepare-wizard-spell/"+a, "prepare-wizard-spell/"+groups[0].Options[2], 1),
	} {
		if _, err := BindAdvancementChoice(&f.build, 1, good); err != nil {
			t.Fatal(err)
		}
		if _, err := BindAdvancementChoice(&f.build, 1, entry); err == nil || f.build.casterStep != nil {
			t.Fatalf("retained an invalid Wizard step %q", entry)
		}
	}
	if WeaponAttackerClass(f.sheet()) != "" {
		t.Fatal("legacy Wizard gained first-class weapon training")
	}
}

func TestWizardLevelGainsAndSources(t *testing.T) {
	catalogue := wizardCatalogue(t)
	for level := 1; level <= 20; level++ {
		if level <= 5 {
			id := fmt.Sprintf("%slevel/wizard/%d", subclassCatalogue, level)
			index := slices.IndexFunc(catalogue.Records, func(r CharacterRecord) bool { return r.ID == id })
			if index < 0 {
				t.Fatal(id)
			}
			row := catalogue.Records[index]
			if row.Progression.ProficiencyBonus != ProficiencyBonus(level) || !slices.Equal(row.Progression.FeatureRefs, wizardRowFeaturesSources(level)) {
				t.Fatalf("Wizard %d sources differ from catalogue", level)
			}
		}
		if level == 1 {
			continue
		}
		var eligible []string
		for _, spell := range WizardSpellList() {
			if spell.Level == highestSlotLevel(level) {
				eligible = append(eligible, spell.ID)
			}
		}
		pair := eligible[:2]
		if !validWizardGain(nil, pair, level) || validWizardGain(pair, pair, level) || validWizardGain(nil, pair[:1], level) || validWizardGain(nil, append(slices.Clone(pair), "shield"), level) {
			t.Fatalf("Wizard %d did not learn exactly two distinct spells", level)
		}
	}
}

func wizardRowFeaturesSources(level int) []string {
	var features []string
	for _, id := range wizardRowSources(level) {
		if strings.HasPrefix(id, subclassCatalogue+"feature/") {
			features = append(features, id)
		}
	}
	return features
}
