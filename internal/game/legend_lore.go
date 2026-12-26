package game

import (
	"bytes"
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"io"
)

func readLoreRuling(stats []byte, location *uuid.UUID) *srd521.LegendLoreRuling {
	if location == nil {
		return nil
	}
	var stored map[string]json.RawMessage
	if json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	var r srd521.LegendLoreRuling
	d := json.NewDecoder(bytes.NewReader(stored[srd521.LegendLoreKey]))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF || r.Validate(location.String()) != nil {
		return nil
	}
	return &r
}
func projectLoreChoices(sheet *srd521.CharacterSheet, stats []byte, location *uuid.UUID) {
	if sheet.Spellcasting == nil {
		return
	}
	r := readLoreRuling(stats, location)
	for i := range sheet.Spellcasting.Spells {
		spell := &sheet.Spellcasting.Spells[i]
		if spell.ID != srd521.LegendLoreSpell {
			continue
		}
		if r != nil {
			spell.Choices = r.Choices()
		}
	}
}

// readIvoryStrips chooses four strips the caster owns. A record's worth is that
// of each strip in it.
func readIvoryStrips(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]CohortMaterial, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,quantity,properties->'value_gp' FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND properties->>'srd521_id'=$3 ORDER BY id`+locking, campaign, actor, srd521.IvoryStripID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortMaterial
	for rows.Next() {
		var m CohortMaterial
		var raw []byte
		if err := rows.Scan(&m.ID, &m.Quantity, &raw); err != nil {
			return nil, err
		}
		if json.Unmarshal(raw, &m.ValueGP) != nil || m.ValueGP < srd521.IvoryStripGP {
			continue
		}
		for n := 0; n < m.Quantity && len(out) < srd521.IvoryStripCount; n++ {
			out = append(out, m)
		}
	}
	return out, rows.Err()
}

// readIvory finds the ivory strips that Legend Lore needs. An item that casts it needs none.
func (p *CohortPlan) readIvory(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) (string, error) {
	if p.Item != nil {
		return "", nil
	}
	strips, err := readIvoryStrips(ctx, database, campaign, actor, lock)
	if err != nil {
		return "", err
	}
	if len(strips) != srd521.IvoryStripCount {
		return "Legend Lore needs four ivory strips, each worth 50 GP or more.", nil
	}
	p.IvoryStrips = strips
	return "", nil
}
