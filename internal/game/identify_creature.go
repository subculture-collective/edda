package game

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// identifiable are the creatures that Identify can be cast on: the caster and whoever is
// willing beside it. Nondetection, or an Amulet of Proof against Detection and Location,
// keeps a creature from being the target of a Divination
// spell, and under Mind Blank no spell gathers information about it.
func identifiable(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, lock bool) ([]CohortTarget, error) {
	needs := cohortNeeds{rangeFeet: 5, willing: true}
	characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	characters = append([]CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}, living(characters)...)
	out := slices.DeleteFunc(characters, func(t CohortTarget) bool {
		if _, amulet := srd521.WornRing(t.Raw, srd521.AmuletAgainstMagicID, now); amulet != "" {
			return true
		}
		effects, err := srd521.DecodeRangerEffects(t.Raw)
		return err != nil || slices.ContainsFunc(effects, func(e srd521.RangerEffect) bool {
			return (e.Spell == srd521.NondetectionSpell || e.Spell == srd521.MindBlankSpell) && e.StartedAt <= now && now < e.ExpiresAt
		})
	})
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil || len(creatures) == 0 {
		return out, err
	}
	ids := make([]uuid.UUID, len(creatures))
	for i, t := range creatures {
		ids[i] = t.ID
	}
	rows, err := database.Query(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND id=ANY($2) AND properties ? 'srd521_object'`, campaign.ID, ids)
	if err != nil {
		return nil, fmt.Errorf("read the objects here: %w", err)
	}
	objects, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("read the objects here: %w", err)
	}
	return append(out, slices.DeleteFunc(creatures, func(t CohortTarget) bool { return slices.Contains(objects, t.ID) })...), nil
}

// creatureFinding is what Identify learns of a creature: only the ongoing spells on it.
func creatureFinding(t CohortTarget, on map[uuid.UUID][]string) IdentifyFinding {
	return IdentifyFinding{Item: t.ID, Info: srd521.IdentifiedObject{Name: t.Name, Creature: true, Properties: []string{}, Ongoing: append([]string{}, on[t.ID]...)}}
}

// Identified is what a finished Identify learns of its target at campaign second now, or
// nil when there is nothing to learn it from any more.
func (p *CohortPlan) Identified(ctx context.Context, database statedb.DBTX, campaign, caster, target uuid.UUID, now int) (*srd521.IdentifiedObject, error) {
	i := slices.IndexFunc(p.Targets, func(t CohortTarget) bool { return t.ID == target })
	if i < 0 {
		return nil, nil
	}
	if p.Targets[i].Kind != "item" {
		on, err := spellsOn(ctx, database, campaign, now)
		if err != nil {
			return nil, err
		}
		found := creatureFinding(p.Targets[i], on)
		return &found.Info, nil
	}
	found, err := ReadIdentifyFinding(ctx, database, campaign, caster, target, now, true)
	if err != nil || found == nil {
		return nil, err
	}
	return &found.Info, nil
}
