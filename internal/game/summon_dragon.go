package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The encounter can represent one allied spirit. Resolve ties the same way
// for the ally and the caster's resistance, regardless of map or row order.
func preferDragon(next, current *srd521.DraconicManifest) bool {
	if next.Slot != current.Slot {
		return next.Slot > current.Slot
	}
	if next.StartedAt != current.StartedAt {
		return next.StartedAt > current.StartedAt
	}
	return next.Cast.String() > current.Cast.String()
}

// DraconicCasterResistance follows the confirmed cast. A normal Summon Dragon
// needs its matching concentration, while a Dragon Companion is backed by
// its saved one-minute manifest. When more than one valid source exists, the
// strongest slot wins, then the newest cast, then its stable UUID.
func DraconicCasterResistance(ctx context.Context, db statedb.DBTX, campaign, caster uuid.UUID, now int) (*srd521.ResistanceSource, error) {
	rows, err := db.Query(ctx, `SELECT n.properties->'srd521_draconic_spirit',p.stats#>'{srd521,casting,concentration}' `+dragonCastJoin, campaign, caster)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var chosen *srd521.DraconicManifest
	var source *srd521.ResistanceSource
	for rows.Next() {
		var raw, concentration []byte
		if err := rows.Scan(&raw, &concentration); err != nil {
			return nil, err
		}
		var manifest srd521.DraconicManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return nil, err
		}
		if _, err := manifest.Record(); err != nil {
			return nil, err
		}
		var c *srd521.Concentration
		if !manifest.NonConcentrating {
			var parsed srd521.Concentration
			if err := json.Unmarshal(concentration, &parsed); err != nil {
				return nil, err
			}
			c = &parsed
		}
		candidate := manifest.CasterResistance(c, now)
		if candidate == nil {
			continue
		}
		if chosen == nil || preferDragon(&manifest, chosen) {
			chosen = &manifest
			source = candidate
		}
	}
	if err := rows.Err(); err != nil || chosen == nil {
		return nil, err
	}
	return source, nil
}

// DragonRulingTurn is the current authoritative campaign turn.
func DragonRulingTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	return readGlibnessTurn(ctx, db, campaign)
}

type DragonPlacementDraft struct {
	Placement srd521.DragonPlacement
	At, Turn  int
}

func prepareSummonDragon(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int, lock bool) (string, error) {
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	if enc != nil && enc.Status == "active" {
		return "Summon Dragon can't be cast during an encounter yet.", nil
	}
	var d DragonPlacementDraft
	turn, err := readGlibnessTurn(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	if pc.CurrentLocationID == nil || !readContact(pc.Stats, srd521.SummonDragonPlacementKey, &d) || !d.Placement.Valid() || d.Placement.Location != *pc.CurrentLocationID || d.At != now || d.Turn != turn {
		return "Summon Dragon needs a current visible unoccupied Large space within 60 feet.", nil
	}
	ok, err := DragonSpaceAvailable(ctx, db, c.ID, d.Placement)
	if err != nil {
		return "", err
	}
	if !ok {
		return "That Large footprint is occupied.", nil
	}
	if p.Spell.Costly {
		p.Material, err = p.costly(ctx, db, c.ID, pc.ID, srd521.SummonDragonComponentID, srd521.SummonDragonComponentGP, lock)
		if err != nil {
			return "", err
		}
		if p.Material == nil {
			return "Summon Dragon needs your dragon-engraved object worth at least 500 GP.", nil
		}
	}
	p.SummonDragon = &d
	p.Targets = []CohortTarget{{ID: d.Placement.Point, Kind: "summon-dragon-space", Name: "Authorized unoccupied Large space"}}
	return "", nil
}

// DragonSpaceAvailable checks existing manifested Large footprints as well as
// the GM's current ruling for occupancy by all other creatures and objects.
func DragonSpaceAvailable(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, p srd521.DragonPlacement) (bool, error) {
	rows, err := db.Query(ctx, `SELECT properties->'srd521_draconic_spirit' FROM npcs WHERE campaign_id=$1 AND location_id=$2 AND alive AND hp>0 AND properties ? 'srd521_draconic_spirit'`, campaign, p.Location)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return false, err
		}
		var m srd521.DraconicManifest
		if json.Unmarshal(raw, &m) != nil || !m.Placement.Valid() {
			return false, nil
		}
		overlap := true
		for i, x := range p.Corner {
			if x+10 <= m.Placement.Corner[i] || m.Placement.Corner[i]+10 <= x {
				overlap = false
			}
		}
		if overlap {
			return false, nil
		}
	}
	return true, rows.Err()
}
