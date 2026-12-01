package engine

import (
	"context"
	"fmt"
	"strconv"
	"strings"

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
	entry := request.Intent.EntryID
	choice, ok := srd521.ParseUnarmedEntry(entry)
	if !ok || (choice.MartialArts || choice.Dexterity || choice.Bonus) && !srd521.HasFeature(sheet, srd521.FeatureMartialArts) {
		return nil, ErrActionRefresh
	}
	option := choice.Option
	r := &srd521.UnarmedReceipt{RulesVersion: "srd-5.2.1", Kind: "unarmed-strike", Option: entry, TargetID: target.ID.String(), Target: target.Name, SourceIDs: []string{srd521.UnarmedSource}}
	raging := encounter.RageOf(pc.ID) != nil
	if err := encounter.PlayerAttackRoll(option == srd521.UnarmedDamage, choice.Reckless); err != nil {
		return nil, ErrActionRefresh
	}
	if option == srd521.UnarmedDamage {
		if choice.Reckless && srd521.RecklessReason(sheet, false) != "" {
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
		if choice.Brutal != "" {
			// Brutal Strike forgoes every Advantage on a roll without
			// Disadvantage.
			if srd521.BrutalStrikeReason(sheet, choice.Brutal, encounter.PlayerReckless(), facts.Disadvantage) != "" {
				return nil, ErrActionRefresh
			}
			facts.Advantage = nil
		}
		attack, err := srd521.ResolveUnarmedStrike(sheet, ac, facts, entry, dice)
		if err != nil {
			return nil, err
		}
		attack.SourceIDs = append(attack.SourceIDs, conditionSources...)
		if raging && !choice.Dexterity {
			srd521.ApplyRageDamage(sheet, attack)
		}
		if choice.Brutal != "" {
			if err := srd521.ApplyBrutalStrike(attack, choice.Brutal, dice); err != nil {
				return nil, err
			}
		}
		own := encounter.Active().ID == pc.ID
		if srd521.FrenzyApplies(sheet, attack, raging, encounter.PlayerReckless(), own, !encounter.Budget.FrenzyDealt, choice.Ability()) {
			if err := srd521.ApplyFrenzy(sheet, attack, dice); err != nil {
				return nil, err
			}
			encounter.Budget.FrenzyDealt = true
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
		if b := attack.BrutalStrike; b != nil {
			r.Effect += fmt.Sprintf(" Brutal Strike adds %d (%s) and applies %s.", b.Damage, joinFaces(b.Dice), srd521.BrutalEffectNames[b.Effect])
		} else if choice.Brutal != "" {
			r.Effect += " Brutal Strike missed: no extra damage and no effect."
		}
		if f := attack.Frenzy; f != nil {
			r.Effect += fmt.Sprintf(" Frenzy adds %d (%s).", f.Damage, joinFaces(f.Dice))
		}
		if choice.Bonus {
			r.Effect += " It took your Bonus Action."
		}
		if choice.Reckless {
			r.Effect += " You attack recklessly: until your next turn starts, your Strength attack rolls and attack rolls against you have Advantage."
		}
		if note := attack.RollNote(); note != "" {
			r.Effect += " " + note
		}
		r.Effect += srd521.ResistanceNote(attack.Resistance)
		encounter.SetHP(target.ID, hp)
		if b := attack.BrutalStrike; b != nil && encounter.Status == "active" {
			note, err := applyBrutalEffect(encounter, pc.ID, target.ID, choice)
			if err != nil {
				return nil, err
			}
			b.FollowFeet = choice.Follow
			r.Effect += " " + note
		}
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
	r.DC = srd521.UnarmedDC(sheet, choice.Ability())
	if r.Save, err = srd521.ResolveTargetSave(saves, foe.Conditions, bless, r.DC, dice); err != nil {
		return nil, err
	}
	r.Applied = r.Save.Outcome == "failure"
	name := map[string]string{srd521.UnarmedGrapple: "Grapple", srd521.UnarmedShovePush: "Shove", srd521.UnarmedShoveProne: "Shove"}[option]
	if choice.Bonus {
		name += ", Bonus Action"
	}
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

// spendKind is the encounter resource intent spends: a Martial Arts strike
// with "+bonus" spends the Bonus Action, not the Attack action.
func spendKind(intent game.ActionIntent) string {
	if c, ok := srd521.ParseUnarmedEntry(intent.EntryID); intent.Kind == combat.EncounterUnarmed && ok && c.Bonus {
		return combat.EncounterBonusUnarmed
	}
	return intent.Kind
}

// applyBrutalEffect applies a hit's Brutal Strike effect: Forceful Blow pushes
// the target 15 feet and may move the player toward it; Hamstring Blow takes 15
// feet of its Speed until the player's next turn starts. The level 13 effects
// are recorded only.
func applyBrutalEffect(encounter *combat.Encounter, player, target uuid.UUID, choice srd521.UnarmedChoice) (string, error) {
	switch choice.Brutal {
	case srd521.BrutalForcefulBlow:
		if err := encounter.ForcefulPush(srd521.ForcefulBlowFeet); err != nil {
			return "", ErrActionRefresh
		}
		note := fmt.Sprintf("Forceful Blow pushes it 15 feet away; the distance is now %d feet.", *encounter.Space.DistanceFeet)
		if choice.Follow > 0 {
			if err := encounter.FreeMove(combat.EncounterApproach, choice.Follow, "Forceful Blow's follow"); err != nil {
				return "", ErrActionRefresh
			}
			note += fmt.Sprintf(" You follow %d feet without provoking Opportunity Attacks; the distance is now %d feet.", choice.Follow, *encounter.Space.DistanceFeet)
		}
		return note, nil
	case srd521.BrutalHamstringBlow:
		encounter.Hamstring(target, player)
		return "Hamstring Blow: its Speed drops by 15 feet until the start of your next turn.", nil
	}
	return srd521.BrutalEffectNames[choice.Brutal] + " is recorded but not applied yet.", nil
}

// joinFaces lists dice faces as "3 + 5".
func joinFaces(faces []int) string {
	out := make([]string, len(faces))
	for i, f := range faces {
		out[i] = strconv.Itoa(f)
	}
	return strings.Join(out, " + ")
}
