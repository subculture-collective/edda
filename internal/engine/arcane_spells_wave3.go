package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmUtility commits Prestidigitation, Augury, Divination and Continual
// Flame in the cast's transaction. The caster's saved state (a lasting
// Prestidigitation effect, the Divination count) is already in its saved build.
// prior is how many times the divination spell was cast since the last Long
// Rest before this casting.
func confirmUtility(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt, prior int, dice srd521.Dice, sheet *srd521.CharacterSheet) error {
	spell, first := plan.Spell, targets[0]
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	switch spell.ID {
	case srd521.TeleportCircleSpell:
		return confirmCircleTeleport(ctx, tx, campaignID, pc, plan, request, r)
	case srd521.PrivateSanctumSpell:
		return confirmPrivateSanctum(ctx, tx, campaignID, pc, plan, first, request, r)
	case srd521.ProgrammedIllusionSpell:
		return confirmProgrammedIllusion(ctx, tx, campaignID, pc, plan, first, request, r, sheet)
	case srd521.MisleadSpell:
		return confirmMislead(ctx, tx, campaignID, pc, plan, first, request, r)
	case srd521.MagicMouthSpell:
		return confirmMagicMouth(ctx, tx, campaignID, pc, plan, first, request, r)
	case srd521.InstantSummonsSpell:
		return confirmInstantSummons(ctx, tx, campaignID, pc, plan, first, request, r)
	case srd521.GlibnessSpell:
		return confirmGlibness(ctx, tx, campaignID, pc, plan, request, r)
	case srd521.SpeakDeadSpell:
		return confirmSpeakDead(ctx, tx, campaignID, pc, plan, first, request, r)
	case srd521.IllusoryScriptSpell:
		return confirmScript(ctx, tx, campaignID, pc, plan, first, request, r)
	case srd521.ContactOtherPlaneSpell:
		return confirmContactOtherPlane(ctx, tx, campaignID, pc, plan, request, r, dice)
	case srd521.IdentifySpell:
		// Final identification is read after the casting clock and existing dawn recharge.
		if plan.Material == nil || len(plan.Identify) == 0 {
			return ErrActionRefresh
		}
	case srd521.LegendLoreSpell:
		if plan.Lore == nil || plan.Item == nil && len(plan.IvoryStrips) != srd521.IvoryStripCount {
			return ErrActionRefresh
		}
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return err
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: plan.Lore.Subject, Outcome: plan.Lore.Outcome()})
	case srd521.PrestidigitationSpell:
		outcome, _, _, ok := srd521.PrestidigitationOutcome(plan.Choice)
		if !ok {
			return ErrActionRefresh
		}
		if r.Metamagic.ExtendsSpell(spell.ID) {
			outcome = strings.Replace(outcome, "1 hour", "2 hours", 1)
		}
		result(first, outcome)
	case srd521.CreateFoodAndWaterSpell:
		if plan.Placement == nil {
			return ErrActionRefresh
		}
		result(first, srd521.CreatedProvisionsOutcome(r.TimeAfter+srd521.CreatedFoodSpoilHours*3600))
	case srd521.PurifyFoodAndDrinkSpell:
		if plan.Provisions == nil {
			return ErrActionRefresh
		}
		after, poison, rot, magical := plan.Provisions.Purify()
		kept := *plan.Provisions
		kept.Entries = after
		encoded, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		// The Sphere's entries are now clean, so a second casting finds nothing to do.
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.ProvisionsKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, pc.ID, campaignID)
		if err == nil && tag.RowsAffected() != 1 {
			err = ErrActionRefresh
		}
		if err != nil {
			return err
		}
		outcome := fmt.Sprintf("poison leaves %d and rot leaves %d of the nonmagical food and drink in the 5-foot Sphere", poison, rot)
		if magical > 0 {
			outcome += fmt.Sprintf("; %d magical ones are unaffected", magical)
		}
		result(first, outcome+"; a creature's Poisoned condition is not cured")
	case srd521.ThaumaturgySpell:
		outcome, _, ok := srd521.ThaumaturgyOutcome(plan.Choice)
		if !ok {
			return ErrActionRefresh
		}
		result(first, outcome)
	case srd521.AugurySpell, srd521.DivinationSpell, srd521.CommuneSpell:
		if spell.ID == srd521.DivinationSpell {
			if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
				return err
			}
		}
		none, rolls, err := srd521.NoAnswer(prior, dice)
		if err != nil {
			return err
		}
		r.Dice = rolls
		label := "Omen"
		if spell.ID == srd521.DivinationSpell {
			label = "Reply"
		}
		switch {
		case none:
			r.Results = append(r.Results, srd521.CohortResult{TargetID: first.ID.String(), Target: label, Outcome: fmt.Sprintf("no answer comes: this is casting %d of %s since your last Long Rest, with a %d percent chance of none", prior+1, spell.Label, srd521.NoAnswerPercent(prior))})
		case spell.ID == srd521.CommuneSpell:
			if !srd521.CommuneAnswers(plan.Answers) {
				return ErrActionRefresh
			}
			for i, a := range plan.Answers {
				r.Results = append(r.Results, srd521.CohortResult{TargetID: first.ID.String(), Target: fmt.Sprintf("Answer %d", i+1), Outcome: a})
			}
		case spell.ID == srd521.AugurySpell:
			omen, ok := srd521.AuguryOmens[plan.Omen]
			if !ok {
				return ErrActionRefresh
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: first.ID.String(), Target: label, Outcome: omen})
		default:
			if !srd521.DivinationAnswerValid(plan.Answer) {
				return ErrActionRefresh
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: first.ID.String(), Target: label, Outcome: plan.Answer})
		}
	case srd521.ContinualFlameSpell:
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return err
		}
		effect, err := json.Marshal(srd521.ContinualFlameEffect{CastID: request.ActionID.String(), CasterID: pc.ID.String(), StartedAt: r.TimeAfter})
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{`+srd521.ContinualFlameKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND NOT properties ? '`+srd521.ContinualFlameKey+`'`, effect, first.ID, campaignID)
		if err == nil && tag.RowsAffected() != 1 {
			err = ErrActionRefresh
		}
		if err != nil {
			return err
		}
		result(first, "a flame springs from it, shedding "+srd521.ContinualFlameLight+". Ruby dust consumed")
	default:
		return ErrActionRefresh
	}
	return nil
}

// applyUntilStart gives a creature that failed an area spell's save the spell's
// condition until the start of the caster's next turn (Sunbeam's Blinded). A
// creature the encounter doesn't track has no turns to end it, so the receipt
// says so and nothing is saved.
func applyUntilStart(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, spellID string, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (string, error) {
	if encounterActor(encounter, t.ID) == nil {
		return fmt.Sprintf("; it has the %s condition until the start of your next turn (no turn order is tracked for it here)", area.Condition), nil
	}
	instance := srd521.ConditionInstance{ID: spellID + ":" + request.ActionID.String(), Condition: area.Condition, Source: area.Source}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return fmt.Sprintf("; it is immune to the %s condition", area.Condition), nil
	}
	encounter.AddTimed(combat.TimedCondition{HolderID: t.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: pc.ID, AtStart: true})
	return fmt.Sprintf("; it has the %s condition until the start of your next turn", area.Condition), nil
}

// healCaster restores up to total Hit Points to the caster, as Vampiric Touch
// does from the damage it dealt.
func healCaster(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, total int, encounter *combat.Encounter, dice srd521.Dice) (srd521.CohortResult, error) {
	return healCohortTarget(ctx, tx, campaignID, game.CohortTarget{ID: pc.ID, Kind: "character", Name: pc.Name}, total, encounter, dice)
}

// thunderPush words what a failed Thunderwave save does to a creature. Edda has
// no coordinates, so the push is stated, not played.
func thunderPush(area srd521.AreaSpell) string {
	return fmt.Sprintf("; it is pushed %d feet away from you (positions are not tracked)", area.PushFeet)
}
