package srd521

import (
	"slices"

	"github.com/google/uuid"
)

const HallucinatoryTerrainSpell = "hallucinatory-terrain"
const HallucinatoryWitness = "observe-terrain"
const HallucinatoryTerrainRange = 300
const HallucinatoryTerrainSide = 150
const HallucinatoryTerrainSeconds = 24 * 3600
const HallucinatoryPlacementKey = "srd521_hallucinatory_terrain_declaration"
const HallucinatoryMarksKey = "srd521_hallucinatory_terrain_marks"
const HallucinatoryWitnessKey = "srd521_hallucinatory_terrain_witness"

type TerrainPresentation struct {
	Look  string `json:"look,omitempty"`
	Sound string `json:"sound,omitempty"`
	Smell string `json:"smell,omitempty"`
}

// Closed natural sensory profiles never write terrain mechanics or stand in
// for a manufactured structure, piece of equipment, or living character.
var naturalTerrain = map[string]TerrainPresentation{
	"field":  {"open field", "wind through short grass", "fresh grass"},
	"pond":   {"an open pond", "gentle ripples", "damp pond weeds"},
	"marsh":  {"a reed marsh", "water rustling through reeds", "wet peat"},
	"hill":   {"an earthen hill", "wind over an open slope", "dry earth"},
	"gully":  {"a rock-strewn gully", "wind echoing along stone", "dusty stone"},
	"meadow": {"a grassy meadow", "grass stirring in the wind", "meadow flowers"},
}

// SceneCube is a cube fixed in a scene, with its sides along the scene's axes.
// Its minimum corner is a point on its boundary, not its center.
type SceneCube struct {
	Location uuid.UUID `json:"location_id"`
	Point    uuid.UUID `json:"point_id"`
	Corner   []int     `json:"minimum_corner_feet"`
	Side     int       `json:"cube_side_feet"`
}

func (c SceneCube) Valid() bool {
	if c.Location == uuid.Nil || c.Point == uuid.Nil || len(c.Corner) != 3 || c.Side < 5 || c.Side > 600 {
		return false
	}
	for _, axis := range c.Corner {
		if axis < -1000000 || axis > 1000000-c.Side {
			return false
		}
	}
	return true
}

func (c SceneCube) SamePoint(other SceneCube) bool {
	return c.Location == other.Location && c.Point == other.Point && slices.Equal(c.Corner, other.Corner)
}

type HallucinatoryPlacement struct {
	SceneCube
	Distance  *int   `json:"distance_feet"`
	ClearPath *bool  `json:"clear_path"`
	Natural   string `json:"actual_natural_terrain"`
	Apparent  string `json:"apparent_natural_terrain"`
}

func (p HallucinatoryPlacement) Valid() bool {
	_, a := naturalTerrain[p.Natural]
	_, b := naturalTerrain[p.Apparent]
	return p.SceneCube.Valid() && p.Side == HallucinatoryTerrainSide &&
		p.Distance != nil && *p.Distance >= 0 && *p.Distance <= HallucinatoryTerrainRange &&
		p.ClearPath != nil && *p.ClearPath && a && b && p.Natural != p.Apparent
}

type HallucinatoryMark struct {
	Cast      uuid.UUID              `json:"cast_id"`
	Caster    uuid.UUID              `json:"caster_id"`
	Placement HallucinatoryPlacement `json:"placement"`
	DC        int                    `json:"dc,omitempty"`
	StartedAt int                    `json:"started_at"`
}

func (m HallucinatoryMark) Valid() bool {
	return m.Cast != uuid.Nil && m.Caster != uuid.Nil && m.Placement.Valid() && m.StartedAt >= 0
}
func (m HallucinatoryMark) Live(now int) bool {
	return m.Valid() && now >= m.StartedAt && now-m.StartedAt < HallucinatoryTerrainSeconds
}

type TerrainWitness struct {
	Cast     uuid.UUID `json:"cast_id"`
	Point    uuid.UUID `json:"point_id"`
	Creature uuid.UUID `json:"creature_id"`
	Scene    uuid.UUID `json:"location_id"`
	Position []int     `json:"witness_position_feet"`
	Sees     *bool     `json:"sees"`
	Hears    *bool     `json:"hears"`
	Smells   *bool     `json:"smells"`
}

func (w TerrainWitness) Valid() bool {
	return w.Cast != uuid.Nil && w.Point != uuid.Nil && w.Creature != uuid.Nil && w.Scene != uuid.Nil && len(w.Position) == 3 &&
		w.Sees != nil && w.Hears != nil && w.Smells != nil
}
func (w TerrainWitness) Observes(m HallucinatoryMark, now int) bool {
	if !w.Valid() || !m.Live(now) || w.Cast != m.Cast || w.Point != m.Placement.Point || w.Scene != m.Placement.Location {
		return false
	}
	return w.InCube(m.Placement)
}

func (w TerrainWitness) InCube(p HallucinatoryPlacement) bool {
	if len(w.Position) != 3 || !p.Valid() || w.Scene != p.Location {
		return false
	}
	for i, at := range w.Position {
		if at < p.Corner[i] || at > p.Corner[i]+p.Side {
			return false
		}
	}
	return true
}
func (w TerrainWitness) Presentation(p HallucinatoryPlacement) TerrainPresentation {
	terrain := naturalTerrain[p.Apparent]
	if !*w.Sees {
		terrain.Look = ""
	}
	if !*w.Hears {
		terrain.Sound = ""
	}
	if !*w.Smells {
		terrain.Smell = ""
	}
	return terrain
}
