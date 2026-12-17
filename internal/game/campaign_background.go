package game

import (
	"context"
	"encoding/json"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// CampaignBackgroundChoices resolves the same published versions for owner
// discovery and confirmation. No definitions are taken from the action.
func CampaignBackgroundChoices(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, stats []byte, sheet *srd521.CharacterSheet, entry string) (*srd521.CampaignBackground, error) {
	if !srd521.IsFeatSelectionFixture(sheet) {
		return nil, nil
	}
	var e struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &e) != nil {
		return nil, nil
	}
	pending := e.Build.PendingCampaignBackground()
	if pending == nil {
		return nil, nil
	}
	query := `SELECT version_id::text,definition FROM srd521_backgrounds WHERE campaign_id=$1 AND source_version='5.2.1'`
	args := []any{campaign}
	if entry != "" {
		version, _, ok := strings.Cut(strings.TrimPrefix(entry, "background/gm/"), "/")
		id, err := uuid.Parse(version)
		if !ok || err != nil || id.String() != version {
			return nil, nil
		}
		query += " AND version_id=$2"
		args = append(args, id)
	}
	rows, err := db.Query(ctx, query+" ORDER BY version_id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var matched *srd521.CampaignBackground
	for rows.Next() {
		c := *pending
		var data []byte
		if err := rows.Scan(&c.Version, &data); err != nil {
			return nil, err
		}
		if json.Unmarshal(data, &c.Definition) != nil {
			continue
		}
		for _, choice := range c.Options() {
			sheet.CreationChoices = append(sheet.CreationChoices, choice)
			if entry == choice.EntryID {
				matched = &c
			}
		}
	}
	return matched, rows.Err()
}
