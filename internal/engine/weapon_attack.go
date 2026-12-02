package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmWeaponAttack resolves the previewed weapon attack inside the
// confirmation transaction: the roll, its damage riders (Rage Damage, Sneak
// Attack with any Cunning Strike, Radiant Strikes, Divine Strike), the damage,
// then the weapon's mastery property and the Cunning Strike effect. The caller
// has spent the attack or Reaction. It returns the receipt and its narration.
func confirmWeaponAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, target *game.MartialTarget, dice srd521.Dice) (*srd521.AttackReceipt, string, error) {
	weapon, known := srd521.LookupWeapon(prepared.Weapon)
	item, options, ok := srd521.ParseWeaponEntry(request.Intent.EntryID)
	if !known || !ok {
		return nil, "", ErrActionRefresh
	}
	ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
	if err != nil {
		return nil, "", err
	}
	active := encounter != nil && encounter.Status == "active"
	own := active && encounter.Active().ID == pc.ID
	heavy := srd521.HeavyDisadvantage(sheet, weapon)
	// The Light property's extra attack follows an Attack action attack with a
	// different Light weapon on this turn; the spend has already checked the
	// rest of the turn's budget.
	extra := options.Light || options.Nick
	if extra && (!own || request.Intent.Kind != srd521.MartialAttack || encounter.Budget.LightWeapon == "" || encounter.Budget.LightWeapon == item || !weapon.Has("light")) {
		return nil, "", ErrActionRefresh
	}
	var facts srd521.IncomingAttack
	var factSources []string
	if active {
		if facts, factSources, err = encounter.PlayerWeaponAttack(weapon, heavy); err != nil {
			return nil, "", ErrActionRefresh
		}
		if err := encounter.PlayerAttackRoll(true, false); err != nil {
			return nil, "", ErrActionRefresh
		}
		// The roll spends an open Vex on this creature.
		if slices.Contains(facts.Advantage, srd521.VexAdvantage) {
			encounter.TakeVex(target.ID)
		}
	} else {
		reach, err := game.WeaponSpace(target.Space, weapon, true)
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		if heavy != "" {
			facts.Disadvantage = append(facts.Disadvantage, heavy)
		}
		facts.Disadvantage = append(facts.Disadvantage, reach.Disadvantage...)
		factSources = reach.SourceIDs
	}
	if heavy != "" {
		factSources = append(factSources, "srd-5.2.1:content/weapons/properties/heavy")
	}
	if facts.AttackerBless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
		return nil, "", err
	}
	facts.MagicWeapon = prepared.MagicWeapon
	resolve := srd521.ResolveWeaponAttack
	if extra {
		resolve = srd521.ResolveLightAttack
	} else if own && request.Intent.Kind == srd521.MartialAttack && weapon.Has("light") {
		encounter.Budget.LightWeapon = item
	}
	attack, err := resolve(sheet, weapon, ac, facts, dice)
	if err != nil {
		return nil, "", err
	}
	attack.SourceIDs = append(attack.SourceIDs, factSources...)
	attack.TargetID, attack.Target = target.ID.String(), target.Name
	if active {
		// The roll spends an open Studied Attacks window on this creature; a
		// miss opens a new one.
		encounter.TakeStudied(target.ID)
		if srd521.StudiedAttacksOpens(sheet, attack.Outcome) {
			encounter.StudyMiss(target.ID)
		}
		// An attack roll ends Hide's Invisible condition after the roll.
		encounter.EndHide(srd521.HideEndAttack)
	}
	ability := srd521.WeaponAbility(sheet, weapon)
	if active && encounter.PlayerRage() != nil && ability == "strength" {
		srd521.ApplyRageDamage(sheet, attack)
	}
	// Sneak Attack needs a turn to count once in, so only an encounter has
	// one. Every target is a creature. Cunning Strike forgoes its die first.
	finesseOrRanged := weapon.Has("finesse") || weapon.Ranged()
	if active && finesseOrRanged {
		forgo := 0
		if options.Cunning != "" && srd521.CunningStrikeReason(sheet, options.Cunning) == "" {
			forgo = srd521.CunningStrikeCost
		}
		applied, err := srd521.ApplySneakAttackForgoing(sheet, attack, srd521.SneakAttackFacts{FinesseOrRanged: true, Creature: true, AllyWithinFive: encounter.AllyNear(target.ID), UsedThisTurn: encounter.Budget.SneakAttackUsed}, forgo, dice)
		if err != nil {
			return nil, "", err
		}
		encounter.Budget.SneakAttackUsed = encounter.Budget.SneakAttackUsed || applied
	}
	strike := srd521.StrikeMeleeWeapon
	if weapon.Ranged() {
		strike = srd521.StrikeRangedWeapon
	}
	if srd521.RadiantStrikesApplies(sheet, strike, attack.Outcome) {
		if err := srd521.ApplyRadiantStrikes(sheet, attack, strike, dice); err != nil {
			return nil, "", err
		}
	}
	divineNote := ""
	if options.Divine != "" {
		reason := "Divine Strike needs your turn in an encounter."
		if active {
			reason = srd521.DivineStrikeReason(sheet, attack, own, encounter.Budget.DivineStrikeUsed)
		}
		if reason == "" {
			if err := srd521.ApplyDivineStrike(sheet, attack, options.Divine, dice); err != nil {
				return nil, "", err
			}
			encounter.Budget.DivineStrikeUsed = true
		} else {
			divineNote = " " + reason
		}
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
	if err != nil {
		return nil, "", err
	}
	attack.Damage, attack.Resistance = taken, resisted
	for _, part := range []*srd521.ExtraDamage{attack.RadiantStrikes, attack.DivineStrike} {
		if part != nil && hp > 0 {
			if hp, part.Taken, part.Resistance, err = damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
				return nil, "", err
			}
		}
	}
	markNote := ""
	if hp > 0 {
		// Hunter's Mark: a hit on the marked creature adds 1d6 Force damage.
		extra, markedHP, dealt, err := huntersMarkDamage(ctx, tx, campaignID, sheet, target.ID, prepared.Clock, attack.Outcome, encounter, dice)
		if err != nil {
			return nil, "", err
		}
		if extra != nil {
			attack.HuntersMark, hp = extra, markedHP
			markNote = fmt.Sprintf(" Hunter's Mark adds %d (%s) Force damage; %d taken.", extra.Damage, joinFaces(extra.Dice), dealt)
		}
	}
	if active {
		encounter.SetHP(target.ID, hp)
	}
	// A Paladin that casts may smite right after a melee weapon hit on its own
	// turn, as after an Unarmed Strike hit.
	if own && strike == srd521.StrikeMeleeWeapon && srd521.SmiteHit(attack.Outcome) && srd521.HasFeature(sheet, srd521.FeaturePaladinSpellcasting) {
		encounter.OpenSmite(target.ID, srd521.StrikeMeleeWeapon)
	}
	text := fmt.Sprintf("%s attack against %s: %s (total %d), %d %s damage.", weapon.Name, target.Name, attack.Outcome, attack.Total, attack.Damage, attack.DamageType) + markNote
	switch {
	case options.Nick:
		text = "Nick: the Light property's extra attack, as part of the Attack action. " + text
	case options.Light:
		text = "Light: the extra attack, with your Bonus Action. " + text
	}
	if attack.RageDamage > 0 {
		text += fmt.Sprintf(" It includes %d Rage Damage.", attack.RageDamage)
	}
	if sneak := attack.SneakAttack; sneak != nil {
		text += fmt.Sprintf(" Sneak Attack added %d (%dd6); it is spent for this turn.", sneak.Damage, len(sneak.Dice))
	}
	if rs := attack.RadiantStrikes; rs != nil {
		text += fmt.Sprintf(" Radiant Strikes adds %d (%s) Radiant damage; it takes %d.", rs.Damage, joinFaces(rs.Dice), rs.Taken)
	}
	if ds := attack.DivineStrike; ds != nil {
		text += fmt.Sprintf(" Divine Strike adds %d (%s) %s damage; it takes %d.", ds.Damage, joinFaces(ds.Dice), map[string]string{"radiant": "Radiant", "necrotic": "Necrotic"}[ds.DamageType], ds.Taken)
	}
	text += divineNote
	if note := attack.RollNote(); note != "" {
		text += " " + note
	}
	text += srd521.ResistanceNote(attack.Resistance)
	mastery, err := srd521.WeaponMastery(sheet, pc.Stats, weapon.ID)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	// With several foes the encounter goes on after one drops.
	live := active && encounter.Status == "active" && hp > 0
	// Cleave is a choice: without a named second creature it does nothing.
	// Nick only changes how the Light property's extra attack is paid.
	if mastery != "" && mastery != srd521.MasteryNick && !options.NoMastery && (mastery != srd521.MasteryCleave || options.Cleave != "") {
		if err := applyMastery(ctx, tx, campaignID, pc, prepared, sheet, weapon, mastery, attack, encounter, target, active, live, options.Cleave, dice); err != nil {
			return nil, "", err
		}
		text += " " + attack.Mastery.Effect
	}
	if options.Cunning != "" {
		c, err := applyCunningStrike(ctx, tx, campaignID, sheet, attack, options.Cunning, encounter, target, live, dice)
		if err != nil {
			return nil, "", err
		}
		attack.CunningStrike = c
		attack.SourceIDs = append(attack.SourceIDs, c.SourceIDs...)
		text += " " + c.Note
	}
	return attack, text, nil
}

// applyMastery applies the weapon's mastery property to the resolved attack.
// active says the attack was made in an encounter; live that the encounter is
// still running after its damage.
func applyMastery(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, weapon srd521.Weapon, mastery string, attack *srd521.AttackReceipt, encounter *combat.Encounter, target *game.MartialTarget, active, live bool, cleave string, dice srd521.Dice) error {
	if mastery == srd521.MasterySap {
		srd521.ApplySap(attack, active)
		if attack.Mastery.Applied && live {
			encounter.Sap(target.ID)
		}
		return nil
	}
	m := srd521.NewMastery(mastery, attack)
	hit := attack.Outcome != "miss"
	name := map[string]string{srd521.MasteryCleave: "Cleave", srd521.MasteryGraze: "Graze", srd521.MasteryPush: "Push", srd521.MasterySlow: "Slow", srd521.MasteryTopple: "Topple", srd521.MasteryVex: "Vex"}[mastery]
	switch {
	case mastery == srd521.MasteryGraze:
		amount := srd521.GrazeDamage(sheet, weapon)
		switch {
		case hit:
			m.Effect = "Graze applies only on a miss."
		case amount == 0:
			m.Effect = "Graze deals no damage: the attack's ability modifier is not positive."
		default:
			hp, taken, _, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: weapon.Damage.Type, Amount: amount}, encounter)
			if err != nil {
				return err
			}
			if active {
				encounter.SetHP(target.ID, hp)
			}
			m.Applied, m.Damage, m.DamageType = true, taken, weapon.Damage.Type
			m.Effect = fmt.Sprintf("Graze: the miss still deals %d %s damage.", taken, weapon.Damage.Type)
		}
	case !hit:
		m.Effect = name + " has no effect on a miss."
	case !active:
		m.Effect = name + " has no effect outside an encounter."
	case mastery == srd521.MasteryCleave:
		// The first creature dropping does not stop Cleave.
		return applyCleave(ctx, tx, campaignID, pc, prepared, sheet, weapon, m, encounter, target, cleave, dice)
	case !live:
		m.Effect = name + " has no effect: the creature is down."
	case mastery == srd521.MasteryPush:
		size, err := target.TargetSize()
		if err != nil {
			m.Effect = "Push needs the creature's size: " + err.Error()
			break
		}
		if ok, _ := srd521.PushSizeAllows(size); !ok {
			m.Effect = "Push moves only a Large or smaller creature."
			break
		}
		if moved := encounter.MasteryPush(srd521.PushFeet); moved > 0 {
			m.Applied = true
			m.Effect = fmt.Sprintf("Push: %s is pushed %d feet straight away from you; the distance is now %d feet.", target.Name, moved, *encounter.Space.DistanceFeet)
		} else {
			m.Effect = "Push: the declared path is blocked, so the creature does not move."
		}
	case mastery == srd521.MasterySlow, mastery == srd521.MasteryVex:
		if attack.Damage+partTaken(attack.RadiantStrikes)+partTaken(attack.DivineStrike) <= 0 {
			m.Effect = name + " needs the hit to deal damage."
			break
		}
		m.Applied = true
		if mastery == srd521.MasterySlow {
			encounter.MasterySlow(target.ID, pc.ID)
			m.Effect = fmt.Sprintf("Slow: %s's Speed drops by %d feet until the start of your next turn.", target.Name, srd521.SlowFeet)
		} else {
			encounter.Vex(target.ID)
			m.Effect = fmt.Sprintf("Vex: your next attack roll against %s before the end of your next turn has Advantage.", target.Name)
		}
	case mastery == srd521.MasteryTopple:
		foe := encounterActor(encounter, target.ID)
		con, err := target.ConstitutionSave()
		switch {
		case foe == nil:
			return ErrActionRefresh
		case err != nil:
			m.Effect = "Topple needs the creature's Constitution saving throw: " + err.Error() + "."
		case slices.ContainsFunc(target.ConditionImmunities(), func(c string) bool { return strings.EqualFold(c, "prone") }):
			m.Effect = "Topple has no effect: the creature can't be knocked Prone."
		case foe.Prone:
			m.Effect = "Topple has no effect: the creature is already Prone."
		default:
			bless, err := rollBlessCast(ctx, tx, campaignID, target.ID, encounter)
			if err != nil {
				return err
			}
			m.DC = srd521.ToppleDC(sheet, weapon)
			if m.Save, err = srd521.ResolveTargetSaveOf("constitution", con, foe.Conditions, bless, m.DC, dice); err != nil {
				return err
			}
			if m.Save.Outcome == "failure" {
				m.Applied, foe.Prone = true, true
				m.SourceIDs = append(m.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
				m.Effect = fmt.Sprintf("Topple: %s failed its Constitution saving throw (DC %d) and has the Prone condition.", target.Name, m.DC)
			} else {
				m.Effect = fmt.Sprintf("Topple: %s succeeded on its Constitution saving throw (DC %d).", target.Name, m.DC)
			}
		}
	}
	return nil
}

// applyCunningStrike resolves the chosen Cunning Strike effect after the
// attack's damage. It happens only when Sneak Attack dealt damage.
func applyCunningStrike(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, attack *srd521.AttackReceipt, effect string, encounter *combat.Encounter, target *game.MartialTarget, live bool, dice srd521.Dice) (*srd521.CunningStrikeReceipt, error) {
	c := srd521.NewCunningStrike(sheet, effect)
	if attack.SneakAttack == nil {
		c.Forgone, c.DC = 0, 0
		c.Note = "Cunning Strike: no Sneak Attack damage, so no effect and no die forgone."
		return c, nil
	}
	if !live {
		c.Note = "Cunning Strike: the creature is down, so the effect does nothing."
		return c, nil
	}
	foe := encounterActor(encounter, target.ID)
	if foe == nil {
		return nil, ErrActionRefresh
	}
	switch effect {
	case srd521.CunningTrip:
		size, err := target.TargetSize()
		saves, saveErr := target.PhysicalSaves()
		switch {
		case err != nil:
			c.Note = "Cunning Strike (Trip) needs the creature's size: " + err.Error()
		case !slices.Contains([]string{"tiny", "small", "medium", "large"}, size):
			c.Note = "Cunning Strike (Trip) works only on a Large or smaller creature."
		case saveErr != nil:
			c.Note = "Cunning Strike (Trip) needs the creature's Dexterity saving throw: " + saveErr.Error() + "."
		case slices.ContainsFunc(target.ConditionImmunities(), func(n string) bool { return strings.EqualFold(n, "prone") }):
			c.Note = "Cunning Strike (Trip) has no effect: the creature can't be knocked Prone."
		case foe.Prone:
			c.Note = "Cunning Strike (Trip) has no effect: the creature is already Prone."
		default:
			bless, err := rollBlessCast(ctx, tx, campaignID, target.ID, encounter)
			if err != nil {
				return nil, err
			}
			if c.Save, err = srd521.ResolveTargetSaveOf("dexterity", saves["dexterity"], foe.Conditions, bless, c.DC, dice); err != nil {
				return nil, err
			}
			if c.Save.Outcome == "failure" {
				c.Applied, foe.Prone = true, true
				c.SourceIDs = append(c.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
				c.Note = fmt.Sprintf("Cunning Strike (Trip): %s failed its Dexterity saving throw (DC %d) and has the Prone condition.", target.Name, c.DC)
			} else {
				c.Note = fmt.Sprintf("Cunning Strike (Trip): %s succeeded on its Dexterity saving throw (DC %d).", target.Name, c.DC)
			}
		}
	case srd521.CunningWithdraw:
		// Move as far as half the Speed and the declared path allow.
		for feet := encounter.HalfSpeedFeet(); feet >= 5; feet -= 5 {
			if encounter.FreeMove(combat.EncounterRetreat, feet, "Cunning Strike (Withdraw)") == nil {
				c.Applied, c.MovedFeet = true, feet
				break
			}
		}
		if c.Applied {
			c.Note = fmt.Sprintf("Cunning Strike (Withdraw): you move %d feet away without provoking Opportunity Attacks; the distance is now %d feet.", c.MovedFeet, *encounter.Space.DistanceFeet)
		} else {
			c.Note = "Cunning Strike (Withdraw): you can't move away now."
		}
	}
	return c, nil
}

// partTaken is what a separate damage part dealt, or 0.
func partTaken(part *srd521.ExtraDamage) int {
	if part == nil {
		return 0
	}
	return part.Taken
}
