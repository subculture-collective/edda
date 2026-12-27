package combat

import (
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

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
		if a.Ally && a.HP > 0 && !a.IsIncapacitated() && a.ID != id && !e.Away(a.ID) && e.within5(a.ID, id) {
			return true
		}
	}
	return false
}

// EngagedFoe is the first foe still standing, in initiative order, ruled within
// 5 feet of ally id, or nil. An ally leaves a knocked-out foe alone, and can't
// reach one that is away.
func (e *Encounter) EngagedFoe(id uuid.UUID) *EncounterActor {
	for i := range e.Actors {
		if a := &e.Actors[i]; !a.Player && !a.Ally && a.Standing() && !e.Away(a.ID) && e.within5(id, a.ID) {
			return a
		}
	}
	return nil
}

// EngagedAlly is the first living ally, in initiative order, ruled within 5
// feet of foe id, or nil. A foe that an ally Charmed can't attack that one.
func (e *Encounter) EngagedAlly(id uuid.UUID) *EncounterActor {
	foe := e.actor(id)
	for i := range e.Actors {
		if a := &e.Actors[i]; a.Ally && a.HP > 0 && !e.Away(a.ID) && e.within5(id, a.ID) && (foe == nil || !foe.HasFrom(srd521.ConditionCharmed, a.ID.String())) {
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

// AllyDodge is DodgeDisadvantage while ally target's Dodge works against
// attacker, a foe ruled within 5 feet of it: the ally is Dodging, is not
// Incapacitated, its Speed is not 0 and its conditions and the attacker's let
// it see the attacker. Edda keeps no sight ruling between two NPCs, so only
// conditions (Blinded, Invisible) take the benefit away. It is "" otherwise.
func (e *Encounter) AllyDodge(target, attacker uuid.UUID) string {
	t, a := e.actor(target), e.actor(attacker)
	if t == nil || a == nil || !t.Ally || !t.Dodging || t.IsIncapacitated() || actorSpeed(*t) == 0 || !srd521.CanSee(e.seenBy(*t, *a), e.seenBy(*a, *t)) {
		return ""
	}
	return DodgeDisadvantage
}

// ReleaseServant frees a creature that Planar Binding held. It takes no more orders, and
// the Dodge action on each of its turns.
func (e *Encounter) ReleaseServant(id uuid.UUID) {
	if a := e.actor(id); a != nil && a.Ally && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Bound() {
		bond := *a.Foe.Summon
		bond.Release()
		a.Foe.Summon = &bond
	}
}

// simulacrum reports a creature that Simulacrum made. Nothing heals one in a fight.
func (a *EncounterActor) simulacrum() bool {
	return a != nil && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Copied()
}

// Command sets the command every summon in ids follows from its next turn.
func (e *Encounter) Command(ids []uuid.UUID, command string) {
	for _, id := range ids {
		if a := e.actor(id); a != nil && a.Ally && a.Foe != nil && a.Foe.Summon != nil {
			bond := *a.Foe.Summon
			bond.Command, bond.CommandFoe = command, ""
			a.Foe.Summon = &bond
		}
	}
}

// NPCAttack is what the scene and the two creatures' conditions do to an attack roll that
// one creature besides the player makes against another, near or beyond 5 feet.
func (e *Encounter) NPCAttack(attacker, target uuid.UUID, near bool) (srd521.AttackFacts, error) {
	a, t := e.actor(attacker), e.actor(target)
	if a == nil || t == nil {
		return srd521.AttackFacts{}, errors.New("That creature is no longer in the fight.")
	}
	return srd521.ConditionAttack(e.seenBy(*a, *t), e.seenBy(*t, *a), near, e.Sees)
}

// AwareOfPlayer reports a creature that can see or hear the player: one that isn't
// Unconscious, nor both Blinded and Deafened.
func (e *Encounter) AwareOfPlayer(id uuid.UUID) bool {
	a := e.actor(id)
	if a == nil {
		return false
	}
	c := e.conditionsOf(*a)
	return !c.IsUnconscious() && (!c.Has(srd521.ConditionBlinded) || !c.Has(srd521.ConditionDeafened))
}
