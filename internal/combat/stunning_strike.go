package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Stunning Strike and Superior Defense on the encounter (SRD 5.2.1 PDF pp.
// 51-52; adapted, see Attribution).

// StunSlow halves target's Speed until the start of the monk's next turn, as a
// successful Stunning Strike save does, and returns the Speed before and
// after. Nothing magical reduces it, so Freedom of Movement doesn't stop it.
func (e *Encounter) StunSlow(target, monk uuid.UUID) (before, after int) {
	a := e.actor(target)
	if a == nil {
		return 0, 0
	}
	before = actorSpeed(*a)
	after = srd521.HalvedSpeed(before)
	a.SlowedFeet, a.SlowedBy = a.SlowedFeet+before-after, monk
	return before, after
}

// StunAdvantageFor gives the next attack roll against target Advantage until
// the start of the monk's next turn.
func (e *Encounter) StunAdvantageFor(target, monk uuid.UUID) {
	if a := e.actor(target); a != nil {
		a.StunAdvantageBy = monk
	}
}

// TakeStunAdvantage consumes the Advantage the player's attack roll took from
// the target, once.
func (e *Encounter) TakeStunAdvantage() {
	if npc := e.npc(); npc.StunAdvantageBy == e.player().ID {
		npc.StunAdvantageBy = uuid.Nil
	}
}

// StunnedUntilNextTurn records the Stunned instance of a failed save, which
// ends as the monk's next turn starts.
func (e *Encounter) StunnedUntilNextTurn(holder, monk uuid.UUID, instance srd521.ConditionInstance) {
	e.AddTimed(TimedCondition{HolderID: holder, InstanceID: instance.ID, Source: instance.Source, EndsOn: monk, AtStart: true})
}

// endTimedAtStart ends the instances that last until the start of the active
// actor's turn.
func (e *Encounter) endTimedAtStart() {
	active := e.Active().ID
	var keep []TimedCondition
	for _, t := range e.Timed {
		if !t.AtStart || t.EndsOn != active {
			keep = append(keep, t)
			continue
		}
		if a := e.actor(t.HolderID); a != nil {
			a.Conditions, _ = a.Without(func(i srd521.ConditionInstance) bool { return i.ID == t.InstanceID && i.Source == t.Source })
		}
	}
	e.Timed = keep
}

// StartSuperior starts the player's Superior Defense this round: it lasts one
// minute, until the Monk's turn in round EndsRound starts.
func (e *Encounter) StartSuperior() {
	e.player().Superior = &srd521.SuperiorDefense{StartRound: e.Round, EndsRound: e.Round + srd521.SuperiorDefenseRounds}
}

// SuperiorOf is actor's live Superior Defense, or nil: only the player has
// one, and it ends after one minute or when the player is Incapacitated.
func (e *Encounter) SuperiorOf(actor uuid.UUID) *srd521.SuperiorDefense {
	if e == nil || e.Status != "active" {
		return nil
	}
	p := e.player()
	if p == nil || p.ID != actor || p.Superior == nil || p.IsIncapacitated() {
		return nil
	}
	index := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player })
	if e.Round > p.Superior.EndsRound || e.Round == p.Superior.EndsRound && e.Turn >= index {
		return nil
	}
	return p.Superior
}

// PlayerSeesFoe reports whether the player can see the NPC: the declared line
// of sight and cover allow it (Total Cover blocks it) and no condition stops it.
func (e *Encounter) PlayerSeesFoe() bool {
	player, npc := e.player(), e.npc()
	seen, known := e.Sees(player.ID.String(), npc.ID.String())
	return known && seen && srd521.CanSee(e.combatant(*player), e.seenBy(*npc, *player))
}

// FoeDistance is the declared distance to the NPC in feet, or -1 when unknown.
func (e *Encounter) FoeDistance() int {
	if e.Space == nil || e.Space.DistanceFeet == nil {
		return -1
	}
	return *e.Space.DistanceFeet
}
