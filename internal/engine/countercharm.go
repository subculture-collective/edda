package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// offerCountercharm holds an effect back that the player failed to save against and that
// would give it the Charmed or Frightened condition, when the player is a Bard who can
// answer with Countercharm (docs/countercharm.md). It reports whether the effect waits.
func (r *emanationRun) offerCountercharm(ctx context.Context, e *combat.Encounter, by uuid.UUID, saver *areaSaver, save srd521.SaveRoll, effect, condition, source string) (bool, error) {
	player := playerActor(e)
	if save.Success || save.Auto || !srd521.CanCountercharm(saver.sheet) || e.Reaction == nil || !e.Reaction.Available || e.Reaction.Pending != nil || player == nil || player.IsIncapacitated() || player.Wards.Cloud != "" || player.Wards.Mist != "" {
		return false, nil
	}
	// One that is immune has nothing to roll again for.
	immune, err := conditionImmunities(ctx, r.tx, r.campaignID, player.ID, e, srd521.ConditionInstance{Condition: condition, Source: source, Creator: by.String()}, player, true, player.Conditions)
	if err != nil || slices.Contains(immune, condition) {
		return false, err
	}
	e.Reaction.Pending = &combat.ReactionTrigger{ID: uuid.New(), TargetID: by, SpaceRevision: e.Space.Revision, Charm: &combat.CharmTrigger{Effect: effect, Condition: condition, Ability: saver.ability, Hindered: saver.Save.Disadvantage, Save: save}}
	return true, nil
}

// settleCharm gives the player what an effect that waited for Countercharm does, now that
// its save is final.
func (r *emanationRun) settleCharm(ctx context.Context, e *combat.Encounter, by uuid.UUID, t combat.CharmTrigger, save srd521.SaveRoll) (outcome, note string, err error) {
	foe, player := encounterActor(e, by), playerActor(e)
	if foe == nil || player == nil {
		return "", "", ErrActionRefresh
	}
	watch := watchRoll(e, player.ID)
	switch t.Effect {
	case dreadfulGlare:
		outcome, note, err = r.settleGlare(ctx, e, by, player.ID, save.Success)
	case scareAction:
		outcome, note, err = r.settleScare(ctx, e, foe, player, save.Success)
	default:
		err = ErrActionRefresh
	}
	if err != nil {
		return "", "", err
	}
	return outcome, note, watch.noteSave(ctx, r.tx, r.campaignID, e, by, t.Effect, t.Ability, save)
}

// resolveCountercharm spends the Bard's Reaction on the effect that waits: the save is
// rolled again with Advantage, and then the effect has its way or doesn't.
func (r *emanationRun) resolveCountercharm(ctx context.Context, e *combat.Encounter, sheet *srd521.CharacterSheet) (*srd521.CountercharmReceipt, string, error) {
	if e == nil || e.SpendCountercharm() != nil {
		return nil, "", ErrActionRefresh
	}
	player := playerActor(e)
	trigger := *e.Reaction.Pending
	t := *trigger.Charm
	receipt, err := srd521.ResolveCountercharm(sheet, srd521.CountercharmTrigger{Creature: player.Name, Condition: t.Condition, Failed: true, Modifier: t.Save.Total - t.Save.Die, DC: t.Save.DC, ReactionAvailable: true, Hindered: t.Hindered, Lucky: srd521.HasLuck(sheet)}, r.dice)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	e.Reaction.Pending = nil
	outcome, note, err := r.settleCharm(ctx, e, trigger.TargetID, t, srd521.SaveRoll{Dice: receipt.Dice, Die: receipt.Die, Total: receipt.Total, DC: t.Save.DC, Success: receipt.Success, Luck: receipt.Luck})
	if err != nil {
		return nil, "", err
	}
	receipt.ConditionApplied, receipt.Immune = outcome == t.Condition, outcome == "immune-to-condition"
	rolled := make([]string, len(receipt.Dice))
	for i, die := range receipt.Dice {
		rolled[i] = fmt.Sprint(die)
	}
	how := "with Advantage"
	if t.Hindered {
		how = "on one d20, since its Advantage and your Disadvantage cancel out"
	}
	return receipt, fmt.Sprintf("Countercharm spends your Reaction: you roll the save again %s (d20 %s), keeping %d for a total of %d.%s", how, strings.Join(rolled, " and "), receipt.Die, receipt.Total, note), nil
}

// declineCountercharm lets the effect that waits have its way.
func (r *emanationRun) declineCountercharm(ctx context.Context, e *combat.Encounter) (string, error) {
	trigger := *e.Reaction.Pending
	e.Reaction.Pending = nil
	_, note, err := r.settleCharm(ctx, e, trigger.TargetID, *trigger.Charm, trigger.Charm.Save)
	return fmt.Sprintf("Countercharm declined. No reaction spent. %s:%s", trigger.Charm.Effect, note), err
}
