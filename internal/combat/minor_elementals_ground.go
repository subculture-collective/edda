package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// SetMinorElementalsGround uses only the caster owner's current Concentration.
// Movement checks the same cast again against the live campaign clock.
func (e *Encounter) SetMinorElementalsGround(c *srd521.Concentration) {
	e.minorElementalsGround = nil
	if c == nil || c.ExpiresAt-c.StartedAt != srd521.MinorElementalsSeconds || srd521.MinorElementalsSlot(c, c.StartedAt) == 0 {
		return
	}
	if _, err := uuid.Parse(c.ID); err != nil {
		return
	}
	copy := *c
	e.minorElementalsGround = &copy
}

// minorElementalsGroundFeet counts actual feet within the moving caster's
// Emanation for one authorized ground step. The encounter's radial approach
// and retreat own the whole segment. A lateral move, unruled path, dragging,
// or flight owns no such segment and does not get guessed.
func (e *Encounter) minorElementalsGroundFeet(kind string) int {
	if kind != EncounterApproach && kind != EncounterRetreat {
		return 0
	}
	if e.Status != "active" || e.minorElementalsGround == nil {
		return 0
	}
	now, ok := e.RollClock()
	if !ok || srd521.MinorElementalsSlot(e.minorElementalsGround, now) == 0 {
		return 0
	}
	foe, caster := e.Active(), e.player()
	if foe.Player || foe.Ally || foe.FreeMovement || foe.WalkBeforeFlight > 0 ||
		caster.WalkBeforeFlight > 0 || e.other().ID != caster.ID || e.dragging() {
		return 0
	}
	if e.Multi() && e.Focus != foe.ID {
		return 0
	}
	s := e.Space
	if s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover != "none" || s.GroundPath == nil || !*s.GroundPath || s.Rise > 0 {
		return 0
	}
	start := *s.DistanceFeet
	dest := start
	if kind == EncounterApproach {
		dest -= 5
	} else {
		dest += 5
	}
	inside := srd521.MinorElementalsEmanationFeet - min(start, dest)
	return min(5, max(0, inside))
}
