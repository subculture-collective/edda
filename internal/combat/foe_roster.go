package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Roster foes (docs/foe-roster.md): a foe whose facts carry a pinned
// srd521.FoeStatBlock instead of a Bandit or Beast profile.

// EncounterCounterspell casts Counterspell as the Reaction to a foe's spell
// that waits for the decision; the intent's SlotLevel is the slot.
const EncounterCounterspell = "combat-counterspell"

// FoeSpellTrigger is a foe's spell that waits, before it takes effect, for
// the player's Counterspell decision. TargetID is then the caster.
type FoeSpellTrigger struct {
	Spell string `json:"spell"`
}

// RosterOf is creature id's roster stat block, or nil.
func (e *Encounter) RosterOf(id uuid.UUID) *srd521.FoeStatBlock {
	if facts, ok := e.FactsOf(id); ok {
		return facts.Foe
	}
	return nil
}

// FoeTurn plans the focus roster foe's attack. Beyond every played attack's
// reach or normal range it first walks toward the player. It then makes the
// first attack legal without Disadvantage at the distance, or none. It
// returns the feet closed and the action ID, or "".
func (e *Encounter) FoeTurn() (int, string, error) {
	if e.Foe == nil {
		return 0, "", fmt.Errorf("explicit roster foe required")
	}
	reach, err := e.Foe.FoeReach()
	if err != nil {
		return 0, "", err
	}
	closed, _, err := e.Approach(reach)
	if err != nil {
		return 0, "", err
	}
	if e.Status != "active" {
		return closed, "", nil
	}
	return closed, e.FoeAttackNow(), nil
}

// FoeAttackNow is the first attack the focus roster foe makes from where it
// stands without Disadvantage, or "". Unseen targets and Total Cover need
// rulings Edda does not make.
func (e *Encounter) FoeAttackNow() string {
	if e.Foe == nil || e.Space == nil || e.Space.Validate() != nil || !*e.Space.LineOfSight || e.Space.Cover == "total" {
		return ""
	}
	for _, id := range e.Foe.Attacks() {
		if _, a, err := e.Foe.FoeAttack(id); err == nil && srd521.FoeAttackLegal(a, *e.Space.DistanceFeet) {
			return id
		}
	}
	return ""
}

// UseSpent reports a limited use the actor has spent in this encounter.
func (a EncounterActor) UseSpent(use string) bool { return slices.Contains(a.SpentUses, use) }

// FoeSpellPending reports a foe's spell waiting for the Counterspell decision.
func (e *Encounter) FoeSpellPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.FoeSpell != nil
}

// SpendCounterspell spends the player's Reaction on the pending spell.
func (e *Encounter) SpendCounterspell() error {
	if e.Status != "active" || e.Active().Player || e.Reaction == nil || !e.Reaction.Available || !e.FoeSpellPending() {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	return nil
}

// MeleeAttack is the first played melee attack of a roster foe, or "": its
// Opportunity Attack and its attack on an ally within 5 feet.
func MeleeAttack(p *srd521.FoeStatBlock) string {
	if p == nil {
		return ""
	}
	for _, id := range p.Attacks() {
		if _, a, err := p.FoeAttack(id); err == nil && a.Attack.Kind == "melee" {
			return id
		}
	}
	return ""
}

// NoteFoeSpell records a resolved foe spell for the confirmation's receipt.
func (e *Encounter) NoteFoeSpell(r *srd521.FoeSpellReceipt) { e.foeSpells = append(e.foeSpells, r) }

// FoeSpells are the foe spells this confirmation resolved, in order.
func (e *Encounter) FoeSpells() []*srd521.FoeSpellReceipt { return e.foeSpells }
