package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type LocalRouteReview struct {
	ActorID         uuid.UUID `json:"actor_id"`
	LocationID      uuid.UUID `json:"location_id"`
	Name            string    `json:"name"`
	Revision        string    `json:"revision"`
	Revealed        bool      `json:"revealed"`
	Routed          bool      `json:"routed"`
	destination, id uuid.UUID
	facts           []byte
}
type LocalRouteIntent struct {
	ActorID    uuid.UUID       `json:"actor_id"`
	LocationID uuid.UUID       `json:"location_id"`
	Name       string          `json:"name"`
	Revision   string          `json:"revision"`
	Facts      json.RawMessage `json:"facts,omitempty"`
}
type LocalRouteAvailability struct {
	ActorID    uuid.UUID `json:"actor_id"`
	LocationID uuid.UUID `json:"location_id"`
	Paces      []string  `json:"paces"`
}

func LocalRouteFacts(raw []byte) ([]byte, error) {
	r, e := ParseTravelRoute(raw)
	if e != nil || r.AltitudeFeet != nil || r.SpecialHours != nil || r.Scale != "" || r.PaceCheck != nil || r.ForestCheck != "" || r.TrackingDC != nil || r.ForageRations != nil {
		return nil, fmt.Errorf("declare ordinary land distance, terrain and road only")
	}
	if _, e = srd521.PlanTravel(r, srd521.PaceNormal); e != nil {
		return nil, e
	}
	return json.Marshal(r)
}
func localRouteBasis(c domain.Campaign, pc domain.PlayerCharacter, d uuid.UUID, name, fromRev, toRev string) string {
	b, _ := json.Marshal([]any{c.ID, pc.ID, pc.UpdatedAt, *pc.CurrentLocationID, d, name, fromRev, toRev})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func localRouteActor(c domain.Campaign, pc domain.PlayerCharacter) bool {
	return c.Status == domain.CampaignStatusActive && c.RulesVersion == domain.RulesVersionSRD521 && pc.CampaignID == c.ID && pc.Status == "active" && pc.HP > 0 && pc.CurrentLocationID != nil
}
func localRouteInactive(ctx context.Context, db statedb.DBTX, c uuid.UUID, lock bool) (bool, error) {
	enc, e := ReadEncounter(ctx, db, c)
	if e != nil || enc != nil && enc.Status == "active" {
		return false, e
	}
	party, e := ReadTravelParty(ctx, db, c, lock)
	return party == nil, e
}
func ReadLocalRouteReview(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, name string, lock bool) (*LocalRouteReview, error) {
	if !localRouteActor(c, pc) || !ValidBanditDisclosureName(name) {
		return nil, nil
	}
	ok, e := localRouteInactive(ctx, db, c.ID, lock)
	if !ok || e != nil {
		return nil, e
	}
	// Lock the origin and every exact-name row in UUID order before resolving the pair.
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, e := db.Query(ctx, `SELECT id,name,updated_at::text FROM locations WHERE campaign_id=$1 AND (id=$2 OR name=$3) ORDER BY id`+suffix, c.ID, *pc.CurrentLocationID, name)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	q := &LocalRouteReview{ActorID: pc.ID, LocationID: *pc.CurrentLocationID, Name: name}
	var fromRev, toRev string
	n := 0
	for rows.Next() {
		var id uuid.UUID
		var actual, rev string
		if e = rows.Scan(&id, &actual, &rev); e != nil {
			return nil, e
		}
		if id == q.LocationID {
			fromRev = rev
		}
		if actual == name {
			n++
			q.destination = id
			toRev = rev
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if n != 1 || q.destination == uuid.Nil || q.destination == q.LocationID || fromRev == "" {
		return nil, nil
	}
	q.Revision = localRouteBasis(c, pc, q.destination, name, fromRev, toRev)
	suffix = ""
	if lock {
		suffix = " FOR UPDATE"
	}
	found, e := db.Query(ctx, `SELECT id,facts FROM srd521_local_routes WHERE campaign_id=$1 AND actor_id=$2 AND origin_id=$3 AND destination_id=$4 AND (basis=$5 OR facts IS NOT NULL) ORDER BY (facts IS NOT NULL) DESC LIMIT 1`+suffix, c.ID, pc.ID, q.LocationID, q.destination, q.Revision)
	if e != nil {
		return nil, e
	}
	defer found.Close()
	if found.Next() {
		if e = found.Scan(&q.id, &q.facts); e != nil {
			return nil, e
		}
		q.Revealed = true
		q.Routed = len(q.facts) > 0
	}
	return q, found.Err()
}
func RecordLocalRouteName(ctx context.Context, db statedb.DBTX, c uuid.UUID, q *LocalRouteReview) error {
	_, e := db.Exec(ctx, `INSERT INTO srd521_local_routes(id,campaign_id,actor_id,origin_id,destination_id,name,basis) VALUES($1,$2,$3,$4,$5,$6,$7)`, uuid.New(), c, q.ActorID, q.LocationID, q.destination, q.Name, q.Revision)
	return e
}
func RecordLocalRouteEdge(ctx context.Context, db statedb.DBTX, c uuid.UUID, q *LocalRouteReview, facts []byte) (bool, error) {
	// Campaign lock serializes all authoring, including the existing GM route writer.
	var collision bool
	e := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM location_connections WHERE campaign_id=$1 AND ((from_location_id=$2 AND to_location_id=$3) OR (from_location_id=$3 AND to_location_id=$2))) OR EXISTS(SELECT 1 FROM srd521_local_routes WHERE campaign_id=$1 AND id<>$4 AND facts IS NOT NULL AND ((origin_id=$2 AND destination_id=$3) OR (origin_id=$3 AND destination_id=$2)))`, c, q.LocationID, q.destination, q.id).Scan(&collision)
	if e != nil || collision {
		return false, e
	}
	if q.Routed {
		saved, err := LocalRouteFacts(q.facts)
		return err == nil && bytes.Equal(saved, facts), err
	}
	tag, e := db.Exec(ctx, `UPDATE srd521_local_routes SET facts=$1 WHERE id=$2 AND campaign_id=$3 AND actor_id=$4 AND basis=$5 AND facts IS NULL`, facts, q.id, c, q.ActorID, q.Revision)
	return e == nil && tag.RowsAffected() == 1, e
}
func readLocalRouteEdges(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]travelRow, error) {
	if !localRouteActor(c, pc) {
		return nil, nil
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF a,f,d"
	}
	rows, e := db.Query(ctx, `SELECT a.id,a.destination_id,d.name,a.facts
 FROM srd521_local_routes a JOIN locations f ON f.id=a.origin_id AND f.campaign_id=a.campaign_id
 JOIN locations d ON d.id=a.destination_id AND d.campaign_id=a.campaign_id
 WHERE a.campaign_id=$1 AND a.actor_id=$2 AND a.origin_id=$3 AND a.name=d.name AND a.facts IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM location_connections x WHERE x.campaign_id=a.campaign_id AND ((x.from_location_id=f.id AND x.to_location_id=d.id) OR (x.from_location_id=d.id AND x.to_location_id=f.id))) ORDER BY a.destination_id`+suffix, c.ID, pc.ID, *pc.CurrentLocationID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []travelRow
	for rows.Next() {
		var r travelRow
		if e = rows.Scan(&r.RouteID, &r.ToID, &r.To, &r.Facts); e != nil {
			return nil, e
		}
		if _, err := LocalRouteFacts(r.Facts); err == nil {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}
func ReadLocalRouteAvailability(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter) (*LocalRouteAvailability, error) {
	if !localRouteActor(c, pc) {
		return nil, nil
	}
	out := &LocalRouteAvailability{ActorID: pc.ID, LocationID: *pc.CurrentLocationID, Paces: []string{}}
	ok, e := localRouteInactive(ctx, db, c.ID, false)
	if !ok || e != nil {
		return out, e
	}
	routes, e := readLocalRouteEdges(ctx, db, c, pc, false)
	if len(routes) > 0 {
		out.Paces = append(out.Paces, srd521.TravelPaces...)
	}
	return out, e
}
