package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Investment of the Chain Master in an encounter (docs/summons.md): the Bonus
// Action command that makes the familiar attack, and the Reaction that gives
// it Resistance against a hit.

// InvestedFamiliar is the player's living familiar in the encounter that
// Investment of the Chain Master infused, or nil.
func InvestedFamiliar(encounter *combat.Encounter, pc uuid.UUID) *combat.EncounterActor {
	for _, a := range encounter.Allies() {
		if f := a.Foe; f != nil && f.Summon != nil && f.Summon.Familiar() && f.Summon.Investment != "" && f.Summon.CasterID == pc.String() && a.HP > 0 {
			return &a
		}
	}
	return nil
}

func prepareFamiliarCommand(p *ActionPreview, intent ActionIntent, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/invocations/investment-of-the-chain-master", srd521.PactOfTheChainSource}
	familiar := InvestedFamiliar(encounter, pc.ID)
	switch {
	case intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0:
		p.Reason = "Choose the familiar's attack."
		return
	case familiar == nil:
		p.Reason = "No familiar infused by Investment of the Chain Master is in this encounter."
		return
	case familiar.IsIncapacitated() || familiar.CantTakeActions():
		p.Reason = "Your familiar can't act."
		return
	}
	attack, err := srd521.FamiliarAttack(*familiar.Foe.Summon, intent.EntryID)
	switch {
	case err != nil:
		p.Reason = err.Error()
	case encounter.EngagedFoe(familiar.ID) == nil && !encounter.CanReach(familiar.ID):
		p.Reason = "Your familiar can't get to a foe in one turn."
	case !encounter.Budget.BonusAction:
		p.Reason = "bonus action already spent"
	default:
		p.Options = []string{fmt.Sprintf("Investment of the Chain Master: %s takes the Attack action on its next turn, making one %s attack at +%d (%s damage).", familiar.Name, attack.Name, attack.Bonus, attack.DamageType)}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		p.Available, p.Reason = true, ""
	}
}

// applyFamiliarWard previews the decision on a hit that waits against the
// familiar.
func applyFamiliarWard(result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	trigger := encounter.Reaction.Pending
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/invocations/investment-of-the-chain-master", "srd-5.2.1:content/combat/reactions"}
	switch {
	case intent.Kind != combat.EncounterFamiliarWard && intent.Kind != combat.EncounterDecline:
		p.Reason = "Choose or decline the pending reaction before continuing."
		return
	case intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || encounter.Active().Player || encounter.Active().ID != trigger.TargetID:
		p.Reason = "This reaction trigger is unavailable."
		return
	}
	hit := trigger.FamiliarWard.Attack
	p.Options = []string{fmt.Sprintf("%s hit your familiar for %d %s damage. Your Reaction gives it Resistance to that hit's damage; declining spends nothing.", hit.Weapon, hit.Damage, hit.DamageType)}
	if intent.Kind == combat.EncounterFamiliarWard {
		if !encounter.Reaction.Available {
			p.Reason = "Your Reaction is spent."
			return
		}
		p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
	}
	p.Available, p.Reason = true, ""
}
