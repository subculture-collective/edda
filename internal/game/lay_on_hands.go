package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// LayOnHandsTargetOf is the creature the isolated Paladin's Lay On Hands
// touches in the two-actor encounter: the Paladin itself, with its Hit Points
// from the sheet and its conditions from the encounter. Nothing else is in the
// encounter to touch; a creature outside it is not offered.
func LayOnHandsTargetOf(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter) (srd521.LayOnHandsTarget, bool) {
	for _, actor := range encounter.Actors {
		if actor.Player && actor.ID == pc.ID {
			return srd521.LayOnHandsTarget{ID: pc.ID.String(), Self: true, HP: sheet.HP.Value, MaxHP: sheet.MaxHP.Value, Conditions: actor.Conditions.Clone()}, true
		}
	}
	return srd521.LayOnHandsTarget{}, false
}

// prepareLayOnHands previews the isolated Paladin's Lay On Hands with a Bonus
// Action on the player's encounter turn. The only creature to touch is the
// Paladin itself. It rolls nothing: the entry names the healing points and
// whether to remove the Poisoned condition for 5 more.
func prepareLayOnHands(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Lay On Hands needs the isolated Paladin.")
		return
	}
	if reason := srd521.LayOnHandsReason(sheet); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Lay On Hands needs your active encounter turn.")
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	target, ok := LayOnHandsTargetOf(pc, sheet, encounter)
	if !ok {
		unavailable("Lay On Hands needs your active encounter turn.")
		return
	}
	plan, err := srd521.LayOnHandsPlanOf(sheet, target, intent.EntryID)
	if err != nil {
		unavailable(err.Error())
		return
	}
	if err := srd521.CheckLayOnHandsPlan(envelope.Build, sheet, target, plan); err != nil {
		unavailable(err.Error())
		return
	}
	healing, poison := plan.Healing, plan.Poison
	pool, maximum := resourceOf(sheet, srd521.FeatureLayOnHands)
	cost := plan.Cost()
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureLayOnHands, Amount: cost}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/paladin/lay-on-hands"}
	p.Options = []string{
		fmt.Sprintf("Lay On Hands: with a Bonus Action, touch yourself and spend %d of %d pool points (%d left), restoring %d Hit Points (%d to %d).", cost, pool, pool-cost, healing, target.HP, target.HP+healing),
	}
	if healing == 0 {
		p.Options[0] = fmt.Sprintf("Lay On Hands: with a Bonus Action, touch yourself and spend %d of %d pool points (%d left); no Hit Points are restored.", cost, pool, pool-cost)
	}
	if poison {
		p.Options = append(p.Options, fmt.Sprintf("The Poisoned condition is removed for %d of those points; they heal nothing.", srd521.PoisonedRemovalCost))
	}
	if len(plan.Ends) > 0 {
		p.Options = append(p.Options, fmt.Sprintf("Restoring Touch ends %d chosen condition instance(s) for %d points each; those points heal nothing, and every other instance stays.", len(plan.Ends), srd521.RestoringTouchCost))
	}
	p.Options = append(p.Options, fmt.Sprintf("The pool holds %d points (%d per Paladin level). Only a Long Rest restores it. Another creature cannot be touched in this two-actor encounter.", maximum, srd521.LayOnHandsPerLevel))
}
