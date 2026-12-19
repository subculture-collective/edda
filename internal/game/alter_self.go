package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func prepareAlterSelf(pc domain.PlayerCharacter, plan *CohortPlan, now int, self CohortTarget) string {
	form := plan.Choice
	if next, changing := srd521.AlterSelfChange(form); changing {
		if ActiveAlterSelf(pc.Stats, pc.ID, now) == nil {
			return "Changing form requires your own active Alter Self."
		}
		form = next
	}
	if form == srd521.AlterSelfAppearance {
		var ruling srd521.AlterSelfAppearanceRuling
		if !readContact(pc.Stats, srd521.AlterSelfAppearanceRulingKey, &ruling) || !ruling.Valid() {
			return "Alter Self appearance needs an unused GM cosmetic ruling with unchanged size and basic shape."
		}
		plan.AlterSelfAppearance = &ruling
	}
	plan.Targets = []CohortTarget{self}
	return ""
}
