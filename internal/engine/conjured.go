package engine

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// confirmConjured commits a follow-up of a live conjured area.
func confirmConjured(enc *combat.Encounter, p *game.CohortPlan, target game.CohortTarget, r *srd521.CohortCastReceipt) error {
	if !activeEncounter(enc) || enc.Zone == nil || enc.Zone.Spell != p.Spell.ID {
		return ErrActionRefresh
	}
	zone := enc.Zone
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	}
	switch p.Choice {
	case srd521.ConjuredSpare:
		zone.Spared = append(zone.Spared, target.ID)
		result("is spared: " + p.Spell.Label + " forces no save from it until you force saves again")
	case srd521.ConjuredForce:
		zone.Spared = slices.DeleteFunc(slices.Clone(zone.Spared), func(id uuid.UUID) bool { return id == target.ID })
		result("can be forced to save against " + p.Spell.Label + " again")
	default:
		return ErrActionRefresh
	}
	return nil
}
