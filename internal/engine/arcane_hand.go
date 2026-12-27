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

// syncHand keeps the caster's Arcane Hand in the fight while the spell lasts.
func (r *emanationRun) syncHand(encounter *combat.Encounter, caster *areaCaster, now int) {
	cast := uuid.Nil
	if live := game.LiveHand(caster.Stats, caster.Location, now); live != nil {
		cast = live.Cast
	}
	if encounter.Hand != nil && cast == uuid.Nil {
		r.areaNotes = append(r.areaNotes, "Arcane Hand ends, and the hand is gone.")
	}
	encounter.SetHand(cast)
}

// confirmArcaneHand makes the hand, or moves it, and has it do its one thing.
func confirmArcaneHand(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	hand := plan.ArcaneHand
	if hand == nil || !activeEncounter(encounter) || encounter.Active().ID != pc.ID || encounterActor(encounter, t.ID) == nil || sheet == nil || sheet.Spellcasting == nil {
		return ErrActionRefresh
	}
	cast := hand.Cast
	if hand.Later {
		encounter.SetHand(cast)
	} else {
		var err error
		if cast, err = makeHand(ctx, tx, campaign, pc, r, srd521.SpellSaveDC(sheet)); err != nil {
			return err
		}
		endConcentrationEffects(encounter)
	}
	if hand.Does == srd521.HandCrush {
		return crushWithHand(ctx, tx, campaign, plan, t, encounter, request, r, dice)
	}
	if !encounter.MoveHand(cast, t.ID, hand.Does, hand.Later) {
		return ErrActionRefresh
	}
	label := srd521.HandLabel(hand.Does) + ": "
	outcome := ""
	switch hand.Does {
	case srd521.HandFist:
		// The new cast has replaced old concentration before the attack.
		castSheet := *sheet
		castSheet.Concentration = r.After
		at := len(r.Results)
		if _, err := confirmSpellAttack(ctx, tx, campaign, pc, &castSheet, plan, t, encounter, request, r, dice); err != nil {
			return err
		}
		if len(r.Results) != at+1 {
			return ErrActionRefresh
		}
		r.Results[at].Outcome = label + r.Results[at].Outcome
		return nil
	case srd521.HandForce, srd521.HandGrasp:
		var err error
		if outcome, err = handTakesHold(ctx, tx, campaign, pc, hand, cast, t, encounter, srd521.SpellSaveDC(sheet), dice); err != nil {
			return err
		}
	case srd521.HandInterpose:
		outcome = "you have Half Cover against what it does from beyond the hand, and the hand's space is Difficult Terrain for it"
	default:
		return ErrActionRefresh
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: label + outcome})
	return nil
}

// makeHand records the hand of a new cast, with the caster's Hit Point maximum.
func makeHand(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, r *srd521.CohortCastReceipt, dc int) (uuid.UUID, error) {
	if r.After == nil {
		return uuid.Nil, ErrActionRefresh
	}
	cast, err := uuid.Parse(r.After.ID)
	if err != nil {
		return uuid.Nil, ErrActionRefresh
	}
	h, location, place, err := game.ReadCasterMagic(ctx, tx, campaign, pc.ID)
	if err != nil {
		return uuid.Nil, err
	}
	h.Magic = append(h.Magic, game.StoryMagic{Cast: cast, Spell: srd521.ArcaneHandSpell, Slot: r.SlotLevel, Location: location, Place: place, At: r.TimeAfter, DC: dc,
		Hand: &game.HandRecord{HP: pc.MaxHP, MaxHP: pc.MaxHP}})
	return cast, game.SaveHeldMagic(ctx, tx, campaign, h)
}

// handTakesHold is the saving throw against the Forceful or the Grasping Hand, and
// what a failure does.
func handTakesHold(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, hand *game.HandPlan, cast uuid.UUID, t game.CohortTarget, encounter *combat.Encounter, dc int, dice srd521.Dice) (string, error) {
	ability := "strength"
	if hand.Does == srd521.HandGrasp {
		ability = "dexterity"
	}
	saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.ID, ability, "none", dc, encounter)
	if err != nil {
		return "", err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return "", err
	}
	outcome := saveWord(saved, ability) + saver.from()
	if hand.Does == srd521.HandForce {
		if saved {
			return outcome + " and stays where it is", nil
		}
		if encounter.Multi() {
			if err := encounter.FocusOn(t.ID); err != nil {
				return "", ErrActionRefresh
			}
		}
		moved := encounter.HandPushes(srd521.HandPushFeet(hand.Modifier))
		if moved == 0 {
			return outcome + ", but there is nowhere to push it", nil
		}
		return outcome + fmt.Sprintf(": the hand pushes it %d feet away from you and stays beside it", moved), nil
	}
	if saved {
		return outcome + " and stays free", nil
	}
	applied, err := ApplyConditionInstance(ctx, tx, campaign, t.ID, encounter, srd521.HandGrapple(cast.String(), t.ID.String(), dc), dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return outcome + ", but it can't be Grappled", nil
	}
	return outcome + fmt.Sprintf(": the hand grapples it (escape DC %d)", dc), nil
}

// crushWithHand has the hand crush the creature that it holds.
func crushWithHand(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if encounter.HandHolds() != t.ID {
		return ErrActionRefresh
	}
	rolls, total, _, err := srd521.RollSpellDamage(srd521.HandCrushDice(plan.RepeatSlot), 6, "bludgeoning", dice)
	if err != nil {
		return err
	}
	total = max(0, total+plan.ArcaneHand.Modifier)
	r.Dice, r.Total = append(r.Dice, rolls...), r.Total+total
	taken, note := 0, ""
	if total > 0 {
		h, err := damageAreaTarget(ctx, tx, campaign, t.ID, false, []srd521.DamagePart{{Type: "bludgeoning", Amount: total}}, "spell-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return err
		}
		taken, note = h.Taken, h.Note
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("the hand crushes it for %d Bludgeoning damage", taken) + note})
	return nil
}

// handWorn is how many Hit Points a hand has left when a creature that it holds
// strikes it rather than try to get free.
const handWorn = 10

// heldByHand is the action of a foe that the hand holds away from everybody it could
// attack. It tries to escape, or strikes the hand when it can't escape or the hand is
// nearly gone. It reports that the foe is free to move.
func (r *emanationRun) heldByHand(ctx context.Context, encounter *combat.Encounter) ([]*srd521.AttackReceipt, bool, error) {
	foe := encounter.Active()
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return nil, false, err
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return nil, false, err
	}
	hand := game.LiveHand(caster.Stats, caster.Location, now)
	facts, err := game.FightFacts(ctx, r.tx, r.campaignID, foe.ID, caster.ID, caster.Location, true, encounter)
	if err != nil {
		return nil, false, err
	}
	i := slices.IndexFunc(foe.Instances, func(c srd521.ConditionInstance) bool {
		return hand != nil && c.Condition == srd521.ConditionGrappled && c.Creator == hand.Cast.String()
	})
	if i < 0 || facts == nil || foe.IsIncapacitated() {
		return nil, false, nil
	}
	grapple := foe.Instances[i]
	brings, ability, check, err := game.EscapeCheck(ctx, r.tx, r.campaignID, facts)
	if err != nil {
		return nil, false, err
	}
	if blows := wallBlows(encounter); len(blows) > 0 && !encounter.NPCCharmed() && (hand.Hand.HP <= handWorn || brings.Modifier+20 < grapple.EscapeDC) {
		attacks, err := r.strikeHand(ctx, encounter, caster.ID, hand, blows, now)
		return attacks, encounter.Hand == nil, err
	}
	encounter.Budget.Action = false
	hampered, err := r.hampered(ctx, encounter, foe, ability)
	if err != nil {
		return nil, false, err
	}
	free, err := srd521.AreaSave{Creature: creatureRoller(foe), Test: check + " check", DC: grapple.EscapeDC, Modifier: brings.Modifier, Advantage: brings.Advantage || encounter.Strengthened(foe.ID, ability), Disadvantage: hampered}.Resolve(r.dice)
	if err != nil {
		return nil, false, err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: hand.Cast.String(), Spell: srd521.ArcaneHandSpell, CreatureID: foe.ID.String(), Creature: foe.Name, Trigger: "action", Success: free, SourceIDs: []string{srd521.SourceID(srd521.ArcaneHandSpell)}}
	receipt.Reason = fmt.Sprintf("%s takes its action to escape the hand with a %s check and fails.", foe.Name, check)
	if free {
		encounter.Escape(grapple.ID)
		receipt.Reason = fmt.Sprintf("%s takes its action and escapes the hand with a %s check.", foe.Name, check)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil, free, nil
}

// hampered reports a creature of the fight whose checks with this ability have
// Disadvantage.
func (r *emanationRun) hampered(ctx context.Context, encounter *combat.Encounter, a *combat.EncounterActor, ability string) (bool, error) {
	hexed, err := hexedAbility(ctx, r.tx, r.campaignID, encounter, a.ID, ability)
	if err != nil {
		return false, err
	}
	_, hindered, _, err := srd521.ConditionCheck(srd521.Combatant{ID: a.ID.String(), Conditions: a.Conditions}, srd521.CheckSenses{}, encounter.Sees)
	if err != nil {
		return false, ErrActionRefresh
	}
	return hexed || len(hindered) > 0 || encounter.Cursed(a.ID) == ability || ability == "strength" && encounter.Enfeebled(a.ID) || encounter.Weakened(a.ID, ability) || encounter.SunlightSensitive(a.ID) || encounter.Seared(a.ID), nil
}

// strikeHand has the active foe attack the hand that holds it.
func (r *emanationRun) strikeHand(ctx context.Context, encounter *combat.Encounter, caster uuid.UUID, hand *game.StoryMagic, blows []string, now int) ([]*srd521.AttackReceipt, error) {
	foe := encounter.Active()
	if err := encounter.Spend(foe.ID, srd521.MartialAttack); err != nil {
		return nil, nil
	}
	if encounter.Slowed(foe.ID) || encounter.Budget.OneAttack || encounter.Budget.Dazed {
		blows = blows[:1]
	}
	receipts := []*srd521.AttackReceipt{}
	for _, id := range blows {
		attack, err := strikeObject(encounter, foe, id, hand.Cast.String(), srd521.ArcaneHandAC, r.dice)
		if err != nil {
			return nil, err
		}
		attack.Target = "the hand"
		receipts = append(receipts, attack)
		if attack.Outcome == "miss" {
			r.areaNotes = append(r.areaNotes, foe.Name+" strikes at the hand that holds it and misses.")
			continue
		}
		taken, breaks := 0, false
		for _, part := range append([]srd521.FoeDamage{{Damage: attack.Damage, DamageType: attack.DamageType}}, attack.FoeExtra...) {
			if !breaks {
				var takes int
				takes, breaks = hand.StrikeHand(part.Damage, part.DamageType)
				taken += takes
			}
		}
		attack.Damage = taken
		note := fmt.Sprintf("%s strikes the hand that holds it for %d damage", foe.Name, taken)
		if breaks {
			r.areaNotes = append(r.areaNotes, note+", and it has no Hit Points left.")
			over := game.OngoingSpell{Caster: caster, Cast: hand.Cast.String(), Spell: hand.Spell}
			if _, err := game.DispelStoryMagic(ctx, r.tx, r.campaignID, over, uuid.Nil, now); err != nil {
				return nil, err
			}
			return receipts, r.syncAreas(ctx, encounter)
		}
		r.areaNotes = append(r.areaNotes, note+fmt.Sprintf(". It has %d Hit Points left.", hand.Hand.HP))
	}
	return receipts, game.SaveHand(ctx, r.tx, r.campaignID, caster, *hand)
}
