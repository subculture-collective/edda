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

// bendsOrb rolls the saving throw of whoever peers into a Dragon Orb: a success gives them
// control of it, and a failure gives it a hold on them.
func bendsOrb(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, item *game.ItemCast, use *srd521.SpellItemUse, dice srd521.Dice) error {
	saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, pc.ID, "charisma", "none", item.Casting.Gaze, encounter)
	if err != nil {
		return err
	}
	saver.notSpell()
	saver.against(srd521.ConditionCharmed)
	save, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	use.Save = &save
	said := fmt.Sprintf("on a Charisma saving throw (%d against DC %d)%s", save.Total, item.Casting.Gaze, saver.from())
	if save.Success {
		use.Control = srd521.OrbControlled
		use.Became = "you succeed " + said + " and control the orb for as long as you are attuned to it"
		return nil
	}
	use.Failed = true
	immune, err := playerImmune(ctx, tx, campaign, pc.ID, encounter, srd521.ConditionCharmed, item.Casting.Source)
	if err != nil {
		return err
	}
	if immune {
		use.Became = "you fail " + said + ". You are immune to the Charmed condition, so the orb gets no hold on you, but you don't control it either"
		return nil
	}
	use.Control = srd521.OrbCharms
	use.Became = "you fail " + said + ". The orb has you Charmed for as long as you are attuned to it, and you can't end the Attunement. It urges you toward the evil ends that it desires"
	return nil
}

// playerImmune reports whether a character is immune to a condition from that source now.
func playerImmune(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, encounter *combat.Encounter, condition, source string) (bool, error) {
	actor, player, _, before, err := conditionHolder(ctx, tx, campaign, id, encounter)
	if err != nil {
		return false, err
	}
	immunities, err := conditionImmunities(ctx, tx, campaign, id, encounter, srd521.ConditionInstance{Condition: condition, Source: source}, actor, player, before)
	return len(immunities) > 0, err
}

// readsWrong hurts a character who tries to read a Manual of Golems that is beyond them.
func readsWrong(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, item *game.ItemCast, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	rolled, total, err := srd521.RollCohortDice(item.Casting.Harms, 6, dice)
	if err != nil {
		return err
	}
	damage, err := damagePlayer(ctx, tx, campaign, pc.ID, srd521.DamagePart{Type: "psychic", Amount: total}, false, item.Casting.Source, encounter, dice)
	if err != nil {
		return err
	}
	r.Dice, r.Total = rolled, total
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: fmt.Sprintf("%s for %d Psychic damage", item.Casting.Fails, damage.Taken), HPBefore: &damage.HPBefore, HPAfter: &damage.HP})
	return nil
}

// paySupplies takes what the work with an item costs from the recorded coins.
func paySupplies(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.CohortPlan) error {
	price := int64(plan.Item.Casting.GP) * srd521.GoldValueCP
	paid, change, ok := plan.Holding.Coins.SuggestPayment(price)
	if !ok {
		return ErrActionRefresh
	}
	after, err := plan.Holding.Coins.Pay(price, paid, change)
	if err != nil {
		return ErrActionRefresh
	}
	written, err := game.WriteCoinHolding(ctx, tx, campaign, actor, plan.Holding, after)
	if err == nil && !written {
		err = ErrActionRefresh
	}
	return err
}
