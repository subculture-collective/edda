package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// ShillelaghLive reports a Club or Quarterstaff, with item properties
// properties and srd521_id id, that carries caster's live Shillelagh at
// campaign second now.
func ShillelaghLive(properties []byte, id string, caster uuid.UUID, now int) bool {
	var stored struct {
		Effect *srd521.ShillelaghEffect `json:"srd521_shillelagh"`
	}
	if !srd521.ShillelaghWeapon(id) || json.Unmarshal(properties, &stored) != nil {
		return false
	}
	return stored.Effect.Live(now) && stored.Effect.CasterID == caster.String()
}

// HasItem reports an item of the character with this slug, in any quantity above zero:
// carried on its person, equipped or not. A bought one names its catalogue record instead.
func HasItem(ctx context.Context, database statedb.DBTX, campaign, owner uuid.UUID, id string) (bool, error) {
	var found bool
	err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (properties->>'srd521_id'=$3 OR properties->>'srd521_item'=$4))`, campaign, owner, id, srd521.EquipmentIdentityForSlug(id)).Scan(&found)
	return found, err
}

// CreatureSize is a creature's size from its saved properties: the "size" fact
// of its trusted target ruling, or its stat block's only size. Missing or
// conflicting facts need a ruling.
func CreatureSize(properties []byte, bandit *srd521.BanditProfile, beast *srd521.BeastProfile) (string, error) {
	var stored struct {
		Target json.RawMessage `json:"srd521_target"`
	}
	_ = json.Unmarshal(properties, &stored)
	return MartialTarget{Bandit: bandit, Beast: beast, targetFacts: stored.Target}.TargetSize()
}

// creatureSizeNow is CreatureSize with the live Enlarge or Reduce on the creature.
func creatureSizeNow(ctx context.Context, db statedb.DBTX, campaign, id uuid.UUID, properties []byte) (string, error) {
	size, err := CreatureSize(properties, nil, nil)
	if err != nil {
		return "", err
	}
	now, err := ReadSpellClock(ctx, db, campaign)
	if err != nil {
		return "", err
	}
	return resizedNow(ctx, db, campaign, id, size, now)
}
