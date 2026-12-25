package engine

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// reviveCreature returns a creature that is no character with all its Hit Points. One
// whose body was lost appears at the caster's place. note joins its description, for the
// storyteller.
func reviveCreature(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.CohortTarget, here *uuid.UUID, note string) error {
	if err := guarded(ctx, tx, `UPDATE npcs SET alive=true,hp=$3,location_id=CASE WHEN $4 THEN $5::uuid ELSE location_id END,description=NULLIF(CONCAT_WS(' ',NULLIF(description,''),NULLIF($6::text,'')),''),properties=properties`+clearedDeath+game.ClearedRemains+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND NOT alive`, t.ID, campaignID, t.MaxHP, t.Lost, here, note); err != nil {
		return err
	}
	if t.Lost {
		return game.LeaveWalls(ctx, tx, campaignID, t.ID)
	}
	return nil
}

// confirmReincarnate gives a dead Humanoid's soul a new body. The d10 or the GM decides
// its species. Whatever ailed the old body stays with it; a curse is on the soul as well.
func confirmReincarnate(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, t game.CohortTarget, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	body := srd521.DecodeNewBody(t.Raw)
	if body == nil {
		return ErrActionRefresh
	}
	if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
		return err
	}
	rolls, species, err := body.RollReincarnation(dice)
	if err != nil {
		return err
	}
	name := srd521.SpeciesName(species)
	how := "the GM chose the species"
	if len(rolls) > 0 {
		r.Dice, r.Total = rolls, rolls[len(rolls)-1]
		how = "d10 " + strings.Trim(strings.ReplaceAll(fmt.Sprint(rolls), " ", ", then "), "[]")
	}
	entry := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name}
	if t.Kind == "remains" {
		if err := reviveCreature(ctx, tx, campaignID, t, pc.CurrentLocationID, "Reincarnate gave them a new body: they are "+srd521.Indefinite(name)+" now."); err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE npcs SET properties=properties-'srd521_conditions',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, t.ID, campaignID); err != nil {
			return err
		}
		entry.Outcome = fmt.Sprintf("returns to life in a new body with all its Hit Points, and remembers its former life. It is %s now (%s). The rare oils are consumed", srd521.Indefinite(name), how)
		r.Results = append(r.Results, entry)
		return nil
	}

	exhaustion, err := reviveCharacter(ctx, tx, campaignID, t.ID, dice)
	if err != nil {
		return err
	}
	if err := saveConditions(ctx, tx, campaignID, t.ID, game.Conditions{}); err != nil {
		return err
	}
	if err := restoreBody(ctx, tx, campaignID, t.ID); err != nil {
		return err
	}
	var level, maxHP, xp int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT level,max_hp,experience,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&level, &maxHP, &xp, &stats); err != nil {
		return err
	}
	reborn, err := body.Reincarnate(stats, level, species)
	if err != nil {
		return err
	}
	maxHP = max(1, maxHP+reborn.HitPoints)
	if _, err := srd521.Project(reborn.Stats, level, maxHP, maxHP, xp); err != nil {
		return fmt.Errorf("the reincarnated character: %w", err)
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET hp=$3,max_hp=$3,stats=$4::jsonb,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, t.ID, campaignID, maxHP, reborn.Stats); err != nil {
		return err
	}
	before := 0
	entry.HPBefore, entry.HPAfter = &before, &maxHP
	entry.Outcome = fmt.Sprintf("returns to life in a new body with all its Hit Points, and remembers its former life. It is %s now (%s): the traits of that species replace those of its old one%s%s. The rare oils are consumed", srd521.Indefinite(reborn.Label), how, reborn.SkillChange(), exhaustion)
	r.Results = append(r.Results, entry)
	return nil
}
