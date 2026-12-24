package combat

import (
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Between is the campaign owner's ruling that one creature stands between the
// player and some of its foes, with the traits that read it. It is set on the
// encounter for one prepared action and never saved.
type Between struct {
	Creature uuid.UUID
	Foes     []uuid.UUID
	// OwnSize and Size are the player's and the creature's current sizes.
	OwnSize, Size string
	// Nimble is Halfling Nimbleness and Stealthy is Naturally Stealthy.
	Nimble, Stealthy bool
}

// SetBetween gives the prepared action the current ruling, or none.
func (e *Encounter) SetBetween(b *Between) { e.between = b }

// Ruled reports a current ruling whose creature still stands.
func (e *Encounter) Ruled() bool { return e.between.standing(e) != nil }

// AimPast turns a step toward the creature in the way into a step toward the
// first foe behind it, when the player already stands next to the creature and
// so can't come closer to it.
func (e *Encounter) AimPast() {
	c := e.between.standing(e)
	if c == nil || !e.between.Nimble || e.npc().ID != c.ID {
		return
	}
	if d := e.DistanceTo(c.ID); d >= 0 && d <= 5 {
		_ = e.Aim(e.between.Foes[0])
	}
}

// standing is the ruled creature while it is still up.
func (b *Between) standing(e *Encounter) *EncounterActor {
	if b == nil {
		return nil
	}
	if a := e.actor(b.Creature); a != nil && !a.Player && a.HP > 0 {
		return a
	}
	return nil
}

// Passage is one step through a larger creature's space to the ground beyond.
type Passage struct {
	Creature, Foe string
	// Feet is the whole step; Rough is the part inside the space that is
	// Difficult Terrain, as every space but an ally's is.
	Feet, Rough int
}

// Passage is the step Halfling Nimbleness makes toward the focus foe when the
// ruled creature stands in the way within 5 feet. It is nil when the ordinary
// step applies, and an error when neither step can be made.
func (e *Encounter) Passage() (*Passage, error) {
	p, reason := e.passage()
	if reason != "" {
		return nil, errors.New(reason)
	}
	return p, nil
}

func (e *Encounter) passage() (*Passage, string) {
	c := e.between.standing(e)
	if c == nil || !e.between.Nimble || !e.Active().Player || !slices.Contains(e.between.Foes, e.npc().ID) {
		return nil, ""
	}
	if d := e.DistanceTo(c.ID); d < 0 || d > 5 {
		if e.Space != nil && e.Space.Cover == "none" {
			return nil, ""
		}
		return nil, fmt.Sprintf("%s stands in the way. Move within 5 feet of it before you move through its space.", c.Name)
	}
	if reason := srd521.LargerReason(c.Name, e.between.OwnSize, e.between.Size); reason != "" {
		return nil, fmt.Sprintf("%s stands in the way. Halfling Nimbleness can't take you through its space: %s", c.Name, reason)
	}
	if e.Space != nil && e.Space.Rise > 0 {
		return nil, ""
	}
	if e.dragging() || e.Mount != nil {
		return nil, "Moving through a creature's space while mounted or dragging a creature isn't supported."
	}
	width := srd521.CreatureSpaceFeet(e.between.Size)
	p := &Passage{Creature: c.Name, Foe: e.npc().Name, Feet: width + 5}
	if !c.Ally && !e.Active().FreeMovement {
		p.Rough = width
	}
	if e.Space == nil {
		return nil, "Clarify spatial facts before moving."
	}
	if err := e.Space.Validate(); err != nil {
		return nil, err.Error()
	}
	if *e.Space.DistanceFeet-p.Feet < 5 {
		return nil, fmt.Sprintf("There is no room beyond %s: the step would end in an occupied space.", c.Name)
	}
	return p, ""
}

// pass moves the player beyond the creature that stood in the way. The ruling
// says nothing else stands there, so the Half Cover it gave ends.
func (s *Space) pass(p *Passage) error {
	if s.Behind != nil {
		return fmt.Errorf("The %s stands in the way.", s.Behind.Label)
	}
	if !*s.LineOfSight || s.Cover != "none" && s.Cover != "half" {
		return errors.New("More than " + p.Creature + " blocks the way. Clarify an unobstructed path before moving.")
	}
	distance := *s.DistanceFeet - p.Feet
	s.DistanceFeet, s.Cover, s.EyebiteFlight = &distance, "none", nil
	return nil
}

// HiddenBehind names the creature Naturally Stealthy hides the player behind,
// or says why it can't. Every foe still up must have the creature in the way
// or be one that the player could Hide from anyway.
func (e *Encounter) HiddenBehind() (string, string) {
	c := e.between.standing(e)
	if c == nil || !e.between.Stealthy {
		return "", ""
	}
	if reason := srd521.LargerReason(c.Name, e.between.OwnSize, e.between.Size); reason != "" {
		return "", "Naturally Stealthy can't hide you behind " + c.Name + ". " + reason
	}
	for _, f := range e.Foes() {
		if !f.Standing() || slices.Contains(e.between.Foes, f.ID) {
			continue
		}
		if e.hideReason(f, e.SpaceOf(f.ID)) != "" {
			return "", fmt.Sprintf("%s hides you from some foes, but %s can still see you.", c.Name, f.Name)
		}
	}
	return c.Name, ""
}
