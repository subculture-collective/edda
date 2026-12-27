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

// shineLights bathes the creatures of a Conjure Celestial's Cylinder that the plan names,
// as it appears or moves. One roll of the Healing Light restores each creature it shines
// on, and the others save against the Searing Light as any other area's creatures do.
func shineLights(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, area srd521.AreaSpell, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Area == nil || sheet.Spellcasting == nil {
		return ErrActionRefresh
	}
	if !srd521.MovesArea(plan.Choice) {
		r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: pillarOutcome(plan.Area)})
	}
	healed, seared := plan.Area.Ruling.Lights(plan.Area.Creatures)
	if len(healed) > 0 {
		slot, modifier := r.SlotLevel, sheet.Spellcasting.Modifier.Value
		if srd521.MovesArea(plan.Choice) {
			slot = plan.RepeatSlot
		}
		light := *r
		light.Results = nil
		var err error
		if light.Dice, light.Total, err = srd521.HealingLight(slot, modifier, srd521.HealingDice(sheet, dice)); err != nil {
			return err
		}
		_, maximum, err := srd521.HealingLight(slot, modifier, srd521.BeaconDice(true, dice))
		if err != nil {
			return err
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Healing Light", Outcome: fmt.Sprintf("%dd12 (%s) %+d: %d Hit Points", len(light.Dice), joinFaces(light.Dice), modifier, light.Total)})
		if err := healSpellRecipients(ctx, tx, campaign, pc, sheet, healed, &light, encounter, dice, maximum, nil); err != nil {
			return err
		}
		r.Results = append(r.Results, light.Results...)
	}
	struck, ruled := *plan, *plan.Area
	ruled.Creatures, struck.Area = seared, &ruled
	if len(seared) == 0 {
		area.Damage = nil
	}
	if err := confirmArea(ctx, tx, campaign, pc, &struck, area, encounter, request, r, srd521.SpellSaveDC(sheet), 0, dice); err != nil {
		return err
	}
	// One light shines on a creature once a turn, whichever it is.
	if z := liveZone(encounter, srd521.ConjureCelestialSpell); z != nil {
		for _, t := range healed {
			z.Saved[t.ID.String()] = turnKey(encounter)
		}
	}
	return nil
}

// liveZone is the fight's concentration area when it is the spell's.
func liveZone(encounter *combat.Encounter, spell string) *combat.SpellZone {
	if !activeEncounter(encounter) || encounter.Zone == nil || encounter.Zone.Spell != spell {
		return nil
	}
	if encounter.Zone.Saved == nil {
		encounter.Zone.Saved = map[string]string{}
	}
	return encounter.Zone
}

// pillarOutcome tells of a new pillar of light.
func pillarOutcome(ruled *game.CohortArea) string {
	return "a pillar of light fills the ruled 10-foot-radius, 40-foot-high Cylinder with Bright Light for up to 10 minutes. A light shines on a creature that enters it or ends its turn there, once per turn, and the pillar can move up to 30 feet when you move; ruled in it: " + ruled.Names()
}

// healingLight restores a creature that enters the pillar or ends its turn there, when the
// ruling has the Healing Light shine on it. It reports whether it did.
func (r *emanationRun) healingLight(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, zone *combat.SpellZone, actor *combat.EncounterActor, trigger string) (bool, error) {
	ruling, ok := ruleFor(encounter, caster, zone.Spell, zone.Slot)
	if !ok || !ruling.Heals(actor.ID) {
		return false, nil
	}
	if actor.MaxHP > 0 && actor.HP >= actor.MaxHP {
		return true, nil // The light has nothing to restore.
	}
	sheet, err := srd521.Project(caster.Stats, caster.Level, caster.HP, caster.MaxHP, caster.XP)
	if err != nil || sheet.Spellcasting == nil {
		return false, ErrActionRefresh
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return false, err
	}
	source := srd521.HealingDice(sheet, r.dice)
	beacon, err := game.BeaconOfHopeCastID(ctx, r.tx, r.campaignID, actor.ID, now)
	if err != nil {
		return false, err
	}
	if beacon != "" {
		source = srd521.BeaconDice(true, r.dice)
	}
	dice, total, err := srd521.HealingLight(zone.Slot, sheet.Caster(srd521.ConjureCelestialSpell).Spellcasting.Modifier.Value, source)
	if err != nil {
		return false, err
	}
	t := game.CohortTarget{ID: actor.ID, Kind: "creature", Name: actor.Name, HP: actor.HP, MaxHP: actor.MaxHP}
	if actor.Player {
		t.Kind = "character"
	}
	healed, err := healCohortTarget(ctx, r.tx, r.campaignID, t, total, encounter, r.dice)
	if err != nil {
		return false, err
	}
	r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: actor.ID.String(), Creature: actor.Name, Trigger: trigger, Success: true, Dice: slices.Clone(dice),
		Reason:    fmt.Sprintf("The Healing Light shines on %s (%s): it %s.", actor.Name, trigger, healed.Outcome),
		SourceIDs: []string{srd521.SourceID(zone.Spell)}})
	return true, nil
}

// feyFrightens gives a creature that Conjure Fey's spirit hits the Frightened condition
// until the start of the caster's next turn. Both of them are the source of the fear.
func feyFrightens(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (string, error) {
	if encounterActor(encounter, t.ID) == nil || !activeEncounter(encounter) {
		return "; it has the Frightened condition until the start of your next turn (no turn order is tracked outside encounters)", nil
	}
	instance := srd521.ConditionInstance{ID: "conjure-fey:" + request.ActionID.String(), Condition: srd521.ConditionFrightened, Source: srd521.ConjureFeySource, Creator: pc.ID.String()}
	applied, err := ApplyConditionInstance(ctx, tx, campaign, t.ID, encounter, instance, dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return "; it is immune to the Frightened condition", nil
	}
	encounter.AddTimed(combat.TimedCondition{HolderID: t.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: pc.ID, AtStart: true})
	return "; it has the Frightened condition until the start of your next turn, and fears you and the spirit", nil
}
