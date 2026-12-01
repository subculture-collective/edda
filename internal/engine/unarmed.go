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

// confirmUnarmed resolves the previewed Unarmed Strike inside the confirmation
// transaction. The caller has already spent the attack. A Grapple goes through
// the encounter's Grapple; the target chooses its saving throw before any die.
func confirmUnarmed(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.UnarmedReceipt, error) {
	target := preparedTarget(prepared, request.TargetID)
	if target == nil || encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var foe *combat.EncounterActor
	var player *combat.EncounterActor
	for i := range encounter.Actors {
		switch {
		case encounter.Actors[i].ID == target.ID:
			foe = &encounter.Actors[i]
		case encounter.Actors[i].ID == pc.ID:
			player = &encounter.Actors[i]
		}
	}
	if foe == nil || player == nil {
		return nil, ErrActionRefresh
	}
	option := request.Intent.EntryID
	r := &srd521.UnarmedReceipt{RulesVersion: "srd-5.2.1", Kind: "unarmed-strike", Option: option, TargetID: target.ID.String(), Target: target.Name, SourceIDs: []string{srd521.UnarmedSource}}
	raging := encounter.RageOf(pc.ID) != nil
	if err := encounter.PlayerAttackRoll(srd521.UnarmedAttackRoll(option), option == srd521.UnarmedRecklessDamage); err != nil {
		return nil, ErrActionRefresh
	}
	if srd521.UnarmedAttackRoll(option) {
		if option == srd521.UnarmedRecklessDamage && srd521.RecklessReason(sheet, false) != "" {
			return nil, ErrActionRefresh
		}
		ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
		if err != nil {
			return nil, err
		}
		facts, conditionSources, err := encounter.PlayerAttack()
		if err != nil {
			return nil, ErrActionRefresh
		}
		if facts.AttackerBless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
			return nil, err
		}
		attack, err := srd521.ResolveUnarmedStrike(sheet, ac, facts, option, dice)
		if err != nil {
			return nil, err
		}
		attack.SourceIDs = append(attack.SourceIDs, conditionSources...)
		if raging {
			srd521.ApplyRageDamage(sheet, attack)
		}
		attack.TargetID, attack.Target = r.TargetID, r.Target
		hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
		if err != nil {
			return nil, err
		}
		attack.Damage, attack.Resistance = taken, resisted
		r.Attack, r.Applied = attack, attack.Outcome != "miss"
		r.SourceIDs = attack.SourceIDs
		r.Effect = fmt.Sprintf("Unarmed Strike against %s: %s (total %d), %d %s damage.", target.Name, attack.Outcome, attack.Total, attack.Damage, attack.DamageType)
		if attack.RageDamage > 0 {
			r.Effect += fmt.Sprintf(" It includes %d Rage Damage.", attack.RageDamage)
		}
		if option == srd521.UnarmedRecklessDamage {
			r.Effect += " You attack recklessly: until your next turn starts, your Strength attack rolls and attack rolls against you have Advantage."
		}
		if note := attack.RollNote(); note != "" {
			r.Effect += " " + note
		}
		r.Effect += srd521.ResistanceNote(attack.Resistance)
		encounter.SetHP(target.ID, hp)
		return r, nil
	}
	saves, err := target.PhysicalSaves()
	if err != nil {
		return nil, ErrActionRefresh
	}
	bless, err := rollBlessCast(ctx, tx, campaignID, target.ID, encounter)
	if err != nil {
		return nil, err
	}
	r.DC = srd521.UnarmedDC(sheet)
	if r.Save, err = srd521.ResolveTargetSave(saves, foe.Conditions, bless, r.DC, dice); err != nil {
		return nil, err
	}
	r.Applied = r.Save.Outcome == "failure"
	name := map[string]string{srd521.UnarmedGrapple: "Grapple", srd521.UnarmedShovePush: "Shove", srd521.UnarmedShoveProne: "Shove"}[option]
	r.Effect = fmt.Sprintf("Unarmed Strike (%s) against %s: it chose a %s saving throw against DC %d", name, target.Name, map[string]string{"strength": "Strength", "dexterity": "Dexterity"}[r.Save.Ability], r.DC)
	switch {
	case r.Save.AutomaticFailure != "":
		r.Effect += fmt.Sprintf(" and failed without a roll: %s.", r.Save.AutomaticFailure)
	case !r.Applied:
		r.Effect += " and succeeded. Nothing happens."
		return r, nil
	default:
		r.Effect += " and failed."
	}
	switch option {
	case srd521.UnarmedGrapple:
		held, err := game.ReadHeldObjects(ctx, tx, campaignID, pc.ID, true)
		if err != nil {
			return nil, err
		}
		if r.Hand, err = game.FreeHand(held, game.GrapplingHands(encounter, pc.ID)); err != nil {
			return nil, ErrActionRefresh
		}
		// Dragging the grappled creature reads both sizes.
		if player.Size, foe.Size, err = target.Sizes(); err != nil {
			return nil, ErrActionRefresh
		}
		if err := encounter.Grapple(pc.ID, srd521.ConditionInstance{ID: "unarmed-" + request.ActionID.String(), Condition: srd521.ConditionGrappled, Source: srd521.UnarmedSource, Creator: pc.ID.String(), Hand: r.Hand, ReachFeet: 5, EscapeDC: r.DC}); err != nil {
			return nil, ErrActionRefresh
		}
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/rules-glossary/grappled")
		r.Effect += fmt.Sprintf(" %s is Grappled by your %s hand.", target.Name, r.Hand)
	case srd521.UnarmedShovePush:
		if err := encounter.Push(); err != nil {
			return nil, ErrActionRefresh
		}
		r.Effect += fmt.Sprintf(" You push %s 5 feet away; the distance is now %d feet.", target.Name, *encounter.Space.DistanceFeet)
	case srd521.UnarmedShoveProne:
		foe.Prone = true
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
		r.Effect += fmt.Sprintf(" %s has the Prone condition.", target.Name)
	default:
		return nil, ErrActionRefresh
	}
	return r, nil
}
