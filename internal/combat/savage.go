package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// SavageWaitingReason is why the player's other actions wait while a Savage
// Attacker choice is open.
const SavageWaitingReason = "Your Savage Attacker roll waits for your choice; the hit's damage has not applied yet."

// SavageWindow is the player's open Savage Attacker choice (SRD 5.2.1 PDF
// p. 87; adapted, see Attribution): a weapon hit rolled its damage dice twice
// and no damage has applied. The window holds the rolled attack and what the
// rest of the attack needs: the weapon entry, the weapon and the Magic Weapon
// and Shillelagh facts the roll used, and the hit creature. It closes when the
// player chooses a roll.
type SavageWindow struct {
	TargetID uuid.UUID `json:"target_id"`
	// Entry is the weapon attack entry, with its options.
	Entry string `json:"entry"`
	// Kind is the attack's intent kind.
	Kind string `json:"kind"`
	// Weapon is the attacking weapon's SRD id.
	Weapon string `json:"weapon"`
	// Shillelagh and PoisonersKit are the prepared attack's facts.
	Shillelagh   bool `json:"shillelagh,omitempty"`
	PoisonersKit bool `json:"poisoners_kit,omitempty"`
	// PactWeapon and MartialArts say the attack was made with the bonded pact
	// weapon, or with a Monk weapon that Martial Arts changed.
	PactWeapon  bool `json:"pact_weapon,omitempty"`
	MartialArts bool `json:"martial_arts,omitempty"`
	// Attack is the rolled hit, its damage the first roll's until chosen.
	Attack *srd521.AttackReceipt `json:"attack"`
}

// OpenSavage opens the player's window on its own turn and marks the feat used
// for this turn. It reports false when there is no player turn to open it on.
func (e *Encounter) OpenSavage(w SavageWindow) bool {
	p := e.player()
	if e.Status != "active" || p == nil || e.Active().ID != p.ID || w.Attack == nil || w.Attack.SavageAttacker == nil {
		return false
	}
	p.Savage = &w
	e.Budget.SavageUsed = true
	return true
}

// SavageWindowOpen returns the player's open Savage Attacker window, or nil.
func (e *Encounter) SavageWindowOpen() *SavageWindow {
	p := e.player()
	if e.Status != "active" || p == nil || p.Savage == nil || e.Active().ID != p.ID {
		return nil
	}
	w := *p.Savage
	return &w
}

// CloseSavage closes the player's window.
func (e *Encounter) CloseSavage() {
	if p := e.player(); p != nil {
		p.Savage = nil
	}
}
