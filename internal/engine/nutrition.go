package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareNutritionDay is the explicit owner confirmation of the actor's full
// recorded daily food intake. It is not a meal suggestion or automatic ration
// consumption. Its private receipt, actual item, exhaustion and exact midnight
// commit together, including when a save fails or the actor dies.
func (e *Engine) DeclareNutritionDay(ctx context.Context, campaign, owner uuid.UUID, d game.NutritionDeclaration) (*game.NutritionReceipt, error) {
	if owner == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if err := d.Validate(); err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	history, err := game.ReadNutritionHistory(pc.Stats)
	if err != nil {
		return nil, conflict("Daily food history unavailable.")
	}
	if history != nil {
		valid, err := game.VerifyNutritionHistory(ctx, tx, campaign, pc.ID, history)
		if err != nil {
			return nil, err
		}
		if !valid {
			return nil, conflict("Daily food history unavailable.")
		}
		if saved := history.Replay(d.Hash()); saved != nil {
			return saved, nil
		}
	}
	waterHistory, err := game.ReadWaterHistory(pc.Stats)
	if err != nil {
		return nil, conflict("Daily water history unavailable.")
	}
	if waterHistory != nil {
		valid, err := game.VerifyNutritionHistory(ctx, tx, campaign, pc.ID, &waterHistory.NutritionHistory)
		if err != nil {
			return nil, err
		}
		if !valid {
			return nil, conflict("Daily water history unavailable.")
		}
		if saved := waterHistory.Replay(d.Hash()); saved != nil {
			return saved, nil
		}
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return nil, conflict("Refresh the current nutrition scene.")
	}
	plan, err := game.PrepareNutritionPlan(ctx, tx, c, pc, enc, true)
	if err != nil {
		return nil, err
	}
	if plan == nil || plan.Revision != d.Revision {
		return nil, conflict("Refresh the actual nutrition day, size and carried ration facts.")
	}
	if plan.Tracked && d.Quarters == nil || plan.WaterTracked && d.Water == nil {
		return nil, conflict("Settle all tracked food and water together before midnight.")
	}
	r := &game.NutritionReceipt{Kind: "nutrition-day", RulesVersion: "srd-5.2.1", Closure: uuid.New(), Day: plan.Day, TimeBefore: plan.Now, TimeAfter: plan.Day * srd521.NutritionDaySeconds}
	if d.Quarters != nil {
		if plan.GoodberryCovered != d.GoodberryNourished {
			return nil, conflict("Use actual complete Goodberry coverage only when the full day is sustained.")
		}
		if plan.GoodberryPartial && *d.Quarters < 4 {
			return nil, conflict("Partial-day Goodberry coverage is not a known ration fraction; this daily outcome needs a GM ruling.")
		}
		rule, err := srd521.ResolveNutritionDay(plan.ZeroStreak, *d.Quarters)
		if err != nil {
			return nil, err
		}
		r.Quarters = *d.Quarters
		if srd521.Nourished(plan.Sheet) {
			r.Sustained, rule.ZeroStreak = true, 0
		}
		r.ZeroStreak = rule.ZeroStreak
		r.SourceIDs = []string{srd521.MalnutritionSource}
		if d.GoodberryNourished {
			r.GoodberryNourished = true
			r.SourceIDs = append(r.SourceIDs, srd521.SourceID(srd521.GoodberrySpell))
			r.Reason = fmt.Sprintf("Day %d: wholly sustained by actual consumed Goodberry coverage; no ration spent.", r.Day)
		} else if r.Quarters > 0 {
			var ration *game.NutritionRation
			for i := range plan.Rations {
				if plan.Rations[i].ID == *d.Item {
					ration = &plan.Rations[i]
					break
				}
			}
			if ration == nil {
				return nil, ErrRulingNotFound
			}
			if ration.Bead && r.Quarters != 4 {
				return nil, conflict("A Bead of Nourishment dissolves whole and is the food of a full day.")
			}
			query := `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp()`
			if ration.Quantity == 1 {
				query = "DELETE FROM items"
			}
			tag, err := tx.Exec(ctx, query+` WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND NOT equipped AND properties=$5::jsonb`, ration.ID, campaign, pc.ID, ration.Quantity, ration.Properties)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrActionRefresh
			}
			r.RationID = &ration.ID
			if ration.Source != uuid.Nil {
				r.RationSource = &ration.Source
			}
			r.Discarded = 4 - r.Quarters
			r.SourceIDs = append(r.SourceIDs, srd521.EquipmentIdentityForSlug("rations"))
			r.Reason = fmt.Sprintf("Day %d: ate %d/4 of one actual day-ration; discarded %d/4.", r.Day, r.Quarters, r.Discarded)
			if ration.Bead {
				r.SourceIDs[len(r.SourceIDs)-1] = srd521.EquipmentIdentityForSlug(srd521.BeadOfNourishmentID)
				r.Reason = fmt.Sprintf("Day %d: a Bead of Nourishment was the day's food.", r.Day)
			}
		} else {
			r.Reason = fmt.Sprintf("Day %d: no food eaten; %d consecutive days without food.", r.Day, r.ZeroStreak)
			if r.Sustained {
				r.Reason = fmt.Sprintf("Day %d: no food eaten.", r.Day)
			}
		}
		failed := false
		if !srd521.ForgoingFoodAndDrinkCausesExhaustion(plan.Sheet) && (r.Quarters == 0 || rule.RequiresSave) {
			rule.RequiresSave, rule.AutomaticExhaustion = false, false
			r.Reason += " " + srd521.Sustenance(plan.Sheet) + ": going without food gives no Exhaustion."
		} else if rule.RequiresSave {
			// The check occurs at the actual day boundary, not the review time.
			sheet, bless := plan.Sheet, plan.Bless
			dice := e.actionDice
			if dice == nil {
				dice = actionDice{}
			}
			result, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.SavingThrow, Ability: "constitution", Conditions: &plan.Conditions, Bless: bless}, srd521.Difficulty{Value: srd521.MalnutritionDC, PlayerKnown: true, OutcomeKnown: true}, dice)
			if err != nil {
				return nil, err
			}
			check := result.PlayerReceipt()
			check.SourceIDs = append(check.SourceIDs, srd521.MalnutritionSource)
			r.Check = &check
			failed = !result.Success()
			if check.Luck != nil {
				r.Reason += " " + check.Luck.Note()
			}
			r.Reason += fmt.Sprintf(" Constitution save %d vs DC 10: %s.", check.Total, check.Outcome)
		} else if rule.AutomaticExhaustion {
			r.Reason += " At least five consecutive days without food; a level is automatic."
		} else {
			r.Reason += " No malnutrition save or automatic gain today."
		}
		if failed || rule.AutomaticExhaustion {
			r.Exhaustion, err = GainExhaustion(ctx, tx, campaign, pc.ID, nil, srd521.ExhaustionLevel{ID: "nutrition:" + r.Closure.String(), Source: srd521.MalnutritionSource, NonRemovable: true}, r.TimeAfter)
			if err != nil {
				return nil, err
			}
			if r.Exhaustion.Replay {
				return nil, ErrActionRefresh
			}
			r.Reason += fmt.Sprintf(" Exhaustion %d → %d; this level cannot be removed until a full day's food is eaten.", r.Exhaustion.Before, r.Exhaustion.After)
			if r.Exhaustion.Died {
				r.Reason += " Level 6 causes death."
			}
		}
		if rule.UnlockRecovery {
			before, err := srd521.DecodeExhaustion(pc.Stats)
			if err != nil {
				return nil, err
			}
			after, ids, err := srd521.UnlockMalnutrition(before)
			if err != nil {
				return nil, err
			}
			r.Unlocked = ids
			if len(ids) > 0 {
				if err := saveExhaustion(ctx, tx, campaign, pc.ID, nil, after); err != nil {
					return nil, err
				}
				r.Reason += fmt.Sprintf(" %d malnutrition level(s) are now eligible for normal recovery; no level was removed.", len(ids))
			}
		}
	}
	if d.Water != nil {
		if err := applyWaterDay(ctx, tx, campaign, pc.ID, d, plan, r); err != nil {
			return nil, err
		}
	}
	event := game.NutritionDay{Hash: d.Hash(), Receipt: *r}
	if d.Quarters != nil {
		next := game.NutritionHistory{Actor: pc.ID, LastDay: r.Day, LastClosure: r.Closure}
		if history != nil {
			next.Days = slices.Clone(history.Days)
		}
		next.Days = append(next.Days, event)
		raw, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_nutrition}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND current_location_id=$4`, raw, pc.ID, campaign, d.Location); err != nil {
			return nil, err
		}
	}
	if d.Water != nil {
		next := game.WaterHistory{NutritionHistory: game.NutritionHistory{Actor: pc.ID, LastDay: r.Day, LastClosure: r.Closure}}
		if waterHistory != nil {
			next.Days = slices.Clone(waterHistory.Days)
		}
		next.Days = append(next.Days, event)
		raw, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_water}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND current_location_id=$4`, raw, pc.ID, campaign, d.Location); err != nil {
			return nil, err
		}
	}
	// A private receipt lives only on the holder. The public log stores its
	// owner proof digest before the midnight trigger checks this exact day.
	args, err := json.Marshal(map[string]any{"actor_id": pc.ID, "day": r.Day, "closure_id": r.Closure, "digest": event.Digest()})
	if err != nil {
		return nil, err
	}
	calls, err := marshalAppliedToolCalls([]AppliedToolCall{{Tool: game.NutritionTool, Arguments: args}})
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'GM ruling','meta','GM ruling: one explicitly tracked daily intake owner was settled.',$2,ARRAY[]::uuid[] FROM session_logs WHERE campaign_id=$1`, campaign, calls); err != nil {
		return nil, err
	}
	if err := saveSpellClock(ctx, tx, campaign, r.TimeAfter); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `UPDATE campaigns SET updated_at=clock_timestamp() WHERE id=$1`, campaign); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r, nil
}
