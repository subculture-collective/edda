package engine

import (
	"context"
	"encoding/json"
	"fmt"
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

// itemDawns is what the dawns that passed did to the campaign's magic items.
type itemDawns struct {
	Recharges []srd521.ItemRecharge
	Beards    []srd521.BeardGrowth
	// Regained tells what a Wand of Magic Detection regained: its charges are no
	// secret. Note tells of a beard.
	Regained, Note string
}

// passDawns gives each item the dawns it hasn't had: those of the confirmed
// action, and those of the time the storyteller passed before it. The second an
// item has had its dawns up to is saved on it, also where there is no dawn. An
// item destroyed during the action is no longer among the locked surviving items.
func passDawns(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, c *game.MissileClock, dice srd521.Dice) (*itemDawns, error) {
	after, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	ids, identities := game.ClockItems()
	rows, err := tx.Query(ctx, `SELECT i.id,c.id,c.name,(i.properties->>'`+srd521.ItemDawnsKey+`')::bigint,i.properties FROM items i JOIN player_characters c ON c.id=i.player_character_id WHERE i.campaign_id=$1 AND i.quantity=1 AND (i.properties->>'srd521_id'=ANY($2) OR i.properties->>'srd521_item'=ANY($3)) ORDER BY i.id FOR UPDATE OF i`, campaign, ids, identities)
	if err != nil {
		return nil, err
	}
	type owned struct {
		ID, Owner uuid.UUID
		Name      string
		Since     *int
		Props     []byte
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[owned])
	if err != nil {
		return nil, err
	}
	out := &itemDawns{}
	for _, w := range items {
		item, ok := srd521.DecodeItemRecord(w.ID.String(), w.Props, true, false)
		if !ok || item.ID == srd521.RingOfRegenerationID {
			continue // regenerate settles the ring
		}
		since := c.Before
		if w.Since != nil {
			since = *w.Since
		}
		events := c.Ruling.EventsFor(item.ID, since, after)
		keys := map[string]any{}
		regained, err := srd521.Recharge(&item.ItemFacts, events, dice)
		if err != nil {
			return nil, err
		}
		if len(regained) > 0 {
			out.Recharges = append(out.Recharges, regained...)
			if item.ID == srd521.WandOfMagicDetectionID {
				out.Regained += regainedNote(w.Name, regained)
			}
			keys[srd521.ItemRechargedKey], keys[srd521.ItemSpentKey] = item.Recharged, item.Spent
			if item.Charges != nil {
				keys[srd521.ItemChargesKey] = *item.Charges
			}
		}
		beards, err := srd521.GrowBeard(&item.ItemFacts, events, dice)
		if err != nil {
			return nil, err
		}
		if len(beards) > 0 {
			for i := range beards {
				beards[i].Name = w.Name
			}
			out.Beards, out.Note = append(out.Beards, beards...), out.Note+srd521.BeardNote(w.Name, beards)
			keys[srd521.ItemRechargedKey] = item.Recharged
		}
		if w.Since == nil || len(srd521.DawnEvents(since, after)) > 0 || len(events) > 0 {
			keys[srd521.ItemDawnsKey] = after
		}
		if len(keys) == 0 {
			continue
		}
		if err := setItemProperties(ctx, tx, campaign, w.Owner, w.ID, keys); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// regainedNote tells what the dawns gave a character's Wand of Magic Detection.
func regainedNote(owner string, regained []srd521.ItemRecharge) string {
	before, after := regained[0].Before, regained[len(regained)-1].After
	if before == after {
		return ""
	}
	return fmt.Sprintf(" At dawn %s's Wand of Magic Detection regains %s (%d to %d).", owner, counted(after-before, "charge"), before, after)
}

// PreviewRest prepares a rest, or a Hunter or Weapon Mastery choice, from its
// kind and the options srd521.RestEntry reads, joined with "+". Only the server
// clock can trigger recharge.
func (e *Engine) PreviewRest(ctx context.Context, campaign uuid.UUID, kind string) (*game.ActionPreview, error) {
	kind, entry, _ := strings.Cut(kind, "+")
	if (kind == srd521.HunterChoice || srd521.IsWeaponMasteryChoice(kind)) && entry != "" {
		if srd521.IsWeaponMasteryChoice(kind) {
			entry = strings.ReplaceAll(entry, "_", " ")
		}
	} else {
		var options []string
		if entry != "" {
			options = strings.Split(entry, "+")
		}
		var ok bool
		if entry, ok = srd521.RestEntry(kind, options); !ok {
			return nil, ErrActionRefresh
		}
	}
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: kind, EntryID: entry})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
