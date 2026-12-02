package combat

import "github.com/google/uuid"

// Allies are friendly NPCs on the player's side (docs/multi-creature-encounters.md).
// An ally joins through a trusted fact, keeps its own facts in Foe, takes its
// turn in initiative order and is never the encounter's focus. Edda keeps no
// map: who stands next to whom comes from the declared within_5_feet rulings.

// SunderingBonus is the bonus Sundering Blow gives the next attack roll by
// another creature against its target.
const SunderingBonus = 5

// Allies lists the allies in initiative order, defeated ones included.
func (e *Encounter) Allies() []EncounterActor {
	var allies []EncounterActor
	for _, a := range e.Actors {
		if a.Ally {
			allies = append(allies, a)
		}
	}
	return allies
}

// IsFoe reports a creature of the encounter that fights against the player.
func (e *Encounter) IsFoe(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && !a.Player && !a.Ally
}

// IsAlly reports a living ally of the player in this encounter.
func (e *Encounter) IsAlly(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Ally && a.HP > 0
}

// within5 reports a declared ruling that a and b stand within 5 feet of each
// other. An unresolved ruling counts as no.
func (e *Encounter) within5(a, b uuid.UUID) bool {
	ok, err := e.Within5(a, b)
	return err == nil && ok
}

// AllyNear reports a living ally that is not Incapacitated and stands within
// 5 feet of creature id by a declared ruling.
func (e *Encounter) AllyNear(id uuid.UUID) bool {
	for _, a := range e.Actors {
		if a.Ally && a.HP > 0 && !a.IsIncapacitated() && a.ID != id && e.within5(a.ID, id) {
			return true
		}
	}
	return false
}

// EngagedFoe is the first living foe, in initiative order, ruled within 5
// feet of ally id, or nil.
func (e *Encounter) EngagedFoe(id uuid.UUID) *EncounterActor {
	for i := range e.Actors {
		if a := &e.Actors[i]; !a.Player && !a.Ally && a.HP > 0 && e.within5(id, a.ID) {
			return a
		}
	}
	return nil
}

// EngagedAlly is the first living ally, in initiative order, ruled within 5
// feet of foe id, or nil.
func (e *Encounter) EngagedAlly(id uuid.UUID) *EncounterActor {
	for i := range e.Actors {
		if a := &e.Actors[i]; a.Ally && a.HP > 0 && e.within5(id, a.ID) {
			return a
		}
	}
	return nil
}

// Sunder records the player's Sundering Blow on target.
func (e *Encounter) Sunder(target, by uuid.UUID) {
	if a := e.actor(target); a != nil {
		a.SunderedBy = by
	}
}

// TakeSundering spends target's Sundering Blow on an attack roll by attacker
// and returns its bonus: 0 when there is none, or when the attacker is the
// Barbarian who struck it.
func (e *Encounter) TakeSundering(target, attacker uuid.UUID) int {
	a := e.actor(target)
	if a == nil || a.SunderedBy == uuid.Nil || a.SunderedBy == attacker {
		return 0
	}
	a.SunderedBy = uuid.Nil
	return SunderingBonus
}

// AllyFacts are ally id's declared facts, or nil.
func (e *Encounter) AllyFacts(id uuid.UUID) *FoeFacts {
	if a := e.actor(id); a != nil && a.Ally {
		return a.Foe
	}
	return nil
}
