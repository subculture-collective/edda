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

// confirmVanish is the Dust of Disappearance: whoever it reaches is Invisible until they
// attack, deal damage or cast a spell, for the same 2d4 minutes.
func confirmVanish(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	faces, minutes, err := srd521.RollCohortDice(2, 4, dice)
	if err != nil {
		return err
	}
	r.Dice = append(r.Dice, faces...)
	until, outcome := r.TimeAfter+minutes*60, fmt.Sprintf("is Invisible for %d minutes, or until it makes an attack roll, deals damage or casts a spell", minutes)
	left := &grip{caster: pc.ID, StoryMagic: game.StoryMagic{Cast: request.ActionID, Spell: srd521.VanishingDustID, At: r.TimeAfter, Until: until}}
	for _, t := range ruled.Creatures {
		switch {
		case t.Kind != "creature":
			if err := storePotion(ctx, tx, campaign, t.ID, srd521.DustInvisibility(request.ActionID.String(), r.TimeAfter, minutes)); err != nil {
				return err
			}
		case activeEncounter(encounter) && encounterActor(encounter, t.ID) != nil:
			if _, err := ApplyConditionInstance(ctx, tx, campaign, t.ID, encounter, srd521.DustInstance(request.ActionID.String(), until), dice); err != nil {
				return err
			}
		default:
			left.Held = append(left.Held, game.HeldOne{ID: t.ID, Name: t.Name})
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	if err := left.keep(ctx, tx, campaign); err != nil {
		return err
	}
	return game.MarkSpellInvisible(ctx, tx, campaign, encounter)
}

// choking is the Dust of Sneezing and Choking at work on one creature or character.
type choking struct {
	caster   uuid.UUID
	location *uuid.UUID
	cast     string
	dc       int

	id        uuid.UUID
	character bool
	// levels are the Exhaustion levels that suffocation has given it so far.
	levels int
}

// save rolls its next saving throw. Each Exhaustion level takes 2 off a creature's; a
// character's sheet does so itself.
func (c *choking) save(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (bool, error) {
	saver, err := saverFor(ctx, tx, campaign, c.caster, c.location, c.id, "constitution", "none", c.dc, encounter)
	if err != nil {
		return false, err
	}
	saver.notSpell()
	c.weakens(saver)
	save, err := saver.Save.Roll(dice)
	return save.Success, err
}

func (c *choking) weakens(saver *areaSaver) {
	if term, tired := srd521.ExhaustionTerm(c.levels); tired && !c.character {
		saver.Save.Modifier += term.Value
	}
}

// worsens gives it one more level, and reports whether it dies.
func (c *choking) worsens(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (died bool, ended []*srd521.EffectReceipt, err error) {
	c.levels++
	if !c.character {
		if c.levels < srd521.ExhaustionMaxLevel {
			return false, nil, nil
		}
		return true, nil, killCreatureOutright(ctx, tx, campaign, c.id, encounter)
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return false, nil, err
	}
	gain := srd521.ExhaustionLevel{ID: fmt.Sprintf("choking:%s:%d", c.cast, c.levels), Source: srd521.SuffocationSource}
	receipt, err := GainExhaustion(ctx, tx, campaign, c.id, encounter, gain, now)
	if err != nil || !receipt.Died {
		return false, nil, err
	}
	ended, err = smothered(ctx, tx, campaign, c.id, now, encounter, dice)
	return true, ended, err
}

// breathes ends the suffocation, and with it the Exhaustion that it gave.
func (c *choking) breathes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) error {
	if !c.character || c.levels == 0 {
		return nil
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, c.id, campaign).Scan(&stats); err != nil {
		return fmt.Errorf("read the Exhaustion of the choking character: %w", err)
	}
	before, err := srd521.DecodeExhaustion(stats)
	if err != nil {
		return err
	}
	after, _ := srd521.RemoveExhaustionSource(before, srd521.SuffocationSource)
	return saveExhaustion(ctx, tx, campaign, c.id, encounter, after)
}

// goesOn plays the rest of it at once where no turns are tracked, and says how it ends.
func (c *choking) goesOn(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, dice srd521.Dice) (string, error) {
	for round := 1; ; round++ {
		ok, err := c.save(ctx, tx, campaign, nil, dice)
		if err != nil {
			return "", err
		}
		if ok {
			return fmt.Sprintf("it sneezes and chokes for about %s, and then gets its breath back", srd521.TimeLeft(round*srd521.SaveSeconds)), c.breathes(ctx, tx, campaign, nil)
		}
		died, _, err := c.worsens(ctx, tx, campaign, nil, dice)
		if err != nil {
			return "", err
		}
		if died {
			return fmt.Sprintf("it chokes to death after about %s", srd521.TimeLeft(round*srd521.SaveSeconds)), nil
		}
	}
}

// chokes is what a failed save against the dust does.
func chokes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, character bool, encounter *combat.Encounter, request PreparedAction, dc int, dice srd521.Dice) (string, error) {
	c := &choking{caster: pc.ID, location: pc.CurrentLocationID, cast: request.ActionID.String(), dc: dc, id: t.ID, character: character}
	if !activeEncounter(encounter) || encounterActor(encounter, t.ID) == nil {
		said, err := c.goesOn(ctx, tx, campaign, dice)
		return ": " + said, err
	}
	area, _ := srd521.AreaSpellByID(srd521.ChokingDustID)
	instance := srd521.ConditionInstance{ID: srd521.ChokingDustID + ":" + c.cast, Condition: area.Condition, Source: area.Source}
	applied, err := ApplyConditionInstance(ctx, tx, campaign, t.ID, encounter, instance, dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return ": it is immune to the Incapacitated condition", nil
	}
	encounter.StartAffliction(combat.Affliction{CastID: c.cast, Spell: srd521.ChokingDustID, CasterID: pc.ID, TargetID: t.ID, InstanceID: instance.ID, Source: instance.Source, Ability: area.Ability, DC: dc}, area.ConditionSeconds/srd521.SaveSeconds)
	return ": it sneezes and chokes. It is Incapacitated, and at the end of each of its turns it saves again or gains 1 Exhaustion level, until it gets its breath back or dies", nil
}

// chokeRepeat is the end of a turn of one who chokes.
func (r *emanationRun) chokeRepeat(ctx context.Context, encounter *combat.Encounter, a combat.Affliction, receipt *srd521.AreaSaveReceipt, saver *areaSaver, ok bool) error {
	c := &choking{caster: a.CasterID, cast: a.CastID, dc: a.DC, id: a.TargetID, character: saver.Character, levels: a.Failures}
	name := actorName(encounter, a.TargetID)
	receipt.Reason = fmt.Sprintf("%s succeeds on the repeated Constitution save%s and gets its breath back.", name, saver.from())
	if ok {
		encounter.EndAffliction(a.TargetID, a.CastID)
		if err := c.breathes(ctx, r.tx, r.campaignID, encounter); err != nil {
			return err
		}
	} else {
		died, ended, err := c.worsens(ctx, r.tx, r.campaignID, encounter, r.dice)
		if err != nil {
			return err
		}
		r.concentration = append(r.concentration, ended...)
		receipt.Reason = fmt.Sprintf("%s fails the repeated Constitution save%s and goes on choking: Exhaustion level %d from suffocating.", name, saver.from(), c.levels)
		if died {
			receipt.Reason = fmt.Sprintf("%s fails the repeated Constitution save%s and chokes to death.", name, saver.from())
		} else {
			encounter.FailAffliction(a.TargetID, a.CastID)
		}
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// settleChoking plays out at once, as the fight ends, how it goes on with those who still
// choke.
func settleChoking(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, location *uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (string, error) {
	note := ""
	for _, a := range append([]combat.Affliction(nil), encounter.Afflictions...) {
		i := slices.IndexFunc(encounter.Actors, func(actor combat.EncounterActor) bool { return actor.ID == a.TargetID })
		if a.Spell != srd521.ChokingDustID || i < 0 || encounter.Actors[i].HP <= 0 && !encounter.Actors[i].Player {
			continue
		}
		actor := encounter.Actors[i]
		encounter.EndAffliction(a.TargetID, a.CastID)
		if actor.Player {
			var dead bool
			if err := tx.QueryRow(ctx, `SELECT COALESCE((stats#>>'{srd521_death_saves,dead}')::bool,false) FROM player_characters WHERE id=$1 AND campaign_id=$2`, a.TargetID, campaign).Scan(&dead); err != nil {
				return "", fmt.Errorf("read whether the choking character lives: %w", err)
			}
			if dead {
				continue
			}
		}
		c := &choking{caster: a.CasterID, location: location, cast: a.CastID, dc: a.DC, id: a.TargetID, character: actor.Player, levels: a.Failures}
		said, err := c.goesOn(ctx, tx, campaign, dice)
		if err != nil {
			return "", err
		}
		note += fmt.Sprintf(" %s still chokes: %s.", actor.Name, said)
	}
	return note, nil
}

// smothered ends what the death of a character who suffocates ends.
func smothered(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, now int, encounter *combat.Encounter, dice srd521.Dice) ([]*srd521.EffectReceipt, error) {
	ended, err := applyConcentrationEvents(ctx, tx, campaign, actor, 0, []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationDead}}, encounter, dice)
	if err != nil {
		return nil, err
	}
	if err := endWardingBondAtZero(ctx, tx, campaign, actor); err != nil {
		return nil, err
	}
	if _, err := endMist(ctx, tx, campaign, actor, now, encounter); err != nil {
		return nil, err
	}
	if encounter != nil {
		encounter.Status = "completed"
	}
	return ended, nil
}
