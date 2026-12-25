package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// danceLine is what a failed save against Irresistible Dance does.
const danceLine = ": while Charmed, it dances in place, has Disadvantage on Dexterity saving throws and attack rolls, and other creatures have Advantage on attacks against it. On each of its turns it can spend its action to repeat the Wisdom save, ending the spell on itself on success"

// danceEffect is the record of a creature under Irresistible Dance in a fight.
func danceEffect(cast string, caster, target uuid.UUID, dc int, instance string) combat.TurnEffect {
	return combat.TurnEffect{ID: cast, Spell: srd521.IrresistibleDanceSpell, CasterID: caster, TargetID: target, Concentration: true, Kind: combat.TurnEffectDanceFailure, Ability: "wisdom", DC: dc, Choice: instance}
}

// danceOutside casts Irresistible Dance where nobody's turns are tracked. A
// creature that saves dances for a few seconds, which is over before anything
// else happens.
func danceOutside(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	holds := heldGrip(plan, pc.ID, request.ActionID, r.SlotLevel, dc, r.TimeAfter)
	for _, t := range targets {
		if t.Kind != "creature" || t.Defense == nil {
			return ErrActionRefresh
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "wisdom", "none", dc, nil)
		if err != nil || saver.Defense == nil {
			return cmpErr(err)
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		immune, err := game.ConditionImmune(ctx, tx, campaignID, t.ID, srd521.ConditionCharmed)
		if err != nil {
			return err
		}
		outcome := saveWord(saved, "wisdom")
		switch {
		case saved:
			outcome += ": it dances comically in place for about 6 seconds"
		case immune:
			outcome += ": it is immune to the Charmed condition"
		default:
			one := game.HeldOne{ID: t.ID, Name: t.Name, Save: t.Defense.Wisdom}
			span := srd521.AfflictionSeconds(plan.Spell.ID, r.SlotLevel)
			if r.After != nil {
				span = r.After.ExpiresAt - r.After.StartedAt
			}
			if one.Until, err = holds.repeats(ctx, tx, campaignID, pc.CurrentLocationID, one, "wisdom", span, dice); err != nil {
				return err
			}
			holds.Held = append(holds.Held, one)
			outcome += danceLine
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	plan.HoldsNobody = len(holds.Held) == 0
	return holds.keep(ctx, tx, campaignID)
}

// The foe chooses to spend its action to collect itself rather than attack.
// A success ends the one sourced Charm; other Charm instances are unaffected.
func collectDance(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, e *combat.Encounter, run *emanationRun) (bool, error) {
	a := e.Active()
	for _, effect := range e.TurnEffectsOn(a.ID) {
		if effect.Kind != combat.TurnEffectDanceFailure {
			continue
		}
		if !slices.ContainsFunc(a.Instances, func(i srd521.ConditionInstance) bool {
			return i.ID == effect.Choice && i.Source == srd521.SourceID(effect.Spell) && i.Condition == srd521.ConditionCharmed
		}) {
			e.EndTurnEffect(effect.ID, a.ID)
			continue
		}
		if !e.Budget.Action {
			return false, nil
		}
		caster, err := run.readAreaCaster(ctx, e)
		if err != nil {
			return false, err
		}
		saver, err := saverFor(ctx, tx, campaignID, effect.CasterID, caster.Location, a.ID, "wisdom", "none", effect.DC, e)
		if err != nil {
			return false, err
		}
		if err := e.Spend(a.ID, combat.EncounterCollectSelf); err != nil {
			return false, err
		}
		success, err := saver.Save.Resolve(run.dice)
		if err != nil {
			return false, err
		}
		receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: effect.ID, Spell: effect.Spell, CreatureID: a.ID.String(), Creature: a.Name, Trigger: "action", Success: success, SourceIDs: []string{srd521.SourceID(effect.Spell)}}
		if success {
			e.EndTurnEffect(effect.ID, a.ID)
			receipt.Reason = fmt.Sprintf("%s takes its action to collect itself and succeeds on the Wisdom save: Irresistible Dance ends on it.", a.Name)
		} else {
			receipt.Reason = fmt.Sprintf("%s takes its action to collect itself but fails the Wisdom save: Irresistible Dance holds.", a.Name)
		}
		run.areaSaves = append(run.areaSaves, receipt)
		return true, nil
	}
	return false, nil
}
