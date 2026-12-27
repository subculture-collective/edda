package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// recklessNote says what declaring a Reckless Attack does.
const recklessNote = "Reckless Attack: until your next turn starts, your attack rolls using Strength have Advantage, and attack rolls against you have Advantage."

// weaponStrikes adds a weapon attack's Reckless Attack, Brutal Strike, Frenzy
// and Stunning Strike to its preview, and to facts what they do to the attack
// roll. It returns why the turn doesn't allow one, or "". The sheet's own
// requirements were checked before (srd521.WeaponStrikeReason).
func weaponStrikes(p *ActionPreview, sheet *srd521.CharacterSheet, encounter *combat.Encounter, weapon srd521.Weapon, o srd521.WeaponOptions, facts *srd521.IncomingAttack, sources *[]string) string {
	ability := srd521.AttackAbility(sheet, weapon, *facts)
	if o.Reckless {
		if reason := srd521.RecklessReason(sheet, encounter.Budget.AttackRolled); reason != "" {
			return reason
		}
		// The preview rolls what the declared Reckless Attack gives.
		encounter = encounter.WithReckless()
		note := recklessNote
		if ability != "strength" {
			note += " This attack doesn't use Strength, so its own roll has none."
		}
		p.Options = append(p.Options, note)
		p.SourceIDs = append(p.SourceIDs, srd521.RecklessSource)
	}
	encounter.RecklessAdvantage(facts, sources, ability)
	if len(o.Brutal) > 0 {
		if reason := brutalStrike(p, sheet, encounter, o.Brutal, o.Follow, facts.Disadvantage); reason != "" {
			return reason
		}
		facts.Advantage = nil
	}
	if encounter.PlayerRage() != nil && ability == "strength" {
		if bonus := srd521.RageDamage(sheet); bonus > 0 {
			p.Options = append(p.Options, fmt.Sprintf("Rage Damage adds %d to a hit.", bonus))
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/rage")
		}
	}
	frenzyNote(p, sheet, encounter, ability)
	if o.Stun {
		if encounter.Budget.StunUsed {
			return "You have already used Stunning Strike this turn."
		}
		p.Options = append(p.Options, stunNote(sheet))
		p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureMonksFocus, Amount: srd521.StunFocus})
		p.SourceIDs = append(p.SourceIDs, srd521.StunningStrikeSource)
	}
	return ""
}

// brutalStrike adds the chosen Brutal Strike effects to a preview, or says why
// this attack roll can't be one. disadvantage lists what gives the roll
// Disadvantage.
func brutalStrike(p *ActionPreview, sheet *srd521.CharacterSheet, encounter *combat.Encounter, effects []string, follow int, disadvantage []string) string {
	if encounter.Budget.BrutalUsed {
		return "You have already used Brutal Strike this turn."
	}
	if reason := srd521.BrutalStrikeReason(sheet, effects[0], encounter.PlayerReckless(), disadvantage); reason != "" {
		return reason
	}
	note, err := brutalEffectNote(encounter, effects[0], follow)
	if err != nil {
		return err.Error()
	}
	dice := srd521.BrutalStrikeDice(sheet)
	text := fmt.Sprintf("Brutal Strike: you forgo Advantage, so this attack roll uses one d20. A hit deals an extra %dd10 damage of the same type (%dd10 on a Critical Hit) and applies ", dice, 2*dice)
	if len(effects) == 1 {
		text += fmt.Sprintf("%s: %s", srd521.BrutalEffectNames[effects[0]], note)
	} else {
		if reason := srd521.BrutalSecondReason(sheet, effects[0], effects[1]); reason != "" {
			return reason
		}
		second, err := brutalEffectNote(encounter, effects[1], follow)
		if err != nil {
			return err.Error()
		}
		text += fmt.Sprintf("two different effects, %s: %s and %s: %s", srd521.BrutalEffectNames[effects[0]], note, srd521.BrutalEffectNames[effects[1]], second)
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/improved-brutal-strike-17")
	}
	p.Options = append(p.Options, text)
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/brutal-strike")
	return ""
}

// frenzyNote adds Frenzy to the preview of a Berserker's Strength attack while
// it rages, attacks recklessly and has not hit yet this turn.
func frenzyNote(p *ActionPreview, sheet *srd521.CharacterSheet, encounter *combat.Encounter, ability string) {
	if srd521.HasFeature(sheet, srd521.FeatureFrenzy) && encounter.PlayerRage() != nil && encounter.PlayerReckless() && !encounter.Budget.FrenzyDealt && ability == "strength" {
		p.Options = append(p.Options, fmt.Sprintf("Frenzy: if this is your first hit this turn, it deals an extra %dd6 damage of the same type.", srd521.RageDamage(sheet)))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/barbarian/berserker/frenzy")
	}
}

// stunTargets leaves only the creatures whose Constitution saving throw is
// known, which Stunning Strike needs, and says why when none is.
func stunTargets(p *ActionPreview, result *StoredAction) string {
	legal, last := []MartialTarget{}, ""
	for _, target := range result.Targets {
		_, err := target.ConstitutionSave()
		if err == nil {
			legal = append(legal, target)
			continue
		}
		last = "Clarify this creature's saving throws: " + err.Error() + "."
		for i := range p.Targets {
			if p.Targets[i].ID == target.ID {
				p.Targets[i].UnavailableReason = last
			}
		}
	}
	if len(legal) == 0 {
		return last
	}
	result.Targets = legal
	return ""
}

// stunNote says what Stunning Strike does.
func stunNote(sheet *srd521.CharacterSheet) string {
	return fmt.Sprintf("Stunning Strike: the first hit this turn may spend 1 Focus Point (once per turn); nothing is spent if no strike hits. The target makes a Constitution saving throw against DC %d. On a failure it is Stunned until the start of your next turn. On a success its Speed is halved and the next attack roll against it before then has Advantage.", sheet.FocusSaveDC.Value)
}
