package engine

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// coverageEffectOutcome words what a first-wave capability spell gave one
// creature.
var coverageEffectOutcome = map[string]string{
	srd521.ComprehendLanguagesSpell: "understands the literal meaning of any language it hears or sees signed, and of written language it touches, for 1 hour; it decodes no symbols and no secret messages",
	srd521.SpeakWithAnimalsSpell:    "comprehends and can talk with Beasts for 10 minutes; they can tell what they perceived within the past day",
	srd521.SeeInvisibilitySpell:     "sees Invisible creatures and objects as if they were visible, and into the Ethereal Plane, for 1 hour",
	srd521.TonguesSpell:             "understands any spoken or signed language it hears or sees, and is understood by any creature that knows a language, for 1 hour",
	srd521.TelepathicBondSpell:      "is linked with the others this spell links: each can communicate telepathically with all the rest, at any distance on the same plane, for 1 hour, whether or not they share a language",
	srd521.TrueSeeingSpell:          "has Truesight out to 120 feet for 1 hour. Mushroom powder consumed",
	srd521.JumpSpell:                "can jump up to 30 feet, once on each of its turns, for 10 feet of movement, for 1 minute",
}

// confirmCoverageEffect stores a first-wave capability spell's effect on each
// recipient in the cast's transaction. True Seeing consumes its powder.
func confirmCoverageEffect(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	spell := plan.Spell
	if spell.ID == srd521.TrueSeeingSpell {
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return err
		}
	}
	for _, t := range targets {
		if spell.ID == srd521.JumpSpell && t.JumpInvalid {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: srd521.InvalidTargetOutcome("", false)})
			continue
		}
		effect := srd521.NewRangerSpellEffect(spell.ID, request.ActionID.String(), pc.ID.String(), r.TimeAfter, r.Metamagic)
		if err := storeRangerEffect(ctx, tx, campaignID, t.ID, effect, r.TimeAfter); err != nil {
			return err
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: timedRangerOutcome(effect, coverageEffectOutcome[spell.ID])})
	}
	return nil
}

// healCreature ends the conditions of event and a Befuddlement on a creature that
// Heal healed, and says so.
func healCreature(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, event srd521.ConditionEndEvent, now int) (string, error) {
	ended, err := endCreatureConditions(ctx, tx, campaignID, id, event)
	if err != nil {
		return "", err
	}
	note := ""
	if ended {
		note = "; its Blinded, Deafened and Poisoned conditions end"
	}
	mind, err := clearMind(ctx, tx, campaignID, id, now)
	return note + mind, err
}

// confirmHeal restores Heal's Hit Points to its target and ends the Blinded,
// Deafened and Poisoned conditions on it, from every source.
func confirmHeal(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, targets []game.CohortTarget, r *srd521.CohortCastReceipt, encounter *combat.Encounter, dice srd521.Dice) error {
	r.Total = srd521.HealAmount(r.SlotLevel)
	return healSpellRecipients(ctx, tx, campaignID, pc, sheet, targets, r, encounter, dice, r.Total, func(t game.CohortTarget, entry *srd521.CohortResult) error {
		event := srd521.ConditionEndEvent{Source: srd521.HealSource, Conditions: srd521.HealEndedConditions()}
		if t.Kind == "creature" {
			note, err := healCreature(ctx, tx, campaignID, t.ID, event, r.TimeAfter)
			entry.Outcome += note
			return err
		}
		// Only the caster stands in the encounter.
		var enc *combat.Encounter
		if t.ID == pc.ID {
			enc = encounter
		}
		ended, err := EndConditionsByEffect(ctx, tx, campaignID, t.ID, enc, event)
		if err != nil {
			return err
		}
		if len(ended.Ended) == 0 {
			entry.Outcome += "; no Blinded, Deafened or Poisoned condition to end"
			return nil
		}
		names := make([]string, 0, len(ended.Ended))
		for _, i := range ended.Ended {
			names = append(names, i.Condition)
		}
		entry.Outcome += fmt.Sprintf("; ends %s", strings.Join(names, ", "))
		return nil
	})
}
