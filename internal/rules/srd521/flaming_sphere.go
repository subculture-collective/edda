package srd521

import "github.com/google/uuid"

const FlamingSphereSpell = "flaming-sphere"
const FlamingSphereSource = "srd-5.2.1:content/spells/flaming-sphere"
const FlamingSphereSeconds = 60
const FlamingSphereDiameter = 5
const FlamingSphereRange = 60
const FlamingSphereBright = 20
const FlamingSphereDim = 20
const FlamingSphereKey = "srd521_flaming_sphere"

func FlamingSphereContract() CohortSpell {
	return CohortSpell{ID: FlamingSphereSpell, Label: "Flaming Sphere", Level: 2, Casting: CastingAction, RangeFeet: FlamingSphereRange, Concentration: FlamingSphereSeconds, Somatic: true, MaterialText: "a ball of wax"}
}

type FlamingSphereCastReceipt struct {
	Cast     uuid.UUID `json:"cast"`
	Diameter int       `json:"diameter_feet"`
	Bright   int       `json:"bright_feet"`
	Dim      int       `json:"dim_further_feet"`
	Expires  int       `json:"expires_at"`
	Digest   string    `json:"digest"`
}
