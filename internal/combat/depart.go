package combat

import (
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// departedFeet is how far everyone is from a player who left by magic: out of
// every reach and range.
const departedFeet = 5280

// Depart ends the fight for a player whom magic took to another place. Nobody
// who stayed holds them any longer, and nobody was defeated by it.
func (e *Encounter) Depart() {
	far, sight := departedFeet, false
	for _, a := range e.Actors {
		if !a.Player {
			e.SetFoeSpace(a.ID, Space{DistanceFeet: &far, LineOfSight: &sight, Cover: "total"})
		}
	}
	e.Status, e.Departed = "completed", true
	e.EndGrapples()
}

// calms reports a spell of the player's that keeps a foe from fighting for as long
// as it lasts: a charm, a suggestion, a prison or a sleep. A creature that is
// Paralyzed, Blinded or Stunned, that sees a phantasm or dances, or that is in the
// chains of Imprisonment, fights on once it can.
func (a Affliction) calms() bool {
	if a.FoeCast {
		return false
	}
	switch a.Spell {
	case srd521.ModifyMemorySpell, srd521.PhantasmalForceSpell, srd521.HoldPersonSpell, srd521.HoldMonsterSpell, srd521.BlindnessDeafnessSpell, srd521.PowerWordStunSpell, srd521.IrresistibleDanceSpell:
		return false
	case srd521.SleepSpell:
		// It has failed the second save.
		return a.Ability == ""
	}
	return a.Choice != srd521.PrisonChains && srd521.IsHeldSpell(a.Spell) && !srd521.IsAfterEffect(a.Spell)
}

// AtPeace reports a fight in which every foe left standing is calmed by a spell of
// the player's, or is an object, and so doesn't fight.
func (e *Encounter) AtPeace() bool {
	foes := 0
	for _, a := range e.Actors {
		if a.Player || a.Ally || !a.Standing() {
			continue
		}
		foes++
		if a.Shape.IsObject() {
			continue
		}
		if !slices.ContainsFunc(e.Afflictions, func(x Affliction) bool { return x.TargetID == a.ID && x.calms() }) {
			return false
		}
	}
	return e.Status == "active" && foes > 0
}

// StandDown ends a fight that is AtPeace. The foes left standing were not
// defeated.
func (e *Encounter) StandDown() {
	e.Status, e.StoodDown = "completed", true
	e.EndGrapples()
}

// SpendPassage pays the player's movement for a way that magic opened: a linked
// plant, or with stride one tree and another.
func (e *Encounter) SpendPassage(actor uuid.UUID, stride bool) error {
	a := e.Active()
	if a.ID != actor || a.IsIncapacitated() {
		return errors.New("command refused: you do that on your turn, while you are not Incapacitated")
	}
	feet := srd521.PlantStepMovement
	if stride {
		if e.Budget.StrideUsed {
			return errors.New("command refused: Tree Stride takes you from one tree to another once on each of your turns")
		}
		feet = srd521.TreeStrideMovement
	}
	left, err := e.MovementLeft()
	if err != nil {
		return err
	}
	if left < feet {
		return errors.New("insufficient movement")
	}
	e.Budget.Movement -= feet
	e.Budget.StrideUsed = e.Budget.StrideUsed || stride
	return nil
}
