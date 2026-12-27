package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Ink is the cloud of ink that an Octopus released before it swam away
// (docs/underwater-combat.md). Edda keeps no map, so the ink hides the Octopus from the
// creatures it lay between, and them from it, until one of the two moves.
type Ink struct {
	Creature uuid.UUID `json:"creature"`
	// Round and Turn are when it was released. It lasts for 1 minute.
	Round int         `json:"round"`
	Turn  int         `json:"turn"`
	Hides []uuid.UUID `json:"hides,omitempty"`
}

// over reports ink that has been in the water for a minute.
func (i Ink) over(e *Encounter) bool {
	last := i.Round + srd521.InkRounds
	return e.Round > last || e.Round == last && e.Turn > i.Turn
}

// inkOf is the ink that creature id released and that is still in the water, or nil.
func (e *Encounter) inkOf(id uuid.UUID) *Ink {
	i := slices.IndexFunc(e.Ink, func(k Ink) bool { return k.Creature == id && !k.over(e) })
	if i < 0 {
		return nil
	}
	return &e.Ink[i]
}

// inkHides reports ink between two creatures.
func (e *Encounter) inkHides(a, b uuid.UUID) bool {
	return slices.ContainsFunc(e.Ink, func(k Ink) bool {
		return !k.over(e) && (k.Creature == a && slices.Contains(k.Hides, b) || k.Creature == b && slices.Contains(k.Hides, a))
	})
}

// leavesInk has a creature that moved see past the ink, and be seen past it. A preview's
// copy of the encounter shares the ink, so this changes a copy.
func (e *Encounter) leavesInk(id uuid.UUID) {
	if len(e.Ink) == 0 {
		return
	}
	e.Ink = slices.Clone(e.Ink)
	for i := range e.Ink {
		k := &e.Ink[i]
		if k.Creature == id {
			k.Hides = nil
		}
		k.Hides = slices.DeleteFunc(slices.Clone(k.Hides), func(o uuid.UUID) bool { return o == id })
	}
}

// swimsRoundInk has the creature whose turn starts see past the ink: one that Edda plays
// swims around it, as it goes to its foes. The player chooses to.
func (e *Encounter) swimsRoundInk() {
	if a := e.Active(); !a.Player && e.inkOf(a.ID) == nil && actorSpeed(*a) >= 5 && !a.IsIncapacitated() {
		e.leavesInk(a.ID)
	}
}

// KeepsAway reports an Octopus that fled in its ink. It doesn't go back to its foes while
// the ink lasts.
func (e *Encounter) KeepsAway(id uuid.UUID) bool { return e.inkOf(id) != nil }

// InkDue lists the creatures that release their ink because the active creature ends its
// turn within 5 feet of them, as its enemy: they have their Reaction and the use of the
// day, and somewhere to go. A strong current would disperse the ink at once, so they
// don't use it there.
func (e *Encounter) InkDue() []uuid.UUID {
	near := e.Active()
	if e.Status != "active" || e.Water != srd521.CalmWater || !near.Standing() || e.Away(near.ID) {
		return nil
	}
	var out []uuid.UUID
	for i := range e.Actors {
		a := &e.Actors[i]
		if a.Player || !a.Standing() || a.ReactionSpent || a.IsIncapacitated() || e.Away(a.ID) || a.UseSpent(srd521.InkCloud) ||
			a.Shape != nil || a.HasFrom(srd521.ConditionCharmed, near.ID.String()) || a.Ally == (near.Player || near.Ally) || !e.InReach(a.ID, near.ID, srd521.InkFeet) || e.SpaceOf(a.ID) == nil {
			continue
		}
		facts, _ := e.FactsOf(a.ID)
		if m, ok := facts.record(); !ok || !m.ReleasesInk() {
			continue
		}
		trial := *e
		if _, feet := trial.fleeWay(a); feet > 0 {
			out = append(out, a.ID)
		}
	}
	return out
}

// ReleaseInk has a creature of InkDue spend its Reaction and its use, fill the 5-foot
// Cube around it with ink and swim away. It returns how far it swam.
func (e *Encounter) ReleaseInk(id uuid.UUID) int {
	feet, reacts := e.flee(id)
	if !reacts {
		return 0
	}
	a := e.actor(id)
	a.Beside = uuid.Nil
	a.SpentUses = append(slices.Clone(a.SpentUses), srd521.InkCloud)
	k := Ink{Creature: id, Round: e.Round, Turn: e.Turn}
	for _, o := range e.Actors {
		if o.ID != id && o.Standing() {
			k.Hides = append(k.Hides, o.ID)
		}
	}
	e.Ink = append(slices.DeleteFunc(slices.Clone(e.Ink), func(k Ink) bool { return k.over(e) }), k)
	return feet
}
