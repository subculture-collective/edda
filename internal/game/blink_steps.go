package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareBlinkSteps previews the Boon of Dimensional Travel's teleport. It
// reads the trusted destination ruling (the one Misty Step reads: at most 30
// feet, seen, unoccupied) and writes nothing. Every refusal of a destination
// is the same, so a refusal discloses nothing about what stands there.
func prepareBlinkSteps(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !srd521.HasFeat(sheet, srd521.FeatBoonOfDimensionalTravel) {
		unavailable("Blink Steps requires the Boon of Dimensional Travel.")
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Blink Steps requires your active encounter turn.")
		return
	}
	if !encounter.Budget.BlinkWindow {
		unavailable("Blink Steps follow an Attack or Magic action immediately.")
		return
	}
	tp, ok := ReadTeleport(pc.Stats, pc.CurrentLocationID)
	if !ok {
		unavailable("Blink Steps need a ruled unoccupied space you can see within 30 feet.")
		return
	}
	after, err := tp.Preview(encounter)
	if err != nil {
		unavailable(err.Error())
		return
	}
	p.Modifier, p.Targets, p.CostStatus = nil, []ActionTarget{}, "fixture-only"
	p.Costs = []ActionCost{}
	p.SourceIDs = []string{"srd-5.2.1:content/feats/boon-of-dimensional-travel"}
	p.Options = []string{fmt.Sprintf("Blink Steps: immediately after your Attack or Magic action, you teleport %d feet to the ruled unoccupied space you can see. It costs no action, provokes no Opportunity Attack, and %s.", tp.Distance, after)}
}
