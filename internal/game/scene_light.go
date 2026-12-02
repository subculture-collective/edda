package game

import (
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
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
