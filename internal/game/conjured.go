package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// prepareConjured offers the creatures that the caster's live conjured area can spare, or
// force to save again.
func prepareConjured(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget) (string, error) {
	plan.Targets = []CohortTarget{self}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc == nil || enc.Status != "active" || enc.Active().ID != pc.ID || enc.Zone == nil || enc.Zone.Spell != plan.Spell.ID || enc.Zone.CasterID != pc.ID {
		return plan.Spell.Label + " needs your live area on your turn in an active encounter.", nil
	}
	plan.Targets = nil
	for _, a := range enc.Actors {
		// These areas leave the caster and the caster's allies alone by themselves.
		if a.ID != pc.ID && !a.Ally && slices.Contains(enc.Zone.Spared, a.ID) == (plan.Choice == srd521.ConjuredForce) {
			plan.Targets = append(plan.Targets, CohortTarget{ID: a.ID, Kind: "creature", Name: a.Name})
		}
	}
	if len(plan.Targets) == 0 {
		return "No creature can be chosen for this.", nil
	}
	return "", nil
}
