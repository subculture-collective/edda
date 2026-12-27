package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SleightReceipt is a confirmed try at a lock, a trap or a pocket. It never holds the DC.
type SleightReceipt struct {
	RulesVersion string                    `json:"rules_version"`
	Kind         string                    `json:"kind"`
	Task         string                    `json:"task"`
	FastHands    bool                      `json:"fast_hands,omitempty"`
	What         string                    `json:"what"`
	From         string                    `json:"from,omitempty"`
	Check        srd521.CheckReceipt       `json:"check"`
	RollChoice   *srd521.RollChoiceReceipt `json:"roll_choice,omitempty"`
	SourceIDs    []string                  `json:"source_ids"`
}

// resolveSleight rolls the check for a lock, a trap or a pocket. A failure that a feature can
// act on waits for that choice.
func resolveSleight(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, prepared *game.StoredAction, dice srd521.Dice) (*SleightReceipt, string, error) {
	s := prepared.Sleight
	if s == nil || encounter == nil {
		return nil, "", ErrActionRefresh
	}
	check := s.Check
	if !activeEncounter(encounter) {
		check.Tester = pc.ID.String()
	}
	rolled, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: s.DC, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	r := &SleightReceipt{RulesVersion: "srd-5.2.1", Kind: "sleight-of-hand", Task: s.Task.ID, FastHands: s.FastHands, What: s.What, From: s.From, Check: rolled.PlayerReceipt(), SourceIDs: prepared.Preview.SourceIDs}
	if !rolled.Success() {
		waits, err := openCheckWindow(pc, sheet, encounter, combat.RollWindow{Action: combat.RollSleight, Entry: s.Task.Entry(s.FastHands)}, r.Check, prepared.Clock)
		if err != nil {
			return nil, "", err
		}
		if waits {
			return r, fmt.Sprintf("%s: your Dexterity (Sleight of Hand) check (total %d) fails. Choose a feature that acts on the failed check, or accept it.", s.Task.Label, r.Check.Total), nil
		}
	}
	text, err := settleSleight(ctx, tx, campaignID, pc.ID, s, r.Check, rolled.Success())
	return r, text, err
}

// settleSleight says what the check did. A thing that is done with is asked about anew.
func settleSleight(ctx context.Context, tx pgx.Tx, campaignID, actor uuid.UUID, s *game.Sleight, check srd521.CheckReceipt, success bool) (string, error) {
	if success {
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(actor), db.ToPgUUID(campaignID), game.SleightKey); err != nil {
			return "", fmt.Errorf("finish the task: %w", err)
		}
	}
	name := s.Task.Label
	if s.FastHands {
		name = "Fast Hands, " + name
	}
	return fmt.Sprintf("%s: Dexterity (Sleight of Hand) total %d; %s", name, check.Total, s.Task.Result(s.What, s.From, success)), nil
}
