package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareAir records a real GM-adjudicated non-water respiratory state. It
// never starts a breath count retrospectively or resets an existing exposure.
func (e *Engine) DeclareAir(ctx context.Context, campaign, owner uuid.UUID, d game.AirDeclaration) (*srd521.SuffocationReceipt, error) {
	if owner == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if err := d.Validate(); err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location || game.AirRevision(pc, enc, now) != d.Revision {
		return nil, conflict("Refresh the current actor's breathing scene.")
	}
	var known bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM locations WHERE id=$1 AND campaign_id=$2)", d.Location, campaign).Scan(&known); err != nil {
		return nil, err
	}
	if !known {
		return nil, ErrRulingNotFound
	}
	active, err := game.ReadSuffocation(pc.Stats)
	if err != nil {
		return nil, conflict("Suffocation history unreadable.")
	}
	if active != nil && active.StartedAt > now {
		return nil, conflict("Suffocation history is ahead of the clock.")
	}
	receipt := &srd521.SuffocationReceipt{RulesVersion: "srd-5.2.1", Kind: "air-ruling", Mode: d.Mode, At: now, SourceIDs: []string{srd521.SuffocationSource}}
	if d.Mode == srd521.BreathingMode {
		if active == nil {
			return nil, RulingRefusal{Reason: "No unresolved non-water breathing exposure."}
		}
		before, err := srd521.DecodeExhaustion(pc.Stats)
		if err != nil {
			return nil, err
		}
		after, change := srd521.RemoveExhaustionSource(before, srd521.SuffocationSource)
		if len(change.Removed) > 0 {
			spent, known := game.AirRecoverySpent(enc)
			if !known {
				return nil, RulingRefusal{Reason: "Restore breathing with an ordinary known own-turn movement account; unresolved Dash costs cannot be refunded."}
			}
			if err := saveExhaustion(ctx, tx, campaign, d.Actor, enc, after); err != nil {
				return nil, err
			}
			if game.AirActiveTurn(pc, enc) {
				if !enc.Budget.SpeedZero {
					enc.Budget.Movement = max(0, enc.BaseSpeed()-spent)
				}
			}
			receipt.Exhaustion = change
		}
		receipt.ID = active.ID.String()
		receipt.BreathSeconds = active.BreathSeconds
		receipt.Reason = fmt.Sprintf("Breathing resumed; removed %d suffocation Exhaustion levels only (%d → %d).", len(change.Removed), change.Before, change.After)
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_suffocation',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign); err != nil {
			return nil, err
		}
	} else {
		if !game.AirActiveTurn(pc, enc) {
			return nil, RulingRefusal{Reason: "Start a breathing exposure on the creature's own active encounter turn."}
		}
		if active == nil {
			mod, err := game.AirConstitution(pc, now)
			if err != nil {
				return nil, RulingRefusal{Reason: err.Error()}
			}
			active = &game.Suffocation{ID: uuid.New(), Location: d.Location, Mode: d.Mode, StartedAt: now, Mod: mod, BreathSeconds: srd521.BreathLimitSeconds(mod)}
		} else {
			if active.Mode == srd521.ChokingMode && d.Mode == srd521.AirlessMode {
				return nil, RulingRefusal{Reason: "Rule that breathing has resumed before beginning a new breath hold."}
			}
			// Adjudicated continuation or choking retains the original interval.
			active.Location = d.Location
			active.Mode = d.Mode
		}
		receipt.ID = active.ID.String()
		receipt.BreathSeconds = active.BreathSeconds
		receipt.Remaining = active.Remaining(now)
		receipt.Reason = fmt.Sprintf("Non-water breathing exposure declared: %s. Breath remaining %d seconds; own turn-end Exhaustion when suffocating.", active.Mode, receipt.Remaining)
		raw, err := json.Marshal(active)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_suffocation}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign); err != nil {
			return nil, err
		}
	}
	// Persist actual encounter condition and fresh budget along with recovery.
	// Public meta history does not disclose the full private encounter.
	payload := map[string]any{"receipt": receipt}
	if game.AirActiveTurn(pc, enc) {
		payload["encounter"] = enc
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	calls, err := marshalAppliedToolCalls([]AppliedToolCall{{Tool: "gm_air", Arguments: json.RawMessage(`{}`), Result: raw}})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,COALESCE(MAX(turn_number),0)+1,'GM ruling','meta',$2,$3 FROM session_logs WHERE campaign_id=$1`, campaign, receipt.Reason, calls); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE campaigns SET updated_at=clock_timestamp() WHERE id=$1`, campaign); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return receipt, nil
}
func (r *emanationRun) suffocationTurnEnd(ctx context.Context, enc *combat.Encounter) error {
	if !activeEncounter(enc) || !enc.Active().Player {
		return nil
	}
	actor := enc.Active().ID
	_, pc, err := game.ReadActionSnapshot(ctx, r.tx, r.campaignID, actor, uuid.Nil, true)
	if err != nil {
		return err
	}
	state, err := game.ReadSuffocation(pc.Stats)
	if err != nil {
		return ErrActionRefresh
	}
	if state == nil {
		return nil
	}
	now, err := r.now(ctx, enc)
	if err != nil {
		return err
	}
	turn := enc.TurnIdentity()
	if state.LastTurn != nil && *state.LastTurn == turn {
		return nil
	}
	if pc.CurrentLocationID == nil || state.Location != *pc.CurrentLocationID || state.StartedAt > now {
		return ErrActionRefresh
	}
	mod, err := game.AirConstitution(pc, now)
	if err != nil || state.Mode == srd521.AirlessMode && state.Remaining(now) > 0 && mod != state.Mod {
		return ErrActionRefresh
	}
	receipt := &srd521.SuffocationReceipt{RulesVersion: "srd-5.2.1", Kind: "air-turn-end", Mode: state.Mode, ID: state.ID.String(), Turn: &turn, At: now, BreathSeconds: state.BreathSeconds, Remaining: state.Remaining(now), SourceIDs: []string{srd521.SuffocationSource}}
	if srd521.SuffocationDue(state.Mode, state.StartedAt, state.BreathSeconds, now) {
		gain := srd521.ExhaustionLevel{ID: fmt.Sprintf("suffocation:%s:%s:%d", state.ID, turn.EncounterID, turn.Sequence), Source: srd521.SuffocationSource}
		receipt.Exhaustion, err = GainExhaustion(ctx, r.tx, r.campaignID, actor, enc, gain, now)
		if err != nil {
			return err
		}
		if receipt.Exhaustion.Replay {
			return ErrActionRefresh
		}
		receipt.Reason = fmt.Sprintf("Suffocating at own turn end: Exhaustion %d → %d.", receipt.Exhaustion.Before, receipt.Exhaustion.After)
		if receipt.Exhaustion.Died {
			receipt.Reason += " Exhaustion level 6: died."
			concentration, err := applyConcentrationEvents(ctx, r.tx, r.campaignID, actor, 0, []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationDead}}, enc, r.dice)
			if err != nil {
				return err
			}
			r.concentration = append(r.concentration, concentration...)
			if err := endWardingBondAtZero(ctx, r.tx, r.campaignID, actor); err != nil {
				return err
			}
			if _, err := endMist(ctx, r.tx, r.campaignID, actor, now, enc); err != nil {
				return err
			}
			enc.Status = "completed"
		}
	} else {
		receipt.Reason = fmt.Sprintf("Holding breath at own turn end: %d seconds remain.", receipt.Remaining)
	}
	state.LastTurn = &turn
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tag, err := r.tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_suffocation}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND stats#>>'{srd521_suffocation,id}'=$4`, raw, actor, r.campaignID, state.ID.String())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	r.suffocationTicks = append(r.suffocationTicks, receipt)
	r.areaNotes = append(r.areaNotes, receipt.Reason)
	return nil
}
