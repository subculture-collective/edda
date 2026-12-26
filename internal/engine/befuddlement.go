package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// befuddle keeps a creature that failed its save against Befuddlement from casting
// spells and taking the Magic action. saver is the save it just rolled: the creature
// repeats it at the end of every 30 days, and those saves are rolled now
// (srd521.BefuddledSeconds). Nobody is told the outcome before its time comes.
func befuddle(ctx context.Context, tx pgx.Tx, campaign, caster, target uuid.UUID, saver *areaSaver, r *srd521.CohortCastReceipt, cast uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) error {
	if saver.Defense == nil || saver.Defense.Intelligence == nil || caster == target {
		return ErrActionRefresh
	}
	// What made this one save harder or easier, such as a condition, is long over by then.
	save := srd521.AreaSave{DC: saver.Save.DC, Modifier: *saver.Defense.Intelligence, Advantage: saver.Defense.MagicResistance}
	lasts, err := srd521.BefuddledSeconds(save, dice)
	if err != nil {
		return err
	}
	effect := game.BefuddlementEffect{Profile: game.BefuddlementProfile, CastID: cast, CasterID: caster, TargetID: target}
	if lasts > 0 {
		effect.EndsAt = r.TimeAfter + lasts
	}
	raw, err := json.Marshal(effect)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, target, campaign, game.BefuddlementKey, raw); err != nil {
		return err
	}
	if a := encounterActor(encounter, target); a != nil {
		a.BefuddlementCast = cast.String()
	}
	return nil
}

// clearMind ends a Befuddlement along with what else a spell does for a creature, and
// says so.
func clearMind(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, now int) (string, error) {
	held, err := game.Befuddled(ctx, tx, campaign, id, now)
	if err != nil || !held {
		return "", err
	}
	return "; its Befuddlement ends, so it can cast spells and take the Magic action again", endBefuddlement(ctx, tx, campaign, id)
}

// endBefuddlement frees a creature from its Befuddlement.
func endBefuddlement(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID) error {
	return guarded(ctx, tx, `UPDATE npcs SET properties=properties-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties ? $3::text`, id, campaign, game.BefuddlementKey)
}
