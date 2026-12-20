package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// doorObjectProof binds the private survey to all physical object rows at the
// exact arrival point. Presence alone cannot determine complete fill. An
// unknown/unwitnessed or relocated object invalidates the survey, not the spell
// effect: only a fully owned outcome can be resolved.
func doorObjectProof(ctx context.Context, db statedb.DBTX, campaign, point uuid.UUID, fill *srd521.DoorObjectFill, lock bool) (string, error) {
	if fill == nil {
		return "", nil
	}
	q := `SELECT n.id,n.updated_at::text,n.properties->'` + objectKey + `',n.properties->'` + GlassBottleKey + `',
	 EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))
	 FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.properties ? '` + objectKey + `'
	 ORDER BY n.id`
	if lock {
		q += " FOR UPDATE OF n"
	}
	rows, err := db.Query(ctx, q, campaign, point)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var matches int
	var stamps []any
	for rows.Next() {
		var id uuid.UUID
		var stamp string
		var raw, bottleRaw []byte
		var recorded bool
		if err := rows.Scan(&id, &stamp, &raw, &bottleRaw, &recorded); err != nil {
			return "", err
		}
		var f ObjectFacts
		bottle, glassValid := readGlassBottle(bottleRaw)
		if !glassValid {
			return "", nil
		}
		if bottle != nil && bottle.HP == 0 {
			continue
		}
		if !recorded || !exactFieldsWith(raw, []string{"profile", "actor_ids", "location_id", "hidden", "distance_feet", "line_of_sight", "cover", "armor_class", "flammable", "attended"}, "magical") ||
			json.Unmarshal(raw, &f) != nil || f.Profile != objectProfile || f.Location != point || f.Hidden == nil || f.Attended == nil || *f.Attended ||
			!slices.Contains(fill.Objects, id) {
			return "", nil
		}
		matches++
		stamps = append(stamps, []any{id, stamp, json.RawMessage(raw)})
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if matches != len(fill.Objects) {
		return "", nil
	}
	return cantripDigest([]any{fill, stamps}), nil
}

// DoorCollision observes real saved creature occupancy at the instant of the
// paid attempt. It is deliberately not used for previews or offer lists.
// The map point rows and authored object witnesses have already been locked
// and revalidated by the in-transaction action snapshot.
func DoorCollision(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, r srd521.DimensionDoorRuling) (bool, error) {
	if !r.Valid() || r.Fill == nil {
		return false, ErrDoorMap
	}
	places := []uuid.UUID{r.Arrival}
	covered := *r.Fill.Complete
	if r.Companion != nil {
		places = append(places, r.Companion.Arrival)
		covered = covered || *r.Companion.Fill.Complete
	}
	var occupied bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM player_characters WHERE campaign_id=$1 AND current_location_id=ANY($2) AND status='active'
	 AND stats#>'{srd521_death_saves,dead}' IS DISTINCT FROM 'true'::jsonb)
	 OR EXISTS (SELECT 1 FROM npcs WHERE campaign_id=$1 AND location_id=ANY($2) AND alive
	  AND NOT (properties ? '`+objectKey+`' OR properties ? '`+plantKey+`'))`, campaign, places).Scan(&occupied)
	return covered || occupied, err
}
