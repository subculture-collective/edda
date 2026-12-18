package game

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

type ClairvoyancePlan struct {
	Ruling           srd521.ClairvoyanceRuling
	LocationRevision time.Time
	Path             uuid.UUID
	DoorRaw          []byte
	Focus            *CohortMaterial
}

// ReadClairvoyanceLocation consumes real same-campaign location records and
// explicit GM familiarity. An obvious behind-door location additionally
// requires the existing directed connection and actual known door authority;
// it doesn't expose the unseen destination's name, map, occupants or lore.
func ReadClairvoyanceLocation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, r srd521.ClairvoyanceRuling, lock bool) (*ClairvoyancePlan, error) {
	if pc.CurrentLocationID == nil || !r.Valid(*pc.CurrentLocationID) {
		return nil, nil
	}
	p := &ClairvoyancePlan{Ruling: r}
	var known, visited bool
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	err := db.QueryRow(ctx, `SELECT player_known,player_visited,updated_at FROM locations WHERE campaign_id=$1 AND id=$2`+suffix, campaign.ID, r.Destination).Scan(&known, &visited, &p.LocationRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	switch r.Familiarity {
	case "seen":
		if !known {
			return nil, nil
		}
	case "visited":
		if !visited {
			return nil, nil
		}
	case "obvious-behind-door":
		doors, err := readKnownDoors(ctx, db, campaign, pc, lock)
		if err != nil {
			return nil, err
		}
		for _, d := range doors {
			if d.ID == r.Door && d.Err == nil && d.Facts.DistanceFeet != nil && *d.Facts.DistanceFeet <= *r.DistanceFeet {
				p.DoorRaw = d.Raw
				break
			}
		}
		if len(p.DoorRaw) == 0 {
			return nil, nil
		}
		err = db.QueryRow(ctx, `SELECT id FROM location_connections WHERE campaign_id=$1 AND ((from_location_id=$2 AND to_location_id=$3) OR (bidirectional AND from_location_id=$3 AND to_location_id=$2)) ORDER BY id LIMIT 1`+suffix, campaign.ID, *pc.CurrentLocationID, r.Destination).Scan(&p.Path)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}
func clairvoyanceWardUnknown(ctx context.Context, db statedb.DBTX, campaign, destination uuid.UUID, now int, lock bool) (bool, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT stats FROM player_characters WHERE campaign_id=$1 AND stats ? $2 ORDER BY id`+suffix, campaign, srd521.PrivateSanctumWardsKey)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return false, err
		}
		wards, err := ReadSanctumWards(raw)
		if err != nil {
			return true, nil
		}
		for _, w := range wards {
			if w.Cube.Location == destination && w.Live(now) {
				return true, nil
			}
		}
	}
	return false, rows.Err()
}
func prepareClairvoyance(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const unavailable = "No qualified GM-authorized familiar or obvious sensor location within 1 mile."
	var r srd521.ClairvoyanceRuling
	if !readContact(pc.Stats, srd521.ClairvoyanceRulingKey, &r) {
		return unavailable, nil
	}
	p, err := ReadClairvoyanceLocation(ctx, db, campaign, pc, r, lock)
	if err != nil {
		return "", err
	}
	if p == nil {
		return unavailable, nil
	}
	// Without qualified point-to-cube geometry, refuse a destination with a
	// live ward instead of inferring a safe spot or exposing ward information.
	ward, err := clairvoyanceWardUnknown(ctx, db, campaign.ID, r.Destination, now+600, lock)
	if err != nil {
		return "", err
	}
	if ward {
		return unavailable, nil
	}
	identity := srd521.ClairvoyanceFocus(plan.Choice)
	if identity == "" {
		return "Choose seeing or hearing.", nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	for _, g := range gear {
		if g.Quantity != 1 {
			continue
		}
		id := readItemIdentity(g.Properties)
		if id.Unreadable || id.CoinRecord || id.Barding != "" {
			continue
		}
		var raw map[string]json.RawMessage
		if json.Unmarshal(g.Properties, &raw) != nil {
			continue
		}
		var key string
		var value int
		if json.Unmarshal(raw["srd521_id"], &key) != nil || key != identity || json.Unmarshal(raw["value_gp"], &value) != nil || value < 100 {
			continue
		}
		if p.Focus == nil || value < p.Focus.ValueGP {
			p.Focus = &CohortMaterial{ID: g.ID, Quantity: 1, ValueGP: value}
		}
	}
	if p.Focus == nil {
		return "Clairvoyance needs the matching owned glass eye or jeweled horn worth 100+ GP, retained.", nil
	}
	plan.Clairvoyance = p
	plan.Material = p.Focus
	return "", nil
}
