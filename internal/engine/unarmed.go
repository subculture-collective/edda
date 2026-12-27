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
	if choice.Grab && (!srd521.HasFeat(sheet, srd521.FeatGrappler) || encounter.Active().ID != pc.ID || encounter.Budget.PunchAndGrab) {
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
		// strike makes one attack roll against the target and applies its
		// damage. A Flurry of Blows makes two, or three from Monk level 10.
		strike := func() (*srd521.AttackReceipt, string, error) {
			ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
			if err != nil {
				return nil, "", err
			}
			// Slow takes 2 off its Armor Class.
			ac -= encounter.ArmorPenalty(target.ID)
			facts, conditionSources, err := encounter.PlayerAttack()
			if err != nil {
				return nil, "", ErrActionRefresh
			}
			if facts.AttackerBless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
				return nil, "", err
			}
			facts.By = playerRoller(pc)
			encounter.RecklessAdvantage(&facts, &conditionSources, choice.Ability())
			preciseHunter(&facts, &conditionSources, sheet, target.ID, prepared.Clock)
			if encounter.Active().ID == pc.ID {
				encounter.NoteAttacked(target.ID)
			}
			if choice.Brutal != "" {
				// Brutal Strike forgoes every Advantage on a roll without
				// Disadvantage.
				conditionSources = append(conditionSources, sheet.HinderAttack(&facts, choice.Ability())...)
				if err := chooseBrutal(sheet, encounter, pc.ID, choice.BrutalEffects(), facts.Disadvantage); err != nil {
					return nil, "", err
				}
				facts.Advantage = nil
			}
			var attack *srd521.AttackReceipt
			if active := game.ActiveAlterSelf(pc.Stats, pc.ID, prepared.Clock); active != nil && srd521.AlterSelfDamageType(active.Choice) != "" {
				attack, err = srd521.ResolveAlterSelfUnarmed(sheet, ac, facts, active.Choice, dice)
			} else {
				attack, err = srd521.ResolveUnarmedStrike(sheet, ac, facts, entry, dice)
			}
			if err != nil {
				return nil, "", err
			}
			// An Advantage rider that lasts for one attack roll (a Stunning
			// Strike save, Guiding Bolt) is spent by this roll.
			encounter.SpendAdvantageAgainst(target.ID, pc.ID)
			// The roll spends an open Studied Attacks window on this creature; a
			// miss opens a new one.
			encounter.TakeStudied(target.ID)
			if srd521.StudiedAttacksOpens(sheet, attack.Outcome) {
				encounter.StudyMiss(target.ID)
			}
			// An attack roll ends Hide's Invisible condition after the roll.
			encounter.EndHide(srd521.HideEndAttack)
			attack.SourceIDs = append(attack.SourceIDs, conditionSources...)
			if raging && !choice.Dexterity {
				srd521.ApplyRageDamage(sheet, attack)
			}
			if choice.Brutal != "" {
				if err := srd521.ApplyBrutalStrikes(sheet, attack, choice.BrutalEffects(), dice); err != nil {
					return nil, "", err
				}
			}
			own := encounter.Active().ID == pc.ID
			// Thirsting Blade's second attack is for the pact weapon only.
			if own && !choice.Bonus && !choice.Flurry {
				if err := thirstingGate(sheet, encounter, false); err != nil {
					return nil, "", err
				}
			}
			if srd521.FrenzyApplies(sheet, attack, raging, encounter.PlayerReckless(), own, !encounter.Budget.FrenzyDealt, choice.Ability()) {
				if err := srd521.ApplyFrenzy(sheet, attack, dice); err != nil {
					return nil, "", err
				}
				encounter.Budget.FrenzyDealt = true
			}
			// Radiant Strikes adds 1d8 Radiant to every Unarmed Strike hit. It is its
			// own damage part, so a Resistance to the strike's type does not touch it.
			if srd521.RadiantStrikesApplies(sheet, srd521.StrikeUnarmed, attack.Outcome) {
				if err := srd521.ApplyRadiantStrikes(sheet, attack, srd521.StrikeUnarmed, dice); err != nil {
					return nil, "", err
				}
			}
			if srd521.ReduceAppliesToHit(sheet, attack.Outcome) {
				if err := srd521.ApplyReduceDamage(sheet, attack, dice); err != nil {
					return nil, "", err
				}
			}
			// An Unarmed Strike of an enlarged creature deals an extra 1d4 on a hit.
			if srd521.EnlargeAppliesToHit(sheet, attack.Outcome) {
				if err := srd521.ApplyEnlargeDamage(sheet, attack, dice); err != nil {
					return nil, "", err
				}
			}
			if _, err := minorElementals(sheet, encounter, target.ID, prepared.Clock, attack, "", dice); err != nil {
				return nil, "", err
			}
			srd521.ApplyOverwhelming(sheet, attack)
			attack.TargetID, attack.Target = r.TargetID, r.Target
			hpBefore := foe.HP
			// Knocking the creature out covers every part of this hit's damage.
			hitCtx, knockOut := ctx, (*knockOutStrike)(nil)
			if choice.KnockOut && attack.Outcome != "miss" {
				hitCtx, knockOut = withKnockOut(ctx, target.ID)
			}
			hp, taken, resisted, err := damageCreature(withCriticalHit(hitCtx, attack.Outcome == "critical-hit"), tx, campaignID, target.ID, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
			if err != nil {
				return nil, "", err
			}
			attack.Damage, attack.Resistance = taken, resisted
			if radiant := attack.RadiantStrikes; radiant != nil && hp > 0 {
				if hp, radiant.Taken, radiant.Resistance, err = damageCreature(hitCtx, tx, campaignID, target.ID, srd521.DamagePart{Type: radiant.DamageType, Amount: radiant.Damage}, encounter); err != nil {
					return nil, "", err
				}
			}
			for _, part := range []*srd521.ExtraDamage{attack.Enlarge, attack.MinorElementals, attack.Overwhelming} {
				if part != nil && hp > 0 {
					if hp, part.Taken, part.Resistance, err = damageCreature(hitCtx, tx, campaignID, target.ID, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
						return nil, "", err
					}
				}
			}
			text := fmt.Sprintf("Unarmed Strike against %s: %s (total %d), %d %s damage.", target.Name, attack.Outcome, attack.Total, attack.Damage, attack.DamageType)
			if reduce := attack.Reduce; reduce != nil {
				text += fmt.Sprintf(" Reduce: d4 %d, damage %d to %d before defenses.", reduce.Die, reduce.Before, reduce.After)
			}
			// Hunter's Mark or Hex: a hit on the marked creature adds 1d6 Force or Necrotic damage.
			if mark, err := huntersMarkDamage(hitCtx, tx, campaignID, sheet, target.ID, prepared.Clock, attack.Outcome, encounter, dice); err != nil {
				return nil, "", err
			} else if mark != nil {
				mark.Record(attack)
				hp = mark.HP
				text += mark.Note()
			}
			if knockOut.landed() {
				if hp, attack.KnockOut, err = applyKnockOut(ctx, tx, campaignID, request.ActionID, target, encounter, dice); err != nil {
					return nil, "", err
				}
				attack.SourceIDs = append(attack.SourceIDs, attack.KnockOut.SourceIDs...)
			}
			if choice.Hurl && attack.Outcome != "miss" {
				note := ""
				if hp, note, err = hurlThroughHell(ctx, tx, campaignID, request.ActionID, pc, sheet, target, attack, encounter, choice.HurlSlot, hp, dice); err != nil {
					return nil, "", err
				}
				text += note
			}
			if attack.RageDamage > 0 {
				text += fmt.Sprintf(" It includes %d Rage Damage.", attack.RageDamage)
			}
			if b := attack.BrutalStrike; b != nil {
				text += fmt.Sprintf(" Brutal Strike adds %d (%s) and applies %s.", b.Damage, joinFaces(b.Dice), brutalNames(choice.BrutalEffects()))
			} else if choice.Brutal != "" {
				text += " Brutal Strike missed: no extra damage and no effect."
			}
			if f := attack.Frenzy; f != nil {
				text += fmt.Sprintf(" Frenzy adds %d (%s).", f.Damage, joinFaces(f.Dice))
			}
			if rs := attack.RadiantStrikes; rs != nil {
				text += fmt.Sprintf(" Radiant Strikes adds %d (%s) Radiant damage; it takes %d.", rs.Damage, joinFaces(rs.Dice), rs.Taken)
			}
			if en := attack.Enlarge; en != nil {
				text += fmt.Sprintf(" Enlarge adds %d (%s) %s damage; it takes %d.", en.Damage, joinFaces(en.Dice), en.DamageType, en.Taken)
			}
			if me := attack.MinorElementals; me != nil {
				text += fmt.Sprintf(" Conjure Minor Elementals adds %d (%s) %s damage; it takes %d.", me.Damage, joinFaces(me.Dice), me.DamageType, me.Taken)
			}
			text += overwhelmingNote(attack)
			if note := attack.RollNote(); note != "" {
				text += " " + note
			}
			text += srd521.ResistanceNote(attack.Resistance)
			if attack.KnockOut != nil {
				text += " " + attack.KnockOut.Effect
			}
			encounter.SetHP(target.ID, knockOut.hitPoints(hp))
			if choice.SuperiorPrey != "" && hp < hpBefore {
				note, err := superiorHuntersPrey(ctx, tx, campaignID, sheet, encounter, target.ID, choice.SuperiorPrey, prepared.Clock, attack, dice)
				if err != nil {
					return nil, "", err
				}
				text += note
			}
			// A Paladin that casts may smite right after this hit (Divine Smite,
			// Searing Smite): the window opens at the hit the server saw.
			if own && !knockOut.landed() && srd521.SmiteHit(attack.Outcome) && srd521.HasFeature(sheet, srd521.FeaturePaladinSpellcasting) {
				encounter.OpenSmite(target.ID, srd521.StrikeUnarmed)
			}
			if b := attack.BrutalStrike; b != nil && encounter.Status == "active" {
				for _, effect := range choice.BrutalEffects() {
					note, err := applyBrutalEffect(encounter, pc.ID, target.ID, effect, choice.Follow)
					if err != nil {
						return nil, "", err
					}
					text += " " + note
				}
				if choice.Brutal == srd521.BrutalForcefulBlow || choice.Brutal2 == srd521.BrutalForcefulBlow {
					b.FollowFeet = choice.Follow
				}
			}
			if attack.Outcome != "miss" && attack.KnockOut == nil && (attack.Damage > 0 || hp < hpBefore) {
				text += offerGiantHit(encounter, pc.Stats, sheet, request.ActionID, target.ID, target, attack.Outcome == "critical-hit", prepared.Clock)
			}
			return attack, text, nil
		}
		focus := newFocusLedger(ctx, tx, campaignID, pc.ID, sheet)
		strikes := 1
		if choice.Flurry {
			if srd521.FlurryReason(sheet, 0) != "" {
				return nil, ErrActionRefresh
			}
			if err := focus.spend(srd521.FlurryFocus); err != nil {
				return nil, err
			}
			strikes = srd521.FlurryStrikes(sheet.MonkLevel)
			r.Effect = "Flurry of Blows (1 Focus Point, Bonus Action)."
		}
		stunDone, palmDone, knockedOut := !choice.Stun, !choice.Palm, false
		for n := 0; n < strikes; n++ {
			// A creature that is already down is not struck again.
			if n > 0 && (encounter.Status != "active" || knockedOut) {
				r.Effect += " The creature is down, so the remaining strikes are not made."
				break
			}
			// A Push beyond reach leaves the later strikes with nothing to hit.
			if n > 0 && encounter.FoeDistance() > srd521.UnarmedReachFeet {
				r.Effect += " The creature is out of reach, so the remaining strikes are not made."
				break
			}
			attack, text, err := strike()
			if err != nil {
				return nil, err
			}
			if n == 0 {
				r.Attack, r.SourceIDs = attack, attack.SourceIDs
			}
			if choice.Flurry {
				r.Strikes = append(r.Strikes, attack)
				text = fmt.Sprintf("Strike %d: %s", n+1, text)
			}
			r.Effect += map[bool]string{true: " ", false: ""}[r.Effect != ""] + text
			if attack.Outcome == "miss" {
				continue
			}
			r.Applied = true
			// A strike that knocks the creature out ends the attack: nothing that
			// follows the hit is spent on it.
			if knockedOut = attack.KnockOut != nil && attack.KnockOut.Applied; knockedOut {
				continue
			}
			if !stunDone {
				stunDone = true
				if r.Stun, text, err = resolveStun(ctx, tx, campaignID, request.ActionID, pc, sheet, target, foe, encounter, focus, dice); err != nil {
					return nil, err
				}
				r.Effect += text
				r.SourceIDs = append(r.SourceIDs, srd521.StunningStrikeSource)
			}
			if n < len(choice.Techniques) && choice.Techniques[n].Effect != srd521.TechniqueNone && encounter.Status == "active" {
				technique, text, err := resolveTechnique(ctx, tx, campaignID, sheet, target, foe, encounter, choice.Techniques[n], n+1, dice)
				if err != nil {
					return nil, err
				}
				r.Techniques = append(r.Techniques, technique)
				r.Effect += text
				r.SourceIDs = append(r.SourceIDs, technique.SourceIDs...)
			}
			if !palmDone {
				palmDone = true
				if r.Palm, text, err = startPalm(ctx, tx, campaignID, pc, sheet, target, prepared.Clock, focus); err != nil {
					return nil, err
				}
				r.Effect += text
				r.SourceIDs = append(r.SourceIDs, r.Palm.SourceIDs...)
			}
		}
		r.Focus = focus.spent()
		// Punch and Grab: the hit also grapples, once per turn.
		if choice.Grab {
			encounter.Budget.PunchAndGrab = true
			if r.Applied && encounter.Status == "active" && foe.Standing() {
				text, err := grab(ctx, tx, campaignID, pc, sheet, target, foe, player, encounter, request, choice, r, dice)
				if err != nil {
					return nil, err
				}
				r.Effect += " Punch and Grab: " + text
				r.SourceIDs = append(r.SourceIDs, srd521.GrapplerSource)
			}
		}
		if choice.Bonus {
			r.Effect += " It took your Bonus Action."
		}
		if choice.Reckless {
			r.Effect += recklessText
		}
		r.Effect += offerChampionMove(encounter, sheet, request, target.ID, r.Attack, &r.SourceIDs)
		return r, nil
	}
	if err := targetSave(ctx, tx, campaignID, sheet, target, foe, encounter, choice, r, dice); err != nil {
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
		if err := applyGrapple(ctx, tx, campaignID, pc, target, foe, player, encounter, request, r); err != nil {
			return nil, err
		}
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

// targetSave rolls the target's Strength or Dexterity saving throw against
// the Unarmed Strike's DC, saving both on r.
func targetSave(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, target *game.MartialTarget, foe *combat.EncounterActor, encounter *combat.Encounter, choice srd521.UnarmedChoice, r *srd521.UnarmedReceipt, dice srd521.Dice) error {
	saves, err := target.PhysicalSaves()
	if err != nil {
		return ErrActionRefresh
	}
	bless, err := rollBlessCast(ctx, tx, campaignID, target.ID, encounter)
	if err != nil {
		return err
	}
	r.DC = srd521.UnarmedDC(sheet, choice.Ability())
	r.Save, err = srd521.ResolveTargetSave(saves, foe.SaveConditions(), bless, r.DC, srd521.SavedBy(dice, target.ID.String(), target.Name))
	return err
}

// applyGrapple grapples the target with a free hand after a failed save.
func applyGrapple(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, target *game.MartialTarget, foe, player *combat.EncounterActor, encounter *combat.Encounter, request PreparedAction, r *srd521.UnarmedReceipt) error {
	held, err := game.ReadHeldObjects(ctx, tx, campaignID, pc.ID, true)
	if err != nil {
		return err
	}
	if r.Hand, err = game.FreeHand(held, game.GrapplingHands(encounter, pc.ID)); err != nil {
		return ErrActionRefresh
	}
	// Dragging the grappled creature reads both sizes.
	if player.Size, foe.Size, err = target.Sizes(); err != nil {
		return ErrActionRefresh
	}
	player.Size = game.GrapplerSize(encounter, pc.ID, player.Size)
	if err := encounter.Grapple(pc.ID, srd521.ConditionInstance{ID: "unarmed-" + request.ActionID.String(), Condition: srd521.ConditionGrappled, Source: srd521.UnarmedSource, Creator: pc.ID.String(), Hand: r.Hand, ReachFeet: 5, EscapeDC: r.DC}); err != nil {
		return ErrActionRefresh
	}
	r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/rules-glossary/grappled")
	return nil
}

// grab is Punch and Grab's Grapple after the hit: the target's saving throw
// and, on a failure, the grapple.
func grab(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, target *game.MartialTarget, foe, player *combat.EncounterActor, encounter *combat.Encounter, request PreparedAction, choice srd521.UnarmedChoice, r *srd521.UnarmedReceipt, dice srd521.Dice) (string, error) {
	if err := targetSave(ctx, tx, campaignID, sheet, target, foe, encounter, choice, r, dice); err != nil {
		return "", err
	}
	text := fmt.Sprintf("it chose a %s saving throw against DC %d", map[string]string{"strength": "Strength", "dexterity": "Dexterity"}[r.Save.Ability], r.DC)
	switch {
	case r.Save.AutomaticFailure != "":
		text += fmt.Sprintf(" and failed without a roll: %s.", r.Save.AutomaticFailure)
	case r.Save.Outcome != "failure":
		return text + " and succeeded, so it is not Grappled.", nil
	default:
		text += " and failed."
	}
	if err := applyGrapple(ctx, tx, campaignID, pc, target, foe, player, encounter, request, r); err != nil {
		return "", err
	}
	r.Grabbed = true
	return text + fmt.Sprintf(" %s is Grappled by your %s hand.", target.Name, r.Hand), nil
}

// brutalNames lists effect display names joined with "and".
func brutalNames(effects []string) string {
	names := make([]string, len(effects))
	for i, e := range effects {
		names[i] = srd521.BrutalEffectNames[e]
	}
	return strings.Join(names, " and ")
}

// recklessText ends the story of an attack that declared a Reckless Attack.
const recklessText = " You attack recklessly: until your next turn starts, your Strength attack rolls and attack rolls against you have Advantage."

// chooseBrutal spends the turn's one Brutal Strike on the attack roll about to
// be made. disadvantage lists what gives that roll Disadvantage. The caller
// checked that it uses Strength, and forgoes its Advantage.
func chooseBrutal(sheet *srd521.CharacterSheet, encounter *combat.Encounter, player uuid.UUID, effects, disadvantage []string) error {
	if encounter.Active().ID != player || encounter.Budget.BrutalUsed || srd521.BrutalStrikeReason(sheet, effects[0], encounter.PlayerReckless(), disadvantage) != "" || len(effects) == 2 && srd521.BrutalSecondReason(sheet, effects[0], effects[1]) != "" {
		return ErrActionRefresh
	}
	encounter.Budget.BrutalUsed = true
	return nil
}

// applyBrutalEffect applies a hit's Brutal Strike effect: Forceful Blow pushes
// the target 15 feet and may move the player toward it; Hamstring Blow takes 15
// feet of its Speed until the player's next turn starts; Sundering Blow gives
// another creature's next attack roll against it +5 until then; Staggering Blow
// gives its next saving throw Disadvantage and stops its Opportunity Attacks
// until then.
func applyBrutalEffect(encounter *combat.Encounter, player, target uuid.UUID, effect string, follow int) (string, error) {
	switch effect {
	case srd521.BrutalForcefulBlow:
		if err := encounter.ForcefulPush(srd521.ForcefulBlowFeet); err != nil {
			return "", ErrActionRefresh
		}
		note := fmt.Sprintf("Forceful Blow pushes it 15 feet away; the distance is now %d feet.", *encounter.Space.DistanceFeet)
		if follow > 0 {
			if err := encounter.FreeMove(combat.EncounterApproach, follow, "Forceful Blow's follow"); err != nil {
				return "", ErrActionRefresh
			}
			note += fmt.Sprintf(" You follow %d feet without provoking Opportunity Attacks; the distance is now %d feet.", follow, *encounter.Space.DistanceFeet)
		}
		return note, nil
	case srd521.BrutalHamstringBlow:
		encounter.Hamstring(target, player)
		return "Hamstring Blow: its Speed drops by 15 feet until the start of your next turn.", nil
	case srd521.BrutalSunderingBlow:
		encounter.Sunder(target, player)
		return fmt.Sprintf("Sundering Blow: the next attack roll another creature makes against it before the start of your next turn has a +%d bonus.", combat.SunderingBonus), nil
	case srd521.BrutalStaggeringBlow:
		encounter.Stagger(target, player)
		return "Staggering Blow: it has Disadvantage on the next saving throw it makes, and it can't make Opportunity Attacks until the start of your next turn.", nil
	}
	return srd521.BrutalEffectNames[effect] + " is recorded but not applied yet.", nil
}

// joinFaces lists dice faces as "3 + 5".
func joinFaces(faces []int) string {
	out := make([]string, len(faces))
	for i, f := range faces {
		out[i] = strconv.Itoa(f)
	}
	return strings.Join(out, " + ")
}
