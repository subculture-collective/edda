package game

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const DispelDepictionKey = "srd521_dispel_depiction"

type DispelDepictionRuling struct {
	Actor  uuid.UUID `json:"actor_id"`
	Source uuid.UUID `json:"source_actor_id"`
	Cast   uuid.UUID `json:"cast_id"`
	Scene  uuid.UUID `json:"location_id"`
	Feet   *int      `json:"distance_feet"`
	Clear  *bool     `json:"clear_path"`
}

func (r DispelDepictionRuling) Valid() bool {
	return r.Actor != uuid.Nil && r.Source != uuid.Nil && r.Cast != uuid.Nil && r.Scene != uuid.Nil && r.Feet != nil && *r.Feet >= 0 && *r.Feet <= 120 && r.Clear != nil && *r.Clear
}

type DispelDepictionAccess struct {
	Ruling   DispelDepictionRuling `json:"ruling"`
	Revision time.Time             `json:"revision"`
	Digest   string                `json:"digest"`
}

// ReadKnownDispelDepiction verifies both the exact spell receipt and the actor's
// independently acquired knowledge. A visible illusion is not a known spell.
func ReadKnownDispelDepiction(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, r DispelDepictionRuling, now int, lock bool) (*srd521.MajorImageMark, error) {
	if !r.Valid() || r.Actor != pc.ID || pc.UserID != campaign.CreatedBy || pc.CurrentLocationID == nil || *pc.CurrentLocationID != r.Scene || pc.HP <= 0 || pc.Status != "active" {
		return nil, nil
	}
	encounter, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, nil
	}
	source := pc
	if r.Source != pc.ID {
		_, source, err = ReadActionSnapshot(ctx, db, campaign.ID, r.Source, pc.UserID, lock)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	m := ReadLiveMajorImageCast(ctx, db, campaign.ID, source, now, r.Cast)
	if m == nil || m.Cast != r.Cast || m.Ruling.Scene != r.Scene {
		return nil, nil
	}
	if source.ID == pc.ID {
		return m, nil
	}
	var seen []srd521.MajorImageDiscerned
	if !m.PerceivedBy(pc.ID) || !readContact(pc.Stats, srd521.MajorImageDiscernedKey, &seen) {
		return nil, nil
	}
	for _, f := range seen {
		if verifiedMajorDiscerned(ctx, db, campaign.ID, pc.ID, *m, f) {
			return m, nil
		}
	}
	return nil, nil
}

type DispelDepiction struct {
	Mark   srd521.MajorImageMark
	Access DispelDepictionAccess
}

func readDispelDepiction(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, higher, lock bool) (*CohortTarget, error) {
	var a DispelDepictionAccess
	if !readContact(pc.Stats, DispelDepictionKey, &a) || !pc.UpdatedAt.Equal(a.Revision) || len(a.Digest) != 64 {
		return nil, nil
	}
	m, err := ReadKnownDispelDepiction(ctx, db, campaign, pc, a.Ruling, now, lock)
	if err != nil || m == nil || m.Digest() != a.Digest || m.InitialSlot() > 3 && !higher {
		return nil, err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	return &CohortTarget{ID: m.Cast, Kind: "depiction-effect", Name: "Known Major Image effect", Distance: *a.Ruling.Feet, Raw: raw, DispelDepiction: &DispelDepiction{Mark: *m, Access: a}}, nil
}
