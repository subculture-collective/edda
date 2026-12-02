package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const naturesVeilSource = "srd-5.2.1:content/ranger/natures-veil"

// prepareNaturesVeil previews the isolated Ranger's Nature's Veil: a Bonus
// Action on its own encounter turn that makes it Invisible until the end of
// its next turn. It rolls and writes nothing.
func prepareNaturesVeil(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Nature's Veil requires the isolated class feature Ranger of level 14 or more.")
		return
	}
	if reason := srd521.NaturesVeilReason(sheet); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Nature's Veil requires your active encounter turn.")
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	if encounter.VeilOf(pc.ID) != nil {
		unavailable("Nature's Veil is already active.")
		return
	}
	left, maximum := resourceOf(sheet, srd521.FeatureNaturesVeil)
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureNaturesVeil, Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{naturesVeilSource, "srd-5.2.1:content/rules-glossary/invisible"}
	p.Options = []string{
		fmt.Sprintf("Nature's Veil: with a Bonus Action, spend 1 of %d uses (%d of %d remain) and have the Invisible condition until the end of your next turn (round %d).", maximum, left, maximum, encounter.Round+1),
		"It hides nothing else: a creature that perceives you another way, such as with Blindsight, still sees you, and it makes no Hide check and keeps no location secret. A Long Rest regains every use.",
	}
}
