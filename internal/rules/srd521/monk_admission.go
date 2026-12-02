package srd521

import (
	"fmt"
	"slices"
)

// Monk level 1 first-class admission (SRD 5.2.1 PDF pp. 22-25 and 49-52;
// adapted, see Attribution). AdmitMonk previews the one legal first-class
// transition: a new character's Monk level 1. It applies exactly the Monk
// table's row 1 (Hit Die, Martial Arts die, Focus Points and Unarmored
// Movement), takes Proficiency Bonus and XP from the character-advancement
// table at the total character level after the transition (never from the
// Monk table's own column), and grants each source feature once. It writes
// nothing, stores no character, grants no class eligibility and implements no
// feature behavior; a later class's level 1 is the multiclass entry
// (multiclass.go), not this admission.

// MonkAdmissionState is the authoritative state the admission is checked
// against. Classes are the admitted class levels so far (none for a new
// character), XP the earned Experience Points, Revision the character's
// current revision and Granted the grant keys already recorded.
type MonkAdmissionState struct {
	Classes          []ClassLevel
	XP               int
	Revision         string
	ExpectedRevision string
	Granted          []string
}

// MonkGrant is one feature the admission grants, once.
type MonkGrant struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	SourceID string `json:"source_id"`
}

// MonkAdmission is the previewed first-class row.
type MonkAdmission struct {
	ClassLevel       int              `json:"class_level"`
	CharacterLevel   int              `json:"character_level"`
	HitDie           int              `json:"hit_die"`
	MaxHP            int              `json:"max_hp"`
	ProficiencyBonus int              `json:"proficiency_bonus"`
	XP               int              `json:"xp"`
	NextLevelXP      int              `json:"next_level_xp"`
	MartialArtsDie   int              `json:"martial_arts_die"`
	FocusPoints      int              `json:"focus_points"`
	MovementFeet     int              `json:"unarmored_movement_feet"`
	Features         []MonkGrant      `json:"features"`
	Provenance       *ClassProvenance `json:"provenance"`
	SourceIDs        []string         `json:"source_ids"`
}

// AdmitMonk validates a Monk level 1 admission. The Constitution score gives
// the level 1 Hit Points (the Hit Die's maximum plus the modifier, at least 1).
func AdmitMonk(origin ClassOrigin, constitution int, state MonkAdmissionState) (*MonkAdmission, error) {
	switch {
	case state.ExpectedRevision == "" || state.ExpectedRevision != state.Revision:
		return nil, fmt.Errorf("the character changed since the preview; preview the admission again")
	case len(state.Classes) > 0:
		return nil, fmt.Errorf("first-class admission is only at character level 1; a later class takes one adjacent Monk transition under the multiclass rules")
	case origin.Class != "monk":
		return nil, fmt.Errorf("only the Monk is admitted here")
	case state.XP < clericLevelXP[1]:
		return nil, fmt.Errorf("level 1 needs at least %d Experience Points", clericLevelXP[1])
	case constitution < 1 || constitution > 30:
		return nil, fmt.Errorf("unknown Constitution score")
	}
	provenance, err := PreviewClassOrigin(origin)
	if err != nil {
		return nil, err
	}
	// The character level after the transition is the sum of the admitted
	// class levels: one. Its table row, not the Monk's, sets the bonus and XP.
	const level = 1
	admission := &MonkAdmission{
		ClassLevel: level, CharacterLevel: level, HitDie: provenance.HitDie,
		MaxHP:            max(1, provenance.HitDie+abilityModifier(constitution)),
		ProficiencyBonus: ProficiencyBonus(level), XP: clericLevelXP[level], NextLevelXP: clericLevelXP[level+1],
		MartialArtsDie: MartialArtsDie(level), FocusPoints: FocusPoints(level), MovementFeet: UnarmoredMovementFeet(level),
		Provenance: provenance, SourceIDs: []string{prefix + "character/level-advancement", prefix + "monk/core-traits"},
	}
	for _, feature := range monkFeatures {
		if feature.level > level {
			continue
		}
		if slices.Contains(state.Granted, feature.id) {
			return nil, fmt.Errorf("%s was already granted", feature.label)
		}
		admission.Features = append(admission.Features, MonkGrant{feature.id, feature.label, feature.source})
	}
	if admission.MartialArtsDie == 0 {
		return nil, fmt.Errorf("the Monk table has no Martial Arts die at level %d", level)
	}
	return admission, nil
}
