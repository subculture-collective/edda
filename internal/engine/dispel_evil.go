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

// dispelEvil resolves Break Enchantment or Dismissal on t and words what comes of it (SRD
// 5.2.1 PDF p. 124; adapted, see Attribution). The spell ends either way.
func dispelEvil(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, dc int, dice srd521.Dice) (string, error) {
	if plan.DispelEvil == nil {
		return "", ErrActionRefresh
	}
	if plan.Choice == srd521.CohortBreak {
		return breakEnchantment(ctx, tx, campaignID, plan, t, encounter)
	}
	if t.Kind != "creature" || t.Defense == nil {
		return "", ErrActionRefresh
	}
	kind := t.Defense.Type
	const stays = ": it stays where it is"
	if !srd521.EvilWardApplies(srd521.DispelEvilAndGoodSpell, kind) {
		return srd521.InvalidTargetOutcome(saveWord(true, "charisma")+stays, true), nil
	}
	var fight *combat.Encounter
	if activeEncounter(encounter) && encounterActor(encounter, t.ID) != nil {
		fight = encounter
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "charisma", "none", dc, fight)
	if err != nil {
		return "", err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return "", err
	}
	outcome := saveWord(saved, "charisma")
	switch {
	case saved:
		return outcome + stays, nil
	case plan.DispelEvil.AtHome(t.ID, kind):
		return outcome + ", but it is on its home plane already" + stays, nil
	}
	if err := exile(ctx, tx, campaignID, t.ID, fight); err != nil {
		return "", err
	}
	return outcome + ": it is sent " + srd521.DismissedTo(kind), nil
}

// breakEnchantment frees t from the creatures the spell lists.
func breakEnchantment(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter) (string, error) {
	const from = "Celestials, Elementals, Fey, Fiends or Undead"
	conditions, err := game.HeldConditions(encounter, t)
	if err != nil {
		return "", ErrActionRefresh
	}
	ended, err := game.EvilConditions(ctx, tx, campaignID, encounter, conditions)
	if err != nil {
		return "", err
	}
	held := slices.Contains(plan.DispelEvil.Held, t.ID)
	if len(ended) == 0 && !held {
		return "", ErrActionRefresh
	}
	var fight *combat.Encounter
	if activeEncounter(encounter) && encounterActor(encounter, t.ID) != nil {
		fight = encounter
	}
	for _, i := range ended {
		got, err := EndConditionsByEffect(ctx, tx, campaignID, t.ID, fight, srd521.ConditionEndEvent{Source: srd521.DispelBreakSource, Conditions: []string{i.Condition}, InstanceID: i.ID})
		if err != nil {
			return "", err
		}
		if len(got.Ended) != 1 {
			return "", ErrActionRefresh
		}
	}
	outcome := fmt.Sprintf("is freed of %d Charmed or Frightened condition(s) from %s; conditions from any other creature stay", len(ended), from)
	if held {
		outcome = "is no longer possessed, Charmed or Frightened by " + from
	}
	return outcome, nil
}
