package combat

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// EncounterChampionCriticalMove is the no-action choice that must immediately
// follow a Champion's scored Critical Hit.
const EncounterChampionCriticalMove = "combat-champion-critical-move"

// ChampionCriticalMoveWindow binds Remarkable Athlete's optional movement to
// the action that scored its Critical Hit. It is part of the saved encounter
// JSON, so retry and reload retain the same narrow decision window.
type ChampionCriticalMoveWindow struct {
	ActionID uuid.UUID `json:"action_id"`
	TargetID uuid.UUID `json:"target_id"`
	// Withdrawal keeps the NPC's opportunity-withdrawal trigger paused while
	// the Champion chooses the immediate movement or decline.
	Withdrawal bool `json:"withdrawal,omitempty"`
}

// OpenChampionCriticalMove makes the no-action decision available directly
// after the recorded Critical Hit. A later action clears it.
func (e *Encounter) OpenChampionCriticalMove(actionID, targetID uuid.UUID, withdrawal bool) {
	if e == nil || actionID == uuid.Nil || targetID == uuid.Nil || e.Status != "active" || e.Active().Player == withdrawal {
		return
	}
	e.CriticalMove = &ChampionCriticalMoveWindow{ActionID: actionID, TargetID: targetID, Withdrawal: withdrawal}
}

// ConsumeChampionCriticalMove validates and applies the move without spending
// ordinary movement, actions, or provoking an Opportunity Attack.
func (e *Encounter) ConsumeChampionCriticalMove(entry string) (int, string, error) {
	if e == nil || e.Status != "active" || e.CriticalMove == nil || e.CriticalMove.ActionID == uuid.Nil ||
		e.CriticalMove.TargetID == uuid.Nil || e.Active().Player == e.CriticalMove.Withdrawal {
		return 0, "", fmt.Errorf("the Champion critical movement must immediately follow its triggering Critical Hit")
	}
	direction, feet, ok := srd521.ParseChampionCriticalMoveEntry(entry)
	if !ok {
		return 0, "", fmt.Errorf("choose a supported Champion critical movement")
	}
	if feet == 0 {
		e.CriticalMove = nil
		return 0, "", nil
	}
	kind := EncounterApproach
	if direction == srd521.TacticalShiftAway {
		kind = EncounterRetreat
	}
	if e.CriticalMove.Withdrawal {
		// Use the player's Speed and conditions for the free move. Restore
		// the foe's turn and distance moved before its withdrawal resumes.
		turn, moved := e.Turn, e.Budget.Moved
		defer func() { e.Turn, e.Budget.Moved = turn, moved }()
		for i := range e.Actors {
			if e.Actors[i].Player {
				e.Turn = i
				break
			}
		}
	}
	if err := e.FreeMove(kind, feet, "Champion critical movement"); err != nil {
		return 0, "", err
	}
	e.CriticalMove = nil
	return feet, direction, nil
}

// ClearChampionCriticalMove closes the immediate-only choice when another
// action commits. The triggering action itself leaves the window open.
func (e *Encounter) ClearChampionCriticalMove(actionID uuid.UUID) {
	if e != nil && e.CriticalMove != nil && e.CriticalMove.ActionID != actionID {
		e.CriticalMove = nil
	}
}
