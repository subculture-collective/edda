package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveCountercharm spends the active Bard's one encounter Reaction on the
// exact persisted fixture trigger. The condition is applied only when the
// replacement save fails; all state changes remain inside ConfirmAction's
// history transaction.
func resolveCountercharm(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pcID uuid.UUID, stats []byte, sheet *srd521.CharacterSheet, encounter *combat.Encounter, dice srd521.Dice) (*srd521.CountercharmReceipt, error) {
	pending, err := srd521.DecodePendingCountercharm(stats)
	trigger, targetID, ok := game.CountercharmSave(encounter, pcID, pending)
	if err != nil || !ok {
		return nil, ErrActionRefresh
	}
	trigger.Lucky = targetID == pcID && srd521.HasLuck(sheet)
	receipt, err := srd521.ResolveCountercharm(sheet, trigger, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	// Consume only this exact trigger. The predicate closes racing/replayed
	// confirmations even before the replay ledger is consulted.
	if tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats - $3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats -> $3::text ->> 'id'=$4`, pcID, campaignID, srd521.CountercharmKey, pending.ID); err != nil || tag.RowsAffected() != 1 {
		if err != nil {
			return nil, err
		}
		return nil, ErrActionRefresh
	}
	encounter.Reaction.Available = false
	if !receipt.Success {
		instance := srd521.ConditionInstance{ID: pending.Source + ":" + pending.ID + ":" + targetID.String(), Condition: pending.Condition, Source: pending.Source, Creator: pending.Creator}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, targetID, encounter, instance, dice)
		if err != nil {
			return nil, err
		}
		receipt.ConditionApplied, receipt.Immune = applied.Applied, applied.Immune
	}
	return receipt, nil
}

func countercharmNarrative(receipt *srd521.CountercharmReceipt) string {
	outcome := "The save succeeds."
	if receipt.Immune {
		outcome = "The save fails, but the creature is immune."
	} else if !receipt.Success {
		outcome = "The save fails. The creature is " + receipt.Condition + "."
	}
	return fmt.Sprintf("Countercharm spends your Reaction. %s rolls %d and %d with Advantage, keeping %d for a total of %d. %s", receipt.Creature, receipt.Dice[0], receipt.Dice[1], receipt.Die, receipt.Total, outcome)
}

// PreviewCountercharm prepares the current Bard's bounded fixture trigger for
// the TUI. It has no client-supplied target or effect facts.
func (e *Engine) PreviewCountercharm(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.CountercharmAction})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
