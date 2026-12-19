package srd521

import "github.com/google/uuid"

const DancingLightsSource = prefix + "spells/dancing-lights"
const DancingLightsSeconds = 60
const DancingLightsRange = 120
const DancingLightsKey = "srd521_dancing_lights"

type DancingLightsReceipt struct {
	Cast    uuid.UUID `json:"cast"`
	Mode    string    `json:"mode"`
	Points  int       `json:"points"`
	Dim     int       `json:"dim_feet"`
	Expires int       `json:"expires_at"`
	Digest  string    `json:"digest"`
}
