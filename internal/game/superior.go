package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareSuperior previews the Monk's Superior Defense at the start of its own
// encounter turn. It spends no action, Bonus Action or movement, and rolls
// nothing.
func prepareSuperior(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Superior Defense needs a Monk of level 18.")
		return
	}
	switch reason := srd521.SuperiorDefenseReason(sheet); {
	case reason != "":
		unavailable(reason)
		return
	case encounter.Budget.Acted:
		unavailable("Superior Defense is chosen at the start of your turn, before you use an action, Bonus Action or movement.")
		return
	case encounter.SuperiorOf(pc.ID) != nil:
		unavailable("Superior Defense is already active.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: srd521.FeatureMonksFocus, Amount: srd521.SuperiorFocus}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/monk/superior-defense", "srd-5.2.1:content/rules-glossary/resistance"}
	p.Options = []string{fmt.Sprintf("Superior Defense: at the start of your turn, spend %d Focus Points (you have %d). For 1 minute (%d rounds) or until you have the Incapacitated condition, you have Resistance to every damage type except Force. It takes none of your turn.", srd521.SuperiorFocus, srd521.FocusLeft(sheet), srd521.SuperiorDefenseRounds)}
}

// prepareEndPalm previews ending the Open Hand Monk's Quivering Palm
// vibrations harmlessly. It takes no action and does no damage.
func prepareEndPalm(pc domain.PlayerCharacter, intent ActionIntent, now int, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !srd521.HasFeature(sheet, srd521.FeatureQuiveringPalm) {
		unavailable("Quivering Palm needs a Warrior of the Open Hand of Monk level 17.")
		return
	}
	if !sheet.QuiveringPalm.Live(now) {
		unavailable("No creature is under your Quivering Palm.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/quivering-palm"}
	p.Options = []string{fmt.Sprintf("End the vibrations in %s harmlessly. It takes no action and does no damage; no Focus Point is returned.", sheet.QuiveringPalm.Target)}
}
