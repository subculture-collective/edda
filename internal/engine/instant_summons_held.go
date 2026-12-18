package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmHeldSummons(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.HeldSummonsPlan, r *srd521.ItemReceipt) (*srd521.ItemReceipt, error) {
	m := plan.Mark
	if err := guarded(ctx, tx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND properties#>>'{srd521_instant_summons_sapphire,cast_id}'=$4`, m.Sapphire, campaign, actor, m.CastID.String()); err != nil {
		return nil, err
	}
	var q string
	args := []any{m.Object, campaign, plan.Carrier, srd521.InstantSummonsObjectKey}
	if len(plan.Remaining) == 0 {
		q = `UPDATE items SET properties=properties-$4::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`
	} else {
		raw, err := json.Marshal(plan.Remaining)
		if err != nil {
			return nil, err
		}
		args = append(args, raw)
		q = `UPDATE items SET properties=jsonb_set(properties,ARRAY[$4::text],$5::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`
	}
	if err := guarded(ctx, tx, q, args...); err != nil {
		return nil, err
	}
	r.Item, r.Action = "Marked sapphire", "magic"
	r.SourceIDs = []string{srd521.InstantSummonsSource}
	r.HeldSummons = &srd521.HeldSummonsReceipt{Carrier: plan.CarrierName, Location: plan.LocationName, Object: m.Name}
	r.Reason = fmt.Sprintf("You crush the sapphire. %s is carrying %s at %s. The object does not move.", plan.CarrierName, m.Name, plan.LocationName)
	return r, nil
}

func (e *Engine) PreviewHeldSummons(ctx context.Context, campaign, gem uuid.UUID) (*game.ActionPreview, error) {
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: gem.String() + game.InstantSummonsCrushSuffix})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}

// DeclareSummonsHandoff records a confirmed physical handoff for just one
// eligible bound object; it never casts, consumes, or transfers the sapphire.
func (e *Engine) DeclareSummonsHandoff(ctx context.Context, campaign, owner uuid.UUID, d game.SummonsHandoff) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if !d.Valid() {
		return RulingRefusal{Reason: "An accepted physical handoff at the common saved scene is required."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if enc != nil && enc.Status == "active" {
		return conflict("Confirm the physical handoff outside an active encounter.")
	}
	// Read both actual actor rows at the same scene; the campaign owner cannot
	// assert another location, and a foreign ID is indistinguishable from absent.
	rows, err := tx.Query(ctx, `SELECT id FROM player_characters WHERE campaign_id=$1 AND id=ANY($2) AND current_location_id=$3 AND status='active' AND hp>0 ORDER BY id FOR UPDATE`, campaign, []uuid.UUID{d.From, d.To}, d.Location)
	if err != nil {
		return err
	}
	present := 0
	for rows.Next() {
		present++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if present != 2 {
		return ErrRulingNotFound
	}
	clear, err := game.SummonsHandoffGearClear(ctx, tx, campaign, d.Object)
	if err != nil {
		return err
	}
	if !clear {
		return conflict("Unload the object before a physical handoff.")
	}
	var properties []byte
	err = tx.QueryRow(ctx, `SELECT properties FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND NOT equipped FOR UPDATE`, d.Object, campaign, d.From).Scan(&properties)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	marks, err := srd521.DecodeSummonsMarks(properties)
	if err != nil || !slices.ContainsFunc(marks, func(m srd521.InstantSummonsMark) bool { return m.Object == d.Object && m.Caster == d.From }) {
		return ErrRulingNotFound
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET player_character_id=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND quantity=1 AND NOT equipped AND properties=$5::jsonb`, d.To, d.Object, campaign, d.From, properties)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_confirmed_handoff", struct{}{}, "The GM recorded an accepted physical handoff.")
}
