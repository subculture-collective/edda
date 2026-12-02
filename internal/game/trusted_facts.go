package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"github.com/google/uuid"
)

// exactFields reports whether raw is an object holding exactly keys, each with
// a non-null value. Go's decoder ignores key case and unknown keys, so trusted
// fixture rulings are checked here before they are decoded.
func exactFields(raw []byte, keys ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(keys) {
		return false
	}
	for _, key := range keys {
		value := bytes.TrimSpace(fields[key])
		if len(value) == 0 || bytes.Equal(value, []byte("null")) {
			return false
		}
	}
	return true
}

// recipientSpace reads one trusted isolated recipient ruling: exactly seven
// explicit facts under profile that name this caster at its current scene, a
// visible recipient within rangeFeet and a clear path. Missing, unknown,
// foreign-scene and hidden facts are not offered.
func recipientSpace(raw []byte, profile string, caster uuid.UUID, location *uuid.UUID, rangeFeet int) (combat.Space, bool) {
	var facts struct {
		Profile  string      `json:"profile"`
		Actors   []uuid.UUID `json:"actor_ids"`
		Location uuid.UUID   `json:"location_id"`
		Hidden   *bool       `json:"hidden"`
		Distance *int        `json:"distance_feet"`
		Sight    *bool       `json:"line_of_sight"`
		Cover    string      `json:"cover"`
	}
	if !exactFields(raw, "profile", "actor_ids", "location_id", "hidden", "distance_feet", "line_of_sight", "cover") || json.Unmarshal(raw, &facts) != nil || facts.Profile != profile || facts.Hidden == nil || *facts.Hidden || location == nil || facts.Location != *location || !slices.Contains(facts.Actors, caster) {
		return combat.Space{}, false
	}
	space := combat.Space{DistanceFeet: facts.Distance, LineOfSight: facts.Sight, Cover: facts.Cover}
	if space.Validate() != nil || *facts.Distance > rangeFeet || !*facts.Sight || facts.Cover == "total" {
		return combat.Space{}, false
	}
	space.Revision = fmt.Sprintf("%x", sha256.Sum256(raw))
	return space, true
}

// exactFieldsWith reports a JSON object with every required field, any of the
// optional ones and nothing else.
func exactFieldsWith(raw []byte, required []string, optional ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	for _, name := range required {
		if _, ok := fields[name]; !ok {
			return false
		}
	}
	for name, value := range fields {
		if (!slices.Contains(required, name) && !slices.Contains(optional, name)) || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return false
		}
	}
	return true
}
