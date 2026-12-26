package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The phantom watchdog of a Faithful Hound stands in the fight like a barrier that
// stops nobody: its middle is the hound's space, and inside are the creatures within 5
// feet of it.

// HoundBarrier is the hound of a cast, before the fight places it.
func HoundBarrier(cast uuid.UUID) Barrier {
	spell, _ := srd521.StorySpellByID(srd521.FaithfulHoundSpell)
	return Barrier{CastID: cast, Spell: spell.ID, Label: spell.Label, Reach: srd521.HoundReach}
}

// HoundPosts are the creatures of the fight that the hound can stand beside, the player
// among them. from is where it sets out: its own space, or the player's when cast is
// one that the fight doesn't hold yet.
func (e *Encounter) HoundPosts(cast uuid.UUID) []uuid.UUID {
	from := 0
	if b := e.hound(cast); b != nil && b.Middle != nil {
		from = *b.Middle
	}
	reach := func(at int) bool { return max(at-from, from-at) <= srd521.HoundMove+srd521.HoundReach }
	out := []uuid.UUID{}
	if reach(0) {
		out = append(out, e.player().ID)
	}
	for _, foe := range e.Foes() {
		if d := e.GroundTo(foe.ID); d >= 0 && e.Living(foe.ID) && reach(d) {
			out = append(out, foe.ID)
		}
	}
	return out
}

// PostHound has the hound stand beside a creature of the fight, on the player's side of
// a foe.
func (e *Encounter) PostHound(cast, beside uuid.UUID) error {
	if !slices.Contains(e.HoundPosts(cast), beside) {
		return fmt.Errorf("The hound can't get there.")
	}
	b := HoundBarrier(cast)
	if beside == e.player().ID {
		e.place(&b)
	} else {
		middle := max(0, e.GroundTo(beside)-srd521.HoundReach)
		b.Middle, b.Inside = &middle, []uuid.UUID{beside}
		b.put(e.player().ID, b.reaches(middle))
	}
	if old := e.hound(cast); old != nil {
		*old = b
	} else {
		e.Barriers = append(slices.Clone(e.Barriers), b)
	}
	return nil
}

func (e *Encounter) hound(cast uuid.UUID) *Barrier {
	i := slices.IndexFunc(e.Barriers, func(b Barrier) bool { return b.CastID == cast && b.Spell == srd521.FaithfulHoundSpell })
	if i < 0 {
		return nil
	}
	return &e.Barriers[i]
}

// HoundBite is a hound of the player and the foe that it bites.
type HoundBite struct{ Cast, Foe uuid.UUID }

// HoundBites are what the player's hounds bite as the player's turn starts: each one
// foe within 5 feet of it.
func (e *Encounter) HoundBites() []HoundBite {
	out := []HoundBite{}
	for _, b := range e.Barriers {
		if b.Spell != srd521.FaithfulHoundSpell {
			continue
		}
		if i := slices.IndexFunc(b.Inside, func(id uuid.UUID) bool { return e.standing(id) && e.HeightOf(id) <= 5 && !e.Quelled(id) }); i >= 0 {
			out = append(out, HoundBite{Cast: b.CastID, Foe: b.Inside[i]})
		}
	}
	return out
}
