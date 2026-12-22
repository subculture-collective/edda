package engine

import (
	"context"
	"log/slog"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// experienceAwardedKey marks an NPC whose defeat already earned Experience
// Points, so a creature that recovers and falls again earns nothing more.
const experienceAwardedKey = "srd521_experience_awarded"

const experienceSource = "srd-5.2.1:monsters/experience-points-by-challenge-rating"

// ExperienceAward is the public receipt of the XP an encounter earned. It names
// no creature, because a foe's identity can be private to the action receipt.
type ExperienceAward struct {
	XP       int    `json:"xp"`
	Before   int    `json:"before"`
	After    int    `json:"after"`
	SourceID string `json:"source_id"`
}

// awardExperience gives the player's character the XP of the foes this
// encounter defeated. It returns nil when nothing was earned.
func awardExperience(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (*ExperienceAward, error) {
	foes, err := encounter.DefeatedExperience()
	if err != nil {
		return nil, err
	}
	earned := 0
	var counted []uuid.UUID
	for _, foe := range foes {
		var awarded bool
		if err := tx.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb) ? '`+experienceAwardedKey+`' FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, foe.ID, campaignID).Scan(&awarded); err != nil {
			return nil, err
		}
		if !awarded {
			earned += foe.XP
			counted = append(counted, foe.ID)
		}
	}
	if earned == 0 {
		return nil, nil
	}
	i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player })
	if i < 0 {
		return nil, ErrActionRefresh
	}
	actorID := encounter.Actors[i].ID
	var stats []byte
	var level, hp, maxHP, before int
	if err := tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats, &level, &hp, &maxHP, &before); err != nil {
		return nil, err
	}
	award := &ExperienceAward{XP: earned, Before: before, After: before + earned, SourceID: experienceSource}
	// The winning blow must stand even if a build cannot hold the new total.
	if _, err := srd521.Project(stats, level, hp, maxHP, award.After); err != nil {
		slog.WarnContext(ctx, "encounter XP not awarded", "campaign_id", campaignID, "character_id", actorID, "xp", earned, "error", err)
		return nil, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+experienceAwardedKey+`}',to_jsonb($1::text)),updated_at=clock_timestamp() WHERE id=ANY($2) AND campaign_id=$3`, encounter.ID.String(), counted, campaignID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET experience=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, award.After, actorID, campaignID); err != nil {
		return nil, err
	}
	return award, nil
}
