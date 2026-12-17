package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PublishBackground adds an immutable campaign version under the GM ruling
// lock. Repeating a request may never replace an earlier definition.
func (e *Engine) PublishBackground(ctx context.Context, campaignID, ownerID, versionID uuid.UUID, b srd521.AuthoredBackground) error {
	if ownerID == uuid.Nil || versionID == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return err
	}
	defer done()
	var active bool
	if err = tx.QueryRow(ctx, `SELECT status='active' FROM campaigns WHERE id=$1`, campaignID).Scan(&active); err != nil {
		return err
	}
	if !active {
		return ErrRulingNotFound
	}
	if err = b.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO srd521_backgrounds(campaign_id,version_id,source_version,definition) VALUES($1,$2,'5.2.1',$3::jsonb) ON CONFLICT DO NOTHING`, campaignID, versionID, data)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var same bool
		if err = tx.QueryRow(ctx, `SELECT definition=$3::jsonb AND source_version='5.2.1' FROM srd521_backgrounds WHERE campaign_id=$1 AND version_id=$2`, campaignID, versionID, data).Scan(&same); err != nil {
			return err
		}
		if !same {
			return ErrActionIDConflict
		}
	}
	return tx.Commit(ctx)
}
