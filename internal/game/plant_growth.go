package game

import (
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// plantGrowthKey is the ruling, in the caster's own stats, of the normal plants
// around a point: the model can't write it.
const (
	plantGrowthKey     = "srd521_plant_growth"
	plantGrowthProfile = "plant-growth-v1"
)

// PlantArea is one separate area of normal plants in the Sphere, which the
// caster can include or exclude, and the creatures standing in it.
type PlantArea struct {
	ID        uuid.UUID   `json:"id"`
	Name      string      `json:"name"`
	Occupants []uuid.UUID `json:"occupants"`
}

// PlantCrop is one food plant within half a mile and its normal harvest.
type PlantCrop struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Pounds int       `json:"harvest_pounds"`
}

// PlantRuling is the trusted statement of the plants around a point.
type PlantRuling struct {
	Areas []PlantArea
	Crops []PlantCrop
}

// ReadPlantRuling reads the caster's ruling for its location. An unreadable
// ruling, or a point beyond range, rules no plants.
func ReadPlantRuling(stats []byte, location *uuid.UUID) PlantRuling {
	var stored map[string]json.RawMessage
	var r struct {
		Profile  string      `json:"profile"`
		Location uuid.UUID   `json:"location_id"`
		Distance int         `json:"point_distance_feet"`
		Areas    []PlantArea `json:"areas"`
		Crops    []PlantCrop `json:"crops"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[plantGrowthKey], "profile", "location_id", "point_distance_feet", "areas", "crops") || json.Unmarshal(stored[plantGrowthKey], &r) != nil {
		return PlantRuling{}
	}
	if r.Profile != plantGrowthProfile || r.Location != *location || r.Distance < 0 || r.Distance > srd521.PlantGrowthRangeFeet || len(r.Areas) > 16 || len(r.Crops) > 16 {
		return PlantRuling{}
	}
	ids := []uuid.UUID{}
	named := func(id uuid.UUID, name string) bool {
		if id == uuid.Nil || name == "" || len(name) > 80 || slices.Contains(ids, id) {
			return false
		}
		ids = append(ids, id)
		return true
	}
	for _, a := range r.Areas {
		if !named(a.ID, a.Name) {
			return PlantRuling{}
		}
	}
	for _, c := range r.Crops {
		if !named(c.ID, c.Name) || c.Pounds < 1 || c.Pounds > 1_000_000 {
			return PlantRuling{}
		}
	}
	return PlantRuling{Areas: r.Areas, Crops: r.Crops}
}

// Overgrown is who stands in an overgrown area of the caster's scene.
func Overgrown(stats []byte, location *uuid.UUID) []uuid.UUID {
	var stored struct {
		Casts []srd521.Overgrowth `json:"srd521_overgrowth"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	var out []uuid.UUID
	for _, area := range ReadPlantRuling(stats, location).Areas {
		grown := slices.ContainsFunc(stored.Casts, func(c srd521.Overgrowth) bool {
			return c.LocationID == location.String() && slices.Contains(c.Areas, area.ID.String())
		})
		if !grown {
			continue
		}
		for _, id := range area.Occupants {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}
