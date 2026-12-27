package combat

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// runUp counts the feet that the active creature walks without anything in between: a jump
// after at least 10 of them is a running one.
func (e *Encounter) runUp(kind string, feet int) {
	switch kind {
	case EncounterFree, srd521.ItemUseFree:
	case EncounterMove, EncounterApproach, EncounterRetreat:
		if a := e.Active(); a.IsProne() || a.WalkBeforeFlight > 0 || e.Underwater() {
			e.Budget.RunUp = 0
			return
		}
		e.Budget.RunUp += feet
	default:
		e.Budget.RunUp = 0
	}
}

// RunningStart reports a run-up of at least 10 feet right before now.
func (e *Encounter) RunningStart() bool { return e.Budget.RunUp >= srd521.JumpRunUpFeet }

// PrepareLongJump binds an ordinary Long Jump of this many feet to the action. Like the Jump
// spell's, it doesn't change the declared range to a foe.
func (e *Encounter) PrepareLongJump(feet int) { e.jumpFeet, e.longJump = feet, true }

// longJumpCost is a foot of movement for each foot of the jump.
func (e *Encounter) longJumpCost() (int, error) {
	switch {
	case e.Active().WalkBeforeFlight > 0:
		return 0, fmt.Errorf("You are flying: a Long Jump starts from the ground.")
	case e.Underwater():
		return 0, fmt.Errorf("You can't jump underwater.")
	case e.jumpFeet < 1:
		return 0, fmt.Errorf("Choose how far you jump.")
	case e.Budget.Movement < e.jumpFeet:
		return 0, fmt.Errorf("A Long Jump of %d feet takes %d feet of movement; %d are left this turn.", e.jumpFeet, e.jumpFeet, e.Budget.Movement)
	}
	return e.jumpFeet, nil
}
