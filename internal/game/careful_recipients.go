package game

import (
	"context"
	"math"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type CarefulRecipients struct {
	Limit   int                `json:"limit"`
	Targets []CarefulRecipient `json:"targets"`
}

type CarefulRecipient struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
}

// publicCarefulRecipients intersects one already-validated area with the same
// known, sighted targets used by ordinary creature spells. It never projects
// the raw area, actor facts, HP or tactics. A current encounter is stricter.
func publicCarefulRecipients(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, area *CohortArea, sheet *srd521.CharacterSheet, lock bool) (*CarefulRecipients, error) {
	out := &CarefulRecipients{Limit: srd521.MetamagicCharismaLimit(sheet), Targets: []CarefulRecipient{}}
	if area == nil {
		return out, nil
	}
	conditions, err := casterConditions(ctx, database, campaign, pc)
	if err != nil || conditions.Has(srd521.ConditionBlinded) {
		return out, err
	}
	needs := cohortNeeds{rangeFeet: math.MaxInt, visible: true}
	visible, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	actors, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	visible = append(visible, actors...)
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	for _, actor := range area.Creatures {
		if actor.ID == pc.ID || !slices.ContainsFunc(visible, func(seen CohortTarget) bool { return seen.ID == actor.ID }) {
			continue
		}
		if encounter != nil && encounter.Status == "active" {
			space := encounter.SpaceOf(actor.ID)
			if space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || encounter.Unseen(actor.ID) {
				continue
			}
		}
		out.Targets = append(out.Targets, CarefulRecipient{ID: actor.ID, Label: actor.Name})
	}
	return out, nil
}
