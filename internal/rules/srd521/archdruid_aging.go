package srd521

import "fmt"

// Archdruid (SRD 5.2.1 PDF p. 43; adapted, see Attribution): from Druid level
// 20 the Druid's body ages one year for every ten years that pass. Only the
// body's age is slowed. The actual years that passed stay recorded, nothing
// reverses a death and nothing sets a clock of its own.

const (
	archdruidLevel      = 20
	archdruidYearsRatio = 10
)

// BodyAge is a character's recorded age. ActualYears is the years the campaign
// has counted, whatever the body shows. BodyYears is the body's age. CarriedYears
// (0 to 9) are elapsed years at the Archdruid rate that have not yet made a
// body year, so splitting a span into parts changes nothing.
type BodyAge struct {
	ActualYears  int `json:"actual_years"`
	BodyYears    int `json:"body_years"`
	CarriedYears int `json:"carried_years,omitempty"`
}

// AdvanceBodyAge applies elapsed campaign years to an age. A Druid of class
// level 20 gains one body year per ten elapsed years; any other character gains
// one per year. It reads the Druid class level, never the character level. It
// changes nothing but the age it returns.
func AdvanceBodyAge(druidLevel int, age BodyAge, elapsedYears int) (BodyAge, error) {
	if elapsedYears < 0 || age.ActualYears < 0 || age.BodyYears < 0 || age.CarriedYears < 0 || age.CarriedYears >= archdruidYearsRatio || druidLevel < 0 || druidLevel > archdruidLevel {
		return age, fmt.Errorf("unsupported age or elapsed years")
	}
	age.ActualYears += elapsedYears
	if druidLevel < archdruidLevel {
		if age.CarriedYears != 0 {
			return BodyAge{}, fmt.Errorf("unsupported age or elapsed years")
		}
		age.BodyYears += elapsedYears
		return age, nil
	}
	total := age.CarriedYears + elapsedYears
	age.BodyYears += total / archdruidYearsRatio
	age.CarriedYears = total % archdruidYearsRatio
	return age, nil
}
