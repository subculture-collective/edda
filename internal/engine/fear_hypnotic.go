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

// hypnoticLine and fearLine word what a failed save did to a creature that is
// not an actor of the encounter, which has no turn order here.
const (
	hypnoticLine = "has the Charmed condition while you concentrate, up to 1 minute: it is Incapacitated and its Speed is 0; the spell ends on it if it takes any damage or someone else uses an action to shake it out of its stupor"
	fearFrighten = "has the Frightened condition while you concentrate, up to 1 minute: on each of its turns it must take the Dash action and move away from you by the safest route unless there is nowhere to move, and it saves again when it ends a turn without line of sight to you"
	fearLine     = "drops whatever it is holding and " + fearFrighten
)

// applyHypnoticPattern rolls the Wisdom save of each ruled creature that can
// see the pattern. One that fails has the Charmed condition (by the caster)
// and, with it, the Incapacitated condition and a Speed of 0, while the caster
// concentrates, up to 1 minute. Any damage ends it on that creature, and so
// does another creature's action to shake it awake.
func applyHypnoticPattern(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	cast := request.ActionID.String()
	for _, t := range ruled.Creatures {
		actor := encounterActor(encounter, t.ID)
		if actor != nil && actor.Has(srd521.ConditionBlinded) {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "is Blinded and can't see the pattern: it makes no save and is unaffected"})
			continue
		}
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
		case actor == nil:
			outcome += ": it " + hypnoticLine + " (no turn order is tracked for it here)"
		default:
			note, err := holdWithPattern(ctx, tx, campaignID, pc, t, encounter, cast, dice)
			if err != nil {
				return err
			}
			outcome += note
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// holdWithPattern gives one creature Hypnotic Pattern's Charmed and Incapacitated
// instances, each with its own record that damage and the caster's
// Concentration end. A creature immune to Charmed isn't held at all.
func holdWithPattern(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, encounter *combat.Encounter, cast string, dice srd521.Dice) (string, error) {
	var given []string
	for _, condition := range []string{srd521.ConditionCharmed, srd521.ConditionIncapacitated} {
		instance := srd521.ConditionInstance{ID: srd521.HypnoticPatternSpell + ":" + cast + ":" + condition, Condition: condition, Source: srd521.HypnoticPatternSource}
		if condition == srd521.ConditionCharmed {
			instance.Creator = pc.ID.String()
		}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
		if err != nil {
			return "", err
		}
		if !applied.Applied {
			if condition == srd521.ConditionCharmed {
				return ": it is immune to the Charmed condition", nil
			}
			continue
		}
		encounter.StartAffliction(combat.Affliction{CastID: cast + ":" + condition, Spell: srd521.HypnoticPatternSpell, CasterID: pc.ID, TargetID: t.ID, InstanceID: instance.ID, Source: instance.Source, DamageEnds: true, Concentration: true}, srd521.EncounterRoundsPerMinute)
		given = append(given, condition)
	}
	if len(given) == 1 {
		return ": it has the Charmed condition and a Speed of 0 while you concentrate, up to 1 minute, but is immune to the Incapacitated condition; the spell ends on it if it takes any damage or someone else uses an action to shake it", nil
	}
	return ": it " + hypnoticLine, nil
}

// shakeHypnotized is the action another creature uses to shake a creature out
// of Hypnotic Pattern's stupor: the nearest hypnotized foe within 5 feet of the
// player. It spends the Action the cast of the shake option costs.
func shakeHypnotized(encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	if !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	near := encounter.HypnotizedWithin(5)
	if len(near) == 0 {
		return ErrActionRefresh
	}
	target := near[0]
	if len(encounter.EndHypnotic(target)) == 0 {
		return ErrActionRefresh
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.String(), Target: actorName(encounter, target), Outcome: "is shaken out of its stupor: Hypnotic Pattern ends on it"})
	return nil
}

// applyFear rolls the Wisdom save of each ruled creature in the Cone. One that
// fails drops what it holds and has the Frightened condition while the caster
// concentrates; on each of its turns it must Dash away from the caster, and at
// the end of a turn spent out of the caster's sight it saves again. beasts says
// the item it is cast from affects only Beasts.
func applyFear(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, beasts bool, dice srd521.Dice) error {
	cast := request.ActionID.String()
	for _, t := range ruled.Creatures {
		if beasts && game.ChannelCreatureType(encounter, t.ID) != "beast" {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "is no Beast: no effect"})
			continue
		}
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
			outcome += ": it " + fearLine + " (no turn order is tracked for it here)"
		default:
			instance := srd521.ConditionInstance{ID: srd521.FearSpell + ":" + cast, Condition: srd521.ConditionFrightened, Source: srd521.FearSource, Creator: pc.ID.String()}
			applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
			if err != nil {
				return err
			}
			if !applied.Applied {
				outcome += ": it is immune to the Frightened condition"
				break
			}
			encounter.AddTurnEffect(combat.TurnEffect{ID: cast, Kind: combat.TurnEffectFear, Spell: srd521.FearSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnBoth, Ability: area.Ability, DC: dc, Choice: instance.ID, Concentration: true}, srd521.EncounterRoundsPerMinute)
			outcome += ": it drops what it holds (Edda tracks no object an NPC holds) and " + fearFrighten
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// fearTurn is Fear on the active creature: at the start of its turn it must
// Dash away from the caster (the turn plays it, see commandedTurn); at the end
// of a turn it ends where the caster can't see it, it saves again.
func (r *emanationRun) fearTurn(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect, at string) error {
	a := encounterActor(encounter, t.TargetID)
	if a == nil || !fearHolds(a, t) {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		return nil
	}
	name := a.Name
	if at == combat.TurnStart {
		encounter.Budget.Commanded = srd521.FearCommand
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s is frightened of you and must take the Dash action and move away from you on this turn.", name))
		return nil
	}
	seen, known := encounter.Sees(t.TargetID.String(), t.CasterID.String())
	if !known || seen {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, t.CasterID, caster.Location, t.TargetID, t.Ability, "none", t.DC, encounter)
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnEnd, SourceIDs: []string{srd521.SourceID(t.Spell)}}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	if receipt.Success {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = fmt.Sprintf("%s ends its turn without line of sight to you and succeeds on the Wisdom save: Fear ends on it.", name)
	} else {
		receipt.Reason = fmt.Sprintf("%s ends its turn without line of sight to you and fails the Wisdom save; Fear holds.", name)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// fearHolds reports a creature still Frightened by this cast of Fear, or by a mace that
// makes it flee.
func fearHolds(a *combat.EncounterActor, t combat.TurnEffect) bool {
	for _, i := range a.Instances {
		if i.ID == t.Choice && i.Source == srd521.SourceID(t.Spell) {
			return true
		}
	}
	return false
}

// confirmSlow rolls each chosen creature's Wisdom save. One that fails has its
// Speed halved, takes a -2 penalty to Armor Class and Dexterity saving throws,
// can't take Reactions and can make only one attack with its Attack action,
// while the caster concentrates, up to 1 minute; it saves again at the end of
// each of its turns, a success ending the spell on it. Only the encounter's foes
// are offered: an NPC takes no Bonus Action or spell, so the one-action limit
// and the Somatic spell failure have nothing to act on.
func confirmSlow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) || len(targets) < 1 || len(targets) > srd521.SlowTargets {
		return ErrActionRefresh
	}
	cast := request.ActionID.String()
	for _, t := range targets {
		a := encounterActor(encounter, t.ID)
		if t.Kind != "creature" || a == nil || a.Player || a.Ally {
			return ErrActionRefresh
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "wisdom", "none", dc, encounter)
		if err != nil || saver.Defense == nil {
			return cmpErr(err)
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		outcome := saveWord(saved, "wisdom") + ": no effect"
		if !saved {
			encounter.AddTurnEffect(combat.TurnEffect{ID: cast, Kind: combat.TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnEnd, Ability: "wisdom", DC: dc, Concentration: true}, srd521.EncounterRoundsPerMinute)
			outcome = saveWord(false, "wisdom") + ": it takes a -2 penalty to Armor Class and Dexterity saving throws, can't take Reactions and can make only one attack with its Attack action while you concentrate, up to 1 minute"
			if a.FreeMovement {
				outcome += "; magic can't reduce its Speed"
			} else {
				a.SlowSpell = true
				outcome += "; its Speed is halved"
			}
			outcome += ". It saves again at the end of each of its turns, a success ending the spell on it"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}
