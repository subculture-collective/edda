package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveDeclaredSaveDamage rolls the declared effect's damage and the
// character's saving throw, and in the same transaction consumes the
// declaration and applies the damage through the shared pipeline. A save that
// fails with a known DC, when the character has a feature that acts on it,
// waits instead: the failed save window holds the rolled damage and nothing
// is applied until the character chooses. Nothing here accepts a die, a
// damage amount or a halved amount.
func resolveDeclaredSaveDamage(ctx context.Context, tx pgx.Tx, campaignID, actorID, actionID uuid.UUID, stats []byte, entry string, prepared *game.StoredAction, sheet *srd521.CharacterSheet, dice srd521.Dice) (*srd521.SaveDamageReceipt, error) {
	declared := prepared.SaveDamage
	if declared == nil {
		return nil, ErrActionRefresh
	}
	effect, err := declared.Effect()
	if err != nil {
		return nil, ErrActionRefresh
	}
	if effect.Conditions, err = srd521.DecodeConditions(stats); err != nil {
		return nil, ErrActionRefresh
	}
	if effect.Bless, err = game.BlessCastID(ctx, tx, campaignID, actorID, prepared.Clock); err != nil {
		return nil, err
	}
	if effect.Ability == "strength" {
		now, err := game.ReadSpellClock(ctx, tx, campaignID)
		if err != nil {
			return nil, err
		}
		cast, err := game.PackStrengthCast(ctx, tx, campaignID, actorID, now, nil)
		if err != nil {
			return nil, err
		}
		effect.SpectralPack = cast != ""
	}
	effect.Burst = prepared.Burst != nil
	effect.Survivor = strings.HasSuffix(entry, srd521.SurvivorEntry)
	effect.StrokeOfLuck = strings.HasSuffix(entry, srd521.StrokeOfLuckEntry)
	r, err := srd521.ResolveSaveDamage(sheet, effect, dice)
	if err != nil {
		return nil, err
	}
	if r.Check != nil && r.Check.Burst > 0 {
		if err := spendBurst(ctx, tx, campaignID, prepared.Burst); err != nil {
			return nil, err
		}
	}
	if r.StrokeOfLuck != nil {
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,luck_spent}','1'::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID); err != nil {
			return nil, err
		}
	}
	if r.Survivor != nil {
		if err := newFocusLedger(ctx, tx, campaignID, actorID, sheet).spend(srd521.SurvivorFocus); err != nil {
			return nil, err
		}
	}
	// The declaration is consumed exactly once: a second confirmation finds no
	// row.
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_save_damage',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats->'srd521_save_damage'->>'id'=$3`, actorID, campaignID, declared.ID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	// A known failure with a feature that acts on it waits for the player. A
	// standing choice already acted on the failure, so it opens no window.
	if r.Survivor == nil && r.StrokeOfLuck == nil {
		held, err := srd521.DecodeHeldInspiration(stats)
		if err != nil {
			return nil, ErrActionRefresh
		}
		now, err := game.ReadSpellClock(ctx, tx, campaignID)
		if err != nil {
			return nil, err
		}
		ring, err := game.EvasionRing(ctx, tx, campaignID, actorID, stats, effect.Ability, now)
		if err != nil {
			return nil, err
		}
		options := srd521.FailedSaveOptions(sheet, held, now, ring)
		if w, ok := srd521.OpenFailedSave(r, actionID.String(), declared.ID, options); ok {
			encoded, err := json.Marshal(w)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.FailedSaveKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID, encoded); err != nil {
				return nil, err
			}
			r.Waiting = options
			return r, nil
		}
	}
	return r, applySaveDamage(ctx, tx, campaignID, actorID, declared.ID, r, dice)
}

// applySaveDamage applies a settled declared save's damage through the shared
// pipeline: one damage source, so one Concentration save.
func applySaveDamage(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, declarationID string, r *srd521.SaveDamageReceipt, dice srd521.Dice) error {
	damage, err := damagePlayer(ctx, tx, campaignID, actorID, srd521.DamagePart{Type: r.DamageType, Amount: r.SaveDamage}, false, "save-damage-"+declarationID, nil, dice)
	if err != nil {
		return err
	}
	r.Damage, r.Resistance = damage.Taken, damage.Resistance
	r.HPBefore, r.HPAfter = damage.HPBefore, damage.HP
	if r.Resistance != nil {
		r.SourceIDs = append(r.SourceIDs, r.Resistance.SourceIDs...)
	}
	if len(damage.Concentration) > 0 {
		r.Concentration = damage.Concentration[0]
	}
	r.ZeroHP = damage.ZeroHP
	return nil
}

// resolveFailedSave settles the character's failed save window with the chosen
// option, saves what it spent, closes the window and applies the damage.
func resolveFailedSave(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, prepared *game.StoredAction, sheet *srd521.CharacterSheet, choice string, dice srd521.Dice) (*srd521.SaveDamageReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return nil, err
	}
	w, err := srd521.DecodeFailedSave(stats)
	if err != nil || w == nil || prepared.FailedSave == nil || w.CheckID != prepared.FailedSave.CheckID {
		return nil, ErrActionRefresh
	}
	conditions, err := srd521.DecodeConditions(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	held, err := srd521.DecodeHeldInspiration(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	bless, err := game.BlessCastID(ctx, tx, campaignID, actorID, prepared.Clock)
	if err != nil {
		return nil, err
	}
	ring, err := game.EvasionRing(ctx, tx, campaignID, actorID, stats, w.Receipt.Ability, prepared.Clock)
	if err != nil {
		return nil, err
	}
	r, err := srd521.ResolveFailedSave(sheet, *w, choice, conditions, bless, held, prepared.Clock, ring, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if r.Ring != nil {
		item, err := uuid.Parse(ring.ItemID)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := setItemProperties(ctx, tx, campaignID, actorID, item, map[string]any{srd521.ItemChargesKey: r.Ring.After}); err != nil {
			return nil, err
		}
	}
	if r.Indomitable != nil {
		// The spent count is the maximum less what remains after this use.
		_, maximum := srd521.IndomitableUsesLeft(sheet)
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,indomitable_spent}',to_jsonb($3::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID, maximum-r.Indomitable.UsesAfter); err != nil {
			return nil, err
		}
	}
	if r.OwnLuck != nil {
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,own_luck_spent}',to_jsonb(COALESCE((stats#>>'{srd521,features,own_luck_spent}')::int,0)+1)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID); err != nil {
			return nil, err
		}
	}
	if r.Fate != nil {
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=`+spendFate+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID); err != nil {
			return nil, err
		}
	}
	// The window closes, and a rolled Bardic Inspiration die is expended.
	clear := `stats-'` + srd521.FailedSaveKey + `'`
	if r.Inspiration != nil {
		clear = `(stats-'` + srd521.FailedSaveKey + `')-'` + srd521.HeldInspirationKey + `'`
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=`+clear+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID); err != nil {
		return nil, err
	}
	return r, applySaveDamage(ctx, tx, campaignID, actorID, w.DeclarationID, r, dice)
}

// PreviewSaveDamage prepares the acting character's declared saving throw
// effect for the TUI. It takes no choices.
func (e *Engine) PreviewSaveDamage(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent := game.ActionIntent{ActorID: pc.ID, Kind: srd521.SaveDamageResolve}
	if pending := game.PendingSaveDamage(pc.Stats); pending != nil {
		intent.EntryID = pending.ID
	}
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// PreviewFailedSave prepares one choice on the acting character's failed
// declared saving throw for the TUI: indomitable, bardic-inspiration,
// ring-of-evasion or accept.
func (e *Engine) PreviewFailedSave(ctx context.Context, campaignID uuid.UUID, choice string) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, game.ActionIntent{ActorID: pc.ID, Kind: srd521.FailedSaveChoice, EntryID: choice}, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// ErrResistanceHolder reports a creature outside the campaign.
var ErrResistanceHolder = errors.New("this creature is not in the campaign")

// ApplyResistanceChange is the trusted adapter that registers or ends one
// named source of damage Resistance on a character or an NPC. A feature that
// grants Resistance calls it inside its own transaction and never halves
// damage itself. It locks the creature, keeps every other stored fact and
// fails closed on a stored list it cannot read. Nothing here reads client
// input.
func ApplyResistanceChange(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, change srd521.ResistanceChange) ([]srd521.ResistanceSource, error) {
	for _, holder := range []struct{ read, write string }{
		{`SELECT stats->'srd521_resistances' FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`,
			`UPDATE player_characters SET stats=CASE WHEN $1::jsonb='[]'::jsonb THEN stats-'srd521_resistances' ELSE jsonb_set(stats,'{srd521_resistances}',$1::jsonb) END,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`},
		{`SELECT properties->'srd521_resistances' FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`,
			`UPDATE npcs SET properties=CASE WHEN $1::jsonb='[]'::jsonb THEN properties-'srd521_resistances' ELSE jsonb_set(COALESCE(properties,'{}'::jsonb),'{srd521_resistances}',$1::jsonb) END,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`},
	} {
		var stored []byte
		err := tx.QueryRow(ctx, holder.read, creatureID, campaignID).Scan(&stored)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		before, err := srd521.DecodeResistances(stored)
		if err != nil {
			return nil, err
		}
		after, err := srd521.ChangeResistances(before, change)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(append([]srd521.ResistanceSource{}, after...))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, holder.write, encoded, creatureID, campaignID); err != nil {
			return nil, err
		}
		return after, nil
	}
	return nil, ErrResistanceHolder
}

// initiativeNote describes a player Initiative roll that Advantage or
// Disadvantage touched.
func initiativeNote(encounter *combat.Encounter) string {
	for _, actor := range encounter.Actors {
		roll := actor.InitiativeRoll
		// Without either, only Luck touched the roll, and its note says so.
		if !actor.Player || roll == nil || len(roll.Advantage)+len(roll.Disadvantage) == 0 {
			continue
		}
		values := make([]string, len(roll.Dice))
		kept := actor.InitiativeDie
		for i, die := range roll.Dice {
			values[i] = fmt.Sprint(die.Value)
		}
		switch roll.Mode {
		case "advantage":
			return fmt.Sprintf(" %s rolls with Advantage (%s): d20 %s, kept %d.", actor.Name, strings.Join(roll.Advantage, ", "), strings.Join(values, " and "), kept)
		case "disadvantage":
			return fmt.Sprintf(" %s rolls with Disadvantage (%s): d20 %s, kept %d.", actor.Name, strings.Join(roll.Disadvantage, ", "), strings.Join(values, " and "), kept)
		}
		return fmt.Sprintf(" %s's Advantage (%s) and Disadvantage (%s) cancel: one d20, %d.", actor.Name, strings.Join(roll.Advantage, ", "), strings.Join(roll.Disadvantage, ", "), kept)
	}
	return ""
}
