package game

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const SuffocationKey = "srd521_suffocation"

type AirDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	Mode     string    `json:"mode"`
}

func (d AirDeclaration) Validate() error {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" {
		return fmt.Errorf("Choose a current actor and scene.")
	}
	switch d.Mode {
	case srd521.AirlessMode, srd521.ChokingMode, srd521.BreathingMode:
		return nil
	}
	return fmt.Errorf("Explicitly adjudicate non-water airless exposure, choking, or resumed breathing.")
}

type Suffocation struct {
	ID            uuid.UUID            `json:"id"`
	Location      uuid.UUID            `json:"location_id"`
	Mode          string               `json:"mode"`
	StartedAt     int                  `json:"started_at"`
	Mod           int                  `json:"constitution_modifier"`
	BreathSeconds int                  `json:"breath_seconds"`
	LastTurn      *srd521.TurnIdentity `json:"last_turn,omitempty"`
}

func ReadSuffocation(stats []byte) (*Suffocation, error) {
	var env struct {
		State *Suffocation `json:"srd521_suffocation"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		return nil, err
	}
	s := env.State
	if s != nil && (s.ID == uuid.Nil || s.Location == uuid.Nil || s.StartedAt < 0 || s.BreathSeconds != srd521.BreathLimitSeconds(s.Mod) || (s.Mode != srd521.AirlessMode && s.Mode != srd521.ChokingMode) || s.LastTurn != nil && !s.LastTurn.Valid()) {
		return nil, fmt.Errorf("unreadable suffocation exposure")
	}
	return s, nil
}
func (s *Suffocation) Remaining(now int) int {
	if s.Mode == srd521.ChokingMode {
		return 0
	}
	return max(0, s.BreathSeconds-(now-s.StartedAt))
}
func AirRevision(pc domain.PlayerCharacter, enc *combat.Encounter, now int) string {
	if pc.CurrentLocationID == nil || pc.Status != "active" || pc.HP <= 0 || now < 0 {
		return ""
	}
	if enc != nil && enc.Status == "active" && (!enc.Active().Player || enc.Active().ID != pc.ID || enc.AlertSwap || enc.Reaction == nil || enc.Reaction.Pending != nil) {
		return ""
	}
	raw, err := json.Marshal([]any{pc, enc, now})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("air-ruling-v1:%x", sha256.Sum256(raw))
}
func AirActiveTurn(pc domain.PlayerCharacter, enc *combat.Encounter) bool {
	return enc != nil && enc.Status == "active" && enc.Active().Player && enc.Active().ID == pc.ID
}

// AirRecoverySpent returns the exact movement cost already paid from
// an ordinary, non-Dash budget. An unused Action/Bonus Action (and Haste
// allowance) rules out the untracked extra Dashes; no movement is refunded.
// Unknown mixed/special or spent-action budgets need adjudication.
func AirRecoverySpent(enc *combat.Encounter) (int, bool) {
	if enc == nil || enc.Status != "active" {
		return 0, true
	}
	b := enc.Budget
	if enc.Mount != nil || b.SpecialMovement || b.SurgeUsed || !b.Action || !b.BonusAction || enc.Active().HasteSpell && !b.HasteAction {
		return 0, false
	}
	if b.SpeedZero {
		return 0, b.Movement == 0
	}
	speed := enc.BaseSpeed()
	if b.Movement < 0 || b.Movement > speed {
		return 0, false
	}
	return speed - b.Movement, true
}
func AirRecoveryBudget(enc *combat.Encounter) bool { _, ok := AirRecoverySpent(enc); return ok }

type SuffocationView struct {
	Mode          string `json:"mode"`
	BreathSeconds int    `json:"breath_seconds"`
	Remaining     int    `json:"remaining_seconds"`
}

func AirConstitution(pc domain.PlayerCharacter, now int) (int, error) {
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &env) != nil || srd521.ActiveWildShape(&env.Build, now) != nil {
		return 0, fmt.Errorf("Alternate forms need a separate breath ruling.")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return 0, err
	}
	con, ok := sheet.Abilities["constitution"]
	if !ok {
		return 0, fmt.Errorf("Constitution unavailable")
	}
	return con.Modifier.Value, nil
}
