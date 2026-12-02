package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The isolated Ranger's encounter state (SRD 5.2.1 PDF pp. 59 and 61; adapted,
// see Attribution): Nature's Veil, and the creatures that hit the player this
// turn for Multiattack Defense.

// StartVeil gives the player's Nature's Veil, which begins in this round.
func (e *Encounter) StartVeil(state *srd521.NaturesVeilState) {
	e.player().Veil = state
}

// VeilOf is actor's live Nature's Veil, or nil: only the player has one. It
// lasts until the end of the player's turn in its end round; a turn that has
// gone by ends it.
func (e *Encounter) VeilOf(actor uuid.UUID) *srd521.NaturesVeilState {
	if e == nil || e.Status != "active" || len(e.Actors) == 0 {
		return nil
	}
	p := e.player()
	if p == nil || p.ID != actor || p.Veil == nil {
		return nil
	}
	index := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player })
	if !srd521.NaturesVeilLive(p.Veil, e.Round, e.Turn, index) {
		return nil
	}
	return p.Veil
}

// NoteHitYou records that creature hit the player with an attack roll this
// turn.
func (e *Encounter) NoteHitYou(creature uuid.UUID) {
	if !slices.Contains(e.HitYou, creature) {
		e.HitYou = append(e.HitYou, creature)
	}
}

// HitYouThisTurn reports that creature already hit the player this turn.
func (e *Encounter) HitYouThisTurn(creature uuid.UUID) bool {
	return e != nil && slices.Contains(e.HitYou, creature)
}

// SpendDefense spends the player's Reaction on Superior Hunter's Defense
// against the pending damaging hit.
func (e *Encounter) SpendDefense() error {
	if e.Status != "active" || e.Active().Player || e.Reaction == nil || !e.Reaction.Available || !e.DamagedPending() || !e.Reaction.Pending.Damaged.Defense {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}

// StartDefense gives the player Resistance to the hit's damage type until the
// end of the current turn.
func (e *Encounter) StartDefense(damageType string) *srd521.HuntersDefenseState {
	e.Defense = &srd521.HuntersDefenseState{DamageType: damageType, Round: e.Round, Turn: e.Turn}
	return e.Defense
}

// DefenseOf is actor's live Superior Hunter's Defense, or nil: only the
// player has one, and it ends with the turn it was used on.
func (e *Encounter) DefenseOf(actor uuid.UUID) *srd521.HuntersDefenseState {
	if e == nil || e.Status != "active" || e.Defense == nil {
		return nil
	}
	p := e.player()
	if p == nil || p.ID != actor || e.Defense.Round != e.Round || e.Defense.Turn != e.Turn {
		return nil
	}
	return e.Defense
}
