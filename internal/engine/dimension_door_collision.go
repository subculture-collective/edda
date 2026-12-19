package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmDoorCollision(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.DimensionDoorPlan,
	req PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	actors := []uuid.UUID{pc.ID}
	if b := plan.Offer.Ruling.Companion; b != nil {
		actors = append(actors, b.Actor)
	}
	// Roll each traveler's packet before any secondary damage-triggered save.
	rolls := make([]srd521.DamageRoll, len(actors))
	for i := range actors {
		roll, err := srd521.RollDoorCollision(dice)
		if err != nil {
			return err
		}
		rolls[i] = roll
	}
	r.DimensionDoor.Failed = true
	r.Results = append(r.Results, srd521.CohortResult{Target: "Dimension Door", Outcome: "The teleportation failed. No traveler moved."})
	for i, id := range actors {
		privateKey, name := srd521.DimensionDoorOfferKey, "Caster"
		if i > 0 {
			privateKey, name = srd521.DimensionDoorConsentKey, "Companion"
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND current_location_id=$4`,
			id, campaign, privateKey, plan.Offer.Ruling.Origin); err != nil {
			return err
		}
		roll := rolls[i]
		hit, err := damagePlayer(ctx, tx, campaign, id, srd521.DamagePart{Type: roll.Type, Amount: roll.Total}, false,
			srd521.SourceID(srd521.DimensionDoorSpell)+":"+req.ActionID.String(), nil, dice)
		if err != nil {
			return err
		}
		result := srd521.DoorCollisionDamage{Traveler: name, Rolled: roll}
		if i == 0 {
			result.Taken = &hit.Taken
			result.Concentration = hit.Concentration
		}
		r.DimensionDoor.Collision = append(r.DimensionDoor.Collision, result)
		wording := fmt.Sprintf("%d Force damage rolled (4d6).", roll.Total)
		if i == 0 {
			wording = fmt.Sprintf("%d Force damage (4d6 rolled %d).", hit.Taken, roll.Total)
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: name, Outcome: wording})
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign).Scan(&stats); err != nil {
		return err
	}
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		return err
	}
	if env.Build.Casting == nil {
		return ErrActionRefresh
	}
	r.After = env.Build.Casting.Concentration
	return nil
}
