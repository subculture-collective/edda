package game

import (
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// GuardianScene is the GM's ruling around a Guardian of Faith: the unoccupied
// space it takes, and the creatures within 10 feet of it.
type GuardianScene struct {
	Space  *srd521.FamiliarSpace
	Within []uuid.UUID
}

// ReadGuardianScene reads the ruling in the caster's own stats for its current
// scene, and the stored bytes for the preparation's revision.
func ReadGuardianScene(stats []byte, location *uuid.UUID) (GuardianScene, []byte) {
	var stored map[string]json.RawMessage
	var r struct {
		Profile  string    `json:"profile"`
		Location uuid.UUID `json:"location_id"`
		Space    *struct {
			Distance   *int  `json:"distance_feet"`
			Sight      *bool `json:"line_of_sight"`
			Unoccupied *bool `json:"unoccupied"`
		} `json:"space"`
		Within []uuid.UUID `json:"within_10_feet_ids"`
	}
	var scene GuardianScene
	if location == nil || json.Unmarshal(stats, &stored) != nil || json.Unmarshal(stored[srd521.GuardianSceneKey], &r) != nil || r.Profile != srd521.GuardianSceneProfile || r.Location != *location {
		return scene, nil
	}
	if s := r.Space; s != nil && s.Distance != nil && s.Sight != nil && s.Unoccupied != nil {
		scene.Space = &srd521.FamiliarSpace{DistanceFeet: *s.Distance, Sight: *s.Sight, Unoccupied: *s.Unoccupied}
	}
	scene.Within = r.Within
	return scene, stored[srd521.GuardianSceneKey]
}

// ReadGuardian reads the caster's saved guardian, or nil.
func ReadGuardian(stats []byte) *srd521.Guardian {
	var stored struct {
		Guardian *srd521.Guardian `json:"srd521_guardian_of_faith"`
	}
	if json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	return stored.Guardian
}

// prepareGuardian offers the ruled space. It returns what blocks the casting.
func prepareGuardian(pc domain.PlayerCharacter, plan *CohortPlan) string {
	scene, raw := ReadGuardianScene(pc.Stats, pc.CurrentLocationID)
	if scene.Space == nil || !scene.Space.CanAppear(srd521.GuardianRangeFeet) {
		return "Guardian of Faith needs a Large unoccupied space within 30 feet that you can see, ruled by the GM."
	}
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "space", Name: "an unoccupied space", Distance: scene.Space.DistanceFeet, Raw: raw}}
	if ReadGuardian(pc.Stats) != nil {
		plan.Targets[0].Detail = " (your earlier guardian vanishes)"
	}
	return ""
}
