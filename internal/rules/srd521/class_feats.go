package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Feats from class levels (SRD 5.2.1 PDF pp. 28-88; adapted, see
// Attribution). A class record gains one feat at each Ability Score
// Improvement level and at level 19. The choice stays open after the level is
// saved. A chosen feat is saved with its grant, and its score increases and
// skills are saved in the build's own abilities and skills, so every reader of
// the build sees them.
//
// The character's background gives an Origin feat before any level does
// (PDF p. 83). Alert and Savage Attacker need no choice, so a character has
// them whether or not the feat is saved; Magic Initiate is an open choice.

// ClassFeats are the feats a class record has from its background and levels.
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

// recordBackground is the SRD background a character's stats name, or "". The
// class record itself doesn't hold it.
func recordBackground(stats []byte, class string) string {
	var saved map[string]json.RawMessage
	if json.Unmarshal(stats, &saved) != nil {
		return ""
	}
	var creation struct {
		Background string `json:"background"`
	}
	var admission struct {
		Class ClassOrigin `json:"class"`
	}
	_ = json.Unmarshal(saved["srd521_creation"], &creation)
	_ = json.Unmarshal(saved["srd521_"+class+"_admission"], &admission)
	for _, name := range []string{creation.Background, admission.Class.Background} {
		if id := strings.ToLower(name); originBackgrounds[id].feat != "" {
			return id
		}
	}
	return ""
}

// GrantBackgroundFeat saves the background's Origin feat on a new class
// record when the feat needs no choice.
func (c *ClassFeats) GrantBackgroundFeat(background string) {
	if grant, ok := backgroundFeatGrant(background); ok && grant.Feat != magicInitiateFeat {
		c.Feats = append(c.Feats, SelectedFeat{Grant: grant.ID, Feat: grant.Feat})
	}
}

// classRecordGrants are the feats a class record's background, lesson and levels give, and those
// that a Wish put in place of another one.
func classRecordGrants(b *Build, level int, background string) []FeatGrant {
	b, level = b.entire(level)
	var grants []FeatGrant
	if grant, ok := backgroundFeatGrant(background); ok {
		grants = append(grants, grant)
	}
	if grant, ok := lessonGrant(b); ok {
		grants = append(grants, grant)
	}
	for i, l := range b.Levels(level) {
		for _, grant := range classLevelFeatGrants(l.Class, l.Level) {
			if i > 0 {
				grant.ID = l.Class + "-" + grant.ID
			}
			grants = append(grants, grant)
		}
	}
	return append(grants, wishedGrants(b)...)
}

// classFeatState validates the saved feats in the order they were chosen and
// returns the state the next choice reads. A background feat that needs no
// choice counts as taken when an older record doesn't save it.
func classFeatState(b *Build, level int, grants []FeatGrant) (featState, error) {
	b, level = b.entire(level)
	record := classFeats(b)
	s := featState{class: b.Class, level: level, classes: b.Levels(level), scores: maps.Clone(b.Abilities), proficient: map[string]bool{}, classRecord: true}
	if s.scores == nil {
		s.scores = map[string]int{}
	}
	for _, skill := range b.Skills {
		s.proficient[skill] = true
	}
	for _, tool := range b.traits().tools {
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
	s.taken = append(s.taken, heldStyles(b, level)...)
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
	for _, saved := range record.Feats {
		if _, _, err := s.choose(grants, saved); err != nil {
			return featState{}, fmt.Errorf("invalid saved feat: %w", err)
		}
		s.apply(saved)
	}
	for _, grant := range grants {
		if wishedAway(b, grant.ID) {
			continue
		}
		if f, fixed := featByID(grant.Feat); fixed && f.multi == "" && s.eligible(grant, f) == "" {
			s.apply(SelectedFeat{Grant: grant.ID, Feat: grant.Feat})
		}
	}
	return s, nil
}

// projectClassFeats lists the feats a class record holds or may choose now and
// adds their effects.
func projectClassFeats(sheet *CharacterSheet, b *Build, level int) error {
	record := classFeats(b)
	if record == nil || b.part != nil && b.part.later {
		return nil
	}
	grants := classRecordGrants(b, level, sheet.background)
	state, err := classFeatState(b, level, grants)
	if err != nil {
		return err
	}
	held := slices.DeleteFunc(slices.Clone(state.taken), func(t SelectedFeat) bool { return t.Grant == "" })
	projectFeatGrants(sheet, state, grants, held, &FeatSelectionFixture{Background: sheet.background})
	projectInitiateOptions(sheet, b, level)
	if err := applyFeatBenefits(sheet, held, record.FateSpent); err != nil {
		return err
	}
	return projectClassInitiate(sheet, b, level)
}

// SaveClassFeat records a chosen feat with its score increases and skills on
// the class record, or a Magic Initiate spell change in place of its feat. A
// class without Spellcasting also gets what casts Magic Initiate's spells.
func SaveClassFeat(b *Build, chosen SelectedFeat) error {
	record := classFeats(b)
	if record == nil {
		return fmt.Errorf("no class record holds this feat")
	}
	record.Feats = slices.Clone(record.Feats)
	if chosen.Grant == InitiateReplaceGrant {
		if !replaceInitiate(record.Feats, chosen) {
			return fmt.Errorf("no Magic Initiate holds this spell")
		}
		return nil
	}
	record.Feats = append(record.Feats, chosen)
	if chosen.Feat == magicInitiateFeat && b.Casting == nil && !slices.Contains(spellcastingClasses, b.Class) && b.Class != "warlock" {
		b.Casting = initiateCasting()
	}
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
	if b.Features != nil && b.Features.BarbarianChoices != nil && b.LevelIn("barbarian", level) == 20 {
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
		b.Monk != nil && (b.Monk.Profile != MonkFixtureProfile || !b.Monk.Entitled),
		b.Polymorph != nil: // A Beast has none of them.
		return nil
	}
	return savedFeats(b)
}
