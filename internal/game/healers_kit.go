package game

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const HealersKitSuffix = ":healers-kit"
const HealersKitUsesKey = "srd521_healers_kit_uses"

type HealersKitPlan struct {
	ID         uuid.UUID
	Properties json.RawMessage
	Updated    time.Time
	Uses       int
}

func healersKitID(entry string) (uuid.UUID, bool) {
	raw, ok := strings.CutSuffix(entry, HealersKitSuffix)
	id, err := uuid.Parse(raw)
	return id, ok && err == nil && id != uuid.Nil
}

func readHealersKit(ctx context.Context, db statedb.DBTX, campaign, actor, id uuid.UUID, lock bool) (*HealersKitPlan, error) {
	p := &HealersKitPlan{ID: id, Uses: srd521.HealersKitMaxUses}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	err := db.QueryRow(ctx, `SELECT properties,updated_at FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND item_type='misc' AND rarity='common' AND quantity=1`+suffix, id, campaign, actor).Scan(&p.Properties, &p.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	identity := ReadItemIdentity(p.Properties)
	if identity.Unreadable || identity.CoinRecord || identity.Base != "" || identity.Barding != "" || identity.Identity != srd521.HealersKitSource {
		return nil, nil
	}
	var members map[string]json.RawMessage
	if json.Unmarshal(p.Properties, &members) != nil {
		return nil, nil
	}
	if members["srd521_id"] != nil && members["srd521_item"] != nil {
		return nil, nil
	}
	if v := members[HealersKitUsesKey]; v != nil && (string(v) == "null" || json.Unmarshal(v, &p.Uses) != nil) {
		return nil, nil
	}
	if p.Uses <= 0 || p.Uses > srd521.HealersKitMaxUses {
		return nil, nil
	}
	all, err := ReadTransports(ctx, db, campaign, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(all, id) != nil {
		return nil, nil
	}
	gear, err := readGear(ctx, db, campaign, actor, lock)
	if err != nil {
		return nil, err
	}
	packed, err := packedOwner(gear, id)
	if err != nil || packed != uuid.Nil {
		return nil, err
	}
	return p, nil
}
