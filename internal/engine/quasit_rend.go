package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// applyQuasitRend consumes a real settled hit, not a preview, redirected hit,
// or damage packet. Even zero damage on a hit isn't a saving throw or an
// invented exception; an immune target simply cannot gain Poisoned.
func applyQuasitRend(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, e *combat.Encounter, source, target uuid.UUID, action string, attack *srd521.AttackReceipt, dice srd521.Dice) error {
	if action != srd521.QuasitRend || attack == nil || (attack.Outcome != "hit" && attack.Outcome != "critical-hit") ||
		attackRedirected(attack) || attack.TargetID != target.String() || !activeEncounter(e) {
		return nil
	}
	profile := e.RosterOf(source)
	actor := encounterActor(e, target)
	if profile == nil || profile.Slug != srd521.FoeQuasit || actor == nil || (!actor.Player && actor.HP <= 0) {
		return nil
	}
	instance := srd521.ConditionInstance{ID: "quasit-rend:" + uuid.NewString(), Source: srd521.QuasitRendSource, Condition: srd521.ConditionPoisoned}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, target, e, instance, dice)
	if err != nil {
		return err
	}
	attack.SourceIDs = append(attack.SourceIDs, srd521.QuasitRendSource)
	if !applied.Applied {
		attack.Condition = srd521.QuasitRendImmune
		return nil
	}
	e.AddTimed(combat.TimedCondition{HolderID: target, InstanceID: instance.ID, Source: instance.Source, EndsOn: source, AtStart: true})
	attack.Condition = srd521.QuasitRendPoisoned
	return nil
}
