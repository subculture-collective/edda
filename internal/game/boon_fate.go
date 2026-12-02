package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// applyFate previews the player's decision on a foe's hit waiting for Boon of
// Fate's Improve Fate: subtract 2d4 from the attack roll, or decline. Nothing
// is rolled or spent by the preview.
func applyFate(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	trigger := encounter.Reaction.Pending
	if intent.Kind != combat.EncounterFate && intent.Kind != combat.EncounterDecline {
		refuse("Choose Improve Fate or decline it before continuing.")
		return
	}
	hit := trigger.Fate
	entry := srd521.FatePenalty
	if intent.Kind == combat.EncounterDecline {
		entry = ""
	}
	if hit == nil || hit.Attack == nil || intent.EntryID != entry || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || encounter.Active().Player || encounter.Active().ID != trigger.TargetID {
		refuse("This Improve Fate trigger is unavailable.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/feats/boon-of-fate"}
	attack := hit.Attack
	waiting := fmt.Sprintf("%s's %s %s (total %d against your Armor Class %d) for %d %s damage, which is waiting.", encounter.Active().Name, attack.Weapon, attack.Outcome, attack.Total, hit.ArmorClass, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{waiting + " Declining keeps your Improve Fate use; the hit stands, and a Reaction to it may still be offered."}
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		refuse("Action previews are unavailable for this character build.")
		return
	}
	if reason := srd521.FateReason(sheet); reason != "" {
		refuse(reason)
		return
	}
	if !srd521.CanFateAttack(sheet, attack, encounter.Space.DistanceFeet) {
		refuse("This Improve Fate trigger is unavailable.")
		return
	}
	p.Costs = []ActionCost{{ResourceID: srd521.FateResource, Amount: 1}}
	p.Options = []string{waiting + fmt.Sprintf(" Improve Fate rolls 2d4 and subtracts the total from the attack roll; below %d it misses and deals no damage. It is not a Reaction, and it spends your one use until you roll Initiative or finish a Short or Long Rest.", hit.ArmorClass)}
}
