package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Wall is a wall that a spell of the player keeps between creatures of the fight.
// The caster's record of the spell says what it is, and the engine copies it here.
type Wall struct {
	CastID uuid.UUID `json:"cast_id"`
	Spell  string    `json:"spell"`
	Label  string    `json:"label"`
	Choice string    `json:"choice,omitempty"`
	// Shut are the creatures inside it, or on its far side.
	Shut []uuid.UUID `json:"shut,omitempty"`
	// Around says it closes around them.
	Around bool `json:"around,omitempty"`
	// HP is what the section that is being broken has left, and Open says one is
	// broken: creatures can go through there.
	HP   int  `json:"hp,omitempty"`
	Open bool `json:"open,omitempty"`
	DC   int  `json:"dc,omitempty"`
	Slot int  `json:"slot,omitempty"`
	// Free are the creatures that a Prismatic Wall never harms. Middle says where it
	// stands, on the line from the player to the creatures that the player fights: where
	// its far side begins, or where the middle of a globe is. It is nil when nobody can
	// tell, and then nobody in the fight goes through.
	Free   []uuid.UUID `json:"free,omitempty"`
	Middle *int        `json:"middle,omitempty"`
}

// Facts are what the wall is.
func (w Wall) Facts() srd521.WallFacts {
	facts, _ := srd521.WallByID(w.Spell, w.Choice)
	return facts
}

// Holds reports a creature inside a wall that closes around it and is whole. A
// Prismatic Wall holds nobody.
func (w Wall) Holds(id uuid.UUID) bool {
	return w.Around && !w.Open && !w.Facts().Layered && slices.Contains(w.Shut, id)
}

// sides reports that a and b are on different sides of it.
func (w Wall) sides(a, b uuid.UUID) bool {
	return slices.Contains(w.Shut, a) != slices.Contains(w.Shut, b)
}

// Behind is the wall between the player and a creature. While it stands, the
// creature's other facts say what the wall leaves of them.
type Behind struct {
	Label string `json:"label"`
	// Bars let attacks at range and spells through.
	Bars bool `json:"bars,omitempty"`
	// Layers mark a Prismatic Wall, which a creature can walk through.
	Layers bool `json:"layers,omitempty"`
	// Near is how close a creature outside can come to one inside, in feet, or 0
	// for a wall that stops it where it is.
	Near int `json:"near,omitempty"`
	// Cover and LineOfSight are what the creature has without the wall.
	Cover       string `json:"cover"`
	LineOfSight *bool  `json:"line_of_sight"`
}

// clear is the space without the wall.
func (s Space) clear() Space {
	if s.Behind != nil {
		s.Cover, s.LineOfSight, s.Behind = s.Behind.Cover, s.Behind.LineOfSight, nil
	}
	return s
}

// sighted is the space as far as sight goes: one can see through a wall that hides
// nothing.
func (s Space) sighted() Space {
	if s.Behind != nil && s.LineOfSight != nil && *s.LineOfSight {
		return s.clear()
	}
	return s
}

// SetWalls puts the walls that stand now between the creatures of the fight.
func (e *Encounter) SetWalls(walls []Wall) {
	for i := range walls {
		e.findLayers(&walls[i])
	}
	e.Walls = walls
	for i := range e.Actors {
		a := &e.Actors[i]
		switch {
		case a.Player:
		case a.Foe != nil:
			if a.Foe.Space != nil {
				facts, space := *a.Foe, e.walled(a.ID, *a.Foe.Space)
				facts.Space = &space
				a.Foe = &facts
			}
		case !a.Ally && e.Space != nil:
			space := e.walled(a.ID, *e.Space)
			e.Space = &space
		}
	}
	e.EndGrapples()
}

// walled is the space between the player and creature id with the walls that
// stand between them.
func (e *Encounter) walled(id uuid.UUID, space Space) Space {
	space = space.clear()
	if len(e.Walls) == 0 || space.LineOfSight == nil {
		return space
	}
	player, behind := e.player().ID, (*Behind)(nil)
	cover, sight := space.Cover, space.LineOfSight
	for _, w := range e.Walls {
		if w.Open || !w.sides(player, id) {
			continue
		}
		facts := w.Facts()
		if behind == nil || behind.Bars && !facts.Bars || behind.Layers && !facts.Layered {
			behind = &Behind{Label: w.Label, Bars: facts.Bars, Layers: facts.Layered, Cover: space.Cover, LineOfSight: space.LineOfSight}
			if w.Around && !facts.Layered {
				behind.Near = max(5, facts.Room/2)
			}
		}
		switch {
		case !facts.Bars:
			cover = "total"
		case cover == "none":
			cover = "half"
		}
		if facts.Opaque {
			sight = new(bool)
		}
	}
	if behind != nil {
		space.Cover, space.LineOfSight, space.Behind = cover, sight, behind
	}
	return space
}

// Parted reports a wall between two creatures of the fight.
func (e *Encounter) Parted(a, b uuid.UUID) bool {
	return slices.ContainsFunc(e.Walls, func(w Wall) bool { return !w.Open && w.sides(a, b) })
}

// Enclosing is the wall that closes around creature id, or nil.
func (e *Encounter) Enclosing(id uuid.UUID) *Wall {
	for i := range e.Walls {
		if e.Walls[i].Holds(id) {
			return &e.Walls[i]
		}
	}
	return nil
}

// CageAround is the Forcecage that the player is in, or nil.
func (e *Encounter) CageAround() *Wall {
	if w := e.Enclosing(e.player().ID); w != nil && w.Spell == srd521.ForcecageSpell {
		return w
	}
	return nil
}

// penned is why creature id, whose space relative to other is space, can't move
// or be moved as kind says, or nil.
func (e *Encounter) penned(id, other uuid.UUID, kind string, space *Space) error {
	for _, w := range e.Walls {
		if !w.Holds(id) {
			continue
		}
		facts := w.Facts()
		switch inside := slices.Contains(w.Shut, other); {
		case facts.Rolls && e.Budget.Rolled && id == e.Active().ID:
		case facts.Rolls:
			return fmt.Errorf("The %s holds you. Take an action to roll it.", w.Label)
		case kind == EncounterMove || kind == EncounterJump || inside && kind == EncounterApproach:
		case !inside:
			return fmt.Errorf("The %s holds you.", w.Label)
		case space != nil && space.DistanceFeet != nil && *space.DistanceFeet+5 > facts.Room:
			return fmt.Errorf("The %s leaves you no more room.", w.Label)
		}
	}
	return nil
}

// RollSphere has the active creature push against the sphere it is in: it takes an
// action, and the sphere rolls at up to half the creature's Speed this turn.
func (e *Encounter) RollSphere(actor uuid.UUID) error {
	a, w := e.Active(), e.Enclosing(actor)
	if a.ID != actor || w == nil || !w.Facts().Rolls {
		return fmt.Errorf("You are not in a sphere to roll.")
	}
	if reason := a.UnavailableReason(false); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if err := e.spendAction(true); err != nil {
		return err
	}
	e.Budget.Rolled, e.Budget.Acted = true, true
	e.Budget.Movement = max(0, min(e.Budget.Movement, actorSpeed(*a)/2/5*5-e.Budget.Moved))
	return nil
}

// StepAside has a creature use its Reaction to get out of the way of a wall that
// is about to close around it. It reports one that can't.
func (e *Encounter) StepAside(id uuid.UUID) bool {
	a := e.actor(id)
	if a == nil || a.ReactionSpent || a.IsIncapacitated() || actorSpeed(*a) == 0 {
		return false
	}
	a.ReactionSpent = true
	return true
}

// breached is the broken Wall of Ice between creatures id and other, or nil. Its
// place harms who goes through it.
func (e *Encounter) breached(id, other uuid.UUID) *Wall {
	for i := range e.Walls {
		if w := &e.Walls[i]; w.Open && w.Spell == srd521.WallOfIceSpell && w.sides(id, other) {
			return w
		}
	}
	return nil
}

// changeSide moves creature id to the other side of a wall.
func (e *Encounter) changeSide(cast, id uuid.UUID) {
	e.Walls = slices.Clone(e.Walls)
	for i := range e.Walls {
		w := &e.Walls[i]
		if w.CastID != cast {
			continue
		}
		if w.Shut = slices.Clone(w.Shut); slices.Contains(w.Shut, id) {
			w.Shut = slices.DeleteFunc(w.Shut, func(one uuid.UUID) bool { return one == id })
		} else {
			w.Shut = append(w.Shut, id)
		}
	}
}

// cross notes that creature id goes through the place where a wall between it and
// other is broken.
func (e *Encounter) cross(id, other uuid.UUID) {
	w := e.breached(id, other)
	if w == nil {
		return
	}
	cast := w.CastID
	e.changeSide(cast, id)
	e.crossings = append(e.crossings, Crossing{Creature: id, Wall: cast})
}

// Crossing is a creature that goes through the place where a wall is broken, or through
// a Prismatic Wall. Near marks one that only comes near a Prismatic Wall.
type Crossing struct {
	Creature uuid.UUID
	Wall     uuid.UUID
	Near     bool
}

// TakeCrossings returns who went through a wall or came near one and has not been dealt with
// yet, once.
func (e *Encounter) TakeCrossings() []Crossing {
	out := e.crossings
	e.crossings = nil
	return out
}
