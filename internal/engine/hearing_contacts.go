package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	states "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareHearingContact is an owner-only, private ruling. It does not call
// recordSceneRuling: that would share an NPC ID with everyone in the campaign.
func (e *Engine) DeclareHearingContact(ctx context.Context, campaign, owner uuid.UUID, d game.HearingDeclaration) (uuid.UUID, error) {
	if owner == uuid.Nil {
		return uuid.Nil, ErrRulingNotFound
	}
	if !d.Valid() {
		return uuid.Nil, RulingRefusal{Reason: "Declare one listener, target, current scene, explicit clear sound path and distance 0–60 feet."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return uuid.Nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.ListenerID, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrRulingNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP <= 0 || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.LocationID {
		return uuid.Nil, ErrRulingNotFound
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return uuid.Nil, err
	}
	scene, ok := game.HearingSceneRevision(enc, pc.ID, d.NPCID, *d.DistanceFeet)
	if !ok {
		return uuid.Nil, ErrRulingNotFound
	}
	var rev time.Time
	var props []byte
	err = tx.QueryRow(ctx, `SELECT updated_at,properties FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND alive AND hp>0 FOR UPDATE`, d.NPCID, campaign, d.LocationID).Scan(&rev, &props)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrRulingNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	var shape map[string]json.RawMessage
	if json.Unmarshal(props, &shape) != nil || states.IsSceneObject(props) {
		return uuid.Nil, ErrRulingNotFound
	}
	// Exact delivery retry is idempotent. Changed revisions or distance rotate
	// the opaque token, invalidating every preview of the older contact.
	token := uuid.New()
	err = tx.QueryRow(ctx, `INSERT INTO srd521_hearing_contacts(token,campaign_id,listener_id,npc_id,location_id,campaign_revision,listener_revision,npc_revision,encounter_revision,distance_feet,source_version)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'5.2.1')
 ON CONFLICT(campaign_id,listener_id,npc_id) DO UPDATE SET
 token=CASE WHEN srd521_hearing_contacts.location_id=EXCLUDED.location_id AND srd521_hearing_contacts.campaign_revision=EXCLUDED.campaign_revision AND srd521_hearing_contacts.listener_revision=EXCLUDED.listener_revision AND srd521_hearing_contacts.npc_revision=EXCLUDED.npc_revision AND srd521_hearing_contacts.encounter_revision=EXCLUDED.encounter_revision AND srd521_hearing_contacts.distance_feet=EXCLUDED.distance_feet THEN srd521_hearing_contacts.token ELSE EXCLUDED.token END,
 location_id=EXCLUDED.location_id,campaign_revision=EXCLUDED.campaign_revision,listener_revision=EXCLUDED.listener_revision,npc_revision=EXCLUDED.npc_revision,encounter_revision=EXCLUDED.encounter_revision,distance_feet=EXCLUDED.distance_feet
 RETURNING token`, token, campaign, d.ListenerID, d.NPCID, d.LocationID, c.UpdatedAt, pc.UpdatedAt, rev, scene, *d.DistanceFeet).Scan(&token)
	if err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return token, nil
}

// RevokeHearingContact removes only a contact bound to the given actor and
// campaign. A stale or foreign token has the same not-found result.
func (e *Engine) RevokeHearingContact(ctx context.Context, campaign, owner, listener, token uuid.UUID) error {
	if owner == uuid.Nil || listener == uuid.Nil || token == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	if _, _, err = game.ReadActionSnapshot(ctx, tx, campaign, listener, owner, true); errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	} else if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM srd521_hearing_contacts WHERE campaign_id=$1 AND listener_id=$2 AND token=$3`, campaign, listener, token)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return tx.Commit(ctx)
}

// HearingContacts reads only the authenticated owner's own selected listener.
func (e *Engine) HearingContacts(ctx context.Context, campaign, owner, listener uuid.UUID) ([]game.HearingContact, error) {
	if owner == uuid.Nil || listener == uuid.Nil || e.baseDB == nil {
		return nil, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, listener, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	return game.HearingContactChoices(ctx, e.baseDB, c, pc)
}

// PreviewHearingContacts is the trusted terminal's same private projection,
// for the actor chosen by its current campaign context.
func (e *Engine) PreviewHearingContacts(ctx context.Context, campaign uuid.UUID) ([]game.HearingContact, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaign)
	if err != nil {
		return nil, err
	}
	return game.HearingContactChoices(ctx, e.baseDB, c, pc)
}
