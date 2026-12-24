package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A Prismatic Wall is a Wall that a creature can walk through, at a price. The fight
// keeps it on the line from the player to the creatures that the player fights, so that
// it can tell who goes through it and who is near it.

// mindless is the highest Intelligence of a creature that walks into the light because
// it doesn't know better.
const mindless = 4

// globeFeet is how far a globe reaches from its middle.
func (w Wall) globeFeet() int { return w.Facts().Room / 2 }

// beyond reports a point on the line, feet from the player, that is past a flat wall or
// inside a globe.
func (w Wall) beyond(at int) bool {
	if w.Around {
		return max(at-*w.Middle, *w.Middle-at) <= w.globeFeet()
	}
	return at >= *w.Middle
}

// from is how far the wall is from a point on the line. It is 0 beside it.
func (w Wall) from(at int) int {
	switch off := max(at-*w.Middle, *w.Middle-at); {
	case w.Around && off <= w.globeFeet():
		return w.globeFeet() - off
	case w.Around:
		return off - w.globeFeet() - 5
	case at >= *w.Middle:
		return off
	default:
		return off - 5
	}
}

// findLayers says where a Prismatic Wall stands. The fight keeps the place it knew, and
// otherwise works it out from who is on which side: a flat wall leaves the nearest
// creature on its other side 5 feet of room, unless that creature is next to the player.
func (e *Encounter) findLayers(w *Wall) {
	if !w.Facts().Layered {
		return
	}
	if i := slices.IndexFunc(e.Walls, func(old Wall) bool { return old.CastID == w.CastID }); i >= 0 {
		w.Middle = e.Walls[i].Middle
	}
	if w.Middle != nil {
		return
	}
	player := e.player().ID
	if w.Around {
		inside := func(is bool) int {
			return e.nearest(func(id uuid.UUID) bool { return slices.Contains(w.Shut, id) == is })
		}
		w.Middle = centre(slices.Contains(w.Shut, player), inside(true), inside(false), w.globeFeet())
		return
	}
	if feet := e.nearest(func(id uuid.UUID) bool { return w.sides(player, id) }); feet >= 0 {
		feet = max(feet-5, min(feet, 5))
		w.Middle = &feet
	}
}

// passLayers follows a step of creature mover, which takes the player and foe from one
// distance to another, through the Prismatic Walls. It says which of them stops it: a
// creature that the light harms doesn't walk into it, unless it doesn't know better.
func (e *Encounter) passLayers(mover, foe uuid.UUID, from, to int, forced bool) error {
	if !slices.ContainsFunc(e.Walls, func(w Wall) bool { return w.Middle != nil }) || from == to {
		return nil
	}
	player, walls := e.player().ID, slices.Clone(e.Walls)
	crossings, sides := []Crossing{}, []Crossing{}
	for i := range walls {
		w := &walls[i]
		if w.Middle == nil {
			continue
		}
		apart, way := w.sides(player, foe), 5
		if to < from {
			way = -5
		}
		if apart != (w.beyond(0) != w.beyond(from)) {
			// The wall isn't on the way between these two as the fight has it.
			if apart && to < from {
				return fmt.Errorf("The %s stands in the way.", w.Label)
			}
			continue
		}
		free := slices.Contains(w.Free, mover)
		for at := from; at != to; at += way {
			next := *w.Middle
			var crosses, nears bool
			if mover == player {
				next += way
				moved := *w
				moved.Middle = &next
				crosses, nears = w.beyond(0) != moved.beyond(0), w.from(0) > srd521.PrismaticNear && moved.from(0) <= srd521.PrismaticNear
			} else {
				crosses, nears = w.beyond(at) != w.beyond(at+way), w.from(at) > srd521.PrismaticNear && w.from(at+way) <= srd521.PrismaticNear
			}
			if crosses && !free && !forced && !e.walksIn(mover) {
				return fmt.Errorf("The %s stands in the way.", w.Label)
			}
			if nears && !free {
				crossings = append(crossings, Crossing{Creature: mover, Wall: w.CastID, Near: true})
			}
			if crosses {
				sides = append(sides, Crossing{Creature: mover, Wall: w.CastID})
			}
			w.Middle = &next
		}
	}
	e.Walls = walls
	for _, x := range sides {
		e.changeSide(x.Wall, x.Creature)
	}
	e.crossings = slices.Concat(e.crossings, crossings, sides)
	if mover == player && len(sides) > 0 {
		e.SetWalls(e.Walls)
	}
	return nil
}

// shiftLayers follows a teleport of the player, feet along the line. Whoever teleports
// past the light isn't harmed by it.
func (e *Encounter) shiftLayers(feet int) {
	player := e.player().ID
	for _, w := range slices.Clone(e.Walls) {
		if w.Middle == nil {
			continue
		}
		next, moved := *w.Middle+feet, w
		moved.Middle = &next
		e.Walls = slices.Clone(e.Walls)
		e.Walls[slices.IndexFunc(e.Walls, func(x Wall) bool { return x.CastID == w.CastID })].Middle = &next
		if w.beyond(0) != moved.beyond(0) {
			e.changeSide(w.CastID, player)
			e.crossings = append(e.crossings, Crossing{Creature: player, Wall: w.CastID})
		}
	}
}

// walksIn reports a creature that walks into the light of a Prismatic Wall because it
// doesn't know better.
func (e *Encounter) walksIn(id uuid.UUID) bool {
	facts, ok := e.FactsOf(id)
	if !ok {
		return false
	}
	var block srd521.Monster
	var err error
	switch {
	case facts.Foe != nil:
		block, err = facts.Foe.Record()
	case facts.Beast != nil:
		block, err = facts.Beast.Pinned()
	case facts.Bandit != nil:
		block, _, err = facts.Bandit.Record()
	default:
		return false
	}
	return err == nil && block.Abilities["int"].Score > 0 && block.Abilities["int"].Score <= mindless
}

// WalksThrough reports that the active creature goes on through the Prismatic Wall that
// keeps it from the player: the wall doesn't harm it, or it doesn't know better.
func (e *Encounter) WalksThrough() bool {
	id := e.Active().ID
	return e.Space.Behind.Layers && (e.walksIn(id) || !slices.ContainsFunc(e.Walls, func(w Wall) bool {
		return w.Facts().Layered && w.sides(e.player().ID, id) && !slices.Contains(w.Free, id)
	}))
}

// Glaring is the Prismatic Wall that creature id is so near that its light can blind it,
// or nil. Whether the creature sees it is not the wall's to say.
func (e *Encounter) Glaring(id uuid.UUID) *Wall {
	feet := e.DistanceTo(id)
	if id == e.player().ID {
		feet = 0
	}
	for i := range e.Walls {
		if w := &e.Walls[i]; w.Middle != nil && feet >= 0 && !slices.Contains(w.Free, id) && w.from(feet) <= srd521.PrismaticNear {
			return w
		}
	}
	return nil
}

// LayersFrom is how far creature id is at most from the nearest Prismatic Wall in the
// fight, or -1 when there is none.
func (e *Encounter) LayersFrom(id uuid.UUID) int {
	feet, least := max(0, e.DistanceTo(id)), -1
	if id == e.player().ID {
		feet = 0
	}
	for _, w := range e.Walls {
		if !w.Facts().Layered {
			continue
		}
		contract, _ := srd521.StorySpellByID(w.Spell)
		off := feet + contract.RangeFeet
		if w.Middle != nil {
			off = w.from(feet)
		}
		if least < 0 || off < least {
			least = off
		}
	}
	return least
}
