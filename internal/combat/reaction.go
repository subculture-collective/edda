package combat

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	EncounterReact   = "combat-react"
	EncounterDecline = "combat-decline-reaction"
	// EncounterDeflect takes the Deflect Attacks Reaction against a pending hit.
	EncounterDeflect = "combat-deflect"
)

// ReactionTrigger suspends the NPC immediately before its voluntary withdrawal
// leaves five-foot reach. No attack or reaction cost occurs until player consent.
type ReactionTrigger struct {
	ID            uuid.UUID `json:"id"`
	TargetID      uuid.UUID `json:"target_id"`
	WeaponID      uuid.UUID `json:"weapon_id"`
	SpaceRevision string    `json:"space_revision"`
	// Deflect is set instead of a weapon when the NPC's attack hit and waits,
	// before any damage, for the player's Deflect Attacks decision. TargetID is
	// then the attacker.
	Deflect *DeflectTrigger `json:"deflect,omitempty"`
}

// DeflectTrigger holds the rolled hit and its place in the NPC's action, so
// the rest of that action resumes after the decision.
type DeflectTrigger struct {
	Attack *srd521.AttackReceipt `json:"attack"`
	Index  int                   `json:"index"`
}

// ReactionState tracks the player's reaction separately from the active budget.
type ReactionState struct {
	Available bool             `json:"available"`
	Pending   *ReactionTrigger `json:"pending,omitempty"`
}

// SpendDeflect spends the player's Reaction on the pending hit.
func (e *Encounter) SpendDeflect() error {
	if e.Status != "active" || e.Active().Player || e.Reaction == nil || !e.Reaction.Available || e.Reaction.Pending == nil || e.Reaction.Pending.Deflect == nil {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	return nil
}

// DeflectPending reports an NPC hit waiting for the Deflect Attacks decision.
func (e *Encounter) DeflectPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Deflect != nil
}

// SpendReaction requires the exact pending ordinary opportunity-attack trigger.
// The shared engine validates equipment, current scene and target as well.
func (e *Encounter) SpendReaction() error {
	if e.Status != "active" || e.Active().Player || e.Reaction == nil || !e.Reaction.Available || e.Reaction.Pending == nil || e.Reaction.Pending.Deflect != nil || e.Space == nil {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	if e.Space.Revision != e.Reaction.Pending.SpaceRevision {
		return fmt.Errorf("The trigger's spatial ruling changed; refresh or decline.")
	}
	if err := e.Space.Melee(); err != nil {
		return err
	}
	e.Reaction.Available = false
	return nil
}
