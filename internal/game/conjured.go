package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// prepareConjured offers a follow-up of the caster's live conjured area: the
// creatures to spare or to force again, or the spectral pack's ruled move.
func prepareConjured(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget) (string, error) {
	plan.Targets = []CohortTarget{self}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc == nil || enc.Status != "active" || enc.Active().ID != pc.ID || enc.Zone == nil || enc.Zone.Spell != plan.Spell.ID || enc.Zone.CasterID != pc.ID {
		return plan.Spell.Label + " needs your live area on your turn in an active encounter.", nil
	}
	if plan.Choice != srd521.ConjurePackMove {
		plan.Targets = nil
		for _, a := range enc.Actors {
			// An elemental spirit leaves your allies alone by itself.
			if a.Ally && plan.Spell.ID == srd521.ConjureElementalSpell {
				continue
			}
			if a.ID != pc.ID && slices.Contains(enc.Zone.Spared, a.ID) == (plan.Choice == srd521.ConjuredForce) {
				plan.Targets = append(plan.Targets, CohortTarget{ID: a.ID, Kind: "creature", Name: a.Name})
			}
		}
		if len(plan.Targets) == 0 {
			return "No creature can be chosen for this.", nil
		}
		return "", nil
	}
	if enc.Budget.Moved == 0 {
		return "The pack moves only when you move on your turn: move first.", nil
	}
	if enc.Zone.PackMoved == enc.TurnKey() {
		return "The pack already moved this turn.", nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	var r PackPlacement
	m := ReadLivePack(ctx, db, campaign.ID, pc, now)
	if m == nil || !readContact(pc.Stats, PackMoveKey, &r) || !r.Ruling.Valid() || r.Ruling.Travel == nil || r.Ruling.Actor != pc.ID ||
		*r.Ruling.Cast != m.Cast || r.Ruling.Scene != m.Scene || r.Revision == "" || r.Revision != PackPose(pc, enc) {
		return "Moving the pack needs a current ruled destination: visible, unoccupied and within 30 feet.", nil
	}
	plan.Pack = &r
	plan.Targets[0].Name = "Ruled spectral pack destination"
	return "", nil
}

// PackProximity is the ruled area of the pack at a move's destination: the
// creatures within 10 feet of it that the caster can see.
func PackProximity(ruling PackRuling) AreaRuling {
	hidden, clear, size := false, true, 10
	return AreaRuling{Profile: areaProfile, Location: ruling.Scene, Hidden: &hidden, Distance: ruling.Distance, ClearPath: &clear, Size: &size,
		Creatures: append([]uuid.UUID{}, ruling.Creatures...), Half: []uuid.UUID{}, ThreeQuarters: []uuid.UUID{}, Objects: []uuid.UUID{}}
}
