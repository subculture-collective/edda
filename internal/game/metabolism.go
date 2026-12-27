package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareMetabolism adds Uncanny Metabolism to an encounter start's preview. It
// returns why the Monk can't use it, or "". It rolls nothing.
func prepareMetabolism(pc domain.PlayerCharacter, p *ActionPreview) string {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return "Action previews are unavailable for this character build."
	}
	if reason := srd521.MetabolismReason(sheet); reason != "" {
		return reason
	}
	maximum := srd521.FocusPoints(sheet.MonkLevel)
	p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureUncannyMetabolism, Amount: 1})
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/monk/uncanny-metabolism", "srd-5.2.1:content/monk/martial-arts")
	if reason := sheet.NoHealing(); reason != "" {
		p.Options = append(p.Options, fmt.Sprintf("Uncanny Metabolism: as Initiative is rolled you regain all expended Focus Points (%d of %d remain). %s It works once until you finish a Long Rest.", srd521.FocusLeft(sheet), maximum, reason))
		return ""
	}
	p.Options = append(p.Options, fmt.Sprintf("Uncanny Metabolism: as Initiative is rolled you regain all expended Focus Points (%d of %d remain) and roll your Martial Arts die (1d%d), regaining that many Hit Points plus your Monk level (%d), up to your maximum. It works once until you finish a Long Rest.", srd521.FocusLeft(sheet), maximum, srd521.MartialArtsDie(sheet.MonkLevel), sheet.MonkLevel))
	return ""
}
