package engine

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type TravelPartyDeclaration struct {
	Actor            uuid.UUID   `json:"actor_id"`
	Location         uuid.UUID   `json:"location_id"`
	Members          []uuid.UUID `json:"member_ids"`
	ExpectedRevision uuid.UUID   `json:"expected_revision"`
}

// DeclareTravelParty replaces an explicit owner-chosen roster at one location.
// It never moves, auto-enrolls, or infers membership.
func (e *Engine) DeclareTravelParty(ctx context.Context, campaign, owner uuid.UUID, d TravelPartyDeclaration) (*game.TravelParty, error) {
	if owner == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || !game.ValidPartyIDs(d.Members) || !slices.Contains(d.Members, d.Actor) {
		return nil, RulingRefusal{Reason: "Choose a nonempty distinct roster including the current actor."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	old, err := game.ReadTravelParty(ctx, tx, campaign, true)
	if err != nil {
		return nil, err
	}
	revision := uuid.Nil
	if old != nil {
		revision = old.Revision
	}
	if revision != d.ExpectedRevision {
		return nil, conflict("Refresh the party roster before changing it.")
	}
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if err != nil || c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return nil, ErrRulingNotFound
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, conflict("Resolve the encounter before enrolling a walking party.")
	}
	party := &game.TravelParty{Location: d.Location, Revision: uuid.New(), Members: d.Members}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	_, reason, err := game.ReadPartyMembers(ctx, tx, c, party, now, true)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return nil, conflict(reason)
	}
	_, err = tx.Exec(ctx, `INSERT INTO srd521_travel_parties(campaign_id,location_id,revision,member_ids) VALUES($1,$2,$3,$4) ON CONFLICT(campaign_id) DO UPDATE SET location_id=excluded.location_id,revision=excluded.revision,member_ids=excluded.member_ids`, campaign, party.Location, party.Revision, party.Members)
	if err != nil {
		return nil, err
	}
	// Enrollment is private. Do not disclose actor IDs or condition facts in history.
	if err := recordRuling(ctx, tx, campaign, "gm_travel_party", struct{}{}, "GM ruling: explicitly enrolled a walking travel party."); err != nil {
		return nil, err
	}
	return party, nil
}
