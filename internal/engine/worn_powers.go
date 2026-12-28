package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// useWornPower starts the lasting effect of a worn item's Magic action, such as
// the flight of Winged Boots, or ends one that is live.
func useWornPower(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, r *srd521.ItemReceipt, actionID string, dice srd521.Dice) error {
	item, now := prepared.Item.Record, prepared.Clock
	power, ok := srd521.WornPowerOf(item.ID)
	if !ok || srd521.WornPowerReason(sheet, pc.Stats, item, now) != "" {
		return ErrActionRefresh
	}
	r.SourceIDs = []string{power.Source()}
	if live := srd521.LiveWornPower(pc.Stats, item.Instance, now); live != nil && power.End != "" {
		if prepared.Item.Free {
			r.Action = srd521.EndsFreely
		}
		r.Effect = live
		r.Reason = fmt.Sprintf("%s ends the effect of the %s: %s.", pc.Name, item.Name, power.Ends())
		falls, err := endWornPowers(ctx, tx, campaignID, pc.ID, []srd521.PotionEffect{*live}, now)
		live.ExpiresAt = now
		if falls {
			r.Reason += " Nothing else holds you up: resolve the fall."
		}
		return err
	}
	keys := map[string]any{}
	if item.Charges != nil {
		keys[srd521.ItemChargesKey] = *item.Charges - 1
	}
	effect := power.Start(actionID, item, now, prepared.Item.Laden)
	if power.RestDie > 0 {
		// Rolled now, because a wing that disappears on the clock rolls nothing.
		// endWornPowers brings it forward with the end.
		hours, _, err := srd521.RollCohortDice(1, power.RestDie, dice)
		if err != nil {
			return err
		}
		keys[srd521.ItemReadyKey] = effect.ExpiresAt + hours[0]*3600
	}
	if power.Daily {
		keys[srd521.ItemSpentKey] = append(slices.Clone(item.Spent), item.ID)
	}
	if power.Planted {
		// It stands in the ground where the character is, and no longer in a hand.
		effect.Choice = pc.CurrentLocationID.String()
		if err := guarded(ctx, tx, `UPDATE items SET equipped=false,updated_at=clock_timestamp() WHERE id=$1 AND player_character_id=$2 AND campaign_id=$3 AND equipped`, prepared.Item.ItemID, pc.ID, campaignID); err != nil {
			return err
		}
	}
	if power.Rations {
		// endWornPowers gives back what is left at an early end.
		keys[srd521.ItemLeftKey] = 0
	}
	strained := ""
	if power.Strains {
		keys[srd521.ItemStrainKey] = true
		if item.Strained {
			var err error
			if strained, err = strainsWearer(ctx, tx, campaignID, pc, prepared.Encounter, item, actionID, now, dice); err != nil {
				return err
			}
		}
	}
	if len(keys) > 0 {
		if err := setItemProperties(ctx, tx, campaignID, pc.ID, prepared.Item.ItemID, keys); err != nil {
			return err
		}
	}
	if prepared.Item.Free {
		r.Action = srd521.EndsFreely
	}
	r.Effect = &effect
	r.Reason = fmt.Sprintf("%s uses the %s: %s.", pc.Name, item.Name, power.Does()) + strained
	if power.Rations {
		r.Reason += " They work for " + srd521.TimeLeft(effect.ExpiresAt-now) + " more until a Long Rest."
	}
	if left, spent := keys[srd521.ItemChargesKey]; spent {
		r.Reason += fmt.Sprintf(" Charges left: %d.", left)
	}
	return storePotion(ctx, tx, campaignID, pc.ID, effect)
}

// strainsWearer is the save against Exhaustion for using the ring again before a Long Rest.
func strainsWearer(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, item srd521.ItemRecord, action string, now int, dice srd521.Dice) (string, error) {
	saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, pc.ID, "constitution", "none", srd521.XRaySaveDC, encounter)
	if err != nil {
		return "", err
	}
	saver.notSpell()
	save, err := saver.Save.Roll(dice)
	if err != nil {
		return "", err
	}
	if save.Success {
		return " The Constitution save against Exhaustion succeeds.", nil
	}
	receipt, err := GainExhaustion(ctx, tx, campaign, pc.ID, encounter, srd521.ExhaustionLevel{ID: "x-ray:" + action, Source: "srd-5.2.1:content/items/" + item.ID}, now)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(" The Constitution save fails: Exhaustion %d → %d.", receipt.Before, receipt.After), nil
}

// endWornPowers ends the given live effects of worn items at campaign second now.
// falls reports a character left in the air by it.
func endWornPowers(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, ended []srd521.PotionEffect, now int) (falls bool, err error) {
	live, err := lockedPotions(ctx, tx, campaignID, actorID)
	if err != nil {
		return false, err
	}
	kept := slices.DeleteFunc(live, func(e srd521.PotionEffect) bool {
		return slices.ContainsFunc(ended, func(o srd521.PotionEffect) bool { return o.ID == e.ID })
	})
	encoded, err := json.Marshal(kept)
	if err != nil {
		return false, err
	}
	if err := setStat(ctx, tx, campaignID, actorID, srd521.PotionsKey, encoded); err != nil {
		return false, err
	}
	for _, e := range ended {
		if power, _ := e.Power(); power.Rations {
			if _, err := tx.Exec(ctx, `UPDATE items SET properties=properties||jsonb_build_object($1::text,$2::int),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.ItemLeftKey, max(0, e.ExpiresAt-now), e.Item, campaignID); err != nil {
				return false, err
			}
		}
		// The item may be gone, and only Wings of Flying have hours to wait.
		if _, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,ARRAY[$1::text],to_jsonb((properties->>$1::text)::bigint-$2::bigint)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4 AND properties ? $1::text`, srd521.ItemReadyKey, e.ExpiresAt-now, e.Item, campaignID); err != nil {
			return false, err
		}
	}
	return flightLost(ctx, tx, campaignID, actorID)
}

// flightLost turns the height the GM ruled for a flying character into a fall to
// resolve once nothing keeps it aloft, and reports whether it did.
func flightLost(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (bool, error) {
	var aloft, falls bool
	if err := tx.QueryRow(ctx, `SELECT stats ? 'srd521_fly_landing' AND NOT stats ? 'srd521_fall' FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&aloft); err != nil || !aloft {
		return false, err
	}
	if err := db.ExpireCastingEffects(ctx, tx, campaignID); err != nil {
		return false, err
	}
	err := tx.QueryRow(ctx, `SELECT stats ? 'srd521_fall' FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&falls)
	return falls, err
}

// settleWornPowers ends the effect of every item that is no longer worn and
// attuned, or that merged into a Wild Shape form. It runs with settleItemMaximums.
// The note says what ended.
func settleWornPowers(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID) (string, error) {
	rows, err := tx.Query(ctx, `SELECT id,name,stats,current_location_id FROM player_characters WHERE campaign_id=$1 AND jsonb_path_exists(stats,'$.srd521_potions[*].item') ORDER BY id FOR UPDATE`, campaignID)
	if err != nil {
		return "", err
	}
	type character struct {
		ID       uuid.UUID
		Name     string
		Stats    []byte
		Location *uuid.UUID
	}
	characters, err := pgx.CollectRows(rows, pgx.RowToStructByPos[character])
	if err != nil || len(characters) == 0 {
		return "", err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return "", err
	}
	note := ""
	for _, c := range characters {
		light, ruled, err := game.PlayerLight(ctx, tx, campaignID, c.ID, c.Stats, c.Location, now)
		if err != nil {
			return "", err
		}
		ended := srd521.EndedWornPowers(c.Stats, now, ruled && !srd521.InShadow(light))
		left, err := leftStanding(ctx, tx, c.ID, c.Stats, c.Location, now)
		if err != nil {
			return "", err
		}
		ended = append(ended, left...)
		if len(ended) == 0 {
			continue
		}
		falls, err := endWornPowers(ctx, tx, campaignID, c.ID, ended, now)
		if err != nil {
			return "", err
		}
		for _, e := range ended {
			power, _ := e.Power()
			note += fmt.Sprintf(" The effect of the %s on %s ends.", power.Name, c.Name)
		}
		if falls {
			note += fmt.Sprintf(" Nothing else holds %s up: resolve the fall.", c.Name)
		}
	}
	return note, nil
}

// leftStanding is the effect of each planted rod whose character has gone elsewhere, for
// which they pull it out, or who no longer has it.
func leftStanding(ctx context.Context, tx pgx.Tx, character uuid.UUID, stats []byte, location *uuid.UUID, now int) ([]srd521.PotionEffect, error) {
	live, err := srd521.DecodePotionEffects(stats)
	if err != nil {
		return nil, err
	}
	var left []srd521.PotionEffect
	for _, e := range live {
		if !e.Planted() || e.ExpiresAt <= now {
			continue
		}
		var owned bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND player_character_id=$2 AND quantity>0)`, e.Item, character).Scan(&owned); err != nil {
			return nil, err
		}
		if !owned || location == nil || location.String() != e.Choice {
			left = append(left, e)
		}
	}
	return left, nil
}

// restWornPowers gives Boots of Speed all their time back once their wearer finishes a
// Long Rest, and lets a Ring of X-ray Vision be used again without a save.
func restWornPowers(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, effect *srd521.EffectReceipt) error {
	if srd521.FinishedShortRest(effect) { // A Hat of Many Spells gives a spell again.
		_, err := tx.Exec(ctx, `UPDATE items SET properties=properties-$1::text,updated_at=clock_timestamp() WHERE player_character_id=$2 AND campaign_id=$3 AND properties ? $1::text AND properties->>'srd521_item' LIKE '%/items/'||$4::text||'/%'`, srd521.ItemStrainKey, actorID, campaignID, srd521.HatOfManySpellsID)
		return err
	}
	if !srd521.FinishedLongRest(effect) {
		return nil
	}
	_, err := tx.Exec(ctx, `UPDATE items SET properties=properties-$1::text[],updated_at=clock_timestamp() WHERE player_character_id=$2 AND campaign_id=$3 AND properties ?| $1::text[]`, []string{srd521.ItemLeftKey, srd521.ItemStrainKey}, actorID, campaignID)
	return err
}
