package combat

import (
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	EncounterReact   = "combat-react"
	EncounterDecline = "combat-decline-reaction"
	// EncounterDeflect takes the Deflect Attacks Reaction against a pending hit.
	EncounterDeflect = "combat-deflect"
	// EncounterCuttingWords takes the College of Lore Bard's Cutting Words
	// Reaction against a pending hit; its entry names the roll reduced.
	EncounterCuttingWords = srd521.CuttingWordsAction
	// EncounterUncannyDodge takes the Rogue's Uncanny Dodge Reaction against
	// a pending hit, which waits in the same window as Deflect Attacks.
	EncounterUncannyDodge = "combat-uncanny-dodge"
	// EncounterHellishRebuke casts Hellish Rebuke as the Reaction to a foe's
	// damaging hit; the intent's SlotLevel is the slot.
	EncounterHellishRebuke = "combat-hellish-rebuke"
	// EncounterHuntersDefense takes the Hunter's Superior Hunter's Defense
	// Reaction to a foe's hit that has damaged the player.
	EncounterHuntersDefense = "combat-hunters-defense"
	// EncounterShield casts Shield as the Reaction to a foe's hit that waits
	// for the decision; the intent's SlotLevel is the slot.
	EncounterShield = "combat-shield"
	// EncounterFate subtracts Boon of Fate's 2d4 from a foe's hit that waits
	// for it. It is not a Reaction.
	EncounterFate = srd521.FateAction
	// EncounterFamiliarWard takes the Reaction of Investment of the Chain
	// Master: Resistance for the familiar against a hit that waits.
	EncounterFamiliarWard = "combat-familiar-ward"
	// EncounterCatchArrow takes the Reaction of an Arrow-Catching Shield: the player
	// becomes the target of a hit on somebody close by, which waits as a familiar's does.
	EncounterCatchArrow = "combat-catch-arrow"
	// EncounterSnare takes the Reaction of Gloves of Missile Snaring against a waiting
	// hit with a ranged or thrown weapon.
	EncounterSnare = "combat-snare-missile"
)

// ReactionTrigger suspends the NPC immediately before its voluntary withdrawal
// leaves five-foot reach. No attack or reaction cost occurs until player consent.
type ReactionTrigger struct {
	ID            uuid.UUID `json:"id"`
	TargetID      uuid.UUID `json:"target_id"`
	WeaponID      uuid.UUID `json:"weapon_id"`
	SpaceRevision string    `json:"space_revision"`
	// Form is set instead of a weapon for a player in a Beast's shape: the entry of
	// the form's attack.
	Form string `json:"form,omitempty"`
	// Flee says the NPC follows Command's Flee: after the decision it keeps
	// moving away, not one step.
	Flee bool `json:"flee,omitempty"`
	// Whispers says that the creature flees from the player's Dissonant Whispers
	// with its own Reaction, on the player's turn. After the decision it flees,
	// and the player's turn goes on.
	Whispers bool `json:"whispers,omitempty"`
	// Leaving says that the hit is the Opportunity Attack which the player's own
	// step out of reach provoked. It waits on the player's turn, before the step.
	// After the decision the hit is settled and that turn goes on.
	Leaving bool `json:"leaving,omitempty"`
	// Deflect is set instead of a weapon when the NPC's attack hit and waits,
	// before any damage, for the player's Deflect Attacks decision. TargetID is
	// then the attacker.
	Deflect *DeflectTrigger `json:"deflect,omitempty"`
	// CuttingWords is set instead when the hit waits for the Bard's Cutting
	// Words decision. TargetID is then the attacker.
	CuttingWords *CuttingWordsTrigger `json:"cutting_words,omitempty"`
	// Shield is set when the player can cast Shield against the hit that waits:
	// alone, or beside Deflect or CuttingWords. TargetID is then the attacker.
	Shield *ShieldTrigger `json:"shield,omitempty"`
	// Fate is set instead when the hit waits for the player's Improve Fate
	// decision, before any Reaction. TargetID is then the attacker.
	Fate *FateTrigger `json:"improve_fate,omitempty"`
	// FoeSpell is set instead when a roster foe's spell waits for the
	// player's Counterspell decision. TargetID is then the caster.
	FoeSpell *FoeSpellTrigger `json:"foe_spell,omitempty"`
	// Damaged is set instead when a foe's hit has damaged the player, who may
	// answer it with a Reaction. TargetID is then the attacker.
	Damaged *DamagedTrigger `json:"damaged,omitempty"`
	// FamiliarWard is set instead when a foe's hit on the player's invested
	// familiar waits, before its damage, for the player's Reaction. TargetID
	// is then the attacker.
	FamiliarWard *FamiliarWardTrigger `json:"familiar_ward,omitempty"`
	// Charm is set instead when an effect that would charm or frighten the player waits
	// for the Bard's Countercharm. TargetID is then the creature whose effect it is.
	Charm *CharmTrigger `json:"charm,omitempty"`
	// Snare says that Gloves of Missile Snaring can answer the hit that waits, beside
	// whatever else does.
	Snare bool `json:"snare,omitempty"`
}

// Striker is the creature whose hit waits, in the pending trigger, for the
// player's answer, or nil: the one whose turn it is, or the one that answered the
// player's step with its Opportunity Attack.
func (e *Encounter) Striker() *EncounterActor {
	if e.Reaction == nil || e.Reaction.Pending == nil {
		return nil
	}
	a := e.actor(e.Reaction.Pending.TargetID)
	if a == nil || a.Player || e.Active().Player != e.Reaction.Pending.Leaving || !e.Active().Player && e.Active().ID != a.ID {
		return nil
	}
	return a
}

// LeavingPending reports a hit on the player's own turn, before its step out of
// reach, that waits for the player's answer.
func (e *Encounter) LeavingPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Leaving
}

// AsReaction reports that what the player does now it does with its Reaction:
// on another creature's turn, or on its own while a trigger waits.
func (e *Encounter) AsReaction() bool {
	return !e.Active().Player || e.WhispersPending() || e.LeavingPending()
}

// answerable reports that the player has its Reaction and a hit to answer.
func (e *Encounter) answerable() bool {
	return e.Status == "active" && e.Striker() != nil && e.Reaction.Available
}

// SpendReactionCast counts a Reaction spell the player casts on its own turn as
// that turn's: slot says that it takes a spell slot, of which a turn has one.
// Nothing of level 1 or higher is cast in a turn with Quickened Spell.
func (e *Encounter) SpendReactionCast(slot bool) error {
	if reason := e.ReactionCastReason(slot); reason != "" {
		return errors.New(reason)
	}
	if e.Active().Player {
		e.Budget.LeveledCast = true
		e.Budget.SpellSlotSpent = e.Budget.SpellSlotSpent || slot
	}
	return nil
}

// ReactionCastReason is why the player can't cast a Reaction spell of level 1 or
// higher in this turn, or "".
func (e *Encounter) ReactionCastReason(slot bool) string {
	switch {
	case !e.Active().Player:
		return ""
	case e.Budget.Quickened:
		return "You used Quickened Spell this turn: you can't cast a level 1 or higher spell."
	case slot:
		return srd521.OneSlotPerTurn(e.Budget.SpellSlotSpent)
	}
	return ""
}

// FamiliarWardTrigger holds the rolled hit on the familiar and its place in
// the foe's action.
type FamiliarWardTrigger struct {
	Attack *srd521.AttackReceipt `json:"attack"`
	Index  int                   `json:"index"`
	Ally   uuid.UUID             `json:"ally_id"`
	// Shield says that an Arrow-Catching Shield can turn the hit to the player, and
	// not that the familiar can resist it.
	Shield bool `json:"arrow_shield,omitempty"`
}

// FamiliarWardPending reports a hit on the familiar waiting for the player.
func (e *Encounter) FamiliarWardPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.FamiliarWard != nil
}

// SpendFamiliarWard spends the player's Reaction on the waiting hit.
func (e *Encounter) SpendFamiliarWard() error {
	if e.Status != "active" || e.Active().Player || !e.FamiliarWardPending() || !e.Reaction.Available {
		return fmt.Errorf("no eligible reaction is pending")
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}

// CharmTrigger is an effect that the player failed to save against and that gives the
// Charmed or Frightened condition.
type CharmTrigger struct {
	Effect    string          `json:"effect"`
	Condition string          `json:"condition"`
	Ability   string          `json:"ability"`
	Save      srd521.SaveRoll `json:"save"`
	// Hindered says that the save had Disadvantage, whatever it had besides.
	Hindered bool `json:"hindered,omitempty"`
}

// CharmPending reports an effect that waits for the player's Countercharm.
func (e *Encounter) CharmPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Charm != nil
}

// SpendCountercharm spends the player's Reaction on the effect that waits.
func (e *Encounter) SpendCountercharm() error {
	if !e.CharmPending() || !e.answerable() {
		return fmt.Errorf("no eligible reaction is pending")
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}

// DamagedTrigger is a foe's hit whose damage the player has taken. The hit
// is already applied; Index is the attack the foe's action resumes from.
// Rebuke and Retaliate say which Reactions qualified when the window opened.
type DamagedTrigger struct {
	Attack    *srd521.AttackReceipt `json:"attack"`
	Index     int                   `json:"index"`
	Taken     int                   `json:"taken"`
	Rebuke    bool                  `json:"hellish_rebuke,omitempty"`
	Retaliate bool                  `json:"retaliation,omitempty"`
	// Defense says Superior Hunter's Defense qualified, and HPLost is the Hit
	// Points the hit took (Temporary Hit Points excluded).
	// Absorbed is what the Temporary Hit Points took.
	Defense  bool `json:"hunters_defense,omitempty"`
	HPLost   int  `json:"hp_lost,omitempty"`
	Absorbed int  `json:"temp_hp_absorbed,omitempty"`
	// Thunder says a Goliath's Storm's Thunder qualified.
	Thunder bool `json:"storms_thunder,omitempty"`
}

// DeflectTrigger holds the rolled hit and its place in the NPC's action, so
// the rest of that action resumes after the decision.
type DeflectTrigger struct {
	Attack *srd521.AttackReceipt `json:"attack"`
	Index  int                   `json:"index"`
	// Feature is srd521.FeatureUncannyDodge when the Rogue's Uncanny Dodge,
	// not the Monk's Deflect Attacks, answers the hit, and
	// srd521.TraitStonesEndurance when only the Goliath's trait does, and
	// srd521.GlovesOfSnaringID when only the gloves do.
	Feature string `json:"feature,omitempty"`
}

// CuttingWordsTrigger holds the rolled hit, its place in the NPC's action and
// the Armor Class its total met, so the rest of that action resumes after the
// decision.
type CuttingWordsTrigger struct {
	Attack     *srd521.AttackReceipt `json:"attack"`
	Index      int                   `json:"index"`
	ArmorClass int                   `json:"armor_class"`
}

// ShieldTrigger holds the rolled hit, its place in the NPC's action and the
// Armor Class its total met, so the rest of that action resumes after the
// decision.
type ShieldTrigger struct {
	Attack     *srd521.AttackReceipt `json:"attack"`
	Index      int                   `json:"index"`
	ArmorClass int                   `json:"armor_class"`
}

// FateTrigger holds the rolled hit, its place in the NPC's action and the
// Armor Class its total met. After the decision the hit may still open a
// Reaction window.
type FateTrigger struct {
	Attack     *srd521.AttackReceipt `json:"attack"`
	Index      int                   `json:"index"`
	ArmorClass int                   `json:"armor_class"`
}

// FatePending reports an NPC hit waiting for the Improve Fate decision.
func (e *Encounter) FatePending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Fate != nil
}

// ReactionState tracks the player's reaction separately from the active budget.
type ReactionState struct {
	Available bool             `json:"available"`
	Pending   *ReactionTrigger `json:"pending,omitempty"`
}

// SpendDeflect spends the player's Reaction on the pending hit.
func (e *Encounter) SpendDeflect() error {
	if !e.answerable() || !e.DeflectPending() {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}

// SpendCuttingWords spends the player's Reaction on the pending hit.
func (e *Encounter) SpendCuttingWords() error {
	if !e.answerable() || !e.CuttingWordsPending() {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}

// SpendShield spends the player's Reaction on the pending hit.
func (e *Encounter) SpendShield() error {
	if reason := e.RageCastReason(); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if !e.answerable() || !e.ShieldPending() && (!e.FoeSpellPending() || !e.Reaction.Pending.FoeSpell.Shield) {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	return nil
}

// ShieldPending reports an NPC hit that Shield can answer.
func (e *Encounter) ShieldPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Shield != nil
}

// CuttingWordsPending reports an NPC hit waiting for the Cutting Words decision.
func (e *Encounter) CuttingWordsPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.CuttingWords != nil
}

// DeflectPending reports an NPC hit waiting for the Deflect Attacks or the
// Uncanny Dodge decision.
func (e *Encounter) DeflectPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Deflect != nil
}

// UncannyDodgePending reports an NPC hit waiting for the Uncanny Dodge
// decision.
func (e *Encounter) UncannyDodgePending() bool {
	return e.DeflectPending() && e.Reaction.Pending.Deflect.Feature == srd521.FeatureUncannyDodge
}

// DamagedPending reports a foe's damaging hit waiting for the player's
// Reaction to it.
func (e *Encounter) DamagedPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Damaged != nil
}

// SpendRebuke spends the player's Reaction on Hellish Rebuke against the
// pending damaging hit.
func (e *Encounter) SpendRebuke() error {
	if reason := e.RageCastReason(); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if !e.answerable() || !e.DamagedPending() || !e.Reaction.Pending.Damaged.Rebuke {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}

// WhispersPending reports a creature that waits, before it flees from Dissonant
// Whispers, for the player's Opportunity Attack decision.
func (e *Encounter) WhispersPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.Whispers
}

// SpendReaction requires the exact pending ordinary opportunity-attack trigger,
// or a damaging hit Berserker Retaliation answers.
// The shared engine validates equipment, current scene and target as well.
func (e *Encounter) SpendReaction() error {
	if e.Status != "active" || !e.AsReaction() || e.Reaction == nil || !e.Reaction.Available || e.Reaction.Pending == nil || e.Reaction.Pending.Deflect != nil || e.Reaction.Pending.CuttingWords != nil || e.Reaction.Pending.Shield != nil || e.Reaction.Pending.FoeSpell != nil || e.Reaction.Pending.Fate != nil || e.Reaction.Pending.FamiliarWard != nil || e.Reaction.Pending.Charm != nil || e.Space == nil {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	if d := e.Reaction.Pending.Damaged; d != nil && !d.Retaliate {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	if e.Space.Revision != e.Reaction.Pending.SpaceRevision {
		return fmt.Errorf("The trigger's spatial ruling changed; refresh or decline.")
	}
	if err := e.Space.Melee(); err != nil {
		return err
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}
