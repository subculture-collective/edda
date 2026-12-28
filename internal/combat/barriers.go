package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Barrier is a spell of the player that stops some creatures, or some spells, 10
// feet around its middle: Magic Circle, Antilife Shell and Globe of Invulnerability. A
// Faithful Hound is one too (hound.go), which reaches less far and stops nobody.
// The caster's record of the spell says what it is and who was inside at first. While
// the fight lasts, the fight says who is.
type Barrier struct {
	CastID uuid.UUID `json:"cast_id"`
	Spell  string    `json:"spell"`
	Label  string    `json:"label"`
	Slot   int       `json:"slot,omitempty"`
	// Reach is how far it reaches from its middle, or 0 for the 10 feet of the others.
	Reach int `json:"reach,omitempty"`
	// Keeps marks a Magic Circle cast in reverse, which keeps creatures in.
	Keeps bool `json:"keeps,omitempty"`
	// Stops are the creatures of the fight that it stops, and Inside those inside it.
	Stops  []uuid.UUID `json:"stops,omitempty"`
	Inside []uuid.UUID `json:"inside,omitempty"`
	// Middle is how far the middle is from the player, on the line to the creatures
	// that the player fights: 5 is one step toward them, -5 one step away from them.
	// It is nil when nobody can tell, and then nobody in the fight enters or leaves.
	Middle *int `json:"middle,omitempty"`
	// Broken says that the caster pressed the barrier against a creature it stops,
	// which ends the spell.
	Broken bool `json:"broken,omitempty"`
	// The rest is for the ground of a Forbiddance or a Hallow (holy_ground.go). Effect is
	// the damage type of a Forbiddance or the extra effect of a Hallow, and Type the damage
	// type of that effect. Affects are the creatures that
	// the Forbiddance hurts or that the extra effect works on, whether they are inside or
	// not, and Free the ones that said the password.
	Effect  string      `json:"effect,omitempty"`
	Type    string      `json:"damage_type,omitempty"`
	Affects []uuid.UUID `json:"affects,omitempty"`
	Free    []uuid.UUID `json:"free,omitempty"`
	// Entered came in and nothing has come of it yet, and Struck are the turns on which
	// entering last hurt a creature.
	Entered []uuid.UUID          `json:"entered,omitempty"`
	Struck  map[uuid.UUID]string `json:"struck,omitempty"`
}

// follows reports a barrier that moves with its caster, the player.
func (b Barrier) follows() bool { return srd521.BarrierFollows(b.Spell) }

// has reports a creature inside it.
func (b Barrier) has(id uuid.UUID) bool { return slices.Contains(b.Inside, id) }

// put says whether a creature is inside it now.
func (b *Barrier) put(id uuid.UUID, inside bool) {
	switch {
	case inside && !b.has(id):
		b.Inside = append(slices.Clone(b.Inside), id)
	case !inside:
		b.Inside = slices.DeleteFunc(slices.Clone(b.Inside), func(one uuid.UUID) bool { return one == id })
	}
}

// reaches reports a point inside it that is feet from its middle.
func (b Barrier) reaches(feet int) bool {
	reach := srd521.BarrierFeet
	if b.Reach > 0 {
		reach = b.Reach
	}
	return max(feet, -feet) <= reach
}

// SetBarriers puts the barriers that stand now around the creatures of the fight. One
// that the fight already knows keeps its middle and who is inside.
func (e *Encounter) SetBarriers(barriers []Barrier) {
	for i := range barriers {
		b := &barriers[i]
		if j := slices.IndexFunc(e.Barriers, func(old Barrier) bool { return old.CastID == b.CastID }); j >= 0 {
			old := e.Barriers[j]
			b.Inside, b.Middle, b.Broken = old.Inside, old.Middle, old.Broken
			b.Free, b.Entered, b.Struck = old.Free, old.Entered, old.Struck
			continue
		}
		e.place(b)
	}
	e.Barriers = barriers
	e.settleQuelled()
}

// nearest is the distance of the nearest foe still in the fight that is one of those
// that is reports, or -1 when there is none.
func (e *Encounter) nearest(is func(uuid.UUID) bool) int {
	least := -1
	for _, foe := range e.Foes() {
		if d := e.GroundTo(foe.ID); d >= 0 && e.Living(foe.ID) && is(foe.ID) && (least < 0 || d < least) {
			least = d
		}
	}
	return least
}

// centre works out how far the middle of a circle is from the player: from whether the
// player is inside it, and from the distance of the nearest creature inside and of the
// nearest outside, where -1 is none. It is nil when nobody can tell.
func centre(player bool, in, out, radius int) *int {
	middle := 0
	switch {
	case !player && in < 0:
		return nil
	case !player:
		middle = max(radius+5, in)
	case in >= 0:
		middle = min(max(0, in-radius), radius)
	case out >= 0:
		middle = max(min(0, out-radius-5), -radius)
	}
	return &middle
}

// place works out where the middle of a barrier is from who is inside it, or who is
// inside one with its caster in the middle. A hound is beside its caster until the
// player sends it elsewhere.
func (e *Encounter) place(b *Barrier) {
	player := e.player().ID
	if b.Spell == srd521.FaithfulHoundSpell {
		b.put(player, true)
	}
	if b.Spell != srd521.MagicCircleSpell && b.has(player) {
		for _, foe := range e.Foes() {
			if d := e.GroundTo(foe.ID); d >= 0 {
				b.put(foe.ID, b.reaches(d))
			}
		}
		b.Middle = new(int)
		return
	}
	stopped := func(inside bool) int {
		return e.nearest(func(id uuid.UUID) bool { return slices.Contains(b.Stops, id) && b.has(id) == inside })
	}
	b.Middle = centre(b.has(player), stopped(true), stopped(false), srd521.BarrierFeet)
}

// pass follows one step of creature mover through barriers. The step takes the player
// and foe from one distance to another. It returns the barriers after it, or why one
// of them stops it. forced marks a creature that something else moves.
func (e *Encounter) pass(barriers []Barrier, mover, foe uuid.UUID, from, to int, forced bool) ([]Barrier, error) {
	if len(barriers) == 0 || from == to {
		return barriers, nil
	}
	player, out := e.player().ID, slices.Clone(barriers)
	// Inside an Antimagic Field no barrier stops anybody.
	quelled := e.antimagic() != nil && min(from, to) <= srd521.BarrierFeet
	for i := range out {
		b := &out[i]
		if b.Middle == nil {
			continue
		}
		middle, stops := *b.Middle, slices.Contains(b.Stops, foe) && !quelled
		switch {
		case mover != player || b.follows():
			was, is := b.reaches(from-middle), b.reaches(to-middle)
			switch {
			case was == is:
				continue
			case mover == player:
				b.Broken = b.Broken || stops
			case stops && (b.follows() || !forced && is != b.Keeps && (b.Spell == srd521.MagicCircleSpell || b.ground())):
				return nil, fmt.Errorf("The %s stands in the way.", b.Label)
			}
			b.cross(foe, is)
		default:
			middle += to - from
			b.Middle = &middle
			b.cross(player, b.reaches(middle))
		}
	}
	return out, nil
}

// step has creature mover go one step through the barriers and the layers of light, or
// says what stops it. The step takes the player and foe from one distance along the ground
// to the one in space, which then has the walls that stand between them.
func (e *Encounter) step(mover, foe uuid.UUID, from int, space *Space, forced bool) error {
	to := space.along()
	if from < 0 || to < 0 {
		return nil
	}
	if to < from && e.windBars(mover, e.player().ID, foe) {
		return fmt.Errorf("The %s stands in the way.", windWallLabel)
	}
	if err := e.chained(mover); err != nil {
		return err
	}
	after, err := e.pass(e.Barriers, mover, foe, from, to, forced)
	if err != nil {
		return err
	}
	anchor, err := e.tethered(mover, from, to)
	if err != nil {
		return err
	}
	if err := e.passLayers(mover, foe, from, to, forced); err != nil {
		return err
	}
	e.Anchor = anchor
	e.treads(mover, foe, from, to, forced)
	if mover == e.player().ID {
		e.followHand(foe, to-from)
	}
	if e.Barriers = after; len(e.Walls) > 0 {
		*space = e.walled(foe, *space)
	}
	e.settleQuelled()
	return nil
}

// farthest is the longest way that the player's teleport to feet from each creature
// takes them on the line to one of them, and that creature.
func (e *Encounter) farthest(feet map[uuid.UUID]int) (far uuid.UUID, way int) {
	for _, foe := range e.Foes() {
		to, ok := feet[foe.ID]
		if by := to - e.GroundTo(foe.ID); ok && (far == uuid.Nil || max(by, -by) > max(way, -way)) {
			far, way = foe.ID, by
		}
	}
	return far, way
}

// jump follows the player's teleport to feet from each creature. The longest way on the
// line to one of them says where the barriers' middles are now.
func (e *Encounter) jump(feet map[uuid.UUID]int) {
	for _, foe := range e.Foes() {
		if to, ok := feet[foe.ID]; ok {
			e.follow(foe.ID, to-e.GroundTo(foe.ID))
			e.followHand(foe.ID, to-e.GroundTo(foe.ID))
		}
	}
	far, way := e.farthest(feet)
	for i := range e.Barriers {
		b := e.Barriers[i : i+1]
		for id, to := range feet {
			if !b[0].follows() && id != far {
				continue
			}
			if after, err := e.pass(b, e.player().ID, id, e.GroundTo(id), to, false); err == nil {
				b = after
			}
		}
		e.Barriers = slices.Concat(e.Barriers[:i:i], b, e.Barriers[i+1:])
	}
	e.shiftLayers(way)
	e.shiftGear(way)
	e.settleQuelled()
}

// CircleAgainst reports a Magic Circle that gives attacker Disadvantage on its attack
// rolls against target, and keeps it from charming, frightening or possessing target.
func (e *Encounter) CircleAgainst(attacker, target uuid.UUID) bool {
	return e != nil && !e.Quelled(attacker) && !e.Quelled(target) && slices.ContainsFunc(e.Barriers, func(b Barrier) bool {
		return b.Spell == srd521.MagicCircleSpell && slices.Contains(b.Stops, attacker) && b.has(target) != b.Keeps
	})
}

// shelled reports an Antilife Shell between two creatures, at least one of which it
// stops.
func (e *Encounter) shelled(a, b uuid.UUID) bool {
	return slices.ContainsFunc(e.Barriers, func(x Barrier) bool {
		return x.follows() && x.has(a) != x.has(b) && (slices.Contains(x.Stops, a) || slices.Contains(x.Stops, b))
	})
}

// Globed reports a Globe of Invulnerability that keeps a spell of a level, which
// caster casts, from target.
func (e *Encounter) Globed(caster, target uuid.UUID, level int) bool {
	return e != nil && slices.ContainsFunc(e.Barriers, func(b Barrier) bool {
		return b.Spell == srd521.GlobeSpell && srd521.GlobeBlocks(b.Slot, level, true, b.has(caster), b.has(target))
	})
}

// TakeBarred names the barrier that stopped the active creature on its way to the
// player, once, or is "".
func (e *Encounter) TakeBarred() string {
	out := e.barred
	e.barred = ""
	return out
}
