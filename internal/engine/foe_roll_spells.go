package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmFoeRoll rolls each chosen creature's save against Bane, Ray of
// Enfeeblement, Hideous Laughter, Bestow Curse or Irresistible Dance and leaves the spell's turn effect on it
// (combat.TurnEffect), bound to the caster's Concentration for up to 1 minute.
func confirmFoeRoll(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, spell srd521.CohortSpell, choice string, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	ability := srd521.FoeRollSave(spell.ID)
	cast := request.ActionID.String()
	for _, t := range targets {
		actor := encounterActor(encounter, t.ID)
		if t.Kind != "creature" || actor == nil || t.Defense == nil || (spell.ID == srd521.IrresistibleDanceSpell && (actor.Player || actor.Ally || actor.HP <= 0)) {
			return ErrActionRefresh
		}
		// In a multi-foe encounter the condition owner's immunity comes from
		// the selected foe's pinned profile, never that of a different focus.
		if spell.ID == srd521.IrresistibleDanceSpell && encounter.Multi() {
			if err := encounter.FocusOn(t.ID); err != nil {
				return ErrActionRefresh
			}
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, ability, "none", dc, encounter)
		if err != nil || saver.Defense == nil {
			return cmpErr(err)
		}
		ok, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		outcome := saveWord(ok, ability)
		effect := combat.TurnEffect{ID: cast, Spell: spell.ID, CasterID: pc.ID, TargetID: t.ID, Concentration: true}
		switch {
		case spell.ID == srd521.BaneSpell && ok:
			outcome += ": no effect"
		case spell.ID == srd521.BaneSpell:
			effect.Kind = combat.TurnEffectBane
			encounter.AddTurnEffect(effect, srd521.EncounterRoundsPerMinute)
			outcome += ": it subtracts 1d4 from each attack roll and saving throw it makes while you concentrate, up to 1 minute"
		case spell.ID == srd521.RayOfEnfeeblementSpell && ok:
			// Only its next attack roll before the start of the caster's next
			// turn: the record runs out as that turn starts.
			effect.Kind, effect.Concentration = combat.TurnEffectEnfeebledNext, false
			encounter.AddTurnEffect(effect, 1)
			outcome += ": the next attack roll it makes before the start of your next turn has Disadvantage"
		case spell.ID == srd521.RayOfEnfeeblementSpell:
			effect.Kind, effect.At, effect.Ability, effect.DC = combat.TurnEffectEnfeebled, combat.TurnEnd, "constitution", dc
			encounter.AddTurnEffect(effect, srd521.EncounterRoundsPerMinute)
			outcome += ": it has Disadvantage on Strength-based D20 Tests and subtracts 1d8 from all its damage rolls while you concentrate, up to 1 minute; at the end of each of its turns it saves again, a success ending the spell"
		case spell.ID == srd521.BestowCurseSpell && ok:
			outcome += ": no effect"
		case spell.ID == srd521.BestowCurseSpell:
			note, rounds, err := bestowCurse(&effect, choice, r.SlotLevel, dc)
			if err != nil {
				return err
			}
			encounter.AddTurnEffect(effect, rounds)
			outcome += note
		case spell.ID == srd521.IrresistibleDanceSpell && ok:
			encounter.AddDance(t.ID, pc.ID, cast)
			outcome += ": it dances comically until the end of its next turn and must spend all its movement dancing in place"
		case spell.ID == srd521.IrresistibleDanceSpell:
			instance := srd521.ConditionInstance{ID: "irresistible-dance:" + cast, Condition: srd521.ConditionCharmed, Source: srd521.SourceID(spell.ID), Creator: pc.ID.String()}
			applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
			if err != nil {
				return err
			}
			if !applied.Applied {
				outcome += ": it is immune to the Charmed condition"
				break
			}
			effect.Kind, effect.Ability, effect.DC, effect.Choice = combat.TurnEffectDanceFailure, "wisdom", dc, instance.ID
			encounter.AddTurnEffect(effect, srd521.EncounterRoundsPerMinute)
			outcome += ": while Charmed, it dances in place, has Disadvantage on Dexterity saving throws and attack rolls, and other creatures have Advantage on attacks against it. On each of its turns it can spend its action to repeat the Wisdom save, ending the spell on itself on success"
		case ok:
			outcome += ": it doesn't laugh"
		default:
			instance := srd521.LaughterInstance(cast)
			applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
			if err != nil {
				return err
			}
			if !applied.Applied {
				outcome += ": it is immune to the Incapacitated condition"
				break
			}
			effect.Kind, effect.At, effect.Ability, effect.DC, effect.Choice = combat.TurnEffectLaughter, combat.TurnEnd, "wisdom", dc, instance.ID
			if a := encounterActor(encounter, t.ID); !a.Prone {
				a.Prone, effect.Amount = true, 1
			}
			encounter.AddTurnEffect(effect, srd521.EncounterRoundsPerMinute)
			outcome += ": it has the Prone and Incapacitated conditions while you concentrate, up to 1 minute, and laughs if it can; it can't end Prone on itself. It saves again at the end of each of its turns and, with Advantage, each time it takes damage; a success ends the spell on it"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// foeRollRepeat is Ray of Enfeeblement's or Hideous Laughter's save at the end
// of the target's turn, or Hideous Laughter's save after damage, with
// Advantage. A success ends the spell on it.
func (r *emanationRun) foeRollRepeat(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect, damaged bool) error {
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, t.CasterID, caster.Location, t.TargetID, t.Ability, "none", t.DC, encounter)
	if err != nil {
		return err
	}
	saver.Save.Advantage = saver.Save.Advantage || damaged
	name := actorName(encounter, t.TargetID)
	trigger := srd521.ZoneTurnEnd
	if damaged {
		trigger = "damage"
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: trigger, SourceIDs: []string{srd521.SourceID(t.Spell)}}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	label, ability := "Ray of Enfeeblement", "Constitution"
	switch t.Kind {
	case combat.TurnEffectLaughter:
		label, ability = "Hideous Laughter", "Wisdom"
	case combat.TurnEffectSlow:
		label, ability = "Slow", "Wisdom"
	}
	when := "the repeated"
	if damaged {
		when = "the damage's repeated"
	}
	encounter.ClearLaughterDamaged(t.ID, t.TargetID)
	if receipt.Success {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = fmt.Sprintf("%s succeeds on %s %s save: %s ends on it.", name, when, ability, label)
	} else {
		receipt.Reason = fmt.Sprintf("%s fails %s %s save; %s holds.", name, when, ability, label)
	}
	if damaged {
		receipt.Reason = fmt.Sprintf("Taking damage, %s saves with Advantage. %s", name, receipt.Reason)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// laughterDamageSaves resolves the saves Hideous Laughter's targets owe for
// the damage they took since the engine last settled.
func (r *emanationRun) laughterDamageSaves(ctx context.Context, encounter *combat.Encounter) error {
	for _, t := range encounter.LaughterDamaged() {
		if !activeEncounter(encounter) {
			return nil
		}
		if a := encounterActor(encounter, t.TargetID); a == nil || a.HP <= 0 {
			encounter.EndTurnEffect(t.ID, t.TargetID)
			continue
		}
		if err := r.foeRollRepeat(ctx, encounter, t, true); err != nil {
			return err
		}
	}
	return nil
}

// confirmHellishRebuke casts Hellish Rebuke as the player's Reaction to the
// pending damaging hit: the slot through the shared cohort cast, then the
// attacker's Dexterity save against 2d10 Fire (1d10 more for each slot level
// above 1), half on a success. It returns the receipt, the narrative and the
// attack the creature's action resumes from.
func confirmHellishRebuke(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, now int, dice srd521.Dice) (*srd521.CohortCastReceipt, string, int, error) {
	if !activeEncounter(encounter) || !encounter.DamagedPending() || sheet == nil {
		return nil, "", 0, ErrActionRefresh
	}
	pending := encounter.Reaction.Pending
	attacker, choice, slot := pending.TargetID, request.Intent.EntryID, request.Intent.SlotLevel
	if _, reason := game.RebukeSlot(pc.Stats, sheet, choice, slot); reason != "" {
		return nil, "", 0, ErrActionRefresh
	}
	if reason, err := game.RebukeTargetReason(ctx, tx, campaignID, pc, encounter, attacker, true); err != nil || reason != "" {
		return nil, "", 0, cmpErr(err)
	}
	if encounter.SpendRebuke() != nil {
		return nil, "", 0, ErrActionRefresh
	}
	next := pending.Damaged.Index
	encounter.Reaction.Pending = nil
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, "", 0, err
	}
	entry, spent := srd521.HellishRebukeSpell, fmt.Sprintf("level %d slot", slot)
	if choice != "" {
		entry, spent = entry+":"+choice, "no slot"
	}
	srd521.InitiateCastSheet(sheet, &envelope.Build, entry)
	r, err := srd521.BeginCohortCast(&envelope.Build, sheet, entry, slot, request.ActionID.String(), now)
	if err != nil {
		return nil, "", 0, ErrActionRefresh
	}
	if err := srd521.RecallSpellSlot(&envelope.Build, sheet, r, dice); err != nil {
		return nil, "", 0, err
	}
	if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
		return nil, "", 0, err
	}
	dc := srd521.SpellSaveDC(sheet)
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, attacker, "dexterity", "none", dc, encounter)
	if err != nil {
		return nil, "", 0, err
	}
	ok, err := saver.Save.Resolve(dice)
	if err != nil {
		return nil, "", 0, err
	}
	rolls, total, err := srd521.RollHellishRebuke(slot, dice)
	if err != nil {
		return nil, "", 0, ErrActionRefresh
	}
	r.Dice, r.Total = rolls, total
	amount := total
	if ok {
		amount = total / 2
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, attacker, srd521.DamagePart{Type: "fire", Amount: amount}, encounter)
	if err != nil {
		return nil, "", 0, err
	}
	encounter.SetHP(attacker, hp)
	name := actorName(encounter, attacker)
	outcome := fmt.Sprintf("%s: takes %d fire damage", saveWord(ok, "dexterity"), taken) + srd521.ResistanceNote(resisted)
	r.Results = append(r.Results, srd521.CohortResult{TargetID: attacker.String(), Target: name, Outcome: outcome})
	r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/combat/reactions")
	text := fmt.Sprintf("Hellish Rebuke (%s, Reaction): %s %s (%s).", spent, name, outcome, joinFaces(rolls))
	return r, text, next, nil
}

// bestowCurse fills in the turn effect of a failed Bestow Curse save and words
// what the curse does, for as many rounds as the slot's duration lasts. A slot
// of level 5 or higher needs no Concentration (the effect isn't tied to it) and
// lasts 8 hours, 24 hours or until dispelled, far longer than an encounter, so
// the curse stays on the creature to the end of the encounter, which is as long
// as Edda holds an effect.
func bestowCurse(effect *combat.TurnEffect, choice string, slot, dc int) (string, int, error) {
	seconds, forever := srd521.BestowCurseDuration(slot)
	kind, ability, ok := srd521.BestowCurseChoice(choice)
	if (seconds == 0 && !forever) || !ok {
		return "", 0, ErrActionRefresh
	}
	effect.Kind, effect.Choice = combat.TurnEffectBestowCurse, choice
	effect.Concentration = srd521.BestowCurseSeconds(slot) > 0
	rounds := seconds / 6
	if forever {
		rounds = bestowCurseForeverRounds
	}
	until := bestowCurseSpan(slot)
	switch kind {
	case "ability":
		return ": it is cursed, with Disadvantage on " + ability + " ability checks and saving throws" + until, rounds, nil
	case srd521.BestowCurseAttack:
		return ": it is cursed, with Disadvantage on attack rolls against you" + until, rounds, nil
	case srd521.BestowCurseDodge:
		effect.At, effect.Ability, effect.DC = combat.TurnStart, "wisdom", dc
		return ": it is cursed: at the start of each of its turns it makes a Wisdom saving throw or takes the Dodge action on that turn" + until, rounds, nil
	}
	return ": it is cursed: when you deal damage to it with an attack roll it takes 1d8 more Necrotic damage" + until, rounds, nil
}

// bestowCurseForeverRounds stands for a curse that lasts until dispelled (a
// level 9 slot): ten days of rounds, more than any encounter lasts.
const bestowCurseForeverRounds = 10 * 24 * 600

// bestowCurseSpan words how long the curse lasts with slot.
func bestowCurseSpan(slot int) string {
	switch slot {
	case 3:
		return " while you concentrate, up to 1 minute"
	case 4:
		return " while you concentrate, up to 10 minutes"
	case 5, 6:
		return " for 8 hours with no Concentration (it lasts to the end of this encounter, the longest Edda holds an effect)"
	case 7, 8:
		return " for 24 hours with no Concentration (it lasts to the end of this encounter, the longest Edda holds an effect)"
	}
	return " until dispelled, with no Concentration (it lasts to the end of this encounter, the longest Edda holds an effect; nothing dispels it yet)"
}
