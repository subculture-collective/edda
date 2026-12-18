package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type SanctumPlacementInput struct {
	srd521.SanctumCube
	Distance  *int  `json:"distance_feet"`
	Known     *bool `json:"known_point"`
	ClearPath *bool `json:"clear_path"`
}

func (p SanctumPlacementInput) Valid() bool {
	return p.SanctumCube.Valid() && p.Distance != nil && *p.Distance >= 0 && *p.Distance <= srd521.PrivateSanctumReach &&
		p.Known != nil && *p.Known && p.ClearPath != nil && *p.ClearPath
}

type SanctumPlacement struct {
	SanctumPlacementInput
	At int `json:"campaign_second"`
}

type SanctumPlan struct {
	Placement SanctumPlacement
	Prior     *srd521.SanctumWard
	Wards     map[uuid.UUID]srd521.SanctumWard
}

func ReadSanctumWards(stats []byte) (map[uuid.UUID]srd521.SanctumWard, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	wards := map[uuid.UUID]srd521.SanctumWard{}
	if raw, ok := envelope[srd521.PrivateSanctumWardsKey]; ok {
		if err := json.Unmarshal(raw, &wards); err != nil || wards == nil {
			return nil, fmt.Errorf("invalid Private Sanctum wards")
		}
		for id, ward := range wards {
			if !ward.Valid() || ward.Cube.Point != id {
				return nil, fmt.Errorf("invalid Private Sanctum ward")
			}
		}
	}
	return wards, nil
}

func preparePrivateSanctum(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const unavailable = "No known Private Sanctum cube is authorized for this scene."
	var p SanctumPlacement
	if pc.CurrentLocationID == nil || !readContact(pc.Stats, srd521.PrivateSanctumPlacementKey, &p) || !p.Valid() || p.Location != *pc.CurrentLocationID {
		return unavailable, nil
	}
	wards, err := ReadSanctumWards(pc.Stats)
	if err != nil {
		return unavailable, nil
	}
	result := &SanctumPlan{Placement: p, Wards: wards}
	if existing, ok := wards[p.Point]; ok {
		if !existing.Valid() || existing.Caster != pc.ID || !existing.Cube.SamePoint(p.SanctumCube) || existing.StartedAt > now {
			return unavailable, nil
		}
		result.Prior = &existing
	}
	status := plan.Choice == srd521.PrivateSanctumStatus
	if status && result.Prior == nil || !status && p.At != now {
		return unavailable, nil
	}
	var actual uuid.UUID
	sql := `SELECT id FROM locations WHERE campaign_id=$1 AND id=$2`
	if lock {
		sql += " FOR UPDATE"
	}
	if err := db.QueryRow(ctx, sql, campaign.ID, p.Location).Scan(&actual); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return unavailable, nil
		}
		return "", err
	}
	plan.PrivateSanctum = result
	plan.Targets = []CohortTarget{{ID: p.Point, Kind: "sanctum", Name: "Known cube origin"}}
	return "", nil
}
