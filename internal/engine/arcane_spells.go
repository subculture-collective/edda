package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func isAfflictionSpell(id string) bool {
	_, ok := srd521.AfflictionByID(id)
	return ok
}

// confirmSpellAttacks resolves a spell attack cast. A Chromatic Orb names its
// targets in order: after a hit whose damage dice show a repeated number the
// orb leaps to the next one, with its own attack and damage roll. Any other
// spell attack has one target.
func confirmSpellAttacks(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Spell.ID == srd521.ScorchingRaySpell || plan.Spell.ID == srd521.EldritchBlastSpell {
		return confirmRays(ctx, tx, campaignID, pc, sheet, plan, targets, encounter, request, r, dice)
	}
	if plan.Spell.ID != srd521.ChromaticOrbSpell {
		if _, err := confirmSpellAttack(ctx, tx, campaignID, pc, sheet, plan, targets[0], encounter, request, r, dice); err != nil {
			return err
		}
		if plan.Whip != nil {
			now, err := game.ReadSpellClock(ctx, tx, campaignID)
			if err != nil {
				return err
			}
			return game.LashedAt(ctx, tx, campaignID, pc.ID, now, plan.Whip, targets[0].ID)
		}
		if _, strikes := srd521.StrikerOf(plan.Spell.ID); !strikes {
			return nil
		}
		return placeStriker(ctx, tx, campaignID, pc, targets[0], encounter, r)
	}
	for i, t := range targets {
		if t.Shut {
			break // The orb hits nobody and leaps no further.
		}
		t.Leap = i > 0
		rolled, err := confirmSpellAttack(ctx, tx, campaignID, pc, sheet, plan, t, encounter, request, r, dice)
		if err != nil {
			return err
		}
		next := i + 1
		leaps := srd521.ChromaticBounces(rolled)
		switch {
		case next < len(targets) && !leaps:
			r.Results = append(r.Results, srd521.CohortResult{Target: "Chromatic Orb", Outcome: "the orb does not leap: it needs a hit whose damage dice show the same number twice"})
			return nil
		case next == len(targets) && leaps && len(targets) < srd521.ChromaticTargets(r.SlotLevel):
			r.Results = append(r.Results, srd521.CohortResult{Target: "Chromatic Orb", Outcome: "the orb could leap, but you named no further creature"})
		case next < len(targets):
			r.Results = append(r.Results, srd521.CohortResult{Target: "Chromatic Orb", Outcome: "two damage dice match: the orb leaps to " + targets[next].Name + " with a new attack roll"})
		}
	}
	return nil
}

// confirmChainLightning rolls 10d8 Lightning once and each chosen creature's
// Dexterity save. The first creature and the others a ruled 30 feet from it are
// validated when the targets are selected.
func confirmChainLightning(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	spell, _ := srd521.CohortSpellByID(srd521.ChainLightningSpell)
	roll, err := srd521.ChainDamage(spell, r.SlotLevel, dice)
	if err != nil {
		return err
	}
	r.Dice, r.Total = roll.Dice, roll.Total
	for _, t := range targets {
		if t.Kind == "object" && t.Object != nil {
			// An object has no Dexterity score, so it fails the save without a
			// roll (PDF p. 187) and takes the whole roll.
			harm, err := damageObject(ctx, tx, campaignID, t, []srd521.DamagePart{{Type: roll.Type, Amount: srd521.ChainSave(roll.Total, false)}}, encounter, r.TimeAfter)
			if err != nil {
				return err
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "has no Dexterity score and fails the save without a roll: " + harm.Outcome})
			continue
		}
		if t.Kind != "creature" {
			return ErrActionRefresh
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "dexterity", "none", dc, encounter)
		if err != nil {
			return err
		}
		ok, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		amount := srd521.ChainSave(roll.Total, ok)
		h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, saver.Character, []srd521.DamagePart{{Type: roll.Type, Amount: amount}}, "chain-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return err
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("%s: takes %d lightning damage", saveWord(ok, "dexterity"), h.Taken) + h.Note, HPBefore: h.HPBefore, HPAfter: h.HPAfter})
	}
	return nil
}

// confirmAffliction rolls each chosen creature's save. A creature that fails
// gets the spell's source-bound condition through the shared adapter, and the
// encounter records what ends it.
func confirmAffliction(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	spell, fight := plan.Spell, activeEncounter(encounter)
	if !fight && !srd521.AfflictsOutside(spell.ID) {
		return ErrActionRefresh
	}
	a, _ := srd521.AfflictionByID(spell.ID)
	holds := heldGrip(plan, pc.ID, request.ActionID, r.SlotLevel, dc, r.TimeAfter)
	instance, ok := srd521.AfflictionInstance(spell.ID, plan.Choice, request.ActionID.String(), pc.ID.String())
	// Maze and three of Imprisonment's prisons take a creature away without giving
	// it a condition, and Phantasmal Force only deceives it.
	if !ok && spell.ID != srd521.MazeSpell && spell.ID != srd521.PhantasmalForceSpell && !srd521.PrisonHides(plan.Choice) {
		return ErrActionRefresh
	}
	// What the caster sees when the spell doesn't take hold.
	missed := ": no effect"
	if srd521.IsHoldSpell(spell.ID) {
		missed = ": it is not held"
	}
	span := srd521.AfflictionSeconds(spell.ID, r.SlotLevel)
	if a.Concentration && r.After != nil {
		// Extended Spell doubles it.
		span = r.After.ExpiresAt - r.After.StartedAt
	}
	took := false
	for _, t := range targets {
		if t.Kind != "creature" || fight && encounterActor(encounter, t.ID) == nil || t.Defense == nil {
			return ErrActionRefresh
		}
		heightened := plan.Metamagic.Names("heightened-spell", t.ID)
		if heightened {
			r.SourceIDs = append(r.SourceIDs, srd521.HeightenedSpellSource)
		}
		say := func(outcome string) {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome, Heightened: heightened})
		}
		if a.Humanoid || a.Beast {
			stated := t.Defense.Humanoid
			if a.Beast {
				stated = t.Defense.Beast
			}
			switch srd521.StatedValidity(stated) {
			case srd521.TargetUnverified:
				return ErrActionRefresh
			case srd521.TargetInvalid:
				// The slot stays spent and the creature appears to save.
				say(srd521.InvalidTargetOutcome(saveWord(true, a.Ability)+missed, true))
				continue
			}
		}
		if a.Spares > 0 {
			still, err := spared(ctx, tx, campaignID, t.ID, spell.ID, r.TimeAfter)
			if err != nil {
				return err
			}
			if still {
				say("is still immune to it: no effect")
				continue
			}
		}
		saved, noSave := false, a.NoSave
		construct, sleepless := false, false
		if a.ConstructSucceeds {
			// A Construct passes without rolling; a creature that doesn't state
			// whether it is one is not offered, so an unstated one is refused here.
			if t.Defense.Construct == nil {
				return ErrActionRefresh
			}
			construct = *t.Defense.Construct
		}
		if !noSave {
			saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, a.Ability, "none", dc, encounter)
			if err != nil || saver.Defense == nil {
				return cmpErr(err)
			}
			if srd521.IsItemStrike(spell.ID) {
				saver.notSpell()
			}
			// The target saves with Advantage while the caster or its allies are
			// fighting it, which an active encounter means.
			saver.Save.Advantage = saver.Save.Advantage || fight && (a.DamageEnds && !a.PlainSave || a.FightAdvantage)
			saver.Save.Disadvantage = saver.Save.Disadvantage || heightened
			sleepless = spell.ID == srd521.SleepSpell && (!t.Defense.Sleeps || !saver.Defense.Sleeps || saver.Defense.ExhaustionImmune)
			saver.Save.AutoSucceed = saver.Save.AutoSucceed || construct || sleepless
			if saved, err = saver.Save.Resolve(dice); err != nil {
				return err
			}
		}
		if saved {
			outcome := saveWord(true, a.Ability) + missed
			if spell.ID == srd521.ImprisonmentSpell {
				if err := escapePrison(ctx, tx, campaignID, t.ID, r.TimeAfter); err != nil {
					return err
				}
				outcome += ", and the spell can't affect it for the next 24 hours"
			}
			if a.Spares > 0 {
				if err := spare(ctx, tx, campaignID, t.ID, spell.ID, r.TimeAfter+a.Spares); err != nil {
					return err
				}
				outcome += sparedLine(a.Spares)
			}
			if construct {
				outcome = "is a Construct and succeeds on the " + abilityLabel(a.Ability) + " save without rolling"
			}
			if sleepless {
				outcome = "doesn't sleep or is immune to Exhaustion and succeeds automatically"
			}
			if a.SlowOnSave {
				encounter.Slow(t.ID, pc.ID, powerWordStunSlowFeet)
				outcome = strings.TrimSuffix(outcome, missed) + ": it is not restrained, but its Speed is 0 until the start of your next turn"
			}
			say(outcome)
			continue
		}
		// Power Word Stun stuns a creature of 150 Hit Points or fewer; a
		// stronger one only has its Speed reduced to 0 until the caster's next turn.
		if spell.ID == srd521.PowerWordStunSpell && !srd521.PowerWordStunStuns(t.HP) {
			if fight {
				encounter.Slow(t.ID, pc.ID, powerWordStunSlowFeet)
			}
			say("needs no saving throw: it is not Stunned, but its Speed is 0 until the start of your next turn")
			continue
		}
		outcome := "needs no saving throw"
		if !noSave {
			outcome = saveWord(false, a.Ability)
		}
		one := game.HeldOne{ID: t.ID, Name: t.Name, Save: t.Defense.Wisdom, Heightened: heightened}
		if srd521.PhantasmHurts(holds.Choice) {
			harm, err := phantasmStrikes(ctx, tx, campaignID, t.ID, encounter, request.ActionID.String(), dice)
			if err != nil {
				return err
			}
			r.Dice, r.Total = harm.rolls, harm.total
			outcome += fmt.Sprintf(" and takes %d psychic damage%s", harm.Taken, harm.Note)
			if harm.Killed || fight && !activeEncounter(encounter) {
				say(outcome + ": it falls")
				continue
			}
		}
		if !fight {
			condition := srd521.AfflictionCondition(spell.ID, plan.Choice)
			immune, err := game.ConditionImmune(ctx, tx, campaignID, t.ID, condition)
			if err != nil {
				return err
			}
			switch {
			case immune:
				outcome += ": it is immune to the " + abilityLabel(condition) + " condition"
			case spell.ID == srd521.ModifyMemorySpell:
				// Nothing interrupts the caster, who describes the memory at once.
				if err := modifyMemory(ctx, tx, campaignID, t.ID, pc.ID, holds.StoryMagic, r.TimeAfter); err != nil {
					return err
				}
				outcome += ": it " + srd521.AlteredMemory{Choice: plan.Choice, What: holds.What}.Line()
			case spell.ID == srd521.WonderStone:
				// Nobody's turns are tracked here, so the second save is made at once.
				if one.Until, err = holds.repeats(ctx, tx, campaignID, pc.CurrentLocationID, one, a.Ability, srd521.SaveSeconds, dice); err != nil {
					return err
				}
				spared, err := game.ConditionImmune(ctx, tx, campaignID, t.ID, srd521.ConditionPetrified)
				if err != nil {
					return err
				}
				if one.Until > 0 || spared {
					outcome += ": it is Restrained and begins to turn to stone, but a few seconds later it is free again"
					break
				}
				if err := persistPrismaticPetrified(ctx, tx, campaignID, t.ID, srd521.WonderPetrified(request.ActionID.String())); err != nil {
					return err
				}
				outcome += ": it is Restrained, fails its second save a few seconds later, and is Petrified until an effect such as Greater Restoration ends it"
			case spell.ID == srd521.SleepSpell:
				// Nobody's turns are tracked here, so the second save is made at once.
				if one.Until, err = holds.repeats(ctx, tx, campaignID, pc.CurrentLocationID, one, a.Ability, srd521.SaveSeconds, dice); err != nil {
					return err
				}
				if one.Until > 0 {
					outcome += ": it is Incapacitated for a few seconds, then succeeds on its second save, and Sleep ends on it"
					break
				}
				holds.Held, took = append(holds.Held, one), true
				outcome += ": it is Incapacitated, fails its second save a few seconds later and falls Unconscious (Prone) for the duration, until it takes damage or is shaken awake"
			default:
				if srd521.PrisonHides(plan.Choice) {
					if err := game.WithdrawImprisoned(ctx, tx, campaignID, t.ID); err != nil {
						return err
					}
				}
				if a.Repeat {
					if one.Until, err = holds.repeats(ctx, tx, campaignID, pc.CurrentLocationID, one, a.Ability, span, dice); err != nil {
						return err
					}
					if a.Spares > 0 && one.Until > 0 {
						if err := spare(ctx, tx, campaignID, t.ID, spell.ID, one.Until+a.Spares); err != nil {
							return err
						}
					}
				}
				holds.Held, took = append(holds.Held, one), true
				outcome += ": it " + srd521.AfflictionLine(spell.ID, holds.Choice)
			}
			say(outcome)
			continue
		}
		harm := &hurt{}
		if spell.ID == srd521.ContagionSpell {
			var err error
			if harm, err = contagionStrikes(ctx, tx, campaignID, t.ID, encounter, request, r, dice); err != nil {
				return err
			}
			outcome += fmt.Sprintf(" and takes %d necrotic damage%s", harm.Taken, harm.Note)
			if harm.Killed || !activeEncounter(encounter) {
				say(outcome + ": it falls")
				continue
			}
		}
		// Banishment moves the creature even when it can't be Incapacitated.
		sent, held := srd521.SendsAway(spell.ID), true
		if instance.Condition != "" {
			applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
			if err != nil {
				return err
			}
			held = applied.Applied
		}
		if !held && !sent {
			outcome += ": it is immune to the " + abilityLabel(instance.Condition) + " condition"
		} else {
			ability := ""
			if a.Repeat {
				ability = a.Ability
			}
			damageSave := ""
			if a.DamageSave {
				damageSave = a.Ability
			}
			record := combat.Affliction{CastID: request.ActionID.String(), Spell: spell.ID, CasterID: pc.ID, TargetID: t.ID, InstanceID: instance.ID, Source: a.Source, Ability: ability, DamageSave: damageSave, DC: dc, DamageEnds: a.DamageEnds, Concentration: a.Concentration, Heightened: heightened, Order: holds.Order, What: holds.What}
			if spell.ID == srd521.ContagionSpell || srd521.IsHeldSpell(spell.ID) {
				record.Choice = holds.Choice
			}
			if a.DamageSave {
				record.SaveModifier = one.Save
			}
			if a.Repeat && srd521.IsHeldSpell(spell.ID) {
				record.SaveModifier = repeatModifier(t.Defense, a.Ability)
			}
			record.Exile = spell.ID == srd521.BanishmentSpell && srd521.Extraplanar(creatureKind(encounter, t))
			encounter.StartAffliction(record, span/srd521.SaveSeconds)
			if sent {
				encounter.Banish(t.ID, record.CastID)
			}
			if a.Flees {
				encounter.AddTurnEffect(combat.TurnEffect{ID: record.CastID, Kind: combat.TurnEffectFear, Spell: spell.ID, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnStart, Choice: instance.ID}, span/srd521.SaveSeconds)
			}
			if spell.ID == srd521.ModifyMemorySpell {
				if err := stunByMemory(ctx, tx, campaignID, encounter, record, dice); err != nil {
					return err
				}
				holds.Held = append(holds.Held, one)
			}
			took = true
			outcome += ": it " + srd521.AfflictionLine(spell.ID, holds.Choice)
		}
		say(outcome)
	}
	plan.HoldsNobody = srd521.IsHeldSpell(spell.ID) && !took
	return holds.keep(ctx, tx, campaignID)
}

// stunByMemory gives a creature under Modify Memory its second condition. The
// record ends with the first one.
func stunByMemory(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, first combat.Affliction, dice srd521.Dice) error {
	second := first
	second.CastID += ":" + srd521.ConditionIncapacitated
	second.InstanceID += ":" + srd521.ConditionIncapacitated
	instance := srd521.ConditionInstance{ID: second.InstanceID, Condition: srd521.ConditionIncapacitated, Source: first.Source}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, first.TargetID, encounter, instance, dice)
	if err != nil || !applied.Applied {
		return err
	}
	encounter.StartAffliction(second, srd521.AfflictionSeconds(first.Spell, 0)/6)
	return nil
}

// applyAreaCondition gives each ruled creature that fails its save
// the Blinded condition until the end of the caster's next turn, as Ray of
// Sickness does for Poisoned. Outside an encounter no turn order ends it.
func applyAreaCondition(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, spellID string, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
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
			outcome += fmt.Sprintf(": it has the %s condition until the end of your next turn (no turn order is tracked for it here)", area.Condition)
		default:
			instance := srd521.ConditionInstance{ID: spellID + ":" + request.ActionID.String(), Condition: area.Condition, Source: area.Source}
			applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
			if err != nil {
				return err
			}
			if applied.Applied {
				encounter.AddTimed(combat.TimedCondition{HolderID: t.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: pc.ID, SkipApplied: true})
				outcome += fmt.Sprintf(": it has the %s condition until the end of your next turn", area.Condition)
			} else {
				outcome += fmt.Sprintf(": it is immune to the %s condition", area.Condition)
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// afflictionSpell is the spell that holds a creature: for a glyph, the one stored in it.
func afflictionSpell(a combat.Affliction) string {
	if a.Spell == srd521.GlyphSpell {
		return strings.TrimPrefix(a.Source, srd521.SourceID(""))
	}
	return a.Spell
}

// heldBy is what the spell that holds a creature is called.
func heldBy(a combat.Affliction) string {
	id := afflictionSpell(a)
	if s, ok := srd521.CohortSpellByID(id); ok {
		return s.Label
	}
	if id == srd521.RobeOfEyesID {
		return "the glare on the Robe of Eyes"
	}
	return id
}

// afflictionRepeat is an affected creature's save at the end of its turn. On a
// success the spell ends on it, and only its own instance goes.
func (r *emanationRun) afflictionRepeat(ctx context.Context, encounter *combat.Encounter, a combat.Affliction, damaged bool) error {
	if encounter.Quelled(a.TargetID) || encounter.Shuts(a.TargetID, a.Spell) {
		return nil // An Antimagic Field or a Spell Immunity suppresses the spell, and its saves with it.
	}
	// A spell a foe cast on the player lasts only while the foe concentrates:
	// it ends with the foe, or when the foe is Incapacitated.
	if a.FoeCast {
		if foe := encounterActor(encounter, a.CasterID); foe == nil || foe.HP <= 0 || foe.IsIncapacitated() {
			encounter.EndAffliction(a.TargetID, a.CastID)
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s can no longer concentrate: the spell ends on %s.", actorName(encounter, a.CasterID), actorName(encounter, a.TargetID)))
			return nil
		}
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	actor := encounterActor(encounter, a.TargetID)
	var saver *areaSaver
	if a.Source == srd521.QuasitScareSource && actor != nil && !actor.Player {
		// The action asked for no ruling on the creature: its stat block has the save.
		saver, err = statBlockSaver(ctx, r.tx, r.campaignID, a.CasterID, actor, a.Ability, a.DC, encounter)
	} else {
		saver, err = saverFor(ctx, r.tx, r.campaignID, a.CasterID, caster.Location, a.TargetID, a.Ability, "none", a.DC, encounter)
	}
	if err != nil {
		return err
	}
	if saver == nil {
		return ErrActionRefresh
	}
	strike := srd521.IsItemStrike(a.Spell)
	if a.Source == srd521.QuasitScareSource || a.Source == srd521.RobeOfEyesSource || strike {
		saver.notSpell()
	}
	if actor != nil {
		for _, instance := range actor.Instances {
			if instance.ID == a.InstanceID {
				saver.against(instance.Condition)
			}
		}
	}
	if a.Spell == srd521.ChokingDustID {
		(&choking{character: saver.Character, levels: a.Failures}).weakens(saver)
	}
	// Damage in a fight means the caster's side is still fighting the target.
	saver.Save.Advantage = saver.Save.Advantage || damaged
	saver.Save.Disadvantage = saver.Save.Disadvantage || a.Heightened
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	ok := save.Success
	name := actorName(encounter, a.TargetID)
	id, label := afflictionSpell(a), heldBy(a)
	// A creature's action, such as Scare, is its own source; a spell's is the
	// spell's record.
	source := srd521.SourceID(id)
	if a.Source == srd521.QuasitScareSource || a.Source == srd521.RobeOfEyesSource {
		source = a.Source
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: a.CastID, Spell: a.Spell, CreatureID: a.TargetID.String(), Creature: name, Trigger: "repeat", Success: ok, SourceIDs: []string{source}}
	if a.Spell == srd521.FleshToStoneSpell {
		return r.stoneRepeat(ctx, encounter, a, receipt, ok)
	}
	if a.Spell == srd521.WonderStone && !ok {
		receipt.Dice = save.Dice
		receipt.Reason = fmt.Sprintf("%s fails the repeated %s save%s.", name, abilityLabel(a.Ability), saver.from())
		r.areaSaves = append(r.areaSaves, receipt)
		return r.turnToStone(ctx, encounter, a, srd521.WonderPetrified(a.CastID), receipt, "the magic")
	}
	if a.Spell == srd521.ChokingDustID {
		receipt.Dice = save.Dice
		return r.chokeRepeat(ctx, encounter, a, receipt, saver, ok)
	}
	if a.Spell == srd521.ContagionSpell {
		r.contagionRepeat(encounter, a, receipt, saver, ok)
		return nil
	}
	if a.Spell == srd521.PrismaticSpraySpell || a.Spell == srd521.PrismaticWallSpell {
		receipt.Dice = save.Dice
		return r.prismaticIndigoRepeat(ctx, encounter, a, receipt, ok)
	}
	if a.Spell == srd521.GlyphSpell && !damaged {
		outcome, decided, err := r.wardRepeat(ctx, encounter, a, ok)
		if err != nil {
			return err
		}
		if decided {
			receipt.Dice, receipt.Reason = save.Dice, fmt.Sprintf("%s %s against %s%s%s.", name, strings.Replace(saveWord(ok, a.Ability), "the ", "the repeated ", 1), label, saver.from(), outcome)
			r.areaSaves = append(r.areaSaves, receipt)
			return nil
		}
	}
	if srd521.IsHoldSpell(id) {
		receipt.Dice = save.Dice
	}
	if damaged {
		receipt.Trigger = "damage"
		word := "fails the repeated %s save%s; %s holds."
		if ok {
			encounter.EndAffliction(a.TargetID, a.CastID)
			word = "succeeds on the repeated %s save%s: %s ends on it."
		}
		receipt.Reason = fmt.Sprintf("Taking damage, %s saves with Advantage. %s "+word, name, name, abilityLabel(a.Ability), saver.from(), label)
	} else if a.Spell == srd521.SleepSpell && !ok {
		if err := encounter.FallAsleep(a.TargetID, a.CastID); err != nil {
			return ErrActionRefresh
		}
		receipt.Reason = fmt.Sprintf("%s fails the repeated Wisdom save%s and falls Unconscious (Prone) for the duration, until it takes damage or is shaken awake.", name, saver.from())
	} else if ok {
		encounter.EndAffliction(a.TargetID, a.CastID)
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated %s save%s: %s ends on it.", name, abilityLabel(a.Ability), saver.from(), label)
		if hold, _ := srd521.AfflictionByID(a.Spell); hold.Spares > 0 {
			now, err := r.now(ctx, encounter)
			if err != nil {
				return err
			}
			if err := spare(ctx, r.tx, r.campaignID, a.TargetID, a.Spell, now+hold.Spares); err != nil {
				return err
			}
			receipt.Reason = strings.TrimSuffix(receipt.Reason, ".") + sparedLine(hold.Spares) + "."
		}
	} else {
		held := "the spell stays on it"
		if a.Source == srd521.QuasitScareSource || strike {
			held = label + " stays on it"
		}
		if srd521.IsHoldSpell(id) {
			held = "stays Paralyzed"
		}
		if a.Source == srd521.RobeOfEyesSource {
			held = "stays Blinded"
		}
		receipt.Reason = fmt.Sprintf("%s fails the repeated %s save%s and %s.", name, abilityLabel(a.Ability), saver.from(), held)
	}
	if a.Heightened {
		receipt.SourceIDs = append(receipt.SourceIDs, srd521.HeightenedSpellSource)
		receipt.Reason += " Heightened Spell imposed Disadvantage."
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// stoneRepeat counts one Flesh to Stone repeated save. Three successes end the
// spell on the creature; three failures turn it to stone: it gets the Petrified
// condition, through the shared adapter, for the rest of the spell.
func (r *emanationRun) stoneRepeat(ctx context.Context, encounter *combat.Encounter, a combat.Affliction, receipt *srd521.AreaSaveReceipt, ok bool) error {
	record, outcome := encounter.TallyStone(a.TargetID, a.CastID, ok)
	if record == nil {
		return nil
	}
	word := "fails"
	if ok {
		word = "succeeds on"
	}
	receipt.Reason = fmt.Sprintf("%s %s the repeated Constitution save (%d successes, %d failures).", receipt.Creature, word, record.Successes, record.Failures)
	switch outcome {
	case srd521.StoneEnds:
		encounter.EndAffliction(a.TargetID, a.CastID)
		receipt.Reason += " Flesh to Stone ends on it."
	case srd521.StonePetrifies:
		instance := srd521.FleshToStonePetrified(a.CastID)
		applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, a.TargetID, encounter, instance, r.dice)
		if err != nil {
			return err
		}
		if applied.Applied {
			encounter.Petrify(a.TargetID, a.CastID, instance.ID)
			receipt.Reason += " It turns to stone and is Petrified while the spell lasts; if you concentrate for the whole minute, it stays Petrified until an effect such as Greater Restoration ends it."
			receipt.SourceIDs = append(receipt.SourceIDs, applied.SourceIDs...)
		} else {
			encounter.EndAffliction(a.TargetID, a.CastID)
			receipt.Reason += " It is immune to the Petrified condition, and the spell ends on it."
		}
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// recordCharmEnded saves what a charmed creature knows once the charm ends: who
// charmed it. Only the creature holds it; no receipt names it.
func recordCharmEnded(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, ended []combat.Affliction) error {
	for _, a := range ended {
		// Only these two spells explicitly grant target-only awareness. A
		// Charmed condition by itself (e.g. Hypnotic Pattern) does not.
		if !(a.Spell == srd521.CharmPersonSpell && a.Source == srd521.CharmPersonSource ||
			a.Spell == srd521.CharmMonsterSpell && a.Source == srd521.CharmMonsterSource) {
			continue
		}
		raw, err := json.Marshal(srd521.CharmAwareness{CastID: a.CastID, CasterID: a.CasterID.String(), Spell: a.Spell})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.CharmAwareKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, a.TargetID, campaignID); err != nil {
			return err
		}
	}
	return nil
}

// afflictionDamageSaves resolves the saves owed for the damage afflicted
// creatures took since the engine last settled.
func (r *emanationRun) afflictionDamageSaves(ctx context.Context, encounter *combat.Encounter) error {
	for _, a := range encounter.TakeDamageSaves() {
		if !activeEncounter(encounter) {
			return nil
		}
		if actor := encounterActor(encounter, a.TargetID); actor == nil || actor.HP <= 0 {
			encounter.EndAffliction(a.TargetID, a.CastID)
			continue
		}
		a.Ability = a.DamageSave
		if err := r.afflictionRepeat(ctx, encounter, a, true); err != nil {
			return err
		}
	}
	return nil
}

// confirmDominateOrder records the command the caster gives the creature its
// Dominate spell charmed, or has it strike at once with both Reactions (#1048).
func confirmDominateOrder(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, caster uuid.UUID, choice string, targets []game.CohortTarget, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if !activeEncounter(encounter) || r.After == nil || len(targets) != 1 {
		return ErrActionRefresh
	}
	thrall := game.Dominated(encounter, caster, r.After.ID)
	if thrall == nil {
		return ErrActionRefresh
	}
	id, target := thrall.TargetID, targets[0]
	name := actorName(encounter, id)
	outcome := ""
	switch choice {
	case srd521.DominateApproach:
		outcome = name + " will come to you on its turn"
	case srd521.DominateAway:
		outcome = name + " will move away from you on its turn"
	case srd521.DominateHalt:
		outcome = name + " will stay where it is on its turn"
	case srd521.DominateAttack:
		thrall.OrderTarget = target.ID
		outcome = name + " will attack " + target.Name + " on its turn if it is still within its reach"
	case srd521.DominateReaction:
		creature := encounterActor(encounter, id)
		if creature == nil || creature.ReactionSpent || encounter.Reaction == nil || !encounter.Reaction.Available {
			return ErrActionRefresh
		}
		encounter.Reaction.Available, creature.ReactionSpent = false, true
		attacks, err := commandedStrike(ctx, tx, campaignID, encounter, nil, id, target.ID, dice)
		if err != nil {
			return err
		}
		if len(attacks) != 1 {
			return ErrActionRefresh
		}
		r.CommandedAttacks = attacks
		outcome = name + " strikes " + target.Name + " with its Reaction: " + attacks[0].Outcome
		if attacks[0].Outcome != "miss" {
			outcome += fmt.Sprintf(", %d %s damage", attacks[0].Damage, attacks[0].DamageType)
		}
	default:
		return ErrActionRefresh
	}
	if choice != srd521.DominateReaction {
		thrall.Order = choice
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	return nil
}
