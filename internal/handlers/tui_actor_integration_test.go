//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// Every TUI preview acts as the current (newest) character unless one is named.
func TestIntegrationTUIActors(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Actor fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	must(err)
	campaign := dbutil.FromPgtype(c.ID)
	stranger := uuid.New()
	_, err = testPool.Exec(ctx, `INSERT INTO users(id,name,email,password_hash) VALUES($1,'Other',$2,'fixture')`, stranger, stranger.String()+"@fixture.invalid")
	must(err)
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign)
		_, _ = testPool.Exec(ctx, `DELETE FROM users WHERE id=$1`, stranger)
	})
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	must(err)

	if _, err := e.FindActor(ctx, campaign, "Mira"); err == nil || !strings.Contains(err.Error(), "no active character") {
		t.Fatalf("empty campaign: %v", err)
	}

	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	must(err)
	stats, err := build.Stats()
	must(err)
	// Each character is created a minute after the one before.
	start, age := time.Now().Add(-time.Hour), 0
	character := func(owner uuid.UUID, name, status string) uuid.UUID {
		t.Helper()
		pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(owner), Name: name, Stats: stats, Hp: 10, MaxHp: 10, Level: 1, Status: status, Abilities: []byte(`[]`)})
		must(err)
		age++
		id := dbutil.FromPgtype(pc.ID)
		_, err = testPool.Exec(ctx, `UPDATE player_characters SET created_at=$2 WHERE id=$1`, id, start.Add(time.Duration(age)*time.Minute))
		must(err)
		return id
	}
	older := character(testUserID, "Iona  Stone", "active")
	twinA := character(testUserID, "Bram", "active")
	twinB := character(testUserID, "bram", "active")
	retired := character(testUserID, "Retired", "inactive")
	newest := character(testUserID, "Mira", "active")

	previews := map[string]func(context.Context) (*game.ActionPreview, error){
		"light": func(ctx context.Context) (*game.ActionPreview, error) {
			stored, err := e.PreviewLight(ctx, campaign, game.ActionIntent{Kind: srd521.DismissLight})
			if err != nil {
				return nil, err
			}
			return stored.Preview, nil
		},
		"detect magic": func(ctx context.Context) (*game.ActionPreview, error) {
			stored, err := e.PreviewDetectMagic(ctx, campaign, game.ActionIntent{Kind: srd521.DetectMagicStudy})
			if err != nil {
				return nil, err
			}
			return stored.Preview, nil
		},
		"fall": func(ctx context.Context) (*game.ActionPreview, error) { return e.PreviewFall(ctx, campaign, "") },
		"stand": func(ctx context.Context) (*game.ActionPreview, error) {
			return e.PreviewStand(ctx, campaign)
		},
		"death save": func(ctx context.Context) (*game.ActionPreview, error) { return e.PreviewDeathSave(ctx, campaign) },
		"travel": func(ctx context.Context) (*game.ActionPreview, error) {
			return e.PreviewTravel(ctx, campaign, srd521.PaceNormal)
		},
		"coins": func(ctx context.Context) (*game.ActionPreview, error) {
			return e.PreviewCoinAction(ctx, campaign, game.ActionIntent{Kind: srd521.CoinPayment})
		},
		"pack load": func(ctx context.Context) (*game.ActionPreview, error) {
			return e.PreviewTransportAction(ctx, campaign, game.ActionIntent{Kind: srd521.AnimalLoad})
		},
		"easy athletics": func(ctx context.Context) (*game.ActionPreview, error) { return e.PreviewEasyAthletics(ctx, campaign) },
		"bless":          func(ctx context.Context) (*game.ActionPreview, error) { return e.PreviewBless(ctx, campaign) },
		"acid arrow":     func(ctx context.Context) (*game.ActionPreview, error) { return e.PreviewAcidArrow(ctx, campaign) },
	}
	for name, preview := range previews {
		for _, tc := range []struct {
			ctx  context.Context
			want uuid.UUID
		}{{ctx, newest}, {engine.WithActor(ctx, older), older}} {
			got, err := preview(tc.ctx)
			if err != nil || got == nil || got.Intent.ActorID != tc.want {
				t.Errorf("%s = %+v, %v; want actor %s", name, got, err, tc.want)
			}
		}
	}
	if _, err := e.CoinState(ctx, campaign); err != nil {
		t.Errorf("coin state: %v", err)
	}
	if _, err := e.TransportState(engine.WithActor(ctx, older), campaign); err != nil {
		t.Errorf("transport state: %v", err)
	}
	// No window is open for anyone, so Tactical Mind has nothing to name.
	if _, err := e.PreviewTacticalMind(ctx, campaign, "use"); !errors.Is(err, engine.ErrActionRefresh) {
		t.Errorf("tactical mind: %v", err)
	}
	if p, err := e.PreviewCounterspell(ctx, campaign, "decline"); err != nil || p.Reason != "No casting attempt is pending." {
		t.Errorf("counterspell: %+v %v", p, err)
	}

	for name, want := range map[string]uuid.UUID{"mira": newest, " iona stone ": older, twinA.String(): twinA, twinB.String(): twinB} {
		if actor, err := e.FindActor(ctx, campaign, name); err != nil || actor.ID != want {
			t.Errorf("FindActor(%q) = %+v, %v", name, actor, err)
		}
	}
	for name, wants := range map[string][]string{
		"":               {"Name one of your characters.", "Mira (current)", "Iona Stone", twinA.String(), twinB.String()},
		"Nobody":         {"No active character of yours has that name."},
		"Retired":        {"No active character of yours has that name."},
		retired.String(): {"No active character of yours has that name."},
		"BRAM":           {"Several characters have that name; use an ID.", twinA.String(), twinB.String()},
	} {
		_, err := e.FindActor(ctx, campaign, name)
		var refused engine.ActorError
		if !errors.As(err, &refused) {
			t.Errorf("FindActor(%q) = %v", name, err)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(refused.Reason, want) {
				t.Errorf("FindActor(%q) = %q, want %q", name, refused.Reason, want)
			}
		}
	}

	// Another user's character is never acted as, even when it is the newest.
	foreign := character(stranger, "Stranger", "active")
	if _, err := e.PreviewFall(ctx, campaign, ""); !errors.Is(err, engine.ErrActionRefresh) {
		t.Errorf("acted as another user's current character: %v", err)
	}
	if _, err := e.PreviewFall(engine.WithActor(ctx, foreign), campaign, ""); !errors.Is(err, engine.ErrActionRefresh) {
		t.Errorf("acted as a named foreign character: %v", err)
	}
	if _, err := e.FindActor(ctx, campaign, "Stranger"); err == nil {
		t.Error("found another user's character")
	}
}
