package engine

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ExperienceAward is the public receipt of the XP an encounter earned.
type ExperienceAward = game.ExperienceAward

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
		if err := tx.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb) ? '`+game.ExperienceAwardedKey+`' FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, foe.ID, campaignID).Scan(&awarded); err != nil {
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
	award, err := game.GrantExperience(ctx, tx, campaignID, actorID, earned, game.CreatureXPSource)
	// The winning blow must stand even if a build cannot hold the new total.
	if errors.Is(err, game.ErrExperienceNotHeld) {
		slog.WarnContext(ctx, "encounter XP not awarded", "campaign_id", campaignID, "character_id", actorID, "xp", earned, "error", err)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := game.MarkExperienceAwarded(ctx, tx, campaignID, encounter.ID.String(), counted); err != nil {
		return nil, err
	}
	return award, nil
}
