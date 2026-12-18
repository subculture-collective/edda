package game

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const MovementRulingKey = "srd521_movement_step"

type MovementRuling struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	Mode     string    `json:"mode"`
	Check    string    `json:"check"`
}

func (r MovementRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" {
		return errors.New("Choose the current actor, scene and movement revision.")
	}
	switch r.Mode {
	case "walk", "climb", "swim":
	default:
		return errors.New("Choose walk, climb or swim.")
	}
	switch r.Check {
	case "not-required", "required-unresolved", "required-passed":
	default:
		return errors.New("Declare whether a check is required or already successfully adjudicated.")
	}
	return nil
}

// MovementRulingRevision binds the ruling to this actor's current turn,
// spatial facts and durable movement budget without exposing encounter internals.
func MovementRulingRevision(pc domain.PlayerCharacter, e *combat.Encounter) string {
	if pc.CurrentLocationID == nil || e == nil || e.Status != "active" || e.Active().ID != pc.ID || !e.Active().Player || e.Active().HP <= 0 {
		return ""
	}
	b, err := json.Marshal([]any{pc.ID, *pc.CurrentLocationID, e})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("movement-step-v1:%x", sha256.Sum256(b))
}

func ReadMovementRuling(stats []byte) (*MovementRuling, error) {
	var envelope struct {
		Movement *MovementRuling `json:"srd521_movement_step"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	if envelope.Movement != nil {
		if err := envelope.Movement.Validate(); err != nil {
			return nil, err
		}
	}
	return envelope.Movement, nil
}

// ApplyMovementRuling deliberately supports only the existing movement budget:
// equal walking and matching speeds, no matching speed, or Freedom of Movement
// (which grants a Swim Speed equal to Speed). A different special-speed budget,
// active flight, prone combinations and mounted movement fail closed.
func ApplyMovementRuling(pc domain.PlayerCharacter, e *combat.Encounter, intent ActionIntent) (*MovementRuling, bool, error) {
	r, err := ReadMovementRuling(pc.Stats)
	if err != nil {
		return nil, false, errors.New("Movement ruling unreadable.")
	}
	if r == nil {
		return nil, false, nil
	}
	if pc.CurrentLocationID == nil || r.Actor != pc.ID || r.Location != *pc.CurrentLocationID || r.Revision != MovementRulingRevision(pc, e) {
		return nil, false, errors.New("Movement ruling changed; ask the GM to declare the next step again.")
	}
	if r.Check == "required-unresolved" {
		return nil, false, errors.New("The GM must adjudicate the required movement check before this step.")
	}
	if r.Mode == "walk" {
		return r, true, nil
	}
	if intent.Kind != combat.EncounterMove || intent.EntryID != "" {
		return nil, false, errors.New("The ruled climb or swim uses the ordinary next 5-foot step, without changing target distance.")
	}
	actor := e.Active()
	if e.BaseSpeed() == 0 || e.Budget.SpeedZero {
		return nil, false, errors.New("Speed is 0; that movement is unavailable.")
	}
	if actor.IsProne() || actor.WalkBeforeFlight != 0 || e.Mount != nil {
		return nil, false, errors.New("Climbing or swimming while Prone, flying or mounted needs a separate ruling.")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, false, errors.New("A qualified current Speed is required.")
	}
	speed := sheet.WalkingSpeed()
	if speed == 0 {
		if sheet.Speed != nil {
			return nil, false, errors.New("A current nonzero Speed is required.")
		}
		speed = 30 // the existing ordinary encounter default for a missing speed
	}
	budgetSpeed := actor.Speed
	if budgetSpeed == 0 {
		budgetSpeed = 30
	}
	if budgetSpeed != speed {
		return nil, false, errors.New("Different movement speed budgets require a separate ruling.")
	}
	matching := sheet.ClimbSpeed
	if r.Mode == "swim" {
		matching = sheet.SwimSpeed
		if actor.FreeMovement {
			matching = speed
		}
	}
	if matching != 0 && matching != speed {
		return nil, false, errors.New("Different movement speed budgets require a separate ruling.")
	}
	e.SetRuledMovement(matching != 0)
	return r, matching != 0, nil
}
