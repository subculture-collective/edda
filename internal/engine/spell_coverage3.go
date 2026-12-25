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

// confirmCoverage3 leaves a third-wave spell on the caster in the encounter.
// The earlier cast of the same spell ends: none of them combines with itself.
func confirmCoverage3(pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if damageType, ok := srd521.ElementalStrike(plan.Choice); ok {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: "adds " + damageTypeLabel(damageType) + " damage to attacks from now on"})
		return nil
	}
	if !activeEncounter(encounter) || len(targets) != 1 || targets[0].ID != pc.ID || encounterActor(encounter, pc.ID) == nil {
		return ErrActionRefresh
	}
	t := targets[0]
	effect := combat.TurnEffect{ID: request.ActionID.String(), Spell: plan.Spell.ID, CasterID: pc.ID, TargetID: pc.ID}
	outcome := ""
	switch plan.Spell.ID {
	case srd521.MirrorImageSpell:
		effect.Kind, effect.Amount = combat.TurnEffectMirrorImage, srd521.MirrorImageCount
		encounter.AddSelfSpell(effect, srd521.EncounterRoundsPerMinute)
		outcome = fmt.Sprintf("is shadowed by %d illusory duplicates for 1 minute: each hit on you rolls a d6 for each duplicate left, and a 3 or higher sends it to one duplicate instead", srd521.MirrorImageCount)
	case srd521.FireShieldSpell:
		if srd521.FireShieldType(plan.Choice) == "" {
			return ErrActionRefresh
		}
		effect.Kind, effect.Choice = combat.TurnEffectFireShield, plan.Choice
		encounter.AddSelfSpell(effect, 10*srd521.EncounterRoundsPerMinute)
		outcome = fmt.Sprintf("is wreathed in flames for 10 minutes and sheds Bright Light in a 10-foot radius and Dim Light 10 feet further: Resistance to %s damage, and a creature within 5 feet that hits you with a melee attack roll takes %dd%d %s damage", srd521.FireShieldResistedType(plan.Choice), srd521.FireShieldDice, srd521.FireShieldSides, srd521.FireShieldType(plan.Choice))
	case srd521.ExpeditiousRetreatSpell:
		endConcentrationEffects(encounter)
		effect.Kind, effect.Concentration = combat.TurnEffectExpeditious, true
		encounter.AddSelfSpell(effect, 10*srd521.EncounterRoundsPerMinute)
		encounter.GrantDash()
		outcome = "takes the Dash action now, and while you concentrate, up to 10 minutes, can take it as a Bonus Action"
	case srd521.HasteSpell:
		endConcentrationEffects(encounter)
		effect.Kind, effect.Concentration = combat.TurnEffectHaste, true
		encounter.AddSelfSpell(effect, srd521.EncounterRoundsPerMinute)
		encounter.Hasten(pc.ID)
		outcome = "is hasted while you concentrate, up to 1 minute: Speed doubled, +2 Armor Class and Advantage on Dexterity saving throws"
	case srd521.ConjureMinorElementalsSpell:
		// The spirits live in the caster's saved Concentration (its Choice is the
		// slot level) and are read on each attack; a new Concentration
		// ends the effects of the earlier one.
		endConcentrationEffects(encounter)
		encounter.SetMinorElementalsGround(r.After)
		outcome = fmt.Sprintf("is circled by elemental spirits in a 15-foot Emanation for up to 10 minutes while you concentrate: an attack you make that hits a creature in it deals an extra %dd8 Acid, Cold, Fire or Lightning damage, Fire until you choose another type; enemies pay Difficult Terrain for the ground inside the Emanation on a ruled ground path", srd521.MinorElementalsDice(r.SlotLevel))
	default:
		return ErrActionRefresh
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	return nil
}

// meleeFoeAttack reports a foe attack that is a melee attack roll: every attack
// but the Bandit's Light Crossbow.
func meleeFoeAttack(bandit *srd521.BanditProfile) bool {
	return bandit == nil || bandit.ActionID != "light-crossbow"
}

// attackRedirected reports a hit that went to a duplicate: the player takes
// nothing from it.
func attackRedirected(a *srd521.AttackReceipt) bool {
	return a != nil && a.MirrorImage != nil && a.MirrorImage.Redirected
}

// mirrorImageHit sends a hit on the player to one of its duplicates when the d6s
// say so. An attacker that is Blinded or perceives the player with Blindsight or
// Truesight is not fooled, and the receipt says so. The hit does no damage to
// the player when it is redirected.
func mirrorImageHit(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, npc, player *combat.EncounterActor, attack *srd521.AttackReceipt) error {
	images := encounter.MirrorImages(player.ID)
	if images == 0 || attack == nil || (attack.Outcome != "hit" && attack.Outcome != "critical-hit") {
		return nil
	}
	if npc.Has(srd521.ConditionBlinded) {
		attack.MirrorImage = srd521.MirrorImageBypass(images, "the attacker is Blinded")
		return nil
	}
	sees, err := npcSeesThroughIllusion(ctx, tx, campaignID, encounter, player, npc)
	if err != nil {
		return err
	}
	if sees {
		attack.MirrorImage = srd521.MirrorImageBypass(images, "the attacker perceives you with Blindsight or Truesight")
		return nil
	}
	receipt, err := srd521.ResolveMirrorImage(images, dice)
	if err != nil {
		return err
	}
	attack.MirrorImage = receipt
	encounter.SetMirrorImages(player.ID, receipt.After)
	if receipt.Redirected {
		attack.Outcome, attack.Damage, attack.DamageDice, attack.DamageModifier = "duplicate-hit", 0, nil, 0
	}
	return nil
}

// fireShieldErupts deals the shield's 2d8 to a creature within 5 feet that hit
// the player with a melee attack roll. It costs no Reaction.
func fireShieldErupts(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, npc, player *combat.EncounterActor, attack *srd521.AttackReceipt, melee bool) error {
	_, choice := encounter.FireShieldOf(player.ID)
	if choice == "" || !melee || attack == nil || (attack.Outcome != "hit" && attack.Outcome != "critical-hit") || encounter.FoeDistance() < 0 || encounter.FoeDistance() > 5 {
		return nil
	}
	eruption, err := srd521.RollFireShield(choice, dice)
	if err != nil {
		return err
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, npc.ID, srd521.DamagePart{Type: eruption.DamageType, Amount: eruption.Damage}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(npc.ID, hp)
	eruption.Damage, eruption.Resistance = taken, resisted
	attack.FireShield = eruption
	return nil
}

// bestowCurseDamage rolls the extra 1d8 Necrotic of an attack roll that hit a
// creature cursed with Bestow Curse's necrotic curse, or nil.
func bestowCurseDamage(encounter *combat.Encounter, target uuid.UUID, outcome string, dice srd521.Dice) (*srd521.ExtraDamage, error) {
	if !activeEncounter(encounter) || encounter.Cursed(target) != srd521.BestowCurseNecrotic {
		return nil, nil
	}
	return srd521.RollBestowCurse(outcome, dice)
}
