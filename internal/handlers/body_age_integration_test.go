//go:build integration

package handlers_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

func TestIntegrationArchdruidBodyAge(t *testing.T) {
	e := newDruidEnv(t, "Archdruid age", druidOptions{level: 20, wisdom: 16}, "cure-wounds")
	owner := testUserID
	ctx := t.Context()
	en := e.engine()
	if _, err := en.PreviewBodyAge(ctx, e.campaign, owner, e.mira); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("missing authoritative clock: %v", err)
	}
	e.setClock(12345)
	if _, err := en.PreviewBodyAge(ctx, e.campaign, owner, e.bram); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("wrong class: %v", err)
	}
	if _, err := en.PreviewBodyAge(ctx, e.campaign, uuid.New(), e.mira); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("foreign owner: %v", err)
	}
	e19 := newDruidEnv(t, "Not an Archdruid", druidOptions{level: 19, wisdom: 16}, "cure-wounds")
	e19.setClock(12345)
	if _, err := e19.engine().PreviewBodyAge(ctx, e19.campaign, owner, e19.mira); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("prior level: %v", err)
	}
	preview := func() engine.BodyAgePreview {
		p, err := en.PreviewBodyAge(ctx, e.campaign, owner, e.mira)
		e.must(err)
		return p
	}
	before := campaignSnapshot(t, e.campaign)
	p := preview()
	if p.Projection != nil || p.CampaignSecond != 12345 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	actual, body, days := 72, 68, 360
	req := engine.BodyAgeRequest{Actor: e.mira, ID: uuid.New(), Revision: p.Revision, ActualYears: &actual, BodyYears: &body, DaysPerYear: &days}
	e.setClock(12346)
	if _, err := en.ConfirmBodyAge(ctx, e.campaign, owner, req); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale clock %v", err)
	}
	p = preview()
	req.Revision = p.Revision
	before = campaignSnapshot(t, e.campaign)
	reject := rejectWrite(t, "session_logs", "INSERT")
	_, err := en.ConfirmBodyAge(ctx, e.campaign, owner, req)
	reject()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, e.campaign) != before || preview().Projection != nil {
		t.Fatalf("rollback %v", err)
	}
	alternatives := [2]engine.BodyAgeRequest{req, req}
	alternatives[1].ID = uuid.New()
	var wg sync.WaitGroup
	var results [2]error
	for i := range alternatives {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = e.engine().ConfirmBodyAge(ctx, e.campaign, owner, alternatives[i])
		}()
	}
	wg.Wait()
	winner := -1
	for i, result := range results {
		if result == nil {
			if winner >= 0 {
				t.Fatal("competing baselines committed")
			}
			winner = i
		} else if !errors.Is(result, engine.ErrActionRefresh) && !errors.Is(result, engine.ErrTurnInProgress) {
			t.Fatal(result)
		}
	}
	if winner < 0 {
		t.Fatalf("no baseline winner %v", results)
	}
	initial := preview().Projection
	if initial == nil || initial.ActualYears != 72 || initial.BodyYears != 68 || initial.CampaignSecond != 12346 || initial.BaselineSecond != 12346 {
		t.Fatalf("baseline %+v", initial)
	}
	e.setClock(12346 + 9*days*86400)
	if remainder := preview().Projection; remainder.ActualYears != 81 || remainder.BodyYears != 68 || remainder.CarriedYears != 9 {
		t.Fatalf("year nine %+v", remainder)
	}
	e.setClock(12346 + 10*days*86400 - 1)
	if early := preview().Projection; early.BodyYears != 68 || early.ElapsedYears != 9 {
		t.Fatalf("year ten too early %+v", early)
	}
	e.setClock(12346 + 10*days*86400)
	if ten := preview().Projection; ten.ActualYears != 82 || ten.BodyYears != 69 || ten.CarriedYears != 0 || ten.ElapsedYears != 10 || ten.DaysPerYear != days || ten.Source == "" {
		t.Fatalf("year ten %+v", ten)
	}
	before = campaignSnapshot(t, e.campaign)
	same, err := en.ConfirmBodyAge(ctx, e.campaign, owner, alternatives[winner])
	e.must(err)
	if same != *initial || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("replayed %+v; initial %+v", same, initial)
	}
	change := alternatives[winner]
	b := 69
	change.BodyYears = &b
	if _, err = en.ConfirmBodyAge(ctx, e.campaign, owner, change); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatalf("changed payload %v", err)
	}
	e.setClock(12345)
	if _, err = en.PreviewBodyAge(ctx, e.campaign, owner, e.mira); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("rewound clock %v", err)
	}
}
