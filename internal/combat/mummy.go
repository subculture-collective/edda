package combat

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// rottingFistRounds outlasts any fight: only something that ends curses ends this
// one.
const rottingFistRounds = 24 * 60 * 10

// MummyGlareTarget is the creature the active Mummy can use Dreadful Glare on
// as its Action, or uuid.Nil.
func (e *Encounter) MummyGlareTarget() uuid.UUID {
	if e == nil || !e.Budget.Action {
		return uuid.Nil
	}
	return e.MummySees()
}

// MummySees is the creature within the reach of the active Mummy's Dreadful
// Glare. It uses only the real symmetric player/foe sight of the supported
// two-actor fixture. A sight ruling never overrides Invisible, Blindness or
// heavy obscuration; range is not movement or knowledge.
func (e *Encounter) MummySees() uuid.UUID {
	if e.Status != "active" || e.Multi() || e.Foe == nil || e.Foe.Slug != srd521.FoeMummy || e.Space == nil {
		return uuid.Nil
	}
	foe, p := e.Active(), e.player()
	if foe.Player || foe.Ally || foe.ID != e.FocusFoe().ID || foe.HP <= 0 || foe.IsIncapacitated() || foe.CantTakeActions() || p == nil ||
		!e.Space.SeenWithin(srd521.MummyGlareRangeFeet) || *e.Space.DistanceFeet < 0 ||
		!srd521.CanSee(e.seenBy(*foe, *p), e.seenBy(*p, *foe)) ||
		e.NPCCharmed() {
		return uuid.Nil
	}
	return p.ID
}

// SpendMummyGlare consumes the active Mummy's actual ordinary Action. This
// saving-throw ability is not an Attack or a Magic action and never uses a
// spell slot, an attack-only resource, or a counterspell window.
func (e *Encounter) SpendMummyGlare(target uuid.UUID) error {
	if target == uuid.Nil || target != e.MummyGlareTarget() {
		return fmt.Errorf("Dreadful Glare needs one visible creature within 60 feet")
	}
	if err := e.spendAction(false); err != nil {
		return err
	}
	e.Budget.Acted = true
	return nil
}

// CurseRotting puts a Rotting Fist's curse on a creature other than the player and
// reports whether it is new.
func (e *Encounter) CurseRotting(target, mummy uuid.UUID) bool {
	if e.turnEffectOn(target, TurnEffectRottingFist) != nil {
		return false
	}
	e.AddTurnEffect(TurnEffect{ID: uuid.NewString(), Kind: TurnEffectRottingFist, Spell: srd521.MummyRottingFist, CasterID: mummy, TargetID: target}, rottingFistRounds)
	return true
}

// RottingOn is the ID of the Rotting Fist curse on a creature that isn't the player, or "".
func (e *Encounter) RottingOn(target uuid.UUID) string {
	if t := e.turnEffectOn(target, TurnEffectRottingFist); t != nil {
		return t.ID
	}
	return ""
}
