package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmSpeciesAction does what the prepared species action says: starts
// Stonecunning's Tremorsense, or makes, sets off or dismantles a clockwork
// device. A new device takes its ID from the confirmed action.
func confirmSpeciesAction(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, request PreparedAction, dice srd521.Dice) (*srd521.SpeciesActionReceipt, error) {
	plan := prepared.Species
	if plan == nil || plan.Build == nil {
		return nil, ErrActionRefresh
	}
	now := prepared.Clock
	r := &srd521.SpeciesActionReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.SpeciesAction, EntryID: request.Intent.EntryID, Device: plan.Device, TimeBefore: now, TimeAfter: now, SourceIDs: prepared.Preview.SourceIDs}
	switch plan.Verb {
	case srd521.StonecunningEntry:
		if srd521.UseStonecunning(plan.Build, pc.Level, now) != nil {
			return nil, ErrActionRefresh
		}
		left := srd521.SpeciesUsesLeft(sheet, srd521.TraitStonecunning) - 1
		r.UsesAfter, r.ExpiresAt = &left, plan.Build.Species.TremorsenseUntil
		r.Reason = fmt.Sprintf("Stonecunning with a Bonus Action: Tremorsense out to 60 feet through the stone for 10 minutes. Uses left: %d.", left)
	case "make":
		r.TimeAfter = now + srd521.ClockworkSeconds
		made, err := srd521.MakeClockworkDevice(plan.Build, sheet, request.ActionID.String()[:8], plan.Effect, r.TimeAfter)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := saveSpellClock(ctx, tx, campaign, r.TimeAfter); err != nil {
			return nil, err
		}
		if r.Recharges, err = rechargeAtDawn(ctx, tx, campaign, r.TimeBefore, r.TimeAfter, dice); err != nil {
			return nil, err
		}
		r.Device = &made
		r.Reason = fmt.Sprintf("After 10 minutes the clockwork device is finished: %s. It works when a creature touches it with a Bonus Action.", made.Label(r.TimeAfter))
	case "use":
		whose := "the clockwork device"
		if plan.Maker != "" {
			whose = plan.Maker + "'s clockwork device"
		}
		r.Reason = fmt.Sprintf("%s touches %s with a Bonus Action: %s.", pc.Name, whose, plan.Device.Outcome())
		return r, nil
	case "dismantle":
		if _, err := srd521.DismantleClockworkDevice(plan.Build, plan.Device.ID, now); err != nil {
			return nil, ErrActionRefresh
		}
		r.Reason = fmt.Sprintf("%s takes a Utilize action to dismantle the clockwork device. It no longer works.", pc.Name)
	default:
		return nil, ErrActionRefresh
	}
	saved, err := json.Marshal(plan.Build.Species)
	if err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,species}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, saved, pc.ID, campaign)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	return r, nil
}
