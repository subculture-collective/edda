package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The special actions of the familiar creatures as roster foes
// (docs/familiar-creature-actions.md). The preview and the engine both ask
// FoeSpecial, so they agree on what the foe does.

// PlayerCharmedBy reports a player Charmed by creature id, who can't attack it.
func (e *Encounter) PlayerCharmedBy(id uuid.UUID) bool {
	if e == nil {
		return false
	}
	p := e.player()
	return p != nil && p.HasFrom(srd521.ConditionCharmed, id.String())
}

// foeSpecialChoice is the special action the focused roster foe would take
// this turn and the range it needs, or "". A Pseudodragon stings a player who
// is not Poisoned. Every other special action is the foe's declared tactic.
func (e *Encounter) foeSpecialChoice() (string, int) {
	if e == nil || e.Status != "active" || e.Foe == nil || e.Space == nil || e.Space.Validate() != nil || !e.Budget.Action || e.Budget.Dazed {
		return "", 0
	}
	foe, player := e.Active(), e.player()
	if foe.Player || foe.Ally || foe.ID != e.FocusFoe().ID || foe.HP <= 0 || foe.IsIncapacitated() || foe.CantTakeActions() || player == nil || player.HP <= 0 {
		return "", 0
	}
	harmful := !e.NPCCharmed()
	if e.Foe.Slug == srd521.FoePseudodragon {
		if harmful && !player.effectiveConditions().Has(srd521.ConditionPoisoned) {
			return srd521.FoeSting, srd521.StingRangeFeet
		}
		return "", 0
	}
	tactic := e.NPCTactic
	if !srd521.FoeTacticPlays(e.Foe.Slug, tactic) {
		return "", 0
	}
	switch tactic {
	case srd521.FoeTacticInvisibility:
		if foe.FoeInvisibility == nil && foe.BefuddlementCast == "" && !foe.Quelled {
			return srd521.FoeTacticInvisibility, 0
		}
	case srd521.FoeTacticScare:
		if harmful && !foe.UseSpent(srd521.FoeTacticScare) && !player.HasFromSource(srd521.ConditionFrightened, srd521.QuasitScareSource) {
			return srd521.FoeTacticScare, srd521.ScareRangeFeet
		}
	case srd521.FoeTacticHeartSight:
		if harmful && !foe.UseSpent(srd521.FoeTacticHeartSight) {
			return srd521.FoeTacticHeartSight, srd521.HeartSightRangeFeet
		}
	default:
		current := e.Foe.Form
		if current == "" {
			current = srd521.FoeTrueForm
		}
		if srd521.ShapeShiftForm(tactic) != current && !e.HeldTrue(foe.ID) {
			return srd521.FoeShapeShift, 0
		}
	}
	return "", 0
}

// foeSpecialInRange reports that the special action can reach the player from
// where the foe stands: within range, not behind Total Cover, and for Sting
// and Heart Sight a player the foe can see.
func (e *Encounter) foeSpecialInRange(action string, within int) bool {
	if *e.Space.DistanceFeet > within || e.Space.Cover == "total" {
		return false
	}
	return action == srd521.FoeTacticScare || e.FoeSeesPlayer()
}

// FoeSeesPlayer reports that the focused foe can see the player now.
func (e *Encounter) FoeSeesPlayer() bool {
	foe, player := e.npc(), e.player()
	if foe == nil || player == nil {
		return false
	}
	seen, known := e.Sees(foe.ID.String(), player.ID.String())
	return known && seen && srd521.CanSee(e.seenBy(*foe, *player), e.seenBy(*player, *foe))
}

// FoeSpecial moves the focused foe toward the range of its special action and
// returns the feet closed and the action it takes now, or "" to attack as
// usual.
func (e *Encounter) FoeSpecial() (int, string, error) {
	action, within := e.foeSpecialChoice()
	if action == "" || within == 0 {
		return 0, action, nil
	}
	closed, _, err := e.Approach(within)
	if err != nil {
		return 0, "", err
	}
	// A save on the way can leave the foe unable to act.
	if e.Status != "active" || e.Active().HP <= 0 || e.Active().IsIncapacitated() || !e.foeSpecialInRange(action, within) {
		return closed, "", nil
	}
	return closed, action, nil
}

// SpendFoeSpecial consumes the focused foe's Action for its special action.
func (e *Encounter) SpendFoeSpecial() error {
	if e.Status != "active" || e.Foe == nil || e.Active().ID != e.FocusFoe().ID {
		return fmt.Errorf("not this foe's turn")
	}
	if err := e.spendAction(false); err != nil {
		return err
	}
	e.Budget.Acted = true
	return nil
}

// ShapeShiftFoe puts the focused Imp or Quasit in form and gives it that form's
// walking Speed for the rest of the encounter.
func (e *Encounter) ShapeShiftFoe(form string) error {
	if e.Foe == nil {
		return fmt.Errorf("explicit roster foe required")
	}
	block, walk, err := e.Foe.ShapeShift(form)
	if err != nil {
		return err
	}
	foe := e.Active()
	e.Foe, foe.Speed = &block, walk
	e.Budget.Movement = max(0, actorSpeed(*foe)-e.Budget.Moved)
	return nil
}

// Unshift gives a foe that has shape-shifted its true form back, and reports whether it
// had taken another.
func (e *Encounter) Unshift(id uuid.UUID) bool {
	a := e.actor(id)
	if a == nil || a.Player {
		return false
	}
	if a.Ally {
		return e.bond(id) != nil && a.Foe.Foe != nil && a.Foe.Foe.Form != "" && e.ShapeShiftFamiliar(id, srd521.FoeTrueForm) == nil
	}
	block := &e.Foe
	if a.Foe != nil {
		block = &a.Foe.Foe
	}
	if *block == nil || (*block).Form == "" {
		return false
	}
	own, walk, err := (*block).ShapeShift(srd521.FoeTrueForm)
	if err != nil {
		return false
	}
	*block, a.Speed = &own, walk
	if e.Active().ID == id {
		e.Budget.Movement = max(0, actorSpeed(*a)-e.Budget.Moved)
	}
	return true
}

// RevealFoe ends a roster foe's Invisibility, as its attack roll, its damage or
// a lost Concentration does. It reports whether there was one.
func (e *Encounter) RevealFoe(id uuid.UUID) bool {
	a := e.actor(id)
	if a == nil {
		return false
	}
	var gone []srd521.ConditionInstance
	a.Conditions, gone = a.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.SourceID(srd521.VanishingDustID) })
	if a.FoeInvisibility == nil {
		return len(gone) > 0
	}
	a.FoeInvisibility, a.FoeInvisibilityHits = nil, nil
	return true
}

// PlayerStungUnconscious reports a player a Sting holds Unconscious.
func (e *Encounter) PlayerStungUnconscious() bool {
	if e == nil {
		return false
	}
	p := e.player()
	return p != nil && p.HP > 0 && srd521.StungUnconscious(p.Conditions)
}

// WakePlayer ends the Sting's Unconscious condition on the player.
func (e *Encounter) WakePlayer() bool {
	p := e.player()
	if p == nil {
		return false
	}
	after, woke := srd521.WakeStung(p.Conditions)
	p.Conditions = after
	e.DropLooseWards()
	return woke
}

// canWake reports a declared ally that can take an action to wake another
// creature. A summoned creature only follows its caster's commands.
func canWake(a EncounterActor) bool {
	return a.Ally && a.HP > 0 && !a.IsIncapacitated() && !a.CantTakeActions() && a.Foe != nil && a.Foe.Summon == nil
}

// WakeByAlly has the active ally, ruled within 5 feet, take its action to wake
// a player a Sting holds Unconscious. It reports whether it did.
func (e *Encounter) WakeByAlly(id uuid.UUID) bool {
	a := e.actor(id)
	if a == nil || !canWake(*a) || !e.PlayerStungUnconscious() || !e.within5(id, e.player().ID) {
		return false
	}
	return e.Spend(id, EncounterUtilize) == nil && e.WakePlayer()
}

// SettleStung ends the Unconscious condition that a Sting or a Symbol left on the
// player when the encounter is over: a standing ally wakes it, and with none the
// time passes. It returns the time the condition ends when the campaign clock must
// reach it, and whether an ally woke the player.
func (e *Encounter) SettleStung() (until int, woken bool) {
	p := e.player()
	if e.Status == "active" || !e.PlayerStungUnconscious() {
		return 0, false
	}
	if slices.ContainsFunc(e.Actors, canWake) {
		return 0, e.WakePlayer()
	}
	var ended []srd521.ConditionInstance
	p.Conditions, ended = p.Without(func(i srd521.ConditionInstance) bool {
		return i.Source == srd521.PseudodragonStingSource || srd521.IsWardInstance(i.ID) && i.Condition == srd521.ConditionUnconscious
	})
	for _, i := range ended {
		until = max(until, i.Until)
	}
	return until, false
}
