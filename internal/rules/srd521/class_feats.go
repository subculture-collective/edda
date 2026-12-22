package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Feats from class levels (SRD 5.2.1 PDF pp. 28-88; adapted, see
// Attribution). A class record gains one feat at each Ability Score
// Improvement level and at level 19. The choice stays open after the level is
// saved. A chosen feat is saved with its grant, and its score increases and
// skills are saved in the build's own abilities and skills, so every reader of
// the build sees them.

// ClassFeats are the feats a class record chose for its levels.
type ClassFeats struct {
	Feats []SelectedFeat `json:"feats,omitempty"`
	// FateSpent says Boon of Fate's Improve Fate is spent (boon_fate.go).
	FateSpent bool `json:"fate_spent,omitempty"`
}

// classFeats is where a single-class record saves its feats, or nil.
func classFeats(b *Build) *ClassFeats {
	switch {
	case b == nil || b.Multiclass != nil || b.FeatSelection != nil:
		return nil
	case b.Features != nil:
		return &b.Features.ClassFeats
	case b.Monk != nil:
		return &b.Monk.ClassFeats
	}
	return nil
}

// savedFeats are the feats of the feat fixture or of a class record.
func savedFeats(b *Build) []SelectedFeat {
	if b != nil && b.FeatSelection != nil {
		return b.FeatSelection.Feats
	}
	if record := classFeats(b); record != nil {
		return record.Feats
	}
	return nil
}

// fateSpent is where the build saves Improve Fate's spent use, or nil.
func fateSpent(b *Build) *bool {
	if b != nil && b.FeatSelection != nil {
		return &b.FeatSelection.FateSpent
	}
	if record := classFeats(b); record != nil {
		return &record.FateSpent
	}
	return nil
}

// FateSpent reports a spent Improve Fate use that rolling Initiative regains.
func FateSpent(b *Build) bool {
	spent := fateSpent(b)
	return spent != nil && *spent
}

// scoreLimit is the highest score a build may save: 30 with an Epic Boon.
func scoreLimit(b *Build) int {
	for _, saved := range savedFeats(b) {
		if f, ok := featByID(saved.Feat); ok && f.category == FeatEpicBoon && classFeats(b) != nil {
			return f.cap
		}
	}
	return 20
}

// classFeatState validates the saved feats in the order they were chosen and
// returns the state the next choice reads.
func classFeatState(b *Build, level int) (featState, error) {
	record := classFeats(b)
	s := featState{class: b.Class, level: level, scores: maps.Clone(b.Abilities), proficient: map[string]bool{}, classRecord: true}
	if s.scores == nil {
		s.scores = map[string]int{}
	}
	for _, skill := range b.Skills {
		s.proficient[skill] = true
	}
	for _, tool := range classTraitTable[b.Class].tools {
		s.proficient[tool] = true
	}
	if b.Features != nil {
		for _, skill := range b.Features.LoreSkills {
			s.proficient[skill] = true
		}
		for _, invocation := range b.Features.Invocations {
			if id, proficiencies := lessonFeat(invocation); id != "" {
				s.taken = append(s.taken, SelectedFeat{Feat: id})
				for _, p := range proficiencies {
					s.proficient[p] = true
				}
			}
		}
	}
	// Start from the build before its feats, then add each one again.
	for _, saved := range record.Feats {
		for ability, n := range saved.Increases {
			s.scores[ability] -= n
		}
		for _, p := range saved.Proficiencies {
			if isSkilledSkill(p) && !slices.Contains(b.Skills, p) {
				return featState{}, fmt.Errorf("invalid saved feat: Skilled's %s is missing", p)
			}
			s.proficient[p] = false
		}
	}
	grants := classLevelFeatGrants(b.Class, level)
	for _, saved := range record.Feats {
		if _, _, err := s.choose(grants, saved); err != nil {
			return featState{}, fmt.Errorf("invalid saved feat: %w", err)
		}
		s.apply(saved)
	}
	return s, nil
}

// projectClassFeats lists the feats a class record holds or may choose now and
// adds their effects.
func projectClassFeats(sheet *CharacterSheet, b *Build, level int) error {
	record := classFeats(b)
	if record == nil {
		return nil
	}
	state, err := classFeatState(b, level)
	if err != nil {
		return err
	}
	projectFeatGrants(sheet, state, classLevelFeatGrants(b.Class, level), record.Feats, &FeatSelectionFixture{})
	return applyFeatBenefits(sheet, record.Feats, record.FateSpent)
}

// SaveClassFeat records a chosen feat with its score increases and skills on
// the class record.
func SaveClassFeat(b *Build, chosen SelectedFeat) error {
	record := classFeats(b)
	if record == nil {
		return fmt.Errorf("no class record holds this feat")
	}
	record.Feats = append(slices.Clone(record.Feats), chosen)
	abilities := maps.Clone(b.Abilities)
	for ability, n := range chosen.Increases {
		abilities[ability] += n
	}
	b.Abilities = abilities
	skills := slices.Clone(b.Skills)
	for _, p := range chosen.Proficiencies {
		if isSkilledSkill(p) {
			skills = append(skills, p)
		}
	}
	b.Skills = skills
	return nil
}

// featHitPoints is the maximum Hit Points of b at a Constitution score.
func featHitPoints(b *Build, level, constitution int) (int, error) {
	if b.Features != nil && b.Features.BarbarianChoices != nil && level == 20 {
		constitution = primalChampion("constitution", constitution)
	}
	class := featClasses(b.Class)
	value, err := classFixture{class: b.Class, label: class.label, hitDie: class.hitDie, perLevel: class.perLevel}.maxHP(b, level, abilityModifier(constitution))
	return value.Value, err
}

// storedFeats reads the saved feats of an entitled fixture or class record
// from a character's stats.
func storedFeats(stats []byte) []SelectedFeat {
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil {
		return nil
	}
	b := &envelope.Build
	switch {
	case b.FeatSelection != nil && (b.FeatSelection.Profile != FeatSelectionFixtureProfile || !b.FeatSelection.Entitled),
		b.Features != nil && (b.Features.Profile != FeatureFixtureProfile || !b.Features.Entitled),
		b.Monk != nil && (b.Monk.Profile != MonkFixtureProfile || !b.Monk.Entitled):
		return nil
	}
	return savedFeats(b)
}
