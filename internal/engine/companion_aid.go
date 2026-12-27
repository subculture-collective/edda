package engine

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// companionTends has the active companion look after the wounded before anything else on its
// turn (docs/help-in-fights.md). A player at 0 Hit Points comes first: a Priest Acolyte's
// Healing Word, then a Potion of Healing, both a Bonus Action, and otherwise the Help action
// to stabilize it. One that is too far away for that takes the Dash action. A Bloodied
// companion then sees to itself. It returns what happened and whether that took the
// companion's action.
func (r *emanationRun) companionTends(ctx context.Context, e *combat.Encounter) (string, bool, error) {
	ally, player := e.Active(), playerActor(e)
	if r == nil || e.Budget.Commanded != "" || player == nil || !game.TendingCompanion(e, ally.ID) {
		return "", false, nil
	}
	if player.HP == 0 && !e.Away(player.ID) {
		return r.tendsPlayer(ctx, e, ally, player)
	}
	if ally.HP*2 > ally.MaxHP || e.HealingBlocked(ally.ID) || !e.Budget.BonusAction {
		return "", false, nil
	}
	note, err := r.tendsItself(ctx, e, ally)
	return note, false, err
}

func (r *emanationRun) tendsPlayer(ctx context.Context, e *combat.Encounter, ally, player *combat.EncounterActor) (string, bool, error) {
	var maxHP int
	var stats []byte
	if err := r.tx.QueryRow(ctx, `SELECT max_hp,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 AND hp=0 FOR UPDATE`, player.ID, db.ToPgUUID(r.campaignID)).Scan(&maxHP, &stats); err != nil {
		return "", false, err
	}
	saves, err := srd521.DecodeDeathSaves(stats)
	if err != nil || saves.Dead {
		return "", false, err
	}
	heals := !srd521.IsRotting(stats) && !e.HealingBlocked(player.ID) && e.Budget.BonusAction
	if heals && e.CastsDivineAid(ally.ID, player.ID) {
		note, err := r.divineAid(ctx, e, ally, player, maxHP, saves)
		return note, false, err
	}
	dash := !e.Tends(ally.ID)
	if dash && (!e.Budget.Action || !e.CanCome(ally.ID)) {
		return "", false, nil
	}
	var potion *game.CarriedPotion
	whose := "its own"
	if heals {
		if potion, err = game.PotionAtHand(ctx, r.tx, r.campaignID, player.ID, ally.ID, true); err == nil && potion == nil {
			whose = "from your things"
			potion, err = game.PotionAtHand(ctx, r.tx, r.campaignID, player.ID, uuid.Nil, true)
		}
		if err != nil {
			return "", false, err
		}
	}
	if potion == nil && (saves.Stable || !e.Budget.Action) {
		return "", false, nil
	}
	way := ""
	feet, there := e.ComeToPlayer(dash)
	if feet > 0 {
		verb, to := "runs", "to"
		if dash {
			verb = "dashes"
		}
		if !there {
			to = "toward"
		}
		way = fmt.Sprintf(" %s %s %d feet %s you.", ally.Name, verb, feet, to)
		if err := r.thorns(ctx, e); err != nil {
			return "", false, err
		}
	}
	if !there || !canStillAct(e, ally) {
		return way, dash, nil
	}
	if potion != nil {
		note, err := r.givesPotion(ctx, e, ally, player, maxHP, saves, *potion, whose)
		return way + note, dash, err
	}
	if err := e.Spend(ally.ID, srd521.FirstAid); err != nil {
		return way, dash, nil
	}
	medicine, ok := game.FoeCheck(e, ally.ID, "medicine", "wis")
	if !ok {
		return "", false, ErrActionRefresh
	}
	zero, err := srd521.ResolveAllyStabilize(saves, maxHP, medicine.Modifier, r.dice, training(medicine.Advantage)...)
	if err != nil {
		return "", false, err
	}
	zero.HelperID, zero.Helper = ally.ID.String(), ally.Name
	if err := saveDeathSaves(ctx, r.tx, r.campaignID, player.ID, zero.After); err != nil {
		return "", false, err
	}
	r.creatureActions = append(r.creatureActions, creatureActionReceipt{Actor: ally.Name, Action: "stabilize", Target: player.Name, Source: combat.HelpSource, Outcome: zero.Outcome, ZeroHP: zero})
	return fmt.Sprintf("%s %s takes the Help action. %s", way, ally.Name, zero.Reason), true, nil
}

// training names a Commoner's Training in Medicine as the source of the check's Advantage.
func training(trained bool) []string {
	if trained {
		return []string{"Training"}
	}
	return nil
}

// divineAid is a Priest Acolyte's Healing Word on a player at 0 Hit Points or on itself.
func (r *emanationRun) divineAid(ctx context.Context, e *combat.Encounter, ally, target *combat.EncounterActor, maxHP int, saves srd521.DeathSaves) (string, error) {
	now, err := r.now(ctx, e)
	if err != nil {
		return "", err
	}
	dice, err := beaconDice(ctx, r.tx, r.campaignID, target.ID, now, r.dice)
	if err != nil {
		return "", err
	}
	if err := e.Spend(ally.ID, srd521.ConsumableUse); err != nil {
		return "", nil
	}
	ally.SpentUses = append(ally.SpentUses, srd521.FoeHealingWord)
	if err := r.spendDaily(ctx, ally.ID, srd521.DivineAidKey, now); err != nil {
		return "", err
	}
	spell, err := srd521.ResolveDivineAid(*ally.Foe.Foe, ally.Name, ally.ID.String(), target.Name, target.ID.String(), target.HP, maxHP, dice)
	if err != nil {
		return "", ErrActionRefresh
	}
	receipt := creatureActionReceipt{Actor: ally.Name, Action: srd521.FoeHealingWord, Target: target.Name, Source: srd521.SourceID(srd521.HealingWordSpell), Outcome: "healed", Spell: spell}
	note := fmt.Sprintf(" %s casts Healing Word on %s with a Bonus Action: ", ally.Name, r.selfOr(ally, target))
	if target.Player {
		if receipt.ZeroHP, err = r.revives(ctx, e, target, maxHP, spell.HPAfter, saves, nil, spell.SourceIDs); err != nil {
			return "", err
		}
		note += wakesNote(spell.Healing)
	} else {
		if err := mendInFight(ctx, r.tx, r.campaignID, e, target, spell.Healing); err != nil {
			return "", err
		}
		note += fmt.Sprintf("it regains %d Hit Points.", spell.Healing)
	}
	r.creatureActions = append(r.creatureActions, receipt)
	return note, nil
}

// selfOr words the target of a companion's spell or potion.
func (r *emanationRun) selfOr(ally, target *combat.EncounterActor) string {
	switch {
	case target.Player:
		return "you"
	case target.ID == ally.ID:
		return "itself"
	}
	return target.Name
}

func wakesNote(healing int) string {
	return fmt.Sprintf("you regain %d Hit Points and wake up, still Prone.", healing)
}

// givesPotion administers a Potion of Healing with the active companion's Bonus Action.
func (r *emanationRun) givesPotion(ctx context.Context, e *combat.Encounter, ally, target *combat.EncounterActor, maxHP int, saves srd521.DeathSaves, potion game.CarriedPotion, whose string) (string, error) {
	now, err := r.now(ctx, e)
	if err != nil {
		return "", err
	}
	dice, err := beaconDice(ctx, r.tx, r.campaignID, target.ID, now, r.dice)
	if err != nil {
		return "", err
	}
	if err := e.Spend(ally.ID, srd521.ConsumableUse); err != nil {
		return "", nil
	}
	healing, err := srd521.ResolveAdministeredPotion(potion.Potion, target.HP, maxHP, dice)
	if err != nil {
		return "", err
	}
	if err := guarded(ctx, r.tx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND quantity=$3 AND quantity>0`, potion.ID, db.ToPgUUID(r.campaignID), potion.Quantity); err != nil {
		return "", err
	}
	healing.ItemID, healing.TargetID, healing.Target = potion.ID.String(), target.ID.String(), target.Name
	healing.QuantityBefore, healing.QuantityAfter = potion.Quantity, potion.Quantity-1
	receipt := creatureActionReceipt{Actor: ally.Name, Action: "potion-of-healing", Target: target.Name, Source: "srd-5.2.1:content/items/potion-of-healing", Outcome: "healed"}
	if !target.Player {
		receipt.Healing = healing
		r.creatureActions = append(r.creatureActions, receipt)
		return fmt.Sprintf(" %s drinks its %s with a Bonus Action and regains %d Hit Points.", ally.Name, healing.Item, healing.Healing), mendInFight(ctx, r.tx, r.campaignID, e, target, healing.Healing)
	}
	if receipt.ZeroHP, err = r.revives(ctx, e, target, maxHP, healing.HPAfter, saves, healing, healing.SourceIDs); err != nil {
		return "", err
	}
	r.creatureActions = append(r.creatureActions, receipt)
	return fmt.Sprintf(" %s gives you a %s (%s) with a Bonus Action: %s", ally.Name, healing.Item, whose, wakesNote(healing.Healing)), nil
}

// revives brings the player back from 0 Hit Points in a fight: it wakes and stays Prone.
func (r *emanationRun) revives(ctx context.Context, e *combat.Encounter, player *combat.EncounterActor, maxHP, hp int, saves srd521.DeathSaves, healing *srd521.HealingReceipt, sources []string) (*srd521.ZeroHPReceipt, error) {
	if err := guarded(ctx, r.tx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND hp=0`, hp, player.ID, db.ToPgUUID(r.campaignID)); err != nil {
		return nil, err
	}
	if err := saveDeathSaves(ctx, r.tx, r.campaignID, player.ID, srd521.DeathSaves{}); err != nil {
		return nil, err
	}
	out := srd521.AllyHealing(saves, maxHP, hp, healing, sources)
	out.Helper, out.HelperID = e.Active().Name, e.Active().ID.String()
	var err error
	if out.Condition, err = ApplyConditionChange(ctx, r.tx, r.campaignID, player.ID, e, srd521.ConditionChange{Condition: srd521.ConditionUnconscious, Apply: false}, r.dice); err != nil {
		return nil, err
	}
	e.SetHP(player.ID, hp)
	return out, nil
}

// tendsItself has a Bloodied companion drink a Potion of Healing that it carries or, as a
// Priest Acolyte, cast Healing Word on itself.
func (r *emanationRun) tendsItself(ctx context.Context, e *combat.Encounter, ally *combat.EncounterActor) (string, error) {
	potion, err := game.PotionAtHand(ctx, r.tx, r.campaignID, playerActor(e).ID, ally.ID, true)
	switch {
	case err != nil:
		return "", err
	case potion != nil:
		return r.givesPotion(ctx, e, ally, ally, ally.MaxHP, srd521.DeathSaves{}, *potion, "")
	case e.CastsDivineAid(ally.ID, ally.ID):
		return r.divineAid(ctx, e, ally, ally, ally.MaxHP, srd521.DeathSaves{})
	}
	return "", nil
}
