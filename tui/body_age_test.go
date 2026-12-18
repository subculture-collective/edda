package tui

import (
	"context"
	"errors"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type bodyAgeMock struct {
	explorationMock
	actor, owner uuid.UUID
	fail         bool
	confirms     []engine.BodyAgeRequest
}

func (m *bodyAgeMock) CurrentBodyAgeActor(context.Context, uuid.UUID) (uuid.UUID, error) {
	return m.actor, nil
}
func (m *bodyAgeMock) PreviewBodyAge(_ context.Context, _, owner, actor uuid.UUID) (engine.BodyAgePreview, error) {
	if owner != m.owner || actor != m.actor {
		return engine.BodyAgePreview{}, engine.ErrRulingNotFound
	}
	return engine.BodyAgePreview{Revision: "age-rev", CampaignSecond: 100}, nil
}
func (m *bodyAgeMock) ConfirmBodyAge(_ context.Context, _, owner uuid.UUID, r engine.BodyAgeRequest) (srd521.BodyAgeProjection, error) {
	if owner != m.owner || r.Actor != m.actor {
		return srd521.BodyAgeProjection{}, engine.ErrRulingNotFound
	}
	m.confirms = append(m.confirms, r)
	if m.fail {
		return srd521.BodyAgeProjection{}, errors.New("response lost")
	}
	return srd521.BodyAgeProjection{BodyAge: srd521.BodyAge{ActualYears: *r.ActualYears, BodyYears: *r.BodyYears}, DaysPerYear: *r.DaysPerYear}, nil
}
func TestTUIBodyAgePreparationAndRetry(t *testing.T) {
	m := &bodyAgeMock{owner: uuid.New(), actor: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/body-age 72 68 360")
	u.send("/cancel-body-age")
	u.send("/confirm-body-age")
	if len(m.confirms) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/body-age 72 68 360")
	u.shows("at campaign second 100")
	m.fail = true
	u.send("/confirm-body-age")
	m.fail = false
	u.send("/confirm-body-age")
	if len(m.confirms) != 2 || m.confirms[0] != m.confirms[1] || *m.confirms[1].DaysPerYear != 360 {
		t.Fatal("retry changed baseline")
	}
	u.shows("72 actual years; 68 bodily years")
}
