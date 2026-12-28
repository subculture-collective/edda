package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// dazzlesRobe is the drawback of a Robe of Eyes: a Light spell cast on it, or a Daylight
// spell cast within 5 feet of it, gives its wearer the Blinded condition for 1 minute. The
// wearer makes a Constitution saving throw at the end of each of its turns, which ends the
// condition on a success. A fight keeps those saves as an affliction. Outside one they are
// all rolled at once. It returns what the player is told.
func dazzlesRobe(ctx context.Context, tx pgx.Tx, campaign, wearer uuid.UUID, location *uuid.UUID, encounter *combat.Encounter, spell string, now int, dice srd521.Dice) (string, error) {
	dc := srd521.RobeOfEyesDC(spell)
	instance := srd521.ConditionInstance{ID: "robe-of-eyes:" + uuid.NewString(), Condition: srd521.ConditionBlinded, Source: srd521.RobeOfEyesSource}
	told := "The light blinds the eyes of your robe"
	if activeEncounter(encounter) {
		encounter.EndSource(instance.Source)
		encounter.Afflictions = slices.DeleteFunc(encounter.Afflictions, func(a combat.Affliction) bool { return a.Source == instance.Source })
		applied, err := ApplyConditionInstance(ctx, tx, campaign, wearer, encounter, instance, dice)
		if err != nil {
			return "", err
		}
		if !applied.Applied {
			return told + ", but you are immune to the Blinded condition.", nil
		}
		encounter.StartAffliction(combat.Affliction{CastID: instance.ID, Spell: srd521.RobeOfEyesID, CasterID: wearer, TargetID: wearer, InstanceID: instance.ID, Source: instance.Source, Ability: "constitution", DC: dc}, srd521.EncounterRoundsPerMinute)
		return fmt.Sprintf("%s: you have the Blinded condition for 1 minute. At the end of each of your turns you make a Constitution saving throw against DC %d, and a success ends it.", told, dc), nil
	}
	saver, err := saverFor(ctx, tx, campaign, wearer, location, wearer, "constitution", "none", dc, nil)
	if err != nil {
		return "", err
	}
	saver.notSpell().against(srd521.ConditionBlinded)
	seconds, err := srd521.RepeatedSaves(saver.Save, srd521.RobeOfEyesSeconds/srd521.SaveSeconds, dice)
	if err != nil {
		return "", err
	}
	if seconds == 0 {
		seconds = srd521.RobeOfEyesSeconds
	}
	instance.Until = now + seconds
	applied, err := ApplyConditionInstance(ctx, tx, campaign, wearer, nil, instance, dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return told + ", but you are immune to the Blinded condition.", nil
	}
	return fmt.Sprintf("%s: you have the Blinded condition for %s, when your repeated Constitution saving throw against DC %d ends it or the minute is over.", told, srd521.TimeLeft(seconds), dc), nil
}
