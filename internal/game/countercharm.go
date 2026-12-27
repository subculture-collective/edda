package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// applyCountercharm previews the Bard's decision on an effect that waits for it: roll the
// failed save again with Advantage, or let the effect have its way. Nothing is rolled or
// spent by the preview.
func applyCountercharm(result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	p.Available, p.Modifier = false, nil
	p.Targets, p.Costs = []ActionTarget{}, []ActionCost{}
	p.CostStatus = "encounter"
	foe, trigger := encounter.Striker(), encounter.Reaction.Pending.Charm
	switch {
	case intent.Kind != srd521.CountercharmAction && intent.Kind != combat.EncounterDecline:
		p.Reason = "Choose or decline the pending reaction before continuing."
		return
	case intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || foe == nil:
		p.Reason = "This reaction trigger is unavailable."
		return
	}
	p.SourceIDs = []string{"srd-5.2.1:content/bard/countercharm", "srd-5.2.1:content/combat/reactions", "srd-5.2.1:content/d20-tests/advantage-disadvantage", "srd-5.2.1:content/rules-glossary/" + trigger.Condition}
	waiting := fmt.Sprintf("You failed the saving throw against %s's %s (total %d), which gives you the %s condition.", foe.Name, trigger.Effect, trigger.Save.Total, titled(trigger.Condition))
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{waiting + " Declining spends nothing: the effect takes hold, and the creature's turn resumes."}
	} else {
		if !encounter.Reaction.Available {
			p.Reason = "Your Reaction is spent."
			return
		}
		p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
		how := "with Advantage: two new d20s, and the higher one counts."
		if trigger.Hindered {
			how = "on one new d20: Countercharm's Advantage and your Disadvantage cancel out."
		}
		p.Options = []string{waiting + " Spend your Reaction to roll that save again " + how}
	}
	p.Available, p.Reason = true, ""
}
