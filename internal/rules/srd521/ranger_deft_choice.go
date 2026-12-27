package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const ChooseRangerDeft = "ranger-deft-choice"

// Isolated feature fixtures contain no composed origin or multiclass record.
// Common is their creation-table baseline; the two new language names stay
// on the Deft Explorer owner, separate from any later class language grants.
func deftChoiceLanguages() []string {
	return append(slices.Clone(StandardLanguages[1:]), RareLanguages...)
}
func DeftChoiceOptions(b *Build, sheet *CharacterSheet) []string {
	if b == nil || sheet == nil || !IsClassFeatureFixture(sheet) || b.Class != "ranger" || b.Features == nil || !b.Features.Entitled || b.Features.Profile != FeatureFixtureProfile || len(b.Expertise) != 0 || len(b.Features.DeftLanguages) != 0 || fixtureClassLevel(sheet, "ranger") < 2 {
		return nil
	}
	var options []string
	for _, skill := range b.Skills {
		if _, ok := skillAbilities[skill]; ok && !b.expert(skill) {
			options = append(options, "skill/"+skill)
		}
	}
	if len(options) == 0 {
		return nil
	}
	for _, lang := range deftChoiceLanguages() {
		options = append(options, languageEntry(lang))
	}
	return options
}
func ResolveRangerDeftChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	if len(DeftChoiceOptions(b, sheet)) == 0 {
		return nil, nil, fmt.Errorf("No Deft Explorer choice is open for this Ranger")
	}
	parts := strings.Split(entry, "/")
	if len(parts) != 4 || parts[0] != "deft-explorer" {
		return nil, nil, fmt.Errorf("Choose one proficient skill and two distinct languages")
	}
	var languages []string
	for _, part := range parts[2:] {
		i := slices.IndexFunc(deftChoiceLanguages(), func(name string) bool { return languageEntry(name) == part })
		if i < 0 {
			return nil, nil, fmt.Errorf("Choose languages from the creation tables")
		}
		languages = append(languages, deftChoiceLanguages()[i])
	}
	next := *b
	f := b.Features.clone()
	next.Features = &f
	next.Expertise = slices.Clone(b.Expertise)
	level := fixtureClassLevel(sheet, "ranger")
	if err := ChooseDeftExplorerExpertise(&next, level, parts[1]); err != nil {
		return nil, nil, err
	}
	if _, err := ChooseDeftExplorerLanguages(&next, level, languages, []string{"Common"}); err != nil {
		return nil, nil, err
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseRangerDeft, Class: "ranger", ClassLevel: level, Choice: entry, Name: "Deft Explorer", SourceIDs: []string{deftExplorerSource, languageTableSource}, Reason: "Deft Explorer: Expertise in " + parts[1] + "; languages " + strings.Join(languages, ", ")}, &next, nil
}
