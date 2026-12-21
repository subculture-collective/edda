package engine

import (
	"context"
	"errors"
	"math"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type VesselGangwayScope struct {
	VesselID       uuid.UUID `json:"vessel_id"`
	ActorID        uuid.UUID `json:"actor_id"`
	ShoreID        uuid.UUID `json:"shore_id"`
	DeckID         uuid.UUID `json:"deck_id"`
	VesselRevision int       `json:"vessel_revision"`
}

type VesselGangwayPolicy struct {
	Revision    int  `json:"policy_revision"`
	Present     bool `json:"gangway_present"`
	ShoreToDeck bool `json:"shore_to_deck"`
	DeckToShore bool `json:"deck_to_shore"`
}

type VesselGangwayView struct {
	Scope  *VesselGangwayScope  `json:"scope"`
	Policy *VesselGangwayPolicy `json:"policy"`
}

type VesselGangwayDeclaration struct {
	VesselGangwayScope
	EventID          uuid.UUID `json:"event_id"`
	ExpectedRevision *int      `json:"expected_policy_revision"`
	Present          *bool     `json:"gangway_present"`
	ShoreToDeck      *bool     `json:"shore_to_deck"`
	DeckToShore      *bool     `json:"deck_to_shore"`
}

func (e *Engine) VesselGangwayAccess(ctx context.Context, campaign, owner, vessel, actor uuid.UUID) (*VesselGangwayView, error) {
	return e.vesselGangwayAccess(ctx, campaign, owner, vessel, actor, nil)
}

func (e *Engine) DeclareVesselGangwayAccess(ctx context.Context, campaign, owner, vessel uuid.UUID, d VesselGangwayDeclaration) (*VesselGangwayView, error) {
	if d.VesselID != vessel || d.ActorID == uuid.Nil || d.ShoreID == uuid.Nil || d.DeckID == uuid.Nil || d.ShoreID == d.DeckID ||
		d.VesselRevision < 1 || d.EventID == uuid.Nil || d.ExpectedRevision == nil || *d.ExpectedRevision < 0 || *d.ExpectedRevision >= math.MaxInt32 ||
		d.Present == nil || d.ShoreToDeck == nil || d.DeckToShore == nil || (!*d.Present && (*d.ShoreToDeck || *d.DeckToShore)) {
		return nil, RulingRefusal{Reason: "Review the exact endpoints and both independently declared gangway directions."}
	}
	return e.vesselGangwayAccess(ctx, campaign, owner, vessel, d.ActorID, &d)
}

// A gangway declaration records only the owner's explicit ruling. It has no
// authority to create a connection, move a creature, or establish occupancy.
func (e *Engine) vesselGangwayAccess(ctx context.Context, campaign, owner, vessel, actor uuid.UUID, d *VesselGangwayDeclaration) (*VesselGangwayView, error) {
	if owner == uuid.Nil || actor == uuid.Nil || vessel == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	_, pc, t, err := vesselDeckhandScope(ctx, tx, campaign, owner, vessel, actor)
	if err != nil {
		return nil, err
	}
	out := &VesselGangwayView{}
	missing := func() (*VesselGangwayView, error) {
		if d == nil {
			return out, nil
		}
		return nil, conflict("No exact current owned berth and known physical deck were confirmed.")
	}
	shore, err := vesselDeckhandBerth(ctx, tx, campaign, pc, t)
	if errors.Is(err, ErrRulingNotFound) {
		return missing()
	}
	if err != nil {
		return nil, err
	}
	var deck uuid.UUID
	err = tx.QueryRow(ctx, `SELECT deck_id FROM srd521_vessel_decks WHERE campaign_id=$1 AND vessel_id=$2
AND vessel_revision=$3 AND actor_id=$4 AND shore_id=$5 FOR UPDATE`, campaign, vessel, t.Revision, actor, shore).Scan(&deck)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing()
	}
	if err != nil {
		return nil, err
	}
	known, err := game.ReadConfirmedTravelVisit(ctx, tx, campaign, actor, owner, deck)
	if err != nil {
		return nil, err
	}
	if !known || deck == uuid.Nil || deck == shore {
		return missing()
	}
	scope := VesselGangwayScope{VesselID: vessel, ActorID: actor, ShoreID: shore, DeckID: deck, VesselRevision: t.Revision}
	out.Scope = &scope
	if d != nil && d.VesselGangwayScope != scope {
		return nil, conflict("The exact vessel, shore or deck changed.")
	}
	var p VesselGangwayPolicy
	var event uuid.UUID
	err = tx.QueryRow(ctx, `SELECT policy_revision,gangway_present,shore_to_deck,deck_to_shore,event_id FROM srd521_vessel_gangway_access
WHERE campaign_id=$1 AND vessel_id=$2 AND vessel_revision=$3 AND actor_id=$4 AND shore_id=$5 AND deck_id=$6
ORDER BY policy_revision DESC LIMIT 1 FOR UPDATE`, campaign, vessel, t.Revision, actor, shore, deck).
		Scan(&p.Revision, &p.Present, &p.ShoreToDeck, &p.DeckToShore, &event)
	if err == nil {
		out.Policy = &p
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if d == nil {
		return out, nil
	}
	newPolicy := VesselGangwayPolicy{Revision: *d.ExpectedRevision + 1, Present: *d.Present, ShoreToDeck: *d.ShoreToDeck, DeckToShore: *d.DeckToShore}
	if event == d.EventID && p == newPolicy {
		return out, nil
	}
	if *d.ExpectedRevision != p.Revision {
		return nil, conflict("The gangway ruling changed; check and review again.")
	}
	tag, err := tx.Exec(ctx, `INSERT INTO srd521_vessel_gangway_access
(campaign_id,vessel_id,vessel_revision,policy_revision,actor_id,shore_id,deck_id,event_id,gangway_present,shore_to_deck,deck_to_shore)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT DO NOTHING`,
		campaign, vessel, t.Revision, newPolicy.Revision, actor, shore, deck, d.EventID, newPolicy.Present, newPolicy.ShoreToDeck, newPolicy.DeckToShore)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, conflict("Gangway ruling event unavailable.")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	out.Policy = &newPolicy
	return out, nil
}
