package srd521

import "github.com/google/uuid"

const MisleadSpell = "mislead"
const MisleadReview = "review-double"
const MisleadSpaceKey = "srd521_mislead_cast_space"
const MisleadDoubleKey = "srd521_mislead_double"

// MisleadSpace is an authenticated ruling about the actor's present exact
// space, not a selection of any other point in their scene.
type MisleadSpace struct {
	Scene    uuid.UUID `json:"location_id"`
	Point    uuid.UUID `json:"point_id"`
	Occupied *bool     `json:"occupies_point"`
}

func (s MisleadSpace) Valid() bool {
	return s.Scene != uuid.Nil && s.Point != uuid.Nil && s.Occupied != nil && *s.Occupied
}

type MisleadDouble struct {
	Cast   uuid.UUID `json:"cast_id"`
	Caster uuid.UUID `json:"caster_id"`
	Scene  uuid.UUID `json:"location_id"`
	Point  uuid.UUID `json:"point_id"`
}

func (d MisleadDouble) Live(actor uuid.UUID, c *Concentration, now int) bool {
	return d.Cast != uuid.Nil && actor == d.Caster && d.Scene != uuid.Nil && d.Point != uuid.Nil &&
		c != nil && c.Spell == MisleadSpell && c.ID == d.Cast.String() && c.StartedAt <= now && c.ExpiresAt > now
}
