package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// ShieldSlot is the lowest slot level at which the caster could cast Shield
// now, or 0 with the reason it can't. slot 0 asks for any level; another value
// checks that level only.
func ShieldSlot(stats []byte, sheet *srd521.CharacterSheet, slot int) (int, string) {
	return reactionSpellSlot(stats, sheet, srd521.ShieldSpell, "", slot)
}

// applyShield previews the caster's decision on a hit waiting for it: cast
// Shield with a slot, or decline. Nothing is rolled or spent by the preview.
func applyShield(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	trigger := encounter.Reaction.Pending
	if intent.Kind != combat.EncounterShield && intent.Kind != combat.EncounterDecline {
		refuse("Choose or decline the pending reaction before continuing.")
		return
	}
	hit := trigger.Shield
	if hit == nil || hit.Attack == nil || intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || (intent.Kind == combat.EncounterDecline && intent.SlotLevel != 0) || encounter.Active().Player || encounter.Active().ID != trigger.TargetID {
		refuse("This reaction trigger is unavailable.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.SourceID(srd521.ShieldSpell), "srd-5.2.1:content/combat/reactions"}
	attack := hit.Attack
	waiting := fmt.Sprintf("%s's %s %s (total %d against your Armor Class %d) for %d %s damage, which is waiting.", encounter.Active().Name, attack.Weapon, attack.Outcome, attack.Total, hit.ArmorClass, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{waiting + " Declining spends no Reaction or spell slot; you take it and the creature's turn resumes."}
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		refuse("Action previews are unavailable for this character build.")
		return
	}
	if intent.SlotLevel < 1 {
		refuse("Choose the spell slot for Shield.")
		return
	}
	if _, reason := ShieldSlot(pc.Stats, sheet, intent.SlotLevel); reason != "" {
		refuse(reason)
		return
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendShield(); err != nil {
		refuse(err.Error())
		return
	}
	trial := *attack
	srd521.ApplyShield(&trial, hit.ArmorClass)
	outcome := "the hit still lands (a natural 20, or a total of " + fmt.Sprint(trial.Total) + " that meets it)"
	if trial.Outcome == "miss" {
		outcome = "the hit becomes a miss"
	}
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: fmt.Sprintf("spell-slot-%d", intent.SlotLevel), Amount: 1}}
	p.Options = []string{fmt.Sprintf("%s Shield (level %d slot, Reaction): +%d Armor Class until the start of your next turn, so %d to %d against this attack; %s.", waiting, intent.SlotLevel, srd521.ShieldArmorBonus, hit.ArmorClass, hit.ArmorClass+srd521.ShieldArmorBonus, outcome)}
}
