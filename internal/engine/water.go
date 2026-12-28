package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// One atomic adjudicated intake event. Food and water can each be tracked
// independently, but once enrolled neither can skip the shared midnight.
func applyWaterDay(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, d game.NutritionDeclaration, plan *game.NutritionPlan, r *game.NutritionReceipt) error {
	w := &game.WaterReceipt{Declaration: *d.Water, Location: d.Location}
	r.Water = w
	n := *w.Declaration.Pints
	if n > 0 {
		found := false
		for _, skin := range plan.Waterskins {
			if skin.ID == *d.Water.Waterskin {
				found = true
				w.WaterskinSource = &skin.Source
				break
			}
		}
		if !found {
			return ErrRulingNotFound
		}
		r.SourceIDs = append(r.SourceIDs, srd521.EquipmentIdentityForSlug("waterskin"))
	}
	r.SourceIDs = append(r.SourceIDs, srd521.DehydrationSource)
	w.Reason = fmt.Sprintf("Day %d: drank %d of 8 required pints of actual water.", r.Day, n)
	if n < 4 && !srd521.ForgoingFoodAndDrinkCausesExhaustion(plan.Sheet) {
		w.Reason += " " + srd521.Sustenance(plan.Sheet) + ": going without drink gives no Exhaustion."
	} else if n < 4 {
		// A simultaneous fatal food loss has already reached the rules' maximum level.
		if r.Exhaustion != nil && r.Exhaustion.Died {
			w.Reason += " Character already died at this boundary."
		} else {
			ex, err := GainExhaustion(ctx, tx, campaign, actor, nil, srd521.ExhaustionLevel{ID: "water:" + r.Closure.String(), Source: srd521.DehydrationSource, NonRemovable: true}, r.TimeAfter)
			if err != nil {
				return err
			}
			if ex.Replay {
				return ErrActionRefresh
			}
			w.Exhaustion = ex
			if ex.Died {
				w.Reason += fmt.Sprintf(" Below half: automatic Exhaustion %d to %d. Level 6 causes death.", ex.Before, ex.After)
			} else {
				w.Reason += fmt.Sprintf(" Below half: automatic Exhaustion %d to %d, not removable until full day's water.", ex.Before, ex.After)
			}
		}
	} else if n == 8 {
		_, _, stats, _, err := lockedCharacter(ctx, tx, campaign, actor)
		if err != nil {
			return err
		}
		before, err := srd521.DecodeExhaustion(stats)
		if err != nil {
			return err
		}
		after, ids, err := srd521.UnlockDehydration(before)
		if err != nil {
			return err
		}
		w.Unlocked = ids
		if len(ids) > 0 {
			if err := saveExhaustion(ctx, tx, campaign, actor, nil, after); err != nil {
				return err
			}
		}
		w.Reason += fmt.Sprintf(" Full amount: %d dehydration level(s) eligible for normal recovery; no level removed.", len(ids))
	} else {
		w.Reason += " At least half: no automatic Exhaustion; existing dehydration remains locked."
	}
	if r.Reason != "" {
		r.Reason += " "
	}
	r.Reason += w.Reason
	return nil
}
