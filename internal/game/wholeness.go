package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareWholeness previews the Open Hand Monk's Wholeness of Body with a
// Bonus Action on the player's encounter turn. It heals only the Monk and
// rolls nothing.
func prepareWholeness(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Wholeness of Body needs a Warrior of the Open Hand of Monk level 6.")
		return
	}
	if reason := srd521.WholenessReason(sheet); reason != "" {
		unavailable(reason)
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	current, maximum := 0, 0
	for _, r := range sheet.Resources {
		if r.ID == srd521.FeatureWholenessOfBody {
			current, maximum = r.Current, r.Maximum
		}
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureWholenessOfBody, Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/wholeness-of-body", "srd-5.2.1:content/monk/martial-arts"}
	p.Options = []string{
		fmt.Sprintf("Wholeness of Body: with a Bonus Action, roll your Martial Arts die (1d%d) and regain that many Hit Points %+d (Wisdom), at least 1, up to your maximum. It heals only you.", srd521.MartialArtsDie(sheet.MonkLevel), sheet.Abilities["wisdom"].Modifier.Value),
		fmt.Sprintf("Spend 1 of %d remaining uses (%d per Long Rest, your Wisdom modifier and at least 1). Only a Long Rest restores them.", current, maximum),
	}
}
