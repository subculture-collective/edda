package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// An ally on its turn goes to a foe and fights it there. Edda keeps no map: everyone in
// the fight stands on one line that starts at the player, at the distance that is ruled
// for them. An ally 5 feet from the player has 20 feet to go to stand beside a foe at
// 30 feet.

// gap is how far creature a stands from creature b on that line, or -1 when nobody ruled
// where one of them is.
func (e *Encounter) gap(a, b uuid.UUID) int {
	x, y := e.GroundTo(a), e.GroundTo(b)
	if x < 0 || y < 0 {
		return -1
	}
	return max(x-y, y-x)
}

// Paired reports an ally that went to the other creature and still stands beside it.
func (e *Encounter) Paired(a, b uuid.UUID) bool {
	x, y := e.actor(a), e.actor(b)
	if x == nil || y == nil || x.Beside != b && y.Beside != a {
		return false
	}
	feet := e.gap(a, b)
	return feet >= 0 && feet <= 5 && e.rise(a, b) <= 5
}

// follow has the allies beside creature id keep their place there when the player moves
// and its distance changes by feet.
func (e *Encounter) follow(id uuid.UUID, feet int) {
	for i := range e.Actors {
		a := &e.Actors[i]
		if feet == 0 || !a.Ally || a.Beside != id || !e.Paired(a.ID, id) {
			continue
		}
		e.setDistance(a, max(0, e.GroundTo(a.ID)+feet))
	}
}

// drag ends the pairs with creature id, which is dragged away from the allies beside it.
func (e *Encounter) drag(id uuid.UUID) {
	for i := range e.Actors {
		if a := &e.Actors[i]; a.Ally && a.Beside == id {
			a.Beside = uuid.Nil
		}
	}
}

// setDistance rules how far an ally is from the player. Another copy of the encounter
// can share the ally's facts, so it gets its own.
func (e *Encounter) setDistance(a *EncounterActor, feet int) {
	facts, space := *a.Foe, *a.Foe.Space
	space.put(feet, space.Rise)
	facts.Space = &space
	a.Foe = &facts
}

// reach is how near ally a goes to a foe to attack it.
func reach(a *EncounterActor) int {
	if a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Insect() {
		return srd521.InsectJabFeet
	}
	if a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Draconic() {
		return srd521.DraconicRendFeet
	}
	return 5
}

// InReach reports two creatures of a fight within feet of each other, on the line or by a
// ruling. One of them can be the player.
func (e *Encounter) InReach(a, b uuid.UUID, feet int) bool {
	if e.Parted(a, b) || e.shelled(a, b) {
		return false
	}
	// The line starts at the player, who has a declared distance to everyone.
	if away := e.distanceBetween(a, b); away >= 0 {
		return away <= feet
	}
	along := e.gap(a, b)
	return e.within5(a, b) || along >= 0 && max(along, e.rise(a, b)) <= feet
}

// InSight is the nearest foe within feet of an ally that the ally can see, with nothing
// between them, or the first of several in initiative order. It is nil without one.
func (e *Encounter) InSight(ally uuid.UUID, feet int) *EncounterActor {
	var nearest *EncounterActor
	least := 0
	for i := range e.Actors {
		foe := &e.Actors[i]
		away := max(e.gap(ally, foe.ID), e.rise(ally, foe.ID))
		if !e.standing(foe.ID) || e.gap(ally, foe.ID) < 0 || away > feet || nearest != nil && away >= least ||
			e.Parted(ally, foe.ID) || e.shelled(ally, foe.ID) || !e.CanSee(ally, foe.ID) {
			continue
		}
		nearest, least = foe, away
	}
	return nearest
}

// way is how far ally a has to go to have foe within its reach, or -1 when it can't:
// it can't see the foe, something stands between them, the foe frightens it, or one of
// them is up in the air and the ally doesn't fly.
func (e *Encounter) way(a *EncounterActor, foe EncounterActor) int {
	feet := e.gap(a.ID, foe.ID)
	if w := e.Enclosing(a.ID); w != nil && w.Facts().Rolls {
		// A sphere has no room to walk.
		return -1
	}
	if feet < 0 || e.Parted(a.ID, foe.ID) || e.shelled(a.ID, foe.ID) || e.Mirage.parts(a.ID, foe.ID) || e.windBars(a.ID, a.ID, foe.ID) || !e.CanSee(a.ID, foe.ID) ||
		e.conditionsOf(*a).CanApproach(foe.ID.String()) != "" {
		return -1
	}
	rise, near := e.rise(a.ID, foe.ID), reach(a)
	if rise > near && !e.flies(a) || e.adrift(a) != "" {
		return -1
	}
	return max(0, (feet-near+4)/5*5, rise-near)
}

// Quarry is the foe that an ally with nobody to fight beside it goes to, and how far that
// is: the nearest one, or the first of several in initiative order. A steed goes first to
// a foe beside its caster while the caster is Incapacitated. It is nil without one.
func (e *Encounter) Quarry(ally uuid.UUID) (*EncounterActor, int) {
	a := e.actor(ally)
	if a == nil || !a.Ally || a.Foe == nil || a.Foe.Space == nil || a.Foe.Horse != nil || e.Mount != nil && e.Mount.Horse == ally || e.KeepsAway(ally) {
		return nil, 0
	}
	if foe := e.told(a); foe != nil {
		if feet := e.way(a, *foe); feet >= 0 {
			return foe, feet
		}
	}
	guards := a.IsSteed() && e.player().IsIncapacitated()
	var quarry *EncounterActor
	least, beside := 0, false
	for i := range e.Actors {
		foe := &e.Actors[i]
		if !e.standing(foe.ID) {
			continue
		}
		feet, near := e.way(a, *foe), guards && e.DistanceTo(foe.ID) <= 5
		if feet < 0 || quarry != nil && (near == beside && feet >= least || beside && !near) {
			continue
		}
		quarry, least, beside = foe, feet, near
	}
	return quarry, least
}

// CanReach reports an ally that can go to its quarry in one turn without the Dash action.
func (e *Encounter) CanReach(ally uuid.UUID) bool {
	foe, feet := e.Quarry(ally)
	return foe != nil && feet <= e.stride(e.actor(ally))
}

// CanNear reports an ally that can have its quarry within feet of it in one turn without the
// Dash action.
func (e *Encounter) CanNear(ally uuid.UUID, feet int) bool {
	foe, away := e.Quarry(ally)
	return foe != nil && away-(feet-reach(e.actor(ally))) <= e.stride(e.actor(ally))
}

// Cone is every foe in a Cone of this many feet that ally aims. On the line that a fight is
// played on, a Cone covers one side of the ally: the one with more foes that it sees, or else
// the one away from the player. The ally aims past the player and everyone who fights beside
// them.
func (e *Encounter) Cone(ally uuid.UUID, feet int) []uuid.UUID {
	from := e.GroundTo(ally)
	var sides [2][]uuid.UUID
	var seen [2]int
	for i := range e.Actors {
		a := &e.Actors[i]
		if a.Player || a.Ally || !e.standing(a.ID) || e.Away(a.ID) || !e.InReach(ally, a.ID, feet) {
			continue
		}
		at, sees := e.GroundTo(a.ID), e.CanSee(ally, a.ID)
		for side, in := range []bool{at >= from, at <= from} {
			if in {
				sides[side] = append(sides[side], a.ID)
			}
			if in && sees {
				seen[side]++
			}
		}
	}
	side := 0
	if seen[1] > seen[0] {
		side = 1
	}
	if seen[side] == 0 {
		return nil
	}
	return sides[side]
}

// Closing is how an ally's way to its quarry went.
type Closing struct {
	// Foe is the quarry, or nil when there is none that the ally can go to.
	Foe *EncounterActor
	// Feet is how far the ally went, and Beside says it is as near to the foe now as it
	// meant to go.
	Feet   int
	Beside bool
	// Dashed says it took the Dash action for it.
	Dashed bool
}

// CloseIn moves the active ally toward its quarry, 5 feet at a time, for as long as its
// movement lasts. With dash it takes the Dash action when it can't get there otherwise.
func (e *Encounter) CloseIn(dash bool) Closing {
	return e.ComeWithin(reach(e.Active()), dash)
}

// ComeWithin is CloseIn for an ally that stops as soon as its quarry is within this many
// feet of it.
func (e *Encounter) ComeWithin(within int, dash bool) Closing {
	a := e.Active()
	foe, feet := e.Quarry(a.ID)
	if foe == nil {
		return Closing{}
	}
	feet = max(0, feet-(within-reach(a)))
	went := Closing{Foe: foe}
	cost, err := e.moveCost()
	if err != nil {
		return went
	}
	// Against the wind each foot costs 1 extra foot.
	if e.Headwind(a.ID) && e.GroundTo(foe.ID) < e.GroundTo(a.ID) {
		cost += 5
	}
	if left, err := e.MovementLeft(); dash && err == nil && left > 0 && left < feet/5*cost {
		went.Dashed = e.Spend(a.ID, EncounterDash) == nil
	}
	went.Feet = e.walks(a, feet, cost, func() bool { return e.advanceTo(a, e.GroundTo(foe.ID), e.HeightOf(foe.ID)) })
	if went.Beside = went.Feet == feet; went.Beside && e.gap(a.ID, foe.ID) <= 5 {
		a.Beside = foe.ID
	}
	return went
}

// walks moves the active ally feet along the line, 5 feet at a time that cost this much, for
// as long as its movement lasts and advance finds nothing in the way. It returns how far the
// ally went.
func (e *Encounter) walks(a *EncounterActor, feet, cost int, advance func() bool) int {
	a.Beside = uuid.Nil
	gone := 0
	for gone < feet {
		left, err := e.MovementLeft()
		if err != nil || left < cost || !advance() {
			break
		}
		e.Budget.Movement -= cost
		e.Budget.Moved += 5
		e.travel(a.ID, 5)
		if gone += 5; a.winked() {
			break
		}
	}
	if gone > 0 {
		e.leave(a.ID)
	}
	return gone
}

// advanceTo moves an ally 5 feet along the line toward the place to feet from the player, at
// this height, or reports that a barrier stops it.
func (e *Encounter) advanceTo(a *EncounterActor, to, height int) bool {
	from := e.GroundTo(a.ID)
	next := from
	switch {
	case max(from-to, to-from) <= 5:
	case to < from:
		next = max(0, from-5)
	default:
		next = from + 5
	}
	space := *a.Foe.Space
	space.put(next, space.Rise)
	if e.step(a.ID, a.ID, from, &space, false) != nil {
		return false
	}
	facts := *a.Foe
	facts.Space = &space
	a.Foe = &facts
	if up := height - a.Height; up > 5 {
		e.setHeight(a.ID, a.Height+5)
	} else if up < -5 {
		e.setHeight(a.ID, a.Height-5)
	}
	e.settleQuelled()
	return true
}

// leave ends every ruling that creature id stands near another one, because it moved.
func (e *Encounter) leave(id uuid.UUID) {
	gone := func(one uuid.UUID) bool { return one == id }
	for i := range e.Actors {
		a := &e.Actors[i]
		space := e.SpaceOf(a.ID)
		if a.Player || space == nil {
			continue
		}
		mine := a.ID == id
		if mine && space.Near == nil && space.Within30 == nil || !mine && !slices.Contains(space.Near, id) && !slices.Contains(space.Within30, id) {
			continue
		}
		next := *space
		if mine {
			next.Near, next.Within30 = nil, nil
		} else {
			next.Near = slices.DeleteFunc(slices.Clone(next.Near), gone)
			next.Within30 = slices.DeleteFunc(slices.Clone(next.Within30), gone)
		}
		if a.Foe == nil {
			e.Space = &next
			continue
		}
		facts := *a.Foe
		facts.Space = &next
		a.Foe = &facts
	}
}
