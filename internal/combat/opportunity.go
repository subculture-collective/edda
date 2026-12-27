package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Opportunity Attacks against the player (SRD 5.2.1 PDF p. 181; adapted, see
// Attribution): a foe that can see the player may take its Reaction to make
// one melee attack when the player's own movement takes it out of the foe's
// reach. Every supported foe attack has a 5-foot reach.

const (
	// EncounterDisengage is the Disengage action: the player's movement
	// provokes no Opportunity Attack for the rest of the current turn.
	EncounterDisengage = "combat-disengage"
	// DisengageSource is the Disengage action's source.
	DisengageSource = "srd-5.2.1:content/rules-glossary/disengage"
	// OpportunitySource is the Opportunity Attacks rule's source.
	OpportunitySource = "srd-5.2.1:content/combat/opportunity-attacks"
	// CunningActionEntry is the entry of a Dash, Disengage or Hide intent that
	// the Rogue takes with a Bonus Action (Cunning Action).
	CunningActionEntry = "cunning-action"
	// EncounterBonusDash, EncounterBonusDisengage and EncounterBonusHide are
	// what Dash, Disengage or Hide taken with a Bonus Action spends (Cunning
	// Action, Step of the Wind); EncounterBonusDashDisengage is paid Step of
	// the Wind's Bonus Action that takes both Disengage and Dash. They are the
	// cost of an intent's entry, never an intent's kind.
	EncounterBonusDash          = "bonus-dash"
	EncounterBonusDisengage     = "bonus-disengage"
	EncounterBonusHide          = "bonus-hide"
	EncounterBonusDashDisengage = "bonus-dash-disengage"
	// EncounterBonusDisengageDodge is paid Patient Defense's Bonus Action that
	// takes both Disengage and Dodge.
	EncounterBonusDisengageDodge = "bonus-disengage-dodge"
	// EncounterStepDash and EncounterStepDashDisengage are free and paid Step
	// of the Wind's Bonus Action. Fleet Step lets either follow another Bonus
	// Action without spending a second one (TurnBudget.FleetStep).
	EncounterStepDash          = "step-dash"
	EncounterStepDashDisengage = "step-dash-disengage"
)

// IsStepKind reports the Bonus Action of Step of the Wind.
func IsStepKind(kind string) bool {
	return kind == EncounterStepDash || kind == EncounterStepDashDisengage
}

// opportunityReach is the reach of every supported foe's melee attack but some Beasts'
// (meleeReach).
const opportunityReach = 5

// Provoker is the foe whose Opportunity Attack the active player's next
// 5-foot retreat provokes, or nil. The step must take the player from within
// the focus foe's reach to beyond it. The foe must be standing, have its
// Reaction, not be Incapacitated or Charmed by the player, be free to make
// Opportunity Attacks and see the player. Disengage this turn, a grapple the
// player drags along, a shape that provokes none and any unresolved spatial ruling
// provoke nothing.
func (e *Encounter) Provoker() *EncounterActor {
	if e.Status != "active" || !e.Active().Player || e.TimeStopped() || e.disengaged() || e.player().agile() || e.Space == nil || e.Space.Validate() != nil || e.dragging() {
		return nil
	}
	reach := e.meleeReach()
	if *e.Space.DistanceFeet > reach || max(e.Space.along()+5, e.Space.Rise) <= reach {
		return nil
	}
	player, foe := e.player(), e.npc()
	if foe.Player || foe.Ally || foe.HP <= 0 || foe.ReactionSpent || foe.IsIncapacitated() || !e.CanOpportunityAttack(foe.ID) || e.NPCCharmed() {
		return nil
	}
	if e.Space.Behind != nil || !*e.Space.LineOfSight || e.Space.Cover == "total" {
		return nil
	}
	// A roster foe with no melee attack it plays makes no Opportunity Attack.
	if e.Foe != nil && MeleeAttack(e.Foe) == "" || e.Disarmed(foe.ID) {
		return nil
	}
	seen, known := e.Sees(foe.ID.String(), player.ID.String())
	if !known || !seen || !srd521.CanSee(e.seenBy(*foe, *player), e.seenBy(*player, *foe)) {
		return nil
	}
	return foe
}

// disengaged reports that the active player's movement provokes no Opportunity Attacks
// this turn. On a mount that it directs, the mount is what moves.
func (e *Encounter) disengaged() bool {
	if e.Ridden() != nil {
		return e.Mount.Budget.Disengaged
	}
	return e.Budget.Disengaged
}

// WouldFlee reports whether FleeByReaction would move the focus. It changes nothing.
func (e *Encounter) WouldFlee() bool {
	a := e.npc()
	if !e.Living(a.ID) || a.ReactionSpent || a.IsIncapacitated() || e.SpaceOf(a.ID) == nil {
		return false
	}
	trial := *e
	_, feet := trial.fleeWay(a)
	return feet > 0
}

// FleeByReaction makes foe id spend its Reaction, if it has one, to move as far
// from the player as its Speed and the declared path allow (Dissonant Whispers).
// It returns the feet moved and whether it had a Reaction to use.
func (e *Encounter) FleeByReaction(id uuid.UUID) (int, bool) {
	if !e.Living(id) {
		return 0, false
	}
	return e.flee(id)
}

// flee is FleeByReaction for a creature on either side.
func (e *Encounter) flee(id uuid.UUID) (int, bool) {
	a := e.actor(id)
	if a.ReactionSpent || a.IsIncapacitated() {
		return 0, false
	}
	a.ReactionSpent = true
	if e.SpaceOf(id) == nil {
		return 0, true
	}
	space, moved := e.fleeWay(a)
	if moved > 0 {
		e.SetFoeSpace(id, space)
		e.travel(id, moved)
		e.LeavesPhantasm(id, moved)
		e.noteGhastStenchMove(id, true)
		e.EndGrapples()
	}
	return moved, true
}

// fleeWay is where a creature with a declared space gets to when it moves as far
// from the player as it can, and how many feet that is. The barriers and walls
// follow its steps.
func (e *Encounter) fleeWay(a *EncounterActor) (Space, int) {
	id, feet := a.ID, actorSpeed(*a)
	if e.adrift(a) != "" {
		feet = 0
	}
	if halved, err := e.Halved(id); err == nil && halved {
		feet = srd521.HalvedSpeed(feet)
	}
	// Each foot costs one more for crawling and one more in Difficult Terrain,
	// or 4 in all through thick plants.
	cost, open := 1, false
	switch {
	case e.Thickets(id):
		cost = srd521.PlantMoveFeet
	case e.Difficult(id):
		cost = 2
	default:
		open = true
	}
	if a.IsProne() {
		cost++
	}
	if e.wades(id) {
		cost++
	}
	space, moved := *e.SpaceOf(id), 0
	for ; ; moved += 5 {
		if feet -= 5 * cost; open {
			feet -= e.handGround(a, e.GroundTo(id)+moved+5)
		}
		if feet < 0 {
			break
		}
		before := space
		if e.penned(id, e.player().ID, EncounterRetreat, &space) != nil || space.Move(EncounterRetreat) != nil {
			break
		}
		if e.step(id, id, before.along(), &space, false) != nil {
			space = before
			break
		}
	}
	return space, moved
}

// SpendFoeReaction spends the foe's Reaction until the start of its next turn.
func (e *Encounter) SpendFoeReaction(id uuid.UUID) {
	if a := e.actor(id); a != nil && !a.Player {
		a.ReactionSpent = true
	}
}
