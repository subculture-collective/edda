package srd521

import (
	"github.com/google/uuid"
	"strings"
	"unicode"
)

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

const MisleadMove = "move-double"
const MisleadSense = "see-hear"
const MisleadControlKey = "srd521_mislead_control"
const MisleadDraftKey = "srd521_mislead_performance_draft"
const MisleadSensesKey = "srd521_mislead_senses"

func MisleadFollowUp(choice string) bool {
	return choice == MisleadReview || choice == MisleadMove || choice == MisleadSense
}

type MisleadRoute struct {
	Cast     uuid.UUID `json:"cast_id"`
	Scene    uuid.UUID `json:"location_id"`
	From     uuid.UUID `json:"from_point_id"`
	To       uuid.UUID `json:"to_point_id"`
	Distance *int      `json:"distance_feet"`
}

func (x MisleadRoute) Valid(d MisleadDouble) bool {
	return d.Cast == x.Cast && d.Scene == x.Scene && d.Point == x.From && x.To != uuid.Nil &&
		x.Distance != nil && *x.Distance >= 0 && (*x.Distance == 0) == (x.From == x.To)
}

type MisleadBehavior struct {
	Gesture  string `json:"gesture"`
	Speech   string `json:"speech"`
	Behavior string `json:"behavior"`
}

type MisleadPerception struct {
	Cast    uuid.UUID `json:"cast_id"`
	Scene   uuid.UUID `json:"location_id"`
	Point   uuid.UUID `json:"point_id"`
	Visible *string   `json:"visible"`
	Audible *string   `json:"audible"`
}

func (x MisleadPerception) Valid(d MisleadDouble) bool {
	return x.Cast == d.Cast && x.Scene == d.Scene && x.Point == d.Point &&
		x.Visible != nil && x.Audible != nil && validMisleadText(*x.Visible) && validMisleadText(*x.Audible)
}

func validMisleadText(s string) bool {
	return len(s) <= 1200 && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}
func (b MisleadBehavior) Valid() bool {
	return validMisleadText(b.Gesture) && validMisleadText(b.Speech) && validMisleadText(b.Behavior)
}
