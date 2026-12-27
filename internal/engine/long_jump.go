package engine

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// LongJumpReceipt is a confirmed Long Jump: how far it went and, in Difficult Terrain, how the
// landing went.
type LongJumpReceipt struct {
	RulesVersion  string                    `json:"rules_version"`
	JumpFeet      int                       `json:"jump_feet,omitempty"`
	RunningStart  bool                      `json:"running_start,omitempty"`
	MovementSpent int                       `json:"movement_spent,omitempty"`
	Check         *srd521.CheckReceipt      `json:"check,omitempty"`
	Prone         bool                      `json:"prone,omitempty"`
	RollChoice    *srd521.RollChoiceReceipt `json:"roll_choice,omitempty"`
	SourceIDs     []string                  `json:"source_ids"`
}

// resolveLongJump lands a Long Jump whose movement is already spent. In Difficult Terrain the
// jumper rolls Dexterity (Acrobatics); a failure that a feature can act on waits for that choice.
func resolveLongJump(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, prepared *game.StoredAction, dice srd521.Dice) (*LongJumpReceipt, string, error) {
	jump := prepared.LongJump
	r := &LongJumpReceipt{RulesVersion: "srd-5.2.1", JumpFeet: jump.Feet, RunningStart: jump.Running, MovementSpent: jump.Feet, SourceIDs: prepared.Preview.SourceIDs}
	text := fmt.Sprintf("Long Jump: %d feet for %d feet of movement.", jump.Feet, jump.Feet)
	if jump.Landing == nil {
		return r, text, nil
	}
	landing, err := srd521.ResolveCheck(sheet, *jump.Landing, srd521.Difficulty{Value: srd521.JumpLandingDC, PlayerKnown: true, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	check := landing.PlayerReceipt()
	r.Check = &check
	if !landing.Success() {
		waits, err := openCheckWindow(pc, sheet, encounter, combat.RollWindow{Action: combat.RollLanding}, check, prepared.Clock)
		if err != nil {
			return nil, "", err
		}
		if waits {
			return r, text + fmt.Sprintf(" Landing in Difficult Terrain: your Acrobatics check (total %d) fails. Choose a feature that acts on the failed check, or accept it.", check.Total), nil
		}
	}
	return r, text + " " + r.land(encounter.Active(), check, landing.Success()), nil
}

// land applies a landing check's outcome to the jumper.
func (r *LongJumpReceipt) land(jumper *combat.EncounterActor, check srd521.CheckReceipt, keepsFeet bool) string {
	text := fmt.Sprintf("Landing in Difficult Terrain, Dexterity (Acrobatics): total %d against DC %d", check.Total, srd521.JumpLandingDC)
	if keepsFeet {
		return text + "; you keep your feet."
	}
	if !jumper.FallProne() {
		return text + "; you can't be knocked Prone and keep your feet."
	}
	r.Prone = true
	return text + "; you fall Prone."
}
