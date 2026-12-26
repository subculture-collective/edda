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

// guidingBoltRider leaves Guiding Bolt's glow on a creature the bolt hit: the
// next attack roll made against it before the end of the caster's next turn has
// Advantage. Outside an encounter no turn order is kept, so the receipt says so.
func guidingBoltRider(encounter *combat.Encounter, pc domain.PlayerCharacter, t game.CohortTarget, request PreparedAction) string {
	if !activeEncounter(encounter) || encounterActor(encounter, t.ID) == nil {
		return "; the next attack roll made against it before the end of your next turn has Advantage (no turn order is tracked outside encounters)"
	}
	round, turn := encounter.UntilTurnEndOf(pc.ID)
	encounter.AddAdvantageRider(combat.TurnEffect{ID: request.ActionID.String(), Spell: srd521.GuidingBoltSpell, CasterID: pc.ID, TargetID: t.ID, Choice: srd521.GuidingBoltAdvantage, Amount: 1}, round, turn)
	return "; the next attack roll made against it before the end of your next turn has Advantage"
}

// applyFaerieFire rolls each ruled creature's Dexterity save. One that fails is
// outlined while the caster concentrates, up to 1 minute: attack rolls against
// it have Advantage for an attacker that can see it, and it can't benefit from
// the Invisible condition. The rest of the area's objects are outlined too.
func applyFaerieFire(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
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
		switch {
		case saved:
			outcome += ": no effect"
		case encounterActor(encounter, t.ID) == nil:
			outcome += ": it is outlined in light, sheds Dim Light in a 10-foot radius and can't benefit from the Invisible condition while you concentrate, up to 1 minute (no turn order is tracked for it here)"
		default:
			encounter.AddAdvantageRider(combat.TurnEffect{ID: request.ActionID.String(), Spell: srd521.FaerieFireSpell, CasterID: pc.ID, TargetID: t.ID, Choice: srd521.FaerieFireAdvantage, Concentration: true, Unmask: true, Sighted: true}, encounter.Round+srd521.EncounterRoundsPerMinute, encounter.Turn)
			outcome += ": it is outlined in light and sheds Dim Light in a 10-foot radius while you concentrate, up to 1 minute; attack rolls against it have Advantage for an attacker that can see it, and it can't benefit from the Invisible condition"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	for _, o := range ruled.Objects {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: o.ID.String(), Target: o.Name, Outcome: fmt.Sprintf("is outlined in light (%s, your choice) and sheds Dim Light in a 10-foot radius; attack rolls against it have Advantage for an attacker that can see it", srd521.FaerieFireColors)})
	}
	return nil
}

// starryWispRider leaves Starry Wisp's light on a creature the wisp hit: until
// the end of the caster's next turn it sheds Dim Light in a 10-foot radius and
// can't benefit from the Invisible condition. Outside an encounter no turn order
// is kept, so the receipt says so.
func starryWispRider(encounter *combat.Encounter, pc domain.PlayerCharacter, t game.CohortTarget, request PreparedAction) string {
	const effect = "it sheds Dim Light in a 10-foot radius and can't benefit from the Invisible condition until the end of your next turn"
	if !activeEncounter(encounter) || encounterActor(encounter, t.ID) == nil {
		return "; " + effect + " (no turn order is tracked outside encounters)"
	}
	round, turn := encounter.UntilTurnEndOf(pc.ID)
	encounter.AddRiderUntil(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectOutlined, Spell: srd521.StarryWispSpell, CasterID: pc.ID, TargetID: t.ID, Choice: srd521.StarryWispOutline}, round, turn)
	return "; " + effect
}

// confirmIceKnife resolves Ice Knife: the ranged spell attack on its target,
// then the burst of Cold, which a hit or a miss sets off alike. Every creature
// the ruled 5-foot-radius Sphere names, the target included, makes a Dexterity
// save; a failure takes the 2d6 Cold and a success takes none.
func confirmIceKnife(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, target game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if plan.Area == nil || target.Kind != "creature" {
		return ErrActionRefresh
	}
	if !target.Shut {
		if _, err := confirmSpellAttack(ctx, tx, campaignID, pc, sheet, plan, target, encounter, request, r, dice); err != nil {
			return err
		}
	}
	// A defeated target that ends the encounter leaves nothing to burst on.
	if encounter != nil && encounter.Status != "active" && encounterActor(encounter, target.ID) != nil {
		return nil
	}
	area, _ := srd521.AreaSpellByID(plan.Spell.ID)
	r.Results = append(r.Results, srd521.CohortResult{Target: "Ice Knife", Outcome: "the knife shatters in a burst of cold on its target, hit or miss; ruled within 5 feet: " + plan.Area.Names()})
	return confirmArea(ctx, tx, campaignID, pc, plan, area, encounter, request, r, dc, 0, dice)
}
