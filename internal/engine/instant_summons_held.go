package engine

import (
	"cmp"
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

// confirmHeldSummons crushes a linked sapphire. Its object comes back to the caster's hand,
// or stays with the creature that has it, whom the caster then knows.
func confirmHeldSummons(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.HeldSummonsPlan, r *srd521.ItemReceipt) (*srd521.ItemReceipt, error) {
	m := plan.Mark
	if err := guarded(ctx, tx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND properties#>>'{srd521_instant_summons_sapphire,cast_id}'=$4`, m.Sapphire, campaign, actor, m.CastID.String()); err != nil {
		return nil, err
	}
	var owner *uuid.UUID
	if plan.Owner != uuid.Nil {
		owner = &plan.Owner
	}
	remaining, err := json.Marshal(plan.Remaining)
	if err != nil {
		return nil, err
	}
	if err := guarded(ctx, tx, `UPDATE items SET properties=(properties-$4::text)||CASE WHEN $5::jsonb IN ('null'::jsonb,'[]'::jsonb) THEN '{}'::jsonb ELSE jsonb_build_object($4::text,$5::jsonb) END,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id IS NOT DISTINCT FROM $3 AND quantity=1`, m.Object, campaign, owner, srd521.InstantSummonsObjectKey, remaining); err != nil {
		return nil, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3::text WHERE id=$1 AND campaign_id=$2`, actor, campaign, srd521.SummonsWhereKey); err != nil {
		return nil, err
	}
	r.Item, r.Action = "Marked sapphire", "magic"
	r.SourceIDs = []string{srd521.InstantSummonsSource}
	r.HeldSummons = &srd521.HeldSummonsReceipt{Object: m.Name, Returned: plan.Returns(), Carrier: plan.CarrierName, Location: plan.LocationName}
	if !plan.Returns() {
		r.Reason = fmt.Sprintf("You speak the name of the %s and crush the sapphire. It doesn't come: %s has it, at %s. The spell ends.", m.Name, plan.CarrierName, plan.LocationName)
		return r, nil
	}
	if err := recallObject(ctx, tx, campaign, actor, plan, r.TimeAfter); err != nil {
		return nil, err
	}
	r.Reason = fmt.Sprintf("You speak the name of the %s and crush the sapphire. The %s appears in your hand, and the spell ends.", m.Name, m.Name)
	return r, nil
}

// recallObject takes a marked object from wherever it is into the caster's hand.
func recallObject(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.HeldSummonsPlan, now int) error {
	object := plan.Mark.Object
	if plan.Chest != uuid.Nil {
		if err := game.TakeFromChest(ctx, tx, campaign, plan.Chest, object, now); err != nil {
			return err
		}
	}
	if plan.Bag != uuid.Nil {
		contents, err := json.Marshal(append([]uuid.UUID{}, plan.Packed...))
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE items SET properties=jsonb_set(properties,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, plan.Bag, campaign, srd521.BackpackContentsKey, contents); err != nil {
			return err
		}
	}
	if plan.Load != nil {
		if saved, err := game.SaveTransport(ctx, tx, campaign, *plan.Load, plan.Left); err != nil || !saved {
			return cmp.Or(err, ErrActionRefresh)
		}
	}
	// It leaves a quiver, the ground where it was thrown and whoever was attuned to it.
	gone := []string{game.ThrownKey, srd521.AmmoStoreKey}
	if plan.Owner != actor {
		gone = append(gone, srd521.ItemAttunedKey)
	}
	return guarded(ctx, tx, `UPDATE items SET player_character_id=$3,equipped=$4,properties=properties-$5::text[],updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, object, campaign, actor, plan.Holds, gone)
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
