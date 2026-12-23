package engine

import (
	"context"
	"encoding/json"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SetMissileDawn declares normal dawn, no dawn, or one explicit future
// recharge on a plane without dawn. Re-delivery cannot reschedule an event.
func (e *Engine) SetMissileDawn(ctx context.Context, campaign, owner uuid.UUID, r game.MissileDawn) error {
	if owner == uuid.Nil || r.ID == uuid.Nil || r.At < 0 || r.PlaneHasDawn && r.At != 0 {
		return RulingRefusal{Reason: "Invalid dawn ruling."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT tool_calls->0->'Arguments' FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2 AND tool_calls->0->'Arguments'->>'id'=$3 LIMIT 1`, campaign, game.MissileDawnTool, r.ID.String()).Scan(&raw)
	if err == nil {
		var saved game.MissileDawn
		if json.Unmarshal(raw, &saved) == nil && saved == r {
			return nil
		}
		return RulingRefusal{Reason: "Dawn ruling ID already used.", Conflict: true}
	}
	if err != pgx.ErrNoRows {
		return err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if r.At != 0 && r.At <= now {
		return RulingRefusal{Reason: "Choose a future campaign time for a GM recharge."}
	}
	return recordRuling(ctx, tx, campaign, game.MissileDawnTool, r, "The GM recorded a recharge ruling.")
}

// Follow the confirmed action's actual clock interval. An item destroyed
// during the action is no longer among the locked surviving items.
func rechargeMissileWands(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, c *game.MissileClock, dice srd521.Dice) ([]srd521.ItemRecharge, error) {
	after, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	events := c.Ruling.Events(c.Before, after)
	if len(events) == 0 {
		return nil, nil
	}
	ids, identities := game.RechargingItems()
	rows, err := tx.Query(ctx, `SELECT id,player_character_id,properties FROM items WHERE campaign_id=$1 AND player_character_id IS NOT NULL AND quantity=1 AND (properties->>'srd521_id'=ANY($2) OR properties->>'srd521_item'=ANY($3)) ORDER BY id FOR UPDATE`, campaign, ids, identities)
	if err != nil {
		return nil, err
	}
	type owned struct {
		ID, Owner uuid.UUID
		Props     []byte
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[owned])
	if err != nil {
		return nil, err
	}
	var receipts []srd521.ItemRecharge
	for _, w := range items {
		item, ok := srd521.DecodeItemRecord(w.ID.String(), w.Props, true, false)
		if !ok {
			continue
		}
		regained, err := srd521.Recharge(&item.ItemFacts, events, dice)
		if err != nil {
			return nil, err
		}
		if len(regained) == 0 {
			continue
		}
		receipts = append(receipts, regained...)
		keys := map[string]any{srd521.ItemRechargedKey: item.Recharged, srd521.ItemSpentKey: item.Spent}
		if item.Charges != nil {
			keys[srd521.ItemChargesKey] = *item.Charges
		}
		if err := setItemProperties(ctx, tx, campaign, w.Owner, w.ID, keys); err != nil {
			return nil, err
		}
	}
	return receipts, nil
}

// PreviewRest prepares the ordinary rest action. Only the server clock can trigger recharge.
func (e *Engine) PreviewRest(ctx context.Context, campaign uuid.UUID, kind string) (*game.ActionPreview, error) {
	kind, entry, _ := strings.Cut(kind, "+")
	if srd521.IsWeaponMasteryChoice(kind) || strings.HasPrefix(entry, "weapon-mastery=") {
		entry = strings.ReplaceAll(entry, "_", " ")
	}
	if (kind == srd521.HunterChoice || srd521.IsWeaponMasteryChoice(kind)) && entry != "" {
		p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: kind, EntryID: entry})
		if err != nil {
			return nil, err
		}
		return p.Preview, nil
	}

	if (kind != srd521.ShortRest && kind != srd521.LongRest) || (entry != "" && !strings.HasPrefix(entry, "book=") && !strings.HasPrefix(entry, "hunter=") && !strings.HasPrefix(entry, "weapon-mastery=") && (kind != srd521.LongRest || !strings.HasPrefix(entry, "lineage-cantrip=")) && (kind != srd521.ShortRest || !strings.HasPrefix(entry, "arcane-recovery="))) {
		return nil, ErrActionRefresh
	}
	if entry != "" {
		entry = "+" + entry
	}
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: kind, EntryID: entry})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
