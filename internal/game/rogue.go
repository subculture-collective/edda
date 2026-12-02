package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareSteadyAim previews the isolated Rogue's Steady Aim on its encounter
// turn: a Bonus Action before any movement, giving the next attack roll this
// turn Advantage and leaving Speed at 0. It rolls nothing.
func prepareSteadyAim(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Steady Aim requires the isolated Rogue of level 3 or higher.")
		return
	}
	if reason := srd521.SteadyAimReason(sheet, encounter.Budget.BonusAction, encounter.Budget.Moved); reason != "" {
		unavailable(reason)
		return
	}
	turn := *encounter
	turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
	if err := turn.Spend(pc.ID, combat.EncounterSteadyAim); err != nil {
		unavailable(err.Error())
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.SteadyAimSource}
	p.Options = []string{"Steady Aim: with a Bonus Action, your next attack roll this turn has Advantage. Your Speed is 0 until the end of this turn, and the Advantage ends with it."}
}

// applyUncannyDodge previews the decision on an NPC hit that is waiting for
// the Rogue's Uncanny Dodge Reaction. No damage has been applied.
func applyUncannyDodge(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	trigger := encounter.Reaction.Pending
	if intent.Kind != combat.EncounterUncannyDodge && intent.Kind != combat.EncounterDecline {
		refuse("Choose or decline the pending reaction before continuing.")
		return
	}
	attack := trigger.Deflect.Attack
	if intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || attack == nil || encounter.Active().Player || encounter.Active().ID != trigger.TargetID {
		refuse("This reaction trigger is unavailable.")
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		refuse("Action previews are unavailable for this character build.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/rogue/uncanny-dodge", "srd-5.2.1:content/combat/reactions"}
	hit := fmt.Sprintf("%s's %s hit you for %d %s damage, which is waiting.", encounter.Active().Name, attack.Weapon, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{hit + " Declining spends no Reaction; you take it and the creature's turn resumes."}
		return
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendDeflect(); err != nil {
		refuse(err.Error())
		return
	}
	if !srd521.CanUncannyDodge(sheet, attack, encounter.PlayerSeesFoe()) {
		refuse("Uncanny Dodge needs an attacker you can see.")
		return
	}
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
	p.Options = []string{fmt.Sprintf("%s Uncanny Dodge halves it, rounded down, to %d before any Resistance.", hit, attack.Damage/2)}
}
