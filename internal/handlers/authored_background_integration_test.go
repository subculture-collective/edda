//go:build integration

package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPublishBackground(t *testing.T) {
	ctx := context.Background()
	c := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	other := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	v := uuid.New()
	tool := srd521.EquipmentIdentityForSlug("navigators-tools")
	b := srd521.AuthoredBackground{Name: "Deckhand", Abilities: []string{"strength", "dexterity", "wisdom"}, Skills: []string{"athletics", "perception"}, Tool: tool, Feat: "skilled", Items: []srd521.BackgroundItem{{Identity: tool, Quantity: 1}}, Gold: 25}
	e := c.engine()
	for _, actor := range []uuid.UUID{uuid.Nil, uuid.New()} {
		if err := e.PublishBackground(ctx, c.campaign, actor, v, b); !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatal(err)
		}
	}
	before := campaignSnapshot(t, c.campaign)
	restore := rejectWrite(t, "srd521_backgrounds", "INSERT")
	err := e.PublishBackground(ctx, c.campaign, testUserID, v, b)
	restore()
	if err == nil {
		t.Fatal("ignored failed write")
	}
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- e.PublishBackground(ctx, c.campaign, testUserID, v, b) }()
	}
	wins := 0
	for range 2 {
		err := <-errs
		if err == nil {
			wins++
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if wins == 0 {
		t.Fatal("no committed publication")
	}
	c.must(c.engine().PublishBackground(ctx, c.campaign, testUserID, v, b))
	b.Name = "Updated"
	if err = e.PublishBackground(ctx, c.campaign, testUserID, v, b); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatal(err)
	}
	var count int
	c.must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_backgrounds WHERE campaign_id IN ($1,$2) AND version_id=$3 AND (campaign_id=$2 OR definition->>'name'='Deckhand')`, c.campaign, other.campaign, v).Scan(&count))
	if count != 1 || before != campaignSnapshot(t, c.campaign) {
		t.Fatal("publication changed player or public history, or incorrect version count")
	}
}

func campaignBackgroundTable(t *testing.T) *classTable {
	return newClassTable(t, "feat_selection.json", 1, 12, 0, func(b map[string]any) {
		f := b["feat_selection"].(map[string]any)
		delete(f, "background")
		base := map[string]int{"strength": 15, "dexterity": 13, "constitution": 14, "intelligence": 8, "wisdom": 12, "charisma": 10}
		b["abilities"] = base
		f["background_choice"] = map[string]any{"version": "5.2.1", "campaign": srd521.CampaignBackground{Assignment: srd521.AbilityRecord{Base: base, Method: "standard"}}}
	})
}
func TestIntegrationCampaignBackground(t *testing.T) {
	for _, opt := range []string{"a", "b", "compete", "magic-initiate", "alert"} {
		t.Run(opt, func(t *testing.T) {
			c := campaignBackgroundTable(t)
			other := campaignBackgroundTable(t)
			ctx := engine.WithActor(context.Background(), c.actor)
			tool := srd521.EquipmentIdentityForSlug("navigators-tools")
			b := srd521.AuthoredBackground{Name: "Deckhand", Abilities: []string{"strength", "dexterity", "wisdom"}, Skills: []string{"athletics", "perception"}, Tool: tool, Feat: "skilled", Items: []srd521.BackgroundItem{{Identity: tool, Quantity: 1}}, Gold: 25}
			if opt == "magic-initiate" || opt == "alert" {
				b.Feat = opt
				b.Abilities[0] = "constitution"
			}
			v := uuid.New()
			intent := func(option string) game.ActionIntent {
				return game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: "background/gm/" + v.String() + "/" + option + "/210"}
			}
			if c.prepare(intent("a")).Available {
				t.Fatal("unpublished")
			}
			publish := func(user uuid.UUID, source string, want int) {
				t.Helper()
				logger := log.New(io.Discard)
				h := &handlers.ActionHandlers{Engine: c.engine(), Queries: c.queries, Logger: logger}
				owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: logger}
				router := chi.NewRouter()
				router.Use(auth.NewNoOpMiddleware(user).Authenticate)
				router.Route("/campaigns/{id}", func(r chi.Router) {
					owner.CampaignRoutes(r).Put("/backgrounds", handlers.AnyRulesWrite, h.PublishBackground)
				})
				body, err := json.Marshal(map[string]any{"version_id": v, "source_version": source, "definition": b})
				c.must(err)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/campaigns/"+c.campaign.String()+"/backgrounds", bytes.NewReader(body)))
				if w.Code != want || strings.Contains(w.Body.String(), b.Name) {
					t.Fatalf("publication status %d want %d", w.Code, want)
				}
			}
			publish(uuid.New(), "5.2.1", 404)
			publish(testUserID, "unknown", 422)
			publish(testUserID, "5.2.1", 204)
			publish(testUserID, "5.2.1", 204)
			b.Name = "Revised Deckhand"
			publish(testUserID, "5.2.1", 409)
			if other.prepare(intent("a")).Available || len(other.sheet().CreationChoices) != 0 || c.prepare(intent("both")).Available {
				t.Fatal("unavailable choice")
			}
			menu, err := c.engine().CreationChoices(ctx, c.campaign)
			c.must(err)
			if len(menu) != 14 || len(c.sheet().CreationChoices) != 14 {
				t.Fatal("discovery", len(menu), len(c.sheet().CreationChoices))
			}
			if opt == "magic-initiate" || opt == "alert" {
				req := c.request(intent("b"), uuid.Nil)
				c.confirm(req)
				c.confirm(req)
				after := c.sheet()
				if after.MaxHP.Value != 13 || after.Abilities["constitution"].Score != 16 || len(after.FeatGrants) == 0 {
					t.Fatal("Constitution adjustment lost")
				}
				if opt == "alert" {
					if after.FeatGrants[0].Feat != "alert" {
						t.Fatal("missing Alert")
					}
				} else {
					if len(after.FeatGrants[0].Compose) != 1 || !strings.Contains(after.FeatGrants[0].Compose[0], "cleric|druid|wizard") {
						t.Fatal("list was fixed")
					}
					c.confirm(c.request(featIntent("background/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,light+spell=bless"), uuid.Nil))
					if c.sheet().FeatGrants[0].Feat != "magic-initiate" {
						t.Fatal("missing Magic Initiate")
					}
				}
				return
			}
			if opt == "compete" {
				errs := make(chan error, 2)
				requests := []engine.PreparedAction{c.request(intent("a"), uuid.Nil), c.request(intent("b"), uuid.Nil)}
				for _, r := range requests {
					e := c.engine()
					go func() { _, err := e.ConfirmAction(ctx, c.campaign, r); errs <- err }()
				}
				if (<-errs == nil) == (<-errs == nil) {
					t.Fatal("expected one winner")
				}
				return
			}
			before := campaignSnapshot(t, c.campaign)
			preview, err := c.engine().PreviewCreationChoice(ctx, c.campaign, intent(opt).EntryID)
			c.must(err)
			if preview == nil || !preview.Available || campaignSnapshot(t, c.campaign) != before {
				t.Fatal("preview")
			}
			r := c.request(intent(opt), uuid.Nil)
			c.rollsBack(r, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"items", "INSERT"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
			result := c.confirm(r)
			var leaked bool
			c.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs l WHERE campaign_id=$1 AND (to_jsonb(l)::text LIKE '%Deckhand%' OR strpos(to_jsonb(l)::text,$2)>0))`, c.campaign, v.String()).Scan(&leaked))
			if leaked || strings.Contains(result.Narrative, "Deckhand") {
				t.Fatal("public disclosure")
			}
			if c.confirm(r).TurnNumber != result.TurnNumber {
				t.Fatal("retry changed receipt")
			}
			b.Name = "Deckhand"
			b.Skills[1] = "survival"
			c.must(c.engine().PublishBackground(ctx, c.campaign, testUserID, uuid.New(), b))
			after := c.sheet()
			if len(after.OriginResults) != 1 || after.OriginResults[0] != preview.Options[0] || after.Abilities["strength"].Score != 17 || len(after.FeatGrants) == 0 || len(after.FeatGrants[0].Compose) != 1 || c.prepare(intent(opt)).Available {
				t.Fatal("saved choice", after.OriginResults, after.FeatGrants)
			}
			items := characterItems(t, c.campaign)
			if opt == "a" && (len(items) != 2 || !strings.Contains(strings.Join(items, " "), "25 GP")) || opt == "b" && (len(items) != 1 || !strings.Contains(items[0], "50 GP")) {
				t.Fatal(items)
			}
			if c.prepare(featIntent("background/skilled/perception+arcana+stealth")).Available {
				t.Fatal("duplicate trained skill")
			}
			feat := c.request(featIntent("background/skilled/arcana+stealth+survival"), uuid.Nil)
			c.confirm(feat)
			c.confirm(feat)
			if c.sheet().FeatGrants[0].Feat != "skilled" {
				t.Fatal("missing Skilled selection")
			}
			r.Intent.EntryID = intent("other").EntryID
			c.refused(r, engine.ErrActionIDConflict)
		})
	}
}
