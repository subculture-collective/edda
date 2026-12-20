package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ReadMagicPolicy returns only the open campaign-wide policy's ID. A nil ID
// means the policy is off; a missing or foreign campaign is not found.
func (e *Engine) ReadMagicPolicy(ctx context.Context, campaignID, ownerID uuid.UUID) (*uuid.UUID, error) {
	if ownerID == uuid.Nil || campaignID == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	var id *uuid.UUID
	err := e.baseDB.QueryRow(ctx, `SELECT (
   SELECT p.id FROM srd521_economy_records p
   WHERE p.campaign_id=c.id AND p.kind=$3 AND p.status='open'
     AND p.character_id IS NULL AND p.subject=''
 ) FROM campaigns c WHERE c.id=$1 AND c.created_by=$2 AND c.rules_version=$4`,
		campaignID, ownerID, game.RecordMagicPolicy, string(domain.RulesVersionSRD521)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	return id, err
}
