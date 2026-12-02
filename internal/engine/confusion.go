package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// applyConfusion rolls the Wisdom save of each ruled creature in the Sphere. A
// creature that fails can't take Bonus Actions or Reactions and follows the
// d10 turn table at the start of each of its turns, while the caster
// concentrates, up to 1 minute; it saves again at the end of each turn, a
// success ending the spell on it.
func applyConfusion(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	cast := request.ActionID.String()
	for _, t := range ruled.Creatures {
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, area.Ability, t.Cover, dc, encounter)
		if err != nil {
			return err
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		outcome := saveWord(saved, area.Ability)
		a := encounterActor(encounter, t.ID)
		switch {
		case saved:
			outcome += ": no effect"
		case a == nil || a.Player || a.Ally:
			outcome += ": it can't take Bonus Actions or Reactions and follows the confusion turn table while you concentrate, up to 1 minute (no turn order is tracked for it here)"
		default:
			encounter.AddTurnEffect(combat.TurnEffect{ID: cast, Kind: combat.TurnEffectConfusion, Spell: srd521.ConfusionSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnBoth, Ability: area.Ability, DC: dc, Concentration: true}, srd521.EncounterRoundsPerMinute)
			outcome += ": it can't take Bonus Actions or Reactions and rolls a d10 at the start of each of its turns while you concentrate, up to 1 minute; at the end of each turn it saves again, a success ending the spell on it"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// confusionTurn is Confusion on the active creature. At the start of its turn a
// d10 decides what it does (srd521.ConfusionTurn; the turn plays it, see
// commandedTurn); at the end of its turn it makes the Wisdom save that ends the
// spell on a success.
func (r *emanationRun) confusionTurn(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect, at string) error {
	name := actorName(encounter, t.TargetID)
	if at == combat.TurnStart {
		rolls, _, err := srd521.RollCohortDice(1, 10, r.dice)
		if err != nil {
			return err
		}
		receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnStart, Dice: rolls, SourceIDs: []string{srd521.ConfusionSource}}
		switch srd521.ConfusionTurn(rolls[0]) {
		case srd521.ConfusionIdle:
			encounter.Budget.Commanded = srd521.ConfusionIdle
			receipt.Reason = fmt.Sprintf("%s rolls a %d on the confusion table and takes no action and makes no move this turn", name, rolls[0])
			if rolls[0] == 1 {
				receipt.Reason += " (a 1 moves it in a random direction, which Edda has no map to apply)"
			}
			receipt.Reason += "."
		case srd521.ConfusionAttack:
			encounter.Budget.Commanded, encounter.Budget.Dazed, encounter.Budget.OneAttack = srd521.ConfusionAttack, true, true
			receipt.Reason = fmt.Sprintf("%s rolls a %d on the confusion table: it makes no move and one melee attack against a creature within reach, or takes no action if none is.", name, rolls[0])
		default:
			receipt.Reason = fmt.Sprintf("%s rolls a %d on the confusion table and chooses its behavior this turn.", name, rolls[0])
		}
		r.areaSaves = append(r.areaSaves, receipt)
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, t.CasterID, caster.Location, t.TargetID, t.Ability, "none", t.DC, encounter)
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnEnd, SourceIDs: []string{srd521.ConfusionSource}}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	if receipt.Success {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = fmt.Sprintf("%s succeeds on the Wisdom save at the end of its turn: Confusion ends on it.", name)
	} else {
		receipt.Reason = fmt.Sprintf("%s fails the Wisdom save at the end of its turn; Confusion holds.", name)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}
