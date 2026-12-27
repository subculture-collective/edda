package combat

import (
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Height in a fight. Everyone stands on the ground, on the line that starts at the player
// (closing.go), until something takes a creature off it. A creature that is up in the air
// is over its place on that line. How far two creatures are from each other is then the
// longer of the way along the ground and the difference in height, as on a grid.

// Lift is the one creature that a spell of the player holds up. Telekinesis and Levitate
// both need Concentration, so there is never a second one.
type Lift struct {
	CastID uuid.UUID `json:"cast_id"`
	On     uuid.UUID `json:"on"`
	// Floats marks Levitate, which sets its creature down gently at the end.
	Floats bool `json:"floats,omitempty"`
	// Fresh says that Telekinesis took hold on this turn of its caster, so the creature is
	// held until the end of the next one.
	Fresh bool `json:"fresh,omitempty"`
}

// Wrested is a weapon that something took away from a foe.
type Wrested struct {
	// Weapon is the foe's attack with it, and Label its name.
	Weapon string `json:"weapon"`
	Label  string `json:"label"`
	Melee  bool   `json:"melee,omitempty"`
	// Feet is how far beyond the foe it lies, away from the player.
	Feet int `json:"feet"`
}

// along is how far a creature is from the player along the ground, or -1 when nobody
// ruled it.
func (s *Space) along() int {
	switch {
	case s == nil || s.DistanceFeet == nil:
		return -1
	case s.Ground != nil:
		return *s.Ground
	}
	return *s.DistanceFeet
}

// put rules how far a creature is along the ground, and how much higher or lower than
// the player.
func (s *Space) put(ground, rise int) {
	feet := ground
	s.DistanceFeet, s.Rise, s.Ground = &feet, rise, nil
	if rise > 0 {
		feet, s.Ground = max(ground, rise), &ground
	}
}

// GroundTo is how far creature id is from the player along the ground, or -1.
func (e *Encounter) GroundTo(id uuid.UUID) int { return e.SpaceOf(id).along() }

// HeightOf is how high up in the air creature id is, in feet.
func (e *Encounter) HeightOf(id uuid.UUID) int {
	if a := e.actor(id); a != nil {
		return a.Height
	}
	return 0
}

// rise is the difference in height between two creatures.
func (e *Encounter) rise(a, b uuid.UUID) int {
	x, y := e.HeightOf(a), e.HeightOf(b)
	return max(x-y, y-x)
}

// give stores the space of creature id. A preview's copy of the encounter shares the
// facts of a parked creature, so they are replaced and not changed.
func (e *Encounter) give(id uuid.UUID, space Space) {
	if a := e.actor(id); a != nil && !a.Player && a.Foe != nil {
		facts := *a.Foe
		facts.Space = &space
		a.Foe = &facts
		return
	}
	e.Space = &space
}

// Place puts creature id at another distance along the ground.
func (e *Encounter) Place(id uuid.UUID, feet int) {
	if space := e.SpaceOf(id); space != nil {
		next := *space
		next.put(feet, next.Rise)
		e.give(id, next)
	}
}

// setHeight puts creature id at a height, over the same place on the ground.
func (e *Encounter) setHeight(id uuid.UUID, height int) {
	who := e.actor(id)
	if who == nil {
		return
	}
	who.Height = max(0, height)
	for _, a := range e.Actors {
		if a.Player || !who.Player && a.ID != id {
			continue
		}
		space := e.SpaceOf(a.ID)
		if space == nil || space.DistanceFeet == nil || a.Foe == nil && a.ID != e.npc().ID {
			continue
		}
		next := *space
		next.put(space.along(), e.rise(a.ID, e.player().ID))
		e.give(a.ID, next)
	}
}

// Raise takes creature id up or down to a height. It is no longer beside whoever it stood
// next to, nobody rides on, and a grapple that no longer reaches ends.
func (e *Encounter) Raise(id uuid.UUID, height int) {
	if a := e.actor(id); a == nil || a.Height == height {
		return
	}
	e.setHeight(id, height)
	e.unseat(id)
	e.leave(id)
	e.drag(id)
	e.actor(id).Beside = uuid.Nil
	e.EndGrapples()
}

// lifted reports a creature that a spell holds up in the air.
func (e *Encounter) lifted(a *EncounterActor) bool {
	return e.Lift != nil && e.Lift.On == a.ID && a.Height > 0
}

// flies reports a creature that gets about in the air by itself.
func (e *Encounter) flies(a *EncounterActor) bool {
	if e.Lift != nil && e.Lift.On == a.ID || a.IsProne() || a.IsIncapacitated() || actorSpeed(*a) == 0 {
		return false
	}
	if a.WalkBeforeFlight > 0 {
		return true
	}
	if a.Player {
		return false
	}
	block, bond := e.RosterOf(a.ID), e.bond(a.ID)
	switch {
	case block != nil:
		m, err := block.Record()
		return err == nil && srd521.CanFly(m, block, bond)
	case a.Foe != nil && a.Foe.Summon != nil:
		m, err := a.Foe.Summon.Record()
		return err == nil && m.Speeds["fly"] > 0
	}
	return false
}

// adrift is why creature a can't walk: it doesn't fly, and it is up in the air or gravity
// is turned around where it holds on.
func (e *Encounter) adrift(a *EncounterActor) string {
	if e.flies(a) {
		return ""
	}
	if e.holdsOn(a.ID) {
		if a.Player {
			return "Gravity is turned around here. You hold on to something fixed, and you would fall up if you walked away from it."
		}
		return a.Name + " holds on to something fixed, so that it doesn't fall up."
	}
	if a.Height == 0 || e.ceiled(a) {
		return ""
	}
	if a.Player {
		return "You hang in the air, with nothing in reach to push against."
	}
	return a.Name + " hangs in the air, with nothing in reach to push against."
}

// TakeHold has a spell hold creature id up at a height. Whoever it held before is let go
// first (LetGo).
func (e *Encounter) TakeHold(lift Lift, height int) {
	e.Lift = &lift
	e.Raise(lift.On, height)
}

// LetGo ends the hold of a spell. Levitate sets its creature down. One that Telekinesis
// held is no longer Restrained by it, and falls if it was up in the air (Falling).
func (e *Encounter) LetGo() {
	l := e.Lift
	if l == nil {
		return
	}
	e.Lift = nil
	a := e.actor(l.On)
	switch {
	case a == nil:
	case l.Floats:
		landed, _ := srd521.LevitateEnds(a.Height)
		e.Raise(a.ID, landed)
	default:
		e.loosens(a, func(c srd521.ConditionInstance) bool { return c.Source == srd521.SourceID(srd521.TelekinesisSpell) })
	}
}

// Falling are the creatures up in the air that nothing holds there. Under Reverse Gravity
// a creature falls the other way (Rising).
func (e *Encounter) Falling() []uuid.UUID {
	out := []uuid.UUID{}
	for i := range e.Actors {
		if a := &e.Actors[i]; a.Height > 0 && !e.lifted(a) && !e.reversed(a.ID) && !e.holdsOn(a.ID) && (a.HP <= 0 && !a.Player || !e.flies(a)) {
			out = append(out, a.ID)
		}
	}
	return out
}

// climb takes the first step of a flying creature toward the height of the other one. It
// returns the creature's new height, or -1 when the step is an ordinary one.
func (e *Encounter) climb(a *EncounterActor, kind string, space *Space) (int, error) {
	if kind != EncounterApproach || space.Rise <= 5 || !e.flies(a) {
		return -1, nil
	}
	if space.along() > 5 {
		if err := space.Move(kind); err != nil {
			return -1, err
		}
	} else if err := space.open(); err != nil {
		return -1, err
	}
	height := a.Height + 5
	if e.HeightOf(e.other().ID) < a.Height {
		height = a.Height - 5
	}
	space.put(space.along(), space.Rise-5)
	return height, nil
}

// Shove moves the other actor up to feet straight away from the active player, or toward
// it, in 5-foot steps, stopping where the declared path is blocked. It returns the feet
// moved.
func (e *Encounter) Shove(kind string, feet int) int {
	if e.Space == nil {
		return 0
	}
	space := *e.Space
	moved := 0
	for ; moved < feet; moved += 5 {
		before := space
		if e.penned(e.other().ID, e.Active().ID, kind, &space) != nil || space.Move(kind) != nil {
			break
		}
		if e.step(e.other().ID, e.npc().ID, before.along(), &space, true) != nil {
			space = before
			break
		}
	}
	e.Space = &space
	if moved > 0 {
		e.travel(e.other().ID, moved)
		e.noteGhastStenchMove(e.other().ID, true)
		if kind == EncounterApproach {
			e.cross(e.other().ID, e.Active().ID)
		}
	}
	e.EndGrapples()
	return moved
}

// Wrest takes a weapon away from foe id. It lies feet away from it.
func (e *Encounter) Wrest(id uuid.UUID, weapon Wrested) {
	if a := e.actor(id); a != nil && !a.Player {
		a.Wrested = &weapon
	}
}

// armed reports that foe id has what it makes an attack with.
func (e *Encounter) armed(id uuid.UUID, attack string) bool {
	a := e.actor(id)
	return a == nil || a.Wrested == nil || a.Wrested.Weapon != srd521.WeaponOf(attack)
}

// Disarmed reports a foe that something took its melee weapon from.
func (e *Encounter) Disarmed(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Wrested != nil && a.Wrested.Melee
}

// Wields is the weapon that foe id would attack with from where it stands, or nil when
// it holds none: its stat block lists what it carries as gear.
func (e *Encounter) Wields(id uuid.UUID) *Wrested {
	facts, ok := e.FactsOf(id)
	a, space := e.actor(id), e.SpaceOf(id)
	if !ok || a == nil || a.Player || a.Wrested != nil || space.along() < 0 {
		return nil
	}
	var m srd521.Monster
	var played []string
	err := errors.New("no stat block")
	switch {
	case facts.Foe != nil:
		m, err = facts.Foe.Record()
		played = facts.Foe.Attacks()
	case facts.Bandit != nil:
		m, _, err = facts.Bandit.Record()
		played = []string{"scimitar", "light-crossbow"}
	}
	if err != nil {
		return nil
	}
	var out *Wrested
	for _, action := range m.Actions {
		if action.Attack == nil || !slices.Contains(played, action.ID) || !slices.Contains(m.Gear, action.Name) {
			continue
		}
		melee := action.Attack.Kind == "melee"
		if out == nil || melee == (*space.DistanceFeet <= 5) {
			out = &Wrested{Weapon: action.ID, Label: action.Name, Melee: melee}
		}
	}
	return out
}

// FloatLeft is how far Levitate can still take the player up or down this turn, as part
// of their move.
func (e *Encounter) FloatLeft() int {
	left, err := e.MovementLeft()
	if err != nil || e.Lift == nil || !e.Lift.Floats || e.Lift.On != e.player().ID || !e.Active().Player || actorSpeed(*e.Active()) == 0 {
		return 0
	}
	return max(0, min(srd521.LevitateRiseFeet-e.Budget.Floated, left))
}

// Float takes the player up or down to a height by Levitate, as part of their move.
func (e *Encounter) Float(height int) error {
	feet := max(height-e.player().Height, e.player().Height-height)
	if height < 0 || feet == 0 || feet > e.FloatLeft() {
		return errors.New("Levitate takes you up or down by 20 feet a turn at most, as part of your move.")
	}
	e.Budget.Movement -= feet
	e.Budget.Floated += feet
	e.Raise(e.player().ID, height)
	return nil
}

// Fetches moves the active foe one step toward the weapon that it lost, and has it pick
// the weapon up when it gets there. It reports whether the foe moved.
func (e *Encounter) Fetches() bool {
	a := e.Active()
	if a.Wrested == nil {
		return false
	}
	moved := a.Wrested.Feet > 0
	if moved {
		if e.Spend(a.ID, EncounterRetreat) != nil {
			return false
		}
		next := *a.Wrested
		next.Feet -= 5
		a.Wrested = &next
	}
	if a.Wrested.Feet <= 0 {
		a.Wrested = nil
	}
	return moved
}
