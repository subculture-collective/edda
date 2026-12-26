package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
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
	// Difficult says the plants here are Difficult Terrain on their own, and
	// InEmanation that they are within 30 feet of the caster.
	Difficult   bool `json:"difficult,omitempty"`
	InEmanation bool `json:"in_emanation,omitempty"`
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

// PlantState is the caster's ruled plants with what its magic has done to them.
type PlantState struct {
	Ruling PlantRuling
	Speech *srd521.PlantSpeech
	casts  []srd521.Overgrowth
	at     string
}

// ReadPlantState reads the plants of the caster's scene at now.
func ReadPlantState(stats []byte, location *uuid.UUID, now int) PlantState {
	var stored struct {
		Casts  []srd521.Overgrowth `json:"srd521_overgrowth"`
		Speech *srd521.PlantSpeech `json:"srd521_plant_speech"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return PlantState{}
	}
	state := PlantState{Ruling: ReadPlantRuling(stats, location), casts: stored.Casts, at: location.String()}
	if s := stored.Speech; s != nil && s.LocationID == state.at && s.StartedAt <= now && s.ExpiresAt > now {
		state.Speech = s
	}
	return state
}

// Overgrown reports an area Plant Growth thickened and nothing has parted.
func (p PlantState) Overgrown(area PlantArea) bool {
	return !p.parted(area) && slices.ContainsFunc(p.casts, func(c srd521.Overgrowth) bool {
		return c.LocationID == p.at && slices.Contains(c.Areas, area.ID.String())
	})
}

// Difficult reports an area of plants that is Difficult Terrain now.
func (p PlantState) Difficult(area PlantArea) bool {
	return !p.parted(area) && (area.Difficult || p.Speech != nil && slices.Contains(p.Speech.Tangled, area.ID.String()))
}

func (p PlantState) parted(area PlantArea) bool {
	return p.Speech != nil && slices.Contains(p.Speech.Parted, area.ID.String())
}

// Occupants is who stands in overgrown plants and who in other plant Difficult
// Terrain.
func (p PlantState) Occupants() (overgrown, difficult []uuid.UUID) {
	for _, area := range p.Ruling.Areas {
		switch {
		case p.Overgrown(area):
			overgrown = append(overgrown, area.Occupants...)
		case p.Difficult(area):
			difficult = append(difficult, area.Occupants...)
		}
	}
	return overgrown, difficult
}

// overgrownHere names the areas at location that Plant Growth thickened.
func overgrownHere(casts []srd521.Overgrowth, location uuid.UUID) []string {
	var names []string
	for _, c := range casts {
		if c.LocationID != location.String() {
			continue
		}
		for _, name := range c.Names {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// plantLines tell the storyteller what the character's Plant Growth did to the plants
// here: the patches it thickened, and the crops it enriched.
func plantLines(stats []byte, location *uuid.UUID, now int) []string {
	var stored struct {
		Casts []srd521.Overgrowth   `json:"srd521_overgrowth"`
		Crops []srd521.EnrichedCrop `json:"srd521_enriched_crops"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	var out []string
	if names := overgrownHere(stored.Casts, *location); len(names) > 0 {
		out = append(out, "has made these plants here thick and overgrown (Plant Growth): "+joinNames(names)+". A creature spends 4 feet of movement for every foot it moves through them. They stay that way until somebody cuts them down or burns them: then call end_magic with the spell Plant Growth and the name of the patch")
	}
	for _, c := range stored.Crops {
		if c.LocationID == location.String() && c.StartedAt <= now && c.ExpiresAt > now {
			out = append(out, fmt.Sprintf("has enriched the crop “%s” near here (Plant Growth, %s): a harvest gives %d pounds of food in place of %d", c.Name, srd521.TimeLeft(c.ExpiresAt-now), c.HarvestPounds, c.NormalPounds))
		}
	}
	return out
}

// clearPlants takes a patch that was cut down or burned out of the character's Plant
// Growth. It returns nothing when end means another spell.
func (s *StoryService) clearPlants(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd, location *uuid.UUID) (map[string]any, error) {
	spell, _ := srd521.CohortSpellByID(srd521.PlantGrowthSpell)
	if !strings.EqualFold(end.Spell, spell.Label) {
		return nil, nil
	}
	var stats []byte
	if err := s.db.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actor, campaign).Scan(&stats); err != nil {
		return nil, err
	}
	var stored struct {
		Casts []srd521.Overgrowth `json:"srd521_overgrowth"`
	}
	if err := json.Unmarshal(stats, &stored); err != nil {
		return nil, err
	}
	var names []string
	if location != nil {
		names = overgrownHere(stored.Casts, *location)
	}
	if len(names) == 0 {
		return nil, errors.New("the character's Plant Growth has thickened no plants here")
	}
	which := strings.TrimSpace(end.Which)
	if which == "" && len(names) == 1 {
		which = names[0]
	}
	left, cleared := srd521.Cleared(stored.Casts, location.String(), which)
	if !cleared {
		return nil, fmt.Errorf("say in which one of the overgrown patches is gone: %s", strings.Join(names, ", "))
	}
	encoded, err := json.Marshal(left)
	if err != nil {
		return nil, err
	}
	_, err = s.db.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$1]::text[],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.OvergrowthKey, string(encoded), actor, campaign)
	return map[string]any{"name": spell.Label, "reason": end.Reason, "what": which}, err
}

// preparePlantTerrain offers the ruled plant areas within the Emanation that a
// live Speak with Plants can change.
func preparePlantTerrain(pc domain.PlayerCharacter, plan *CohortPlan, now int) string {
	state := ReadPlantState(pc.Stats, pc.CurrentLocationID, now)
	if state.Speech == nil {
		return "No plants are listening: cast Speak with Plants first."
	}
	plan.Speech = state.Speech
	for _, area := range state.Ruling.Areas {
		difficult := state.Overgrown(area) || state.Difficult(area)
		if area.InEmanation && difficult == (plan.Choice == srd521.PlantsPart) {
			plan.Targets = append(plan.Targets, CohortTarget{ID: area.ID, Kind: "plant-area", Name: area.Name})
		}
	}
	plan.MaxTargets = len(plan.Targets)
	if len(plan.Targets) == 0 {
		return "No ruled plants within 30 feet can change that way."
	}
	return ""
}
