package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareSwimHour is the GM-owned continuous interval. It neither moves
// nor rolls; actual confirmation consumes precisely this one interval.
func (e *Engine) DeclareSwimHour(ctx context.Context, campaign, owner uuid.UUID, d game.SwimHourDeclaration) (*game.SwimHourRuling, error) {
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
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location || game.SwimHourRevision(pc, now, encounter) != d.Revision {
		return nil, conflict("Refresh the current swimming scene before ruling.")
	}
	var locationOK bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM locations WHERE id=$1 AND campaign_id=$2)", d.Location, campaign).Scan(&locationOK); err != nil {
		return nil, err
	}
	if !locationOK {
		return nil, ErrRulingNotFound
	}
	history, err := game.ReadSwimHistory(pc.Stats)
	if err != nil || len(history) > 0 && history[len(history)-1].TimeAfter > now {
		return nil, conflict("Swimming history unavailable.")
	}
	r := &game.SwimHourRuling{SwimHourDeclaration: d, ID: uuid.New(), StartedAt: now, Basis: game.SwimHourBasis(pc, now)}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+game.SwimHourKey+`}', $1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, data, pc.ID, campaign)
	if err != nil {
		return nil, err
	}
	if err := recordRuling(ctx, tx, campaign, "gm_swim_hour", struct{}{}, "GM ruling: one continuous swimming interval was declared."); err != nil {
		return nil, err
	}
	return r, nil
}

func (e *Engine) PreviewSwimHour(ctx context.Context, campaign uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.DeepWaterSwimHour})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

func confirmSwimHour(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, dice srd521.Dice) (*srd521.DeepWaterReceipt, error) {
	swim := prepared.SwimHour
	if swim == nil || swim.Ruling == nil || pc.CurrentLocationID == nil || *pc.CurrentLocationID != swim.Ruling.Location || swim.Ruling.StartedAt != prepared.Clock {
		return nil, ErrActionRefresh
	}
	r := &srd521.DeepWaterReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.DeepWaterSwimHour, RulingID: swim.Ruling.ID.String(), DepthFeet: *swim.Ruling.Depth,
		TimeBefore: prepared.Clock, TimeAfter: prepared.Clock + srd521.SwimHourSeconds, SwimSpeed: swim.SwimSpeed, SwimSource: swim.Source, SwimSourceInstance: swim.EffectID,
		Reason: fmt.Sprintf("Completed one continuous swimming hour at the declared water depth of %d feet. ", *swim.Ruling.Depth), SourceIDs: []string{srd521.DeepWaterSource}}
	if swim.Source != "" {
		r.SourceIDs = append(r.SourceIDs, swim.Source)
	}
	if swim.Save != nil {
		check := *swim.Save
		check.Saver, check.SaveAgainst = pc.ID.String(), "an hour of swimming in deep water"
		resolution, err := srd521.ResolveCheck(swim.Sheet, check, srd521.Difficulty{Value: srd521.DeepWaterDC, PlayerKnown: true, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		own := resolution.PlayerReceipt()
		r.Save = &own
		r.Reason += fmt.Sprintf("Constitution save %d against DC 10: %s.", own.Total, own.Outcome)
		if !resolution.Success() {
			gain := srd521.ExhaustionLevel{ID: "deep-water:" + r.RulingID, Source: srd521.DeepWaterSource}
			r.Exhaustion, err = GainExhaustion(ctx, tx, campaign, pc.ID, nil, gain, r.TimeAfter)
			if err != nil {
				return nil, err
			}
			if r.Exhaustion.Replay || r.Exhaustion.Died {
				return nil, ErrActionRefresh
			}
			r.Reason += fmt.Sprintf(" Exhaustion %d → %d.", r.Exhaustion.Before, r.Exhaustion.After)
		}
	} else if r.DepthFeet <= 100 {
		r.Reason += "100 feet or less: no deep-water saving throw."
	} else {
		r.Reason += fmt.Sprintf("Actual Swim Speed %d feet covered the full interval; no deep-water saving throw.", r.SwimSpeed)
	}
	// Like travel or a wait, resolve expiration at the actual arrival clock.
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	if c := envelope.Build.Casting; c != nil && c.Concentration != nil && c.Concentration.ExpiresAt <= r.TimeAfter {
		c.Concentration = nil
		if err := saveCaster(ctx, tx, campaign, pc.ID, &envelope.Build, pc.HP); err != nil {
			return nil, err
		}
	}
	history := append(slices.Clone(swim.History), *r)
	raw, err := json.Marshal(history)
	if err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats-'`+game.SwimHourKey+`','{`+game.SwimHistoryKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND current_location_id=$4 AND stats#>>'{`+game.SwimHourKey+`,id}'=$5`, raw, pc.ID, campaign, swim.Ruling.Location, r.RulingID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	if err := saveSpellClock(ctx, tx, campaign, r.TimeAfter); err != nil {
		return nil, err
	}
	return r, nil
}
