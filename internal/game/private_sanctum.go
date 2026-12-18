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
	return p.SanctumCube.Valid() && p.Side <= srd521.PrivateSanctumMaxCube && p.Distance != nil && *p.Distance >= 0 && *p.Distance <= srd521.PrivateSanctumReach &&
		p.Known != nil && *p.Known && p.ClearPath != nil && *p.ClearPath
}

type SanctumPlacement struct {
	SanctumPlacementInput
	At int `json:"campaign_second"`
}

type SanctumPlan struct {
	Placement SanctumPlacement
	Prior     *srd521.SanctumWard
	Wards     map[string]srd521.SanctumWard
	Cube      srd521.SanctumCube
}

func ReadSanctumWards(stats []byte) (map[string]srd521.SanctumWard, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	wards := map[string]srd521.SanctumWard{}
	if raw, ok := envelope[srd521.PrivateSanctumWardsKey]; ok {
		var stored map[string]srd521.SanctumWard
		if err := json.Unmarshal(raw, &stored); err != nil || stored == nil {
			return nil, fmt.Errorf("invalid Private Sanctum wards")
		}
		for key, ward := range stored {
			footprint := ward.Cube.Footprint()
			_, duplicate := wards[footprint]
			if !ward.Valid() || duplicate || key != footprint && (ward.PaidSlot != 0 || key != ward.Cube.Point.String()) {
				return nil, fmt.Errorf("invalid Private Sanctum ward")
			}
			wards[footprint] = ward
		}
	}
	return wards, nil
}

func preparePrivateSanctum(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot, now int, lock bool) (string, error) {
	const unavailable = "No known Private Sanctum cube is authorized for this scene."
	var p SanctumPlacement
	if pc.CurrentLocationID == nil || !readContact(pc.Stats, srd521.PrivateSanctumPlacementKey, &p) || !p.Valid() || p.Location != *pc.CurrentLocationID {
		return unavailable, nil
	}
	wards, err := ReadSanctumWards(pc.Stats)
	if err != nil {
		return unavailable, nil
	}
	status := plan.Choice == srd521.PrivateSanctumStatus
	cube := p.SanctumCube
	if !status {
		var ok bool
		cube, ok = srd521.SanctumCubeForSlot(p.SanctumCube, slot, plan.Choice == srd521.PrivateSanctumExpand)
		if !ok {
			if plan.Choice == srd521.PrivateSanctumExpand {
				return "Expanding Private Sanctum needs a level 5 or higher paid slot and a valid expanded cube.", nil
			}
			return "Private Sanctum needs a level 4 or higher slot.", nil
		}
	}
	result := &SanctumPlan{Placement: p, Wards: wards, Cube: cube}
	for _, existing := range wards {
		if existing.Cube.Point != p.Point {
			continue
		}
		if existing.Caster != pc.ID || !existing.Cube.SamePoint(p.SanctumCube) || existing.StartedAt > now {
			return unavailable, nil
		}
		if !status && existing.Cube.Side != cube.Side {
			continue
		}
		if result.Prior == nil || existing.StartedAt > result.Prior.StartedAt ||
			existing.StartedAt == result.Prior.StartedAt && existing.Cube.Side < result.Prior.Cube.Side {
			prior := existing
			result.Prior = &prior
		}
	}
	if status && result.Prior != nil {
		result.Cube = result.Prior.Cube
	}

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
