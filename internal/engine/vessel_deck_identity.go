package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type VesselDeckScene struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type VesselDeckIdentityView struct {
	Scope                    *VesselDeckhandScope `json:"scope"`
	Visited                  []VesselDeckScene    `json:"visited_scenes"`
	Deck                     *VesselDeckScene     `json:"deck"`
	PriorDeck                *VesselDeckScene     `json:"prior_deck,omitempty"`
	PriorIdentityUnavailable bool                 `json:"prior_identity_unavailable,omitempty"`
}

type VesselDeckIdentityDeclaration struct {
	ActorID      uuid.UUID `json:"actor_id"`
	ShoreID      uuid.UUID `json:"shore_id"`
	DeckID       uuid.UUID `json:"deck_id"`
	Revision     int       `json:"vessel_revision"`
	PhysicalDeck *bool     `json:"physical_deck"`
}

func (e *Engine) VesselDeckIdentity(ctx context.Context, campaign, owner, vessel, actor uuid.UUID) (*VesselDeckIdentityView, error) {
	return e.vesselDeckIdentity(ctx, campaign, owner, vessel, actor, nil)
}

func (e *Engine) DeclareVesselDeckIdentity(ctx context.Context, campaign, owner, vessel uuid.UUID, d VesselDeckIdentityDeclaration) (*VesselDeckIdentityView, error) {
	if d.PhysicalDeck == nil || !*d.PhysicalDeck || d.ShoreID == uuid.Nil || d.DeckID == uuid.Nil || d.ShoreID == d.DeckID || d.Revision < 1 {
		return nil, RulingRefusal{Reason: "Review the exact berth and affirm a distinct visited physical deck."}
	}
	return e.vesselDeckIdentity(ctx, campaign, owner, vessel, d.ActorID, &d)
}

// This records a signed physical identity, not a passage or an occupant. A
// campaign's generic map disclosure is never accepted as personal knowledge.
func (e *Engine) vesselDeckIdentity(ctx context.Context, campaign, owner, vessel, actor uuid.UUID, d *VesselDeckIdentityDeclaration) (*VesselDeckIdentityView, error) {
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
	out := &VesselDeckIdentityView{Visited: []VesselDeckScene{}}
	shore, err := vesselDeckhandBerth(ctx, tx, campaign, pc, t)
	if d == nil && errors.Is(err, ErrRulingNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if d != nil && (shore != d.ShoreID || t.Revision != d.Revision) {
		return nil, conflict("The vessel or actor shore changed.")
	}
	out.Scope = &VesselDeckhandScope{VesselID: vessel, ActorID: actor, SceneID: shore, Revision: t.Revision}
	var facts struct {
		Visits map[uuid.UUID]bool `json:"srd521_travel_visits"`
	}
	if err := json.Unmarshal(pc.Stats, &facts); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(facts.Visits))
	for id, ok := range facts.Visits {
		if ok && id != uuid.Nil && id != shore {
			ids = append(ids, id)
		}
	}
	rows, err := tx.Query(ctx, `SELECT id,name FROM locations WHERE campaign_id=$1 AND id=ANY($2::uuid[]) ORDER BY name,id FOR SHARE`, campaign, ids)
	if err != nil {
		return nil, err
	}
	scenes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (VesselDeckScene, error) {
		var s VesselDeckScene
		err := row.Scan(&s.ID, &s.Name)
		return s, err
	})
	if err != nil {
		return nil, err
	}
	for _, s := range scenes {
		if strings.TrimSpace(s.Name) != "" {
			out.Visited = append(out.Visited, s)
		}
	}
	find := func(id uuid.UUID) *VesselDeckScene {
		for _, s := range out.Visited {
			if s.ID == id {
				return &s
			}
		}
		return nil
	}
	var savedDeck uuid.UUID
	var savedRevision int
	err = tx.QueryRow(ctx, `SELECT deck_id,vessel_revision FROM srd521_vessel_decks WHERE campaign_id=$1 AND vessel_id=$2 FOR UPDATE`, campaign, vessel).Scan(&savedDeck, &savedRevision)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if d == nil {
		if savedDeck != uuid.Nil {
			if prior := find(savedDeck); prior == nil {
				// Never reveal a scene that the selected actor cannot verify.
				out.PriorIdentityUnavailable = true
			} else if savedRevision == t.Revision {
				out.Deck = prior
			} else {
				out.PriorDeck = prior
			}
		}
		return out, nil
	}
	chosen := find(d.DeckID)
	if chosen == nil {
		return nil, ErrRulingNotFound
	}
	if savedDeck != uuid.Nil && savedDeck != d.DeckID {
		return nil, conflict("The vessel already has a physical deck identity.")
	}
	if savedRevision != t.Revision {
		tag, err := tx.Exec(ctx, `INSERT INTO srd521_vessel_decks(vessel_id,campaign_id,actor_id,shore_id,deck_id,vessel_revision)
VALUES($1,$2,$3,$4,$5,$6)
ON CONFLICT(vessel_id) DO UPDATE SET shore_id=EXCLUDED.shore_id,vessel_revision=EXCLUDED.vessel_revision
WHERE srd521_vessel_decks.deck_id=EXCLUDED.deck_id AND srd521_vessel_decks.actor_id=EXCLUDED.actor_id`, vessel, campaign, actor, shore, d.DeckID, t.Revision)
		var unique bool
		if err != nil {
			// The same location cannot be the physical deck of another vessel.
			var pgErr interface{ SQLState() string }
			unique = errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
			if unique {
				return nil, conflict("Physical deck designation unavailable.")
			}
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, conflict("Physical deck designation unavailable.")
		}
	}
	out.Deck = chosen
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}
