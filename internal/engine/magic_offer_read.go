package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ReadMagicOffer finds the open basic magic-item offer for an exact selection
// in the caller's actor's current scene. It returns no price or other facts.
// An offer remains recoverable for withdrawal if the policy has since closed.
func (e *Engine) ReadMagicOffer(ctx context.Context, campaign, owner, actor, scene uuid.UUID, direction, identity string) (*uuid.UUID, error) {
	if campaign == uuid.Nil || owner == uuid.Nil || actor == uuid.Nil || scene == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	subject, err := basicMagicOfferSubject(scene, direction, identity)
	if err != nil {
		return nil, err
	}
	var id *uuid.UUID
	err = e.baseDB.QueryRow(ctx, `SELECT (
	  SELECT p.id FROM srd521_economy_records p
	  WHERE p.campaign_id=c.id AND p.kind=$5 AND p.status='open'
	    AND p.character_id IS NULL AND p.subject=$6
	) FROM campaigns c JOIN player_characters pc ON pc.campaign_id=c.id
	  JOIN locations loc ON loc.id=pc.current_location_id AND loc.campaign_id=c.id
	  WHERE c.id=$1 AND c.created_by=$2 AND pc.user_id=$2 AND pc.id=$3
	    AND loc.id=$4 AND pc.status='active' AND c.status='active' AND c.rules_version=$7`,
		campaign, owner, actor, scene, game.RecordOffer, subject, string(domain.RulesVersionSRD521)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	return id, err
}

// basicMagicOfferSubject is exactly the native no-base OpenOffer key.
func basicMagicOfferSubject(scene uuid.UUID, direction, identity string) (string, error) {
	if direction != srd521.OfferSells && direction != srd521.OfferBuys {
		return "", RulingRefusal{Reason: "direction must be sells or buys"}
	}
	item, err := srd521.MagicListingFor(identity)
	if errors.Is(err, srd521.ErrNoMagicListing) || (err == nil && item.NeedsBase()) {
		return "", RulingRefusal{Reason: "choose a catalogued magic-item variant that requires no base equipment"}
	}
	if err != nil {
		return "", err
	}

	// Same exact subject as OpenOffer for an identity that does not take a base.
	return scene.String() + "|" + direction + "|" + identity, nil
}
