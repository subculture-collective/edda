package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Banishment, Contagion, Compulsion, Heat Metal and Calm Emotions on the
// encounter (SRD 5.2.1 PDF pp. 112, 114, 117, 119 and 139; adapted, see
// Attribution).

const (
	// TurnEffectHeatMetal is Heat Metal on the creature that holds or wears the
	// object: Choice names the object's kind, Dice and DC repeat its damage and
	// save, and Amount is 1 while the creature has dropped it. It picks a
	// dropped weapon up as its turn starts.
	TurnEffectHeatMetal = "heat-metal"
	// TurnEffectSeared is the Disadvantage on attack rolls and ability checks
	// of a creature that kept the red-hot object, until the start of the
	// caster's next turn. It doesn't need the caster's Concentration.
	TurnEffectSeared = "heat-metal-seared"
	// TurnEffectCalm is Calm Emotions on a creature its caster keeps from being
	// Charmed or Frightened: immunity to both, and the ones it already had
	// suppressed.
	TurnEffectCalm = "calm-emotions"
)

// Banish sends target to the demiplane of cast. Its grapples end; its space
// ruling is kept, so it comes back to the space it left.
func (e *Encounter) Banish(target uuid.UUID, cast string) {
	if a := e.actor(target); a != nil {
		a.Banished = cast
		e.EndGrapples()
	}
}

// Outlast keeps an affliction whose Concentration ran its whole span on the
// creature until the turn the span ends at.
func (e *Encounter) Outlast(target uuid.UUID, castID string) {
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == target && a.CastID == castID {
			a.Concentration = false
		}
	}
}

// Calmed reports a creature Calm Emotions makes immune to Charmed and
// Frightened.
func (e *Encounter) Calmed(id uuid.UUID) bool {
	return e != nil && e.turnEffectOn(id, TurnEffectCalm) != nil
}

// Seared reports a creature that kept Heat Metal's object: its attack rolls
// and ability checks have Disadvantage.
func (e *Encounter) Seared(id uuid.UUID) bool {
	return e != nil && e.turnEffectOn(id, TurnEffectSeared) != nil
}

// HeatedOn is Heat Metal on a creature, or nil.
func (e *Encounter) HeatedOn(id uuid.UUID) *TurnEffect {
	return e.turnEffectOn(id, TurnEffectHeatMetal)
}

// Dropped reports a creature that let go of Heat Metal's weapon and hasn't had
// a turn to pick it up.
func (e *Encounter) Dropped(id uuid.UUID) bool {
	t := e.HeatedOn(id)
	return t != nil && t.Amount == 1
}

// Drop records whether id let go of Heat Metal's weapon.
func (e *Encounter) Drop(id uuid.UUID, dropped bool) {
	if t := e.HeatedOn(id); t != nil {
		t.Amount = 0
		if dropped {
			t.Amount = 1
		}
	}
}

// contagious reports Contagion's Disadvantage on id's saves with ability while
// the spell, cast or stored in a glyph, keeps it Poisoned.
func (e *Encounter) contagious(id uuid.UUID, ability string) bool {
	actor := e.actor(id)
	return actor != nil && slices.ContainsFunc(e.Afflictions, func(a Affliction) bool {
		return a.TargetID == id && (a.Spell == srd521.ContagionSpell || a.Source == srd521.SourceID(srd521.ContagionSpell)) && a.Choice == ability &&
			slices.ContainsFunc(actor.Instances, func(c srd521.ConditionInstance) bool { return c.ID == a.InstanceID && !c.Quelled })
	})
}

// Settle stops a record's repeated saves without giving another condition:
// after three failures Contagion lasts its whole span.
func (e *Encounter) Settle(target uuid.UUID, castID string) { e.Petrify(target, castID, "") }

// Witnessed ends Calm Emotions' indifference on the creatures that see target,
// who is on their side of the fight, take damage.
func (e *Encounter) Witnessed(target uuid.UUID) []Affliction {
	if e == nil || e.Status != "active" || e.actor(target) == nil {
		return nil
	}
	hurt := e.actor(target)
	ours := func(a *EncounterActor) bool { return a.Player || a.Ally }
	var ended []Affliction
	for _, a := range slices.Clone(e.Afflictions) {
		if a.Order != srd521.CalmIndifferent || a.TargetID == target {
			continue
		}
		if seer := e.actor(a.TargetID); seer == nil || ours(seer) == ours(hurt) {
			if gone := e.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	return ended
}
