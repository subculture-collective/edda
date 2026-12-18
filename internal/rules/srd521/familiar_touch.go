package srd521

import (
	"github.com/google/uuid"
	"strings"
)

const FamiliarTouchChoicePrefix = "familiar-touch-"
const FamiliarTouchSource = prefix + "spells/find-familiar"
const FamiliarTouchKey = "srd521_familiar_touch"
const FamiliarTouchProfile = "familiar-touch-v1"

type FamiliarTouchRuling struct {
	Profile   string    `json:"profile"`
	Scene     uuid.UUID `json:"scene"`
	Familiar  uuid.UUID `json:"familiar"`
	Target    uuid.UUID `json:"target"`
	Encounter uuid.UUID `json:"encounter"`
	At        int       `json:"at"`
	Distance  *int      `json:"caster_distance_feet"`
	Touch     *bool     `json:"touch"`
}

func (r FamiliarTouchRuling) Valid() bool {
	return r.Profile == FamiliarTouchProfile && r.Scene != uuid.Nil && r.Familiar != uuid.Nil && r.Target != uuid.Nil && r.Encounter != uuid.Nil && r.At >= 0 && r.Distance != nil && *r.Distance >= 0 && *r.Distance <= 100000 && r.Touch != nil
}

func FamiliarTouchEntry(entry string) bool {
	id, choice, ok := strings.Cut(entry, ":")
	return ok && id == ProtectionFromEnergySpell && strings.HasPrefix(choice, FamiliarTouchChoicePrefix)
}
