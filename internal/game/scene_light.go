package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// SceneLightKey holds the trusted light ruling of the caster's scene: the
// light at each named creature's space. The model can't write it.
const (
	SceneLightKey     = "srd521_scene_light"
	sceneLightProfile = "scene-light-v1"
)

// ReadSceneLight reads the caster's light ruling for its current location:
// exactly profile, location_id and light, a map from creature ID to bright,
// dim or dark. Anything else is no ruling.
func ReadSceneLight(stats []byte, location *uuid.UUID) (map[uuid.UUID]string, bool) {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(stats, &envelope) != nil || envelope[SceneLightKey] == nil {
		return nil, false
	}
	raw := envelope[SceneLightKey]
	var ruling struct {
		Profile  string               `json:"profile"`
		Location uuid.UUID            `json:"location_id"`
		Light    map[uuid.UUID]string `json:"light"`
	}
	if !exactFields(raw, "profile", "location_id", "light") || json.Unmarshal(raw, &ruling) != nil || ruling.Profile != sceneLightProfile || location == nil || ruling.Location != *location {
		return nil, false
	}
	for _, level := range ruling.Light {
		if level != combat.LightBright && level != combat.LightDim && level != combat.LightDark {
			return nil, false
		}
	}
	return ruling.Light, true
}

// PlayerLight is the light at the character's own space: the trusted scene
// ruling for its current location, raised by a Light it carries or a Prismatic Wall. It is
// not ruled, and unknown, when the ruling doesn't name the character's space.
func PlayerLight(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, stats []byte, location *uuid.UUID, now int) (string, bool, error) {
	levels, ok := ReadSceneLight(stats, location)
	level, named := levels[actorID]
	if !ok || !named {
		return "", false, nil
	}
	emitter, err := ReadCarriedIllumination(ctx, database, campaignID, domain.PlayerCharacter{ID: actorID, Stats: stats}, now, false)
	if err != nil {
		return "", false, err
	}
	if emitter != nil {
		distance := 0
		if lit, raised := (combat.Space{DistanceFeet: &distance, Light: level}).Illuminated(emitter.BrightFeet, emitter.DimFeet); raised {
			level = lit.Light
		}
	}
	// Whoever cast a Prismatic Wall was within 60 feet of it.
	if slices.ContainsFunc(StoryMagicOn(stats, location, now), func(m StoryMagic) bool { return m.Wall != nil && m.WallFacts().Layered }) {
		level = combat.LightBright
	}
	return DaylightOn(stats, location, now, actorID, level), true, nil
}
