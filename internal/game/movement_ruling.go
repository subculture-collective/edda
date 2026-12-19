package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const MovementRulingKey = "srd521_movement_step"

type MovementRuling struct {
	Actor       uuid.UUID  `json:"actor_id"`
	Location    uuid.UUID  `json:"location_id"`
	Revision    string     `json:"revision"`
	Mode        string     `json:"mode"`
	Check       string     `json:"check"`
	Ice         string     `json:"ice_transition,omitempty"`
	IceStepKind string     `json:"ice_step_kind,omitempty"`
	IceID       *uuid.UUID `json:"ice_ruling_id,omitempty"`
}

func (r *MovementRuling) acrobatic() bool {
	return r != nil && (r.Mode == "acrobatic-wall" || r.Mode == "acrobatic-liquid")
}

// StepFeet is the distance covered, before terrain and climbing costs.
func (r *MovementRuling) StepFeet() int {
	if r.acrobatic() {
		return 10
	}
	return 5
}

func (r MovementRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" {
		return errors.New("Choose the current actor, scene and movement revision.")
	}
	switch r.Mode {
	case "walk", "climb", "swim", "acrobatic-wall", "acrobatic-liquid":
	default:
		return errors.New("choose walk, climb, swim, acrobatic-wall or acrobatic-liquid")
	}
	switch r.Check {
	case "not-required", "required-unresolved", "required-passed":
	default:
		return errors.New("Declare whether a check is required or already successfully adjudicated.")
	}
	if r.Ice != "" {
		if r.IceStepKind != combat.EncounterMove && r.IceStepKind != combat.EncounterApproach && r.IceStepKind != combat.EncounterRetreat {
			return errors.New("Select the actual next movement action.")
		}
		if r.Mode != "walk" || r.Check != "not-required" {
			return errors.New("Ice uses a separate actual Dexterity save on an ordinary walking step.")
		}
		switch r.Ice {
		case "enter", "stay", "leave", "outside":
		default:
			return errors.New("Invalid ice transition.")
		}
	} else if r.IceStepKind != "" || r.IceID != nil {
		return errors.New("Unqualified ice step.")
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

// IceDeclarationRevision consumes the owner review separately from the unchanged
// actual positional revision. A new nonce makes even identical rulings stale.
func IceDeclarationRevision(pc domain.PlayerCharacter, e *combat.Encounter) string {
	pose := MovementRulingRevision(pc, e)
	if pose == "" || e.AlertSwap || e.Reaction == nil || e.Reaction.Pending != nil || e.Multi() || e.Mount != nil || e.Active().WalkBeforeFlight != 0 {
		return ""
	}
	current, err := ReadMovementRuling(pc.Stats)
	if err != nil {
		return ""
	}
	raw, err := json.Marshal([]any{pose, current})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("ice-ruling-v1:%x", sha256.Sum256(raw))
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
func ApplyMovementRuling(pc domain.PlayerCharacter, e *combat.Encounter, intent ActionIntent, now int) (*MovementRuling, bool, error) {
	r, err := ReadMovementRuling(pc.Stats)
	if err != nil {
		return nil, false, errors.New("Movement ruling unreadable.")
	}
	if r == nil {
		if e.IceTracked() {
			return nil, false, errors.New("Ask the GM to adjudicate the next step across or away from known slippery ice.")
		}
		return nil, false, nil
	}
	if pc.CurrentLocationID == nil || r.Actor != pc.ID || r.Location != *pc.CurrentLocationID || r.Revision != MovementRulingRevision(pc, e) {
		return nil, false, errors.New("Movement ruling changed; ask the GM to declare the next step again.")
	}
	if r.Check == "required-unresolved" {
		return nil, false, errors.New("The GM must adjudicate the required movement check before this step.")
	}
	if r.Mode == "walk" {
		if r.Ice != "" || e.IceTracked() {
			if r.IceStepKind != intent.Kind {
				return nil, false, errors.New("Choose the exact GM-ruled ice movement action.")
			}
			if r.IceID == nil || *r.IceID == uuid.Nil {
				return nil, false, errors.New("Ask the GM for an actual ice occupancy ruling.")
			}
			sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
			if err != nil || sheet.UntrainedArmorBlocks("dexterity") != "" || e.BaneOn(pc.ID) != "" || e.ArmorPenalty(pc.ID) != 0 {
				return nil, false, errors.New("A supported Dexterity saving throw is required for slippery ice.")
			}
			if err := e.IceStep(pc.ID, *pc.CurrentLocationID, r.Ice, r.IceStepKind); err != nil {
				return nil, false, err
			}
		}
		return r, true, nil
	}
	if e.IceTracked() {
		return nil, false, errors.New("this movement needs a separate ice occupancy ruling")
	}
	if intent.Kind != combat.EncounterMove || intent.EntryID != "" {
		return nil, false, errors.New("use the ordinary move action without changing target distance for this ruling")
	}
	actor := e.Active()
	if e.BaseSpeed() == 0 || e.Budget.SpeedZero {
		return nil, false, errors.New("Speed is 0; that movement is unavailable.")
	}
	if actor.IsProne() || actor.WalkBeforeFlight != 0 || e.Mount != nil {
		return nil, false, errors.New("moving while Prone, flying or mounted needs a separate ruling")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, false, errors.New("A qualified current Speed is required.")
	}
	if r.acrobatic() && !srd521.HasFeature(sheet, srd521.FeatureAcrobaticMovement) {
		return nil, false, errors.New("this crossing needs an unarmored Monk of level 9 or higher without a Shield")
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
	switch r.Mode {
	case "acrobatic-liquid":
		// The Monk runs across the surface without swimming.
		matching = speed
	case "swim":
		matching = sheet.SwimSpeed
		if form := ActiveAlterSelf(pc.Stats, pc.ID, now); actor.FreeMovement || (form != nil && form.Choice == srd521.AlterSelfAquatic) {
			matching = speed
		}
	}
	if matching != 0 && matching != speed {
		return nil, false, errors.New("Different movement speed budgets require a separate ruling.")
	}
	if r.acrobatic() {
		e.SetAcrobaticMovement(matching == 0)
	} else {
		e.SetRuledMovement(matching != 0)
	}
	return r, matching != 0, nil
}

// verifyMovementRulingSource requires the campaign owner's actual recorded meta
// event, rather than accepting an otherwise well-formed assertion in stats.
func verifyMovementRulingSource(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, r *MovementRuling) (bool, error) {
	if !r.acrobatic() && (r == nil || r.Ice == "" || r.IceID == nil) {
		return false, nil
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return false, err
	}
	var valid bool
	err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'='gm_declare_movement_step' AND tool_calls->0->'Arguments'=$2::jsonb)`, campaign, raw).Scan(&valid)
	return valid, err
}
