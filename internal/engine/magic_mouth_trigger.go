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

func (e *Engine) SetMagicMouthObservation(ctx context.Context, campaign, owner, actor uuid.UUID, o srd521.MagicMouthObservation) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if pc.CurrentLocationID == nil || pc.Status != "active" {
		return ErrRulingNotFound
	}
	if !o.Valid() {
		return RulingRefusal{Reason: "Invalid Magic Mouth observation."}
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity=1 AND id=$3 FOR UPDATE`, campaign, actor, o.Object).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	marks, err := srd521.DecodeMagicMouthMarks(raw)
	if err != nil || !slices.ContainsFunc(marks, func(m srd521.MagicMouthMark) bool {
		return m.CastID == o.Cast && m.Caster == actor && m.Declaration.Object == o.Object && m.Declaration.Playback.Valid()
	}) {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	turn, err := game.MagicMouthSceneTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	obs := game.MagicMouthObservation{MagicMouthObservation: o, Scene: *pc.CurrentLocationID, At: now, Turn: turn}
	encoded, err := json.Marshal(obs)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.MagicMouthObserveKey, encoded); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func confirmMagicMouthTrigger(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, r *srd521.CohortCastReceipt) error {
	p := plan.MagicMouth
	if p == nil || p.Trigger == nil || first.Kind != "item" {
		return ErrActionRefresh
	}
	t := p.Trigger
	o, m := t.Observation, t.Mark
	if o.Object != first.ID || o.At != r.TimeAfter || !o.Triggers(m) || m.Caster != pc.ID || pc.CurrentLocationID == nil || o.Scene != *pc.CurrentLocationID {
		return ErrActionRefresh
	}
	if _, seen := t.Events[o.Key()]; seen {
		return ErrActionRefresh
	}
	t.Events[o.Key()] = o.At
	ends := !*m.Declaration.Repeat
	marks := slices.Clone(p.Marks)
	if ends {
		marks = slices.DeleteFunc(marks, func(x srd521.MagicMouthMark) bool { return x.CastID == m.CastID })
	}
	marked, err := json.Marshal(marks)
	if err != nil {
		return err
	}
	events, err := json.Marshal(t.Events)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE items SET properties=jsonb_set(jsonb_set(properties,ARRAY[$4::text],$5::jsonb),ARRAY[$6::text],$7::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND player_character_id=$3 AND quantity=1`, campaign, first.ID, pc.ID, srd521.MagicMouthItemKey, marked, srd521.MagicMouthEventsKey, events); err != nil {
		return err
	}
	playback := &srd521.MagicMouthPlayback{Event: o.Event, Cast: o.Cast, Recited: true, Ended: ends}
	outcome := "The mouth recites, but you do not hear the words."
	if *o.Heard {
		pos := "on the marked object"
		if *m.Declaration.Playback.MouthLike {
			pos = "at the marked object’s mouth"
		}
		playback.Message, playback.Voice, playback.Volume = m.Declaration.Message, m.Caster.String(), m.Declaration.Playback.Volume
		playback.Position, playback.Seconds = pos, m.Declaration.DeliverySeconds
		outcome = fmt.Sprintf("The magical mouth appears %s and recites in the original caster’s voice at its recorded volume (%s): %s", pos, playback.Volume, playback.Message)
	}
	if ends {
		outcome += " The spell ends after this recitation."
	}
	r.MouthPlayback = playback
	r.Results = append(r.Results, srd521.CohortResult{Target: first.Name, Outcome: outcome})
	return nil
}
