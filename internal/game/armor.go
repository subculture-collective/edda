package game

import (
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// armoredSheet projects pc with the penalties of its worn armor, or returns nil.
func armoredSheet(pc domain.PlayerCharacter) *srd521.CharacterSheet {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil
	}
	return sheet
}

// casts reports an action that casts a spell, from the character or from an
// item. Using a spell already cast is not one.
func (s *StoredAction) casts(intent ActionIntent) bool {
	switch {
	case s.IsCohortCast():
		return s.Cohort.Spell.NeedsComponents(s.Cohort.Choice)
	case intent.Kind == srd521.SpellCast, intent.Kind == combat.EncounterShield, intent.Kind == combat.EncounterHellishRebuke, intent.Kind == combat.EncounterCounterspell:
		return true
	case intent.Kind == srd521.MartialAttack:
		_, options, ok := srd521.ParseWeaponEntry(intent.EntryID)
		return ok && options.TrueStrike != ""
	case intent.Kind == srd521.ItemUse && s.Item != nil:
		return s.Item.MissileLevel > 0 || s.Item.Record.ID == srd521.RingOfJumpingID || s.Item.Record.ID == srd521.WandOfMagicDetectionID
	}
	return false
}

// armorCastGate refuses a cast in armor the caster isn't trained in
// (SRD 5.2.1 p. 92), and one while a Resurrection strains it.
func armorCastGate(pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) string {
	if !result.casts(intent) {
		return ""
	}
	return armoredSheet(pc).CastReason()
}

// armorCheckNote adds to a preview the Disadvantage the worn armor, or the strain of a
// Resurrection, gives the check, saving throw or Initiative the action rolls, and the Advantage a worn
// item gives it. In a fight it names the Disadvantage of Heat Metal too. An attack roll's preview names it with the roll's other circumstances.
func armorCheckNote(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, result *StoredAction) {
	ability, skill, roll := intent.Ability, intent.Skill, "this roll"
	switch intent.Kind {
	case srd521.AbilityCheck, srd521.SavingThrow, srd521.FallResolve, combat.EncounterEscape:
	case combat.EncounterHide:
		ability, skill = "dexterity", "stealth"
	case combat.EncounterSleight:
		ability, skill = "dexterity", "sleight-of-hand"
	case combat.EncounterStart:
		ability, skill, roll = "dexterity", "", "your Initiative roll"
	case srd521.SaveDamageResolve:
		if declared, found, err := readDeclaredSaveDamage(pc.Stats); err == nil && found {
			ability = declared.Ability
		}
	default:
		if result.Item == nil || result.Item.Tool == nil {
			return
		}
		ability = result.Item.Tool.Check.Ability
	}
	if ability == "" {
		ability, _ = srd521.AbilityForSkill(skill)
	}
	sheet := armoredSheet(pc)
	if reasons := sheet.Hindered(ability, skill); len(reasons) > 0 {
		result.Preview.Options = append(result.Preview.Options, "Disadvantage on "+roll+" ("+strings.Join(reasons, "; ")+"): roll two d20s and keep the lower.")
		result.Preview.SourceIDs = append(result.Preview.SourceIDs, sheet.HinderedBy(ability, skill)...)
	}
	switch intent.Kind {
	case srd521.SavingThrow, srd521.FallResolve, srd521.SaveDamageResolve, combat.EncounterStart:
	default:
		if encounter != nil && encounter.Status == "active" && encounter.Seared(pc.ID) {
			result.Preview.Options = append(result.Preview.Options, "Disadvantage on this check ("+srd521.SearedDisadvantage+"): roll two d20s and keep the lower.")
			result.Preview.SourceIDs = append(result.Preview.SourceIDs, srd521.SourceID(srd521.HeatMetalSpell))
		}
	}
	for _, helps := range itemRolls(intent, skill) {
		if item, has := sheet.ItemAdvantage(helps); has {
			result.Preview.Options = append(result.Preview.Options, "Advantage on "+roll+" ("+item.Label+"): roll two d20s and keep the higher.")
			result.Preview.SourceIDs = append(result.Preview.SourceIDs, item.SourceID)
			break
		}
	}
}

// itemRolls are the rolls of an action a worn item can give Advantage on.
func itemRolls(intent ActionIntent, skill string) []string {
	switch _, sight := SightPerceptionTarget(intent.EntryID); {
	case intent.Kind == combat.EncounterStart:
		return []string{srd521.AdvantageInitiative}
	case intent.Kind == srd521.AbilityCheck && sight:
		return []string{"perception", srd521.InvolvesSight}
	case intent.Kind == srd521.AbilityCheck || intent.Kind == combat.EncounterHide || intent.Kind == combat.EncounterSleight:
		return []string{skill}
	}
	return nil
}

// attackSpell is the spellcasting ability a weapon attack uses, or "".
func (s *StoredAction) attackSpell(sheet *srd521.CharacterSheet, entry string) string {
	if s.Shillelagh {
		return srd521.ShillelaghAbility(sheet)
	}
	if _, options, ok := srd521.ParseWeaponEntry(entry); ok && options.TrueStrike != "" && sheet.Spellcasting != nil {
		return sheet.Spellcasting.Ability
	}
	return ""
}
