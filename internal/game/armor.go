package game

import (
	"context"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// armoredSheet projects pc with the penalties of its worn armor at the campaign
// second now, or returns nil. A Wild Shape form sets them aside.
func armoredSheet(pc domain.PlayerCharacter, now int) *srd521.CharacterSheet {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil
	}
	srd521.SetAsideArmorInForm(pc.Stats, sheet, now)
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
func armorCastGate(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) (string, error) {
	if !result.casts(intent) {
		return "", nil
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	return armoredSheet(pc, now).CastReason(), nil
}

// armorCheckNote adds to a preview the Disadvantage the worn armor, or the strain of a
// Resurrection, gives the check, saving throw or Initiative the action rolls, and the Advantage a worn
// item gives it. In a fight it names the Disadvantage of Heat Metal too. An attack roll's preview names it with the roll's other circumstances.
func armorCheckNote(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, result *StoredAction) error {
	ability, skill, roll := intent.Ability, intent.Skill, "this roll"
	switch intent.Kind {
	case srd521.AbilityCheck, srd521.SavingThrow, srd521.FallResolve, combat.EncounterEscape:
	case combat.EncounterHide:
		ability, skill = "dexterity", "stealth"
	case combat.EncounterStart:
		ability, skill, roll = "dexterity", "", "your Initiative roll"
	case srd521.SaveDamageResolve:
		if declared, found, err := readDeclaredSaveDamage(pc.Stats); err == nil && found {
			ability = declared.Ability
		}
	default:
		if result.Item == nil || result.Item.Tool == nil {
			return nil
		}
		ability = result.Item.Tool.Check.Ability
	}
	if ability == "" {
		ability, _ = srd521.AbilityForSkill(skill)
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	sheet := armoredSheet(pc, now)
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
	return nil
}

// itemRolls are the rolls of an action a worn item can give Advantage on.
func itemRolls(intent ActionIntent, skill string) []string {
	switch _, sight := SightPerceptionTarget(intent.EntryID); {
	case intent.Kind == combat.EncounterStart:
		return []string{srd521.AdvantageInitiative}
	case intent.Kind == srd521.AbilityCheck && sight:
		return []string{"perception", srd521.InvolvesSight}
	case intent.Kind == srd521.AbilityCheck || intent.Kind == combat.EncounterHide:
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
