package game

import (
	"encoding/json"

	"github.com/google/uuid"
)

// windWallBarrierKey is the ruling, in the caster's own stats, of who stands on
// the far side of its Wind Wall: the model can't write it.
const (
	windWallBarrierKey     = "srd521_wind_wall_barrier"
	windWallBarrierProfile = "wind-wall-barrier-v1"
)

// WindWalled is who the ruling puts across the wall from the caster in its
// scene. No ruling puts no one there.
func WindWalled(stats []byte, location *uuid.UUID) []uuid.UUID {
	var stored map[string]json.RawMessage
	var r struct {
		Profile  string      `json:"profile"`
		Location uuid.UUID   `json:"location_id"`
		Behind   []uuid.UUID `json:"behind_ids"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[windWallBarrierKey], "profile", "location_id", "behind_ids") || json.Unmarshal(stored[windWallBarrierKey], &r) != nil {
		return nil
	}
	if r.Profile != windWallBarrierProfile || r.Location != *location {
		return nil
	}
	return r.Behind
}
