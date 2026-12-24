package game

import (
	"context"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

type ScryingLocationPlan struct {
	Ruling   srd521.ScryingLocationRuling
	Revision time.Time
}

func ReadScryingLocation(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, r srd521.ScryingLocationRuling, lock bool) (*ScryingLocationPlan, error) {
	if pc.CurrentLocationID == nil || !r.Valid(*pc.CurrentLocationID) {
		return nil, nil
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	p := &ScryingLocationPlan{Ruling: r}
	var known, visited bool
	err := db.QueryRow(ctx, `SELECT player_known,player_visited,updated_at FROM locations WHERE campaign_id=$1 AND id=$2`+suffix, campaign, r.Location).Scan(&known, &visited, &p.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Discovery alone is not prior sight: the authenticated GM has explicitly
	// attested Seen, and the place must also be known or visited in real state.
	if !known && !visited {
		return nil, nil
	}
	return p, nil
}
func prepareScryingLocation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const reason = "Scrying a location needs actual GM-authorized prior sight of an existing known location."
	var r srd521.ScryingLocationRuling
	if !readContact(pc.Stats, srd521.ScryingLocationRulingKey, &r) {
		return reason, nil
	}
	p, err := ReadScryingLocation(ctx, db, campaign.ID, pc, r, lock)
	if err != nil {
		return "", err
	}
	if p == nil {
		return reason, nil
	}
	blocked, err := SecuredAgainst(ctx, db, campaign.ID, r.Location, now+600, lock, srd521.SanctumSensors)
	if err != nil {
		return "", err
	}
	if blocked {
		return reason, nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	material := plan.scryingFocus(gear)
	if material == nil {
		return "Scrying needs an owned focus worth 1,000+ GP, retained.", nil
	}
	plan.Scrying = &ScryingPlan{Fixed: p, Focus: material}
	plan.Material = material
	return "", nil
}
