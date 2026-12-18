package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareGlassBottle(ctx context.Context, campaign, owner uuid.UUID, d game.GlassBottleDeclaration) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if !d.Valid() {
		return RulingRefusal{Reason: "Choose the agreed AC 13, HP 2 Tiny fragile Glass Bottle profile."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return ErrRulingNotFound
	}
	target, err := game.ReadGlassBottleCandidate(ctx, tx, c, pc, d.Object)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(game.GlassBottle{Profile: game.GlassBottleProfile, HP: 2})
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_agreed_glass_bottle}',$1::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=$3 AND NOT properties ? $4`, raw, campaign, target.ID, game.GlassBottleKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_glass_bottle", struct{}{}, "GM agreed a Glass Bottle profile for a known scene object.")
}

func applyAgreedGlassBottleDamage(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, object game.CohortTarget, rolls []srd521.DamageRoll, now int) (string, bool, error) {
	bottle := *object.GlassBottle
	total := 0
	fire := false
	for _, roll := range rolls {
		if roll.Type != "poison" && roll.Type != "psychic" {
			total += roll.Total
			fire = fire || roll.Type == "fire" && roll.Total > 0
		}
	}
	if total == 0 {
		return "takes no damage", false, nil
	}
	oil := fire && object.OilCoating.Live(now)
	if oil {
		total += srd521.OilBonusFire
	}
	next := max(0, bottle.HP-total)
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_agreed_glass_bottle,hp}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=$3 AND (properties#>>'{srd521_agreed_glass_bottle,hp}')::int=$4`, next, campaign, object.ID, bottle.HP)
	if err != nil {
		return "", false, err
	}
	if tag.RowsAffected() != 1 {
		return "", false, ErrActionRefresh
	}
	outcome := "the agreed Glass Bottle is damaged"
	if next == 0 {
		outcome = "the agreed Glass Bottle breaks"
	}
	if oil {
		outcome = "Burning Oil adds 5 Fire damage; " + outcome
	}
	return outcome, oil, nil
}
