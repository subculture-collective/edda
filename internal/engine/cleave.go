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

// applyCleave resolves Cleave (SRD 5.2.1 p. 90, Mastery Properties; adapted,
// see Attribution) after a melee hit on first: one melee attack with the same
// weapon against the second creature the entry named. It must be another foe
// still in the fight, within 5 feet of the first by a declared ruling and
// legal for this weapon from where the player stands. It happens once per
// turn and costs no attack. A hit deals the weapon's damage without a
// positive ability modifier; if the weapon changed size with its owner
// (resized), Enlarge or Reduce changes it as it changes any hit. A choice to knock out covers this attack too. The
// extra attack goes on the mastery receipt.
func applyCleave(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, weapon srd521.Weapon, m *srd521.MasteryReceipt, encounter *combat.Encounter, first *game.MartialTarget, options srd521.WeaponOptions, resized bool, actionID uuid.UUID, dice srd521.Dice) error {
	id, err := uuid.Parse(options.Cleave)
	if err != nil {
		return ErrActionRefresh
	}
	second := preparedTarget(prepared, id)
	if second == nil || second.ID == first.ID || !encounter.Multi() {
		return ErrActionRefresh
	}
	near, nearErr := encounter.Within5(first.ID, second.ID)
	switch {
	case weapon.Ranged():
		m.Effect = "Cleave needs a melee attack."
		return nil
	case encounter.Budget.CleaveUsed:
		m.Effect = "Cleave was already used this turn."
		return nil
	case encounter.Status != "active" || !encounter.Living(second.ID):
		m.Effect = fmt.Sprintf("Cleave has no effect: %s is down.", second.Name)
		return nil
	case nearErr != nil:
		m.Effect = "Cleave has no effect: " + nearErr.Error()
		return nil
	case !near:
		m.Effect = fmt.Sprintf("Cleave has no effect: %s is not within 5 feet of %s.", second.Name, first.Name)
		return nil
	}
	// The second creature is the focus while its attack resolves.
	if err := encounter.FocusOn(second.ID); err != nil {
		return ErrActionRefresh
	}
	facts, sources, err := encounter.PlayerWeaponAttack(weapon, srd521.HeavyDisadvantage(sheet, weapon))
	if err != nil {
		m.Effect = "Cleave has no effect: " + err.Error()
		return encounter.FocusOn(first.ID)
	}
	if err := encounter.PlayerAttackRoll(true, false); err != nil {
		return ErrActionRefresh
	}
	if slices.Contains(facts.Advantage, srd521.VexAdvantage) {
		encounter.TakeVex(second.ID)
	}
	if facts.AttackerBless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
		return err
	}
	facts.By = playerRoller(pc)
	facts.MagicWeapon, facts.MagicItem = prepared.MagicWeapon, prepared.MagicItem
	item, err := startWeaponItem(ctx, tx, campaignID, prepared, second, &facts)
	if err != nil {
		return err
	}
	ac, err := targetArmorClass(ctx, tx, campaignID, second, prepared.Clock)
	if err != nil {
		return err
	}
	// Slow takes 2 off its Armor Class.
	ac -= encounter.ArmorPenalty(second.ID)
	encounter.RecklessAdvantage(&facts, &sources, srd521.AttackAbility(sheet, weapon, facts))
	attack, err := srd521.ResolveCleaveAttack(sheet, weapon, ac, facts, dice)
	if err != nil {
		return err
	}
	attack.WeaponItem = item
	attack.SourceIDs = append(attack.SourceIDs, sources...)
	attack.TargetID, attack.Target = second.ID.String(), second.Name
	encounter.TakeStudied(second.ID)
	if srd521.StudiedAttacksOpens(sheet, attack.Outcome) {
		encounter.StudyMiss(second.ID)
	}
	if encounter.PlayerRage() != nil && srd521.WeaponAbility(sheet, weapon) == "strength" {
		srd521.ApplyRageDamage(sheet, attack)
	}
	if resized {
		if err := srd521.ApplyResize(attack, encounter.ResizedBy(pc.ID), dice); err != nil {
			return ErrActionRefresh
		}
	}
	srd521.ApplyOverwhelming(sheet, attack)
	magic, err := rollWeaponItem(ctx, tx, campaignID, weapon.ID, second, attack, encounter, dice)
	if err != nil {
		return err
	}
	hitCtx, knockOut := weaponItemContext(ctx, attack), (*knockOutStrike)(nil)
	if options.KnockOut && attack.Outcome != "miss" {
		hitCtx, knockOut = withKnockOut(hitCtx, second.ID)
	}
	hp, taken, resisted, err := damageCreature(withCriticalHit(hitCtx, attack.Outcome == "critical-hit"), tx, campaignID, second.ID, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
	if err != nil {
		return err
	}
	attack.Damage, attack.Resistance = taken, resisted
	for _, part := range append(attack.WeaponItem.Parts(), attack.Overwhelming) {
		if part != nil && hp > 0 {
			if hp, part.Taken, part.Resistance, err = damageCreature(hitCtx, tx, campaignID, second.ID, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
				return err
			}
		}
	}
	if knockOut.landed() {
		if hp, attack.KnockOut, err = applyKnockOut(ctx, tx, campaignID, actionID, second, encounter, dice); err != nil {
			return err
		}
		attack.SourceIDs = append(attack.SourceIDs, attack.KnockOut.SourceIDs...)
	}
	encounter.SetHP(second.ID, knockOut.hitPoints(hp))
	magicNote := ""
	if !knockOut.landed() {
		if _, magicNote, err = magic.follow(ctx, tx, campaignID, pc, encounter, actionID, hp, dice); err != nil {
			return err
		}
	}
	encounter.Budget.CleaveUsed = true
	m.Applied, m.Cleave = true, attack
	m.Effect = fmt.Sprintf("Cleave: %s attack against %s: %s (total %d), %d %s damage.", weapon.Name, second.Name, attack.Outcome, attack.Total, attack.Damage, attack.DamageType) + overwhelmingNote(attack) + magicNote
	if note := attack.RollNote(); note != "" {
		m.Effect += " " + note
	}
	m.Effect += srd521.ResistanceNote(attack.Resistance)
	if attack.KnockOut != nil {
		m.Effect += " " + attack.KnockOut.Effect
	}
	return encounter.FocusOn(first.ID)
}
