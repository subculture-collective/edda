package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareTravelMount(ctx context.Context, campaign, owner uuid.UUID, d game.MountDeclaration) (*game.MountReceipt, error) {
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
	var hash string
	var saved []byte
	err = tx.QueryRow(ctx, `SELECT request_hash,receipt FROM srd521_travel_mount_events WHERE event_id=$1 AND campaign_id=$2 AND actor_id=$3`, d.Event, campaign, pc.ID).Scan(&hash, &saved)
	if err == nil {
		if hash != d.Hash() {
			return nil, conflict("This event already records a different mount request.")
		}
		var r game.MountReceipt
		if json.Unmarshal(saved, &r) != nil {
			return nil, ErrActionRefresh
		}
		return &r, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return nil, ErrRulingNotFound
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	plan, err := game.PrepareTravelMountPlan(ctx, tx, c, pc, enc, true)
	if err != nil {
		return nil, err
	}
	if plan == nil || plan.Revision != d.Revision {
		return nil, conflict("Refresh current enrolled actor, visible mount, owned transport and actual clock.")
	}
	r := &game.MountReceipt{Event: d.Event, Kind: d.Kind, TimeBefore: plan.Now, TimeAfter: plan.Now, SourceIDs: []string{game.MountSource}}
	if d.Kind == "bind" {
		if plan.Binding != nil || !slices.ContainsFunc(plan.Animals, func(x game.MountChoiceView) bool { return x.ID == *d.Animal }) || !slices.ContainsFunc(plan.Horses, func(x game.MountChoiceView) bool { return x.ID == *d.Horse }) {
			return nil, conflict("This is not an available unbound mount pair.")
		}
		r.Binding = game.MountBinding{Actor: pc.ID, Animal: *d.Animal, Horse: *d.Horse, Revision: uuid.New(), BoundAt: plan.Now}
		if err := tx.QueryRow(ctx, `INSERT INTO srd521_travel_mount_bindings(campaign_id,actor_id,animal_id,horse_id,revision,bound_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, campaign, pc.ID, *d.Animal, *d.Horse, r.Binding.Revision, plan.Now).Scan(&r.Binding.ID); err != nil {
			return nil, err
		}
		r.Reason = "Bound the actual living Riding Horse to its owned transport identity. Use the separately confirmed mounted-hour route only when every enrolled mount has an unused actual rest proof."
	} else {
		if plan.Binding == nil || !plan.CanRest {
			return nil, conflict("No current bound healthy mount can complete the supported stationary Short Rest hour.")
		}
		r.Binding = *plan.Binding
		r.Binding.Revision = uuid.New()
		r.TimeAfter = plan.Now + game.MountRestSeconds
		r.Binding.RestID = &d.Event
		r.Binding.RestEnd = &r.TimeAfter
		r.SourceIDs = append(r.SourceIDs, game.MountRestSource)
		tag, err := tx.Exec(ctx, `UPDATE srd521_travel_mount_bindings SET revision=$1,last_rest_id=$2,last_rest_end=$3 WHERE id=$4 AND campaign_id=$5 AND revision=$6`, r.Binding.Revision, d.Event, r.TimeAfter, r.Binding.ID, campaign, plan.Binding.Revision)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		if err := saveSpellClock(ctx, tx, campaign, r.TimeAfter); err != nil {
			return nil, err
		}
		r.Reason = fmt.Sprintf("Actual stationary Riding Horse Short Rest completed: one uninterrupted hour, campaign seconds %d to %d. No Hit Dice or HP change. Use the separately confirmed mounted-hour route only when every enrolled mount has an unused actual rest proof.", r.TimeBefore, r.TimeAfter)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO srd521_travel_mount_events(event_id,campaign_id,actor_id,request_hash,receipt) VALUES($1,$2,$3,$4,$5)`, d.Event, campaign, pc.ID, d.Hash(), raw); err != nil {
		return nil, err
	}
	if err := recordRuling(ctx, tx, campaign, game.TravelMountTool, map[string]any{"event_id": d.Event, "kind": d.Kind, "time_before": r.TimeBefore, "time_after": r.TimeAfter}, "GM ruling: one explicitly bound travelling mount "+map[string]string{"bind": "was identified.", "rest": "completed a stationary Short Rest."}[d.Kind]); err != nil {
		return nil, err
	}
	return r, nil
}
