package srd521

import "github.com/google/uuid"

const ArcaneSwordSpell = "arcane-sword"
const ArcaneSwordRepeat = "move-and-attack"
const ArcaneSwordMoveFeet = 30
const ArcaneSwordRange = 90
const ArcaneSwordReach = 5
const ArcaneSwordFocusID = "miniature-sword"
const ArcaneSwordFocusGP = 250
const ArcaneSwordDraftKey = "srd521_arcane_sword_draft"
const ArcaneSwordStateKey = "srd521_arcane_sword_state"

type ArcaneSwordMotion struct {
	Cast     uuid.UUID `json:"cast_id"`
	From     uuid.UUID `json:"from_point_id"`
	Distance *int      `json:"movement_feet"`
	Visible  *bool     `json:"visible_destination"`
}
type ArcaneSwordPoint struct {
	Motion         *ArcaneSwordMotion `json:"motion,omitempty"`
	Scene          uuid.UUID          `json:"location_id"`
	Point          uuid.UUID          `json:"point_id"`
	Target         uuid.UUID          `json:"target_id"`
	OriginDistance *int               `json:"distance_from_caster_feet"`
	ClearOrigin    *bool              `json:"clear_path_to_point"`
	TargetDistance *int               `json:"distance_from_sword_feet"`
	Cover          string             `json:"cover_from_sword"`
}

func (s ArcaneSwordPoint) Valid() bool {
	if s.Scene == uuid.Nil || s.Point == uuid.Nil || s.Target == uuid.Nil || s.TargetDistance == nil || *s.TargetDistance < 0 {
		return false
	}
	if m := s.Motion; m != nil {
		if s.OriginDistance != nil || s.ClearOrigin != nil || m.Cast == uuid.Nil || m.From == uuid.Nil || m.Visible == nil || m.Distance == nil || *m.Distance < 0 ||
			(*m.Distance == 0) != (m.From == s.Point) {
			return false
		}
	} else if s.OriginDistance == nil || s.ClearOrigin == nil || *s.OriginDistance < 0 {
		return false
	}
	switch s.Cover {
	case "none", "half", "three-quarters", "total":
		return true
	}
	return false
}
func (s ArcaneSwordPoint) Reachable() bool {
	if !s.Valid() || *s.TargetDistance > ArcaneSwordReach || s.Cover == "total" {
		return false
	}
	if m := s.Motion; m != nil {
		return *m.Visible && *m.Distance <= ArcaneSwordMoveFeet
	}
	return *s.ClearOrigin && *s.OriginDistance <= ArcaneSwordRange
}

type ArcaneSwordMark struct {
	Encounter uuid.UUID `json:"encounter_id,omitempty"`
	Round     int       `json:"round,omitempty"`
	Slot      int       `json:"slot_level,omitempty"`
	Cast      uuid.UUID `json:"cast_id"`
	Caster    uuid.UUID `json:"caster_id"`
	Scene     uuid.UUID `json:"location_id"`
	Point     uuid.UUID `json:"point_id"`
}

func (x ArcaneSwordMark) Live(actor uuid.UUID, c *Concentration, now int) bool {
	return x.Caster == actor && x.Cast != uuid.Nil && x.Scene != uuid.Nil && x.Point != uuid.Nil &&
		c != nil && c.ID == x.Cast.String() && c.Spell == ArcaneSwordSpell && c.StartedAt <= now && c.ExpiresAt > now
}
