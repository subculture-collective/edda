package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// shotHit plays what a piece of magic ammunition does once the damage of its hit is dealt: the
// creature has hp left, and the return value is what it has afterwards. A piece of +1, +2 or +3
// ammunition is ordinary once it hits, and one of slaying once it dealt its extra damage.
func shotHit(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, target *game.MartialTarget, attack *srd521.AttackReceipt, encounter *combat.Encounter, hp int, dice srd521.Dice) (int, string, error) {
	shot, text := attack.Shot, ""
	if shot.Slays != "" {
		kind, err := game.MagicCreatureType(ctx, tx, campaignID, target.ID, target.CreatureType())
		if err != nil {
			return hp, "", err
		}
		if kind != shot.Slays || attack.Damage <= 0 || hp <= 0 {
			return hp, "", nil
		}
		roll, effect, err := struckSave(ctx, tx, campaignID, target, shot.Item, shot.SaveDC(), "constitution", encounter, dice)
		if err != nil {
			return hp, "", err
		}
		if text = " " + effect; roll == nil {
			return hp, text, nil
		}
		if shot.Save = roll; shot.Slay(roll.Success, dice) != nil {
			return hp, "", ErrActionRefresh
		}
		extra := shot.Damage
		if hp, extra.Taken, extra.Resistance, err = damageCreature(withCriticalHit(ctx, attack.Outcome == "critical-hit"), tx, campaignID, target.ID, srd521.DamagePart{Type: extra.DamageType, Amount: extra.Damage}, encounter); err != nil {
			return hp, "", err
		}
		if encounter != nil && encounter.Status == "active" {
			encounter.SetHP(target.ID, hp)
		}
		text += fmt.Sprintf(" and takes %d Force damage (%s).", extra.Taken, joinFaces(extra.Dice))
	}
	shot.Spent = true
	return hp, text + " That piece of ammunition is no longer magical.", ordinaryShot(ctx, tx, campaignID, pc, shot, encounter)
}

// ordinaryShot moves a piece spent in this fight from its magic stack to an ordinary one, so a
// search of the battlefield finds an ordinary piece. Outside a fight nobody searches for it.
func ordinaryShot(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, shot *srd521.MagicShot, encounter *combat.Encounter) error {
	if encounter == nil || encounter.Status != "active" {
		return nil
	}
	if pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	const spent, fight, place = game.ExpendedKey, srd521.AmmoEncounterKey, srd521.AmmoLocationKey
	id, err := uuid.Parse(shot.ItemID)
	if err != nil {
		return ErrActionRefresh
	}
	if err := guarded(ctx, tx, `UPDATE items SET properties=CASE WHEN (properties->>'`+spent+`')::int>1
		THEN jsonb_set(properties,'{`+spent+`}',to_jsonb((properties->>'`+spent+`')::int-1))
		ELSE properties-'`+spent+`'-'`+fight+`'-'`+place+`' END,updated_at=clock_timestamp()
		WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND (properties->>'`+spent+`')::int>0`, id, campaignID, pc.ID); err != nil {
		return err
	}
	here := []any{encounter.ID.String(), pc.CurrentLocationID.String()}
	stack, err := game.OrdinaryAmmunition(ctx, tx, campaignID, pc.ID, shot.Slug, encounter.ID, *pc.CurrentLocationID)
	if err != nil {
		return err
	}
	if stack != uuid.Nil {
		return guarded(ctx, tx, `UPDATE items SET properties=properties||jsonb_build_object('`+spent+`',CASE WHEN properties->>'`+fight+`'=$1 THEN COALESCE((properties->>'`+spent+`')::int,0) ELSE 0 END+1,'`+fight+`',$1::text,'`+place+`',$2::text),updated_at=clock_timestamp()
			WHERE id=$3 AND campaign_id=$4 AND player_character_id=$5`, append(here, stack, campaignID, pc.ID)...)
	}
	return guarded(ctx, tx, `INSERT INTO items (campaign_id,player_character_id,name,item_type,rarity,quantity,properties)
		VALUES ($3,$4,$5,'misc','common',0,jsonb_build_object('srd521_id',$6::text,'`+spent+`',1,'`+fight+`',$1::text,'`+place+`',$2::text))`,
		append(here, campaignID, pc.ID, srd521.OrdinaryAmmunitionName(shot.Slug), shot.Slug)...)
}
