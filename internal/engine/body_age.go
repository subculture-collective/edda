package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type BodyAgePreview struct {
	Revision       string                    `json:"expected_revision"`
	CampaignSecond int                       `json:"campaign_second"`
	Projection     *srd521.BodyAgeProjection `json:"projection,omitempty"`
}
type BodyAgeRequest struct {
	Actor       uuid.UUID `json:"actor_id"`
	ID          uuid.UUID `json:"action_id"`
	Revision    string    `json:"expected_revision"`
	ActualYears *int      `json:"actual_years"`
	BodyYears   *int      `json:"body_years"`
	DaysPerYear *int      `json:"days_per_year"`
}

func ageSnapshot(ctx context.Context, tx pgx.Tx, campaign, owner, actor uuid.UUID) (domain.PlayerCharacter, BodyAgePreview, *srd521.BodyAgeBaseline, error) {
	var p BodyAgePreview
	if owner == uuid.Nil || actor == uuid.Nil {
		return domain.PlayerCharacter{}, p, nil, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrRulingNotFound
	}
	if err != nil {
		return pc, p, nil, err
	}
	if c.Status != "active" || pc.Status != "active" || pc.HP <= 0 {
		return pc, p, nil, ErrRulingNotFound
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.HasFeature(sheet, srd521.FeatureArchdruid) || srd521.DruidLevel(sheet) != 20 {
		return pc, p, nil, ErrRulingNotFound
	}
	// Unlike a spell preview, a body-age anchor requires an actual saved clock.
	var minDay int
	if err = tx.QueryRow(ctx, `SELECT day FROM campaign_time WHERE campaign_id=$1 FOR SHARE`, campaign).Scan(&minDay); errors.Is(err, pgx.ErrNoRows) {
		err = ErrRulingNotFound
	}
	if err != nil {
		return pc, p, nil, err
	}
	if minDay < 1 {
		return pc, p, nil, ErrRulingNotFound
	}
	if p.CampaignSecond, err = game.ReadSpellClock(ctx, tx, campaign); err != nil {
		return pc, p, nil, err
	}
	if p.CampaignSecond < 0 {
		return pc, p, nil, ErrActionRefresh
	}
	b, err := srd521.DecodeBodyAgeBaseline(pc.Stats)
	if err != nil {
		return pc, p, b, ErrActionRefresh
	}
	if b != nil {
		projection, err := b.Project(srd521.DruidLevel(sheet), p.CampaignSecond)
		if err != nil {
			return pc, p, b, ErrActionRefresh
		}
		p.Projection = &projection
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%d", campaign, actor, pc.UpdatedAt.UnixNano(), p.CampaignSecond)))
	p.Revision = fmt.Sprintf("archdruid-body-age-v1:%x", h)
	return pc, p, b, nil
}

func (e *Engine) CurrentBodyAgeActor(ctx context.Context, campaign uuid.UUID) (uuid.UUID, error) {
	_, pc, err := e.actingSnapshot(ctx, campaign)
	return pc.ID, err
}

func (e *Engine) PreviewBodyAge(ctx context.Context, campaign, owner, actor uuid.UUID) (BodyAgePreview, error) {
	if owner == uuid.Nil {
		return BodyAgePreview{}, ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return BodyAgePreview{}, err
	}
	defer done()
	_, p, _, err := ageSnapshot(ctx, tx, campaign, owner, actor)
	return p, err
}

type storedAgeBaseline struct {
	srd521.BodyAgeBaseline
	Revision string `json:"expected_revision"`
}

func (e *Engine) ConfirmBodyAge(ctx context.Context, campaign, owner uuid.UUID, r BodyAgeRequest) (srd521.BodyAgeProjection, error) {
	var out srd521.BodyAgeProjection
	if owner == uuid.Nil || r.ID == uuid.Nil || r.Actor == uuid.Nil || r.Revision == "" || r.ActualYears == nil || r.BodyYears == nil || r.DaysPerYear == nil {
		return out, RulingRefusal{Reason: "Choose explicit actual age, body age and fixed days per campaign year."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return out, err
	}
	defer done()
	_, actor, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrRulingNotFound
	}
	if err != nil {
		return out, err
	}
	prior, err := srd521.DecodeBodyAgeBaseline(actor.Stats)
	if err != nil {
		return out, ErrActionRefresh
	}
	base := storedAgeBaseline{BodyAgeBaseline: srd521.BodyAgeBaseline{Profile: srd521.BodyAgeProfile, Action: r.ID.String(), DaysPerYear: *r.DaysPerYear, Age: srd521.BodyAge{ActualYears: *r.ActualYears, BodyYears: *r.BodyYears}}, Revision: r.Revision}
	if prior != nil {
		if prior.Action != base.Action {
			return out, ErrActionRefresh
		}
		var stored map[string]json.RawMessage
		var old storedAgeBaseline
		if json.Unmarshal(actor.Stats, &stored) != nil || json.Unmarshal(stored[srd521.BodyAgeKey], &old) != nil {
			return out, ErrActionRefresh
		}
		base.At = old.At
		if base != old {
			return out, ErrActionIDConflict
		}
		return old.Project(20, old.At)
	}
	_, p, _, err := ageSnapshot(ctx, tx, campaign, owner, r.Actor)
	if err != nil {
		return out, err
	}
	base.At = p.CampaignSecond

	if p.Revision != r.Revision {
		return out, ErrActionRefresh
	}
	if !base.Valid() {
		return out, RulingRefusal{Reason: "Age values and the constant campaign year length must be valid."}
	}
	out, err = base.Project(20, base.At)
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(base)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$1::text],$2::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$3 AND id=$4`, srd521.BodyAgeKey, raw, campaign, r.Actor); err != nil {
		return out, err
	}
	err = recordRuling(ctx, tx, campaign, "srd521_archdruid_age_baseline", struct{}{}, "An Archdruid age baseline was recorded.")
	return out, err
}
