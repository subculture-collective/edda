package srd521

import "github.com/google/uuid"

const ArcaneSwordSpell = "arcane-sword"
const ArcaneSwordRange = 90
const ArcaneSwordReach = 5
const ArcaneSwordFocusID = "miniature-sword"
const ArcaneSwordFocusGP = 250
const ArcaneSwordDraftKey = "srd521_arcane_sword_draft"
const ArcaneSwordStateKey = "srd521_arcane_sword_state"

type ArcaneSwordPoint struct {
	Scene          uuid.UUID `json:"location_id"`
	Point          uuid.UUID `json:"point_id"`
	Target         uuid.UUID `json:"target_id"`
	OriginDistance *int      `json:"distance_from_caster_feet"`
	ClearOrigin    *bool     `json:"clear_path_to_point"`
	TargetDistance *int      `json:"distance_from_sword_feet"`
	Cover          string    `json:"cover_from_sword"`
}

func (s ArcaneSwordPoint) Valid() bool {
	if s.Scene == uuid.Nil || s.Point == uuid.Nil || s.Target == uuid.Nil || s.OriginDistance == nil || s.ClearOrigin == nil || s.TargetDistance == nil ||
		*s.OriginDistance < 0 || *s.TargetDistance < 0 {
		return false
	}
	switch s.Cover {
	case "none", "half", "three-quarters", "total":
		return true
	}
	return false
}
func (s ArcaneSwordPoint) Reachable() bool {
	return s.Valid() && *s.ClearOrigin && *s.OriginDistance <= ArcaneSwordRange &&
		*s.TargetDistance <= ArcaneSwordReach && s.Cover != "total"
}

type ArcaneSwordMark struct {
	Cast   uuid.UUID `json:"cast_id"`
	Caster uuid.UUID `json:"caster_id"`
	Scene  uuid.UUID `json:"location_id"`
	Point  uuid.UUID `json:"point_id"`
}

func (x ArcaneSwordMark) Live(actor uuid.UUID, c *Concentration, now int) bool {
	return x.Caster == actor && x.Cast != uuid.Nil && x.Scene != uuid.Nil && x.Point != uuid.Nil &&
		c != nil && c.ID == x.Cast.String() && c.Spell == ArcaneSwordSpell && c.StartedAt <= now && c.ExpiresAt > now
}
