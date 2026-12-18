package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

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
