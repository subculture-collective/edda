package engine

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// standInMirage has the terrain of the caster's Mirage Arcane slow and stop the creatures
// of the fight that the storyteller named (combat/mirage.go).
func standInMirage(plan *game.CohortPlan, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	if !activeEncounter(encounter) || plan.Story.Terrain == nil {
		return ErrActionRefresh
	}
	encounter.Mirage = plan.Story.Terrain
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: plan.Story.Walks()})
	return nil
}
