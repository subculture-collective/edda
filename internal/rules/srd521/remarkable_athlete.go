package srd521

import (
	"slices"
)

const (
	RemarkableAthlete          = "remarkable-athlete"
	RemarkableAthleteAdvantage = "Remarkable Athlete"
	RemarkableAthleteSource    = subclassCatalogue + "feature/fighter/champion/remarkable-athlete"
)

// HasRemarkableAthlete recognizes the executable source capability of an
// entitled Fighter Champion projection, never a class name or total level.
func HasRemarkableAthlete(sheet *CharacterSheet) bool {
	return IsChampionFixture(sheet) &&
		slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.ID == RemarkableAthlete && c.SourceID == RemarkableAthleteSource && c.Playable
		})
}

func RemarkableAthletics(sheet *CharacterSheet, check Check) bool {
	return check.Kind == AbilityCheck && check.Ability == "strength" && check.Skill == "athletics" && HasRemarkableAthlete(sheet)
}
