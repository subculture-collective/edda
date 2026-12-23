package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
)

const campaignBase = "/api/v1/campaigns/{id}"

// campaignWriteRules is every campaign write route and the campaigns it accepts.
// A new write route must be listed here. Changing a rule to AnyRulesWrite opens
// the route to SRD campaigns, so check the handler enforces its own rules first.
var campaignWriteRules = map[string]handlers.WriteRule{
	"PUT /":                                    handlers.LegacyRulesWrite,
	"DELETE /":                                 handlers.LegacyRulesWrite,
	"PUT /character/name":                      handlers.AnyRulesWrite,
	"POST /character/action-preview":           handlers.AnyRulesWrite,
	"PUT /missile-wand/dawn":                   handlers.AnyRulesWrite,
	"POST /character/fall":                     handlers.AnyRulesWrite,
	"POST /character/geas-violation":           handlers.AnyRulesWrite,
	"POST /character/book-check":               handlers.AnyRulesWrite,
	"POST /character/book-study-review":        handlers.AnyRulesWrite,
	"PUT /character/legend-lore":               handlers.AnyRulesWrite,
	"PUT /character/identify-touch":            handlers.AnyRulesWrite,
	"PUT /character/contact-plane":             handlers.AnyRulesWrite,
	"POST /rulings/hearing":                    handlers.AnyRulesWrite,
	"DELETE /rulings/hearing/{token}":          handlers.AnyRulesWrite,
	"PUT /character/speak-with-dead":           handlers.AnyRulesWrite,
	"POST /rulings/swim-hour":                  handlers.AnyRulesWrite,
	"POST /rulings/travel-mount":               handlers.AnyRulesWrite,
	"POST /rulings/altitude":                   handlers.AnyRulesWrite,
	"PUT /character/instant-summons":           handlers.AnyRulesWrite,
	"PUT /character/magic-mouth":               handlers.AnyRulesWrite,
	"PUT /character/teleportation-circle":      handlers.AnyRulesWrite,
	"PUT /character/scrying":                   handlers.AnyRulesWrite,
	"POST /character/druidic":                  handlers.AnyRulesWrite,
	"POST /character/body-age":                 handlers.AnyRulesWrite,
	"PUT /character/surface-thought":           handlers.AnyRulesWrite,
	"PUT /character/spell-message":             handlers.AnyRulesWrite,
	"PUT /character/words-of-creation-pair":    handlers.AnyRulesWrite,
	"POST /rulings/burning-contact":            handlers.AnyRulesWrite,
	"POST /rulings/tinderbox-fire":             handlers.AnyRulesWrite,
	"POST /rulings/bullseye-lantern":           handlers.AnyRulesWrite,
	"POST /rulings/air":                        handlers.AnyRulesWrite,
	"POST /rulings/weather":                    handlers.AnyRulesWrite,
	"POST /rulings/ground":                     handlers.AnyRulesWrite,
	"POST /character/beast-speech":             handlers.AnyRulesWrite,
	"PUT /character/beast-speech":              handlers.AnyRulesWrite,
	"POST /rulings/backpack-volume":            handlers.AnyRulesWrite,
	"POST /rulings/nutrition-day":              handlers.AnyRulesWrite,
	"PUT /character/magic-mouth-trigger":       handlers.AnyRulesWrite,
	"PUT /character/spell-sending":             handlers.AnyRulesWrite,
	"PUT /character/illusory-script":           handlers.AnyRulesWrite,
	"PUT /character/illusory-script-read":      handlers.AnyRulesWrite,
	"PUT /character/familiar-touch":            handlers.AnyRulesWrite,
	"PUT /character/private-sanctum":           handlers.AnyRulesWrite,
	"PUT /character/minor-illusion":            handlers.AnyRulesWrite,
	"PUT /character/programmed-illusion":       handlers.AnyRulesWrite,
	"PUT /character/programmed-discovery":      handlers.AnyRulesWrite,
	"PUT /character/mislead-space":             handlers.AnyRulesWrite,
	"PUT /character/major-image":               handlers.AnyRulesWrite,
	"PUT /character/major-image-move":          handlers.AnyRulesWrite,
	"PUT /character/mislead-operation":         handlers.AnyRulesWrite,
	"PUT /character/silent-image":              handlers.AnyRulesWrite,
	"PUT /character/silent-image-move":         handlers.AnyRulesWrite,
	"PUT /character/arcane-sword":              handlers.AnyRulesWrite,
	"PUT /character/cantrip-ruling":            handlers.AnyRulesWrite,
	"PUT /character/alter-self":                handlers.AnyRulesWrite,
	"PUT /character/arcane-eye":                handlers.AnyRulesWrite,
	"PUT /character/clairvoyance":              handlers.AnyRulesWrite,
	"POST /rulings/glass-bottle":               handlers.AnyRulesWrite,
	"POST /rulings/summons-handoff":            handlers.AnyRulesWrite,
	"PUT /character/clairvoyance-view":         handlers.AnyRulesWrite,
	"PUT /character/clairvoyance-orb":          handlers.AnyRulesWrite,
	"PUT /character/disguise-self":             handlers.AnyRulesWrite,
	"PUT /character/disguise-audience":         handlers.AnyRulesWrite,
	"POST /rulings/oil-square":                 handlers.AnyRulesWrite,
	"POST /rulings/creature-between":           handlers.AnyRulesWrite,
	"POST /rulings/spell-scene":                handlers.AnyRulesWrite,
	"POST /rulings/spell-scene/ask":            handlers.AnyRulesWrite,
	"PUT /character/terrain-discovery":         handlers.AnyRulesWrite,
	"PUT /character/gaze-two-minds":            handlers.AnyRulesWrite,
	"PUT /character/dispel-depiction":          handlers.AnyRulesWrite,
	"POST /rulings/spectral-pack":              handlers.AnyRulesWrite,
	"POST /rulings/dimension-door":             handlers.AnyRulesWrite,
	"POST /rulings/dimension-door-consent":     handlers.AnyRulesWrite,
	"PUT /character/hallucinatory-terrain":     handlers.AnyRulesWrite,
	"PUT /rulings/sphere-object-size":          handlers.AnyRulesWrite,
	"PUT /rulings/space":                       handlers.AnyRulesWrite,
	"PUT /character/seeming":                   handlers.AnyRulesWrite,
	"PUT /character/scrying-view":              handlers.AnyRulesWrite,
	"PUT /character/scrying-orb":               handlers.AnyRulesWrite,
	"POST /rulings/sunburst-overlap":           handlers.AnyRulesWrite,
	"PUT /character/scrying-location":          handlers.AnyRulesWrite,
	"PUT /character/seeming-audience":          handlers.AnyRulesWrite,
	"PUT /character/dragon-scene":              handlers.AnyRulesWrite,
	"PUT /character/summon-dragon":             handlers.AnyRulesWrite,
	"POST /rulings/flaming-sphere":             handlers.AnyRulesWrite,
	"PUT /character/commune-nature":            handlers.AnyRulesWrite,
	"PUT /character/magic-aura-touch":          handlers.AnyRulesWrite,
	"POST /rulings/travel-party":               handlers.AnyRulesWrite,
	"POST /rulings/movement-step":              handlers.AnyRulesWrite,
	"POST /rulings/doors":                      handlers.AnyRulesWrite,
	"PUT /character/alignment-approval":        handlers.AnyRulesWrite,
	"PUT /backgrounds":                         handlers.AnyRulesWrite,
	"POST /economy/charges":                    handlers.AnyRulesWrite,
	"POST /economy/deckhand-agreements":        handlers.AnyRulesWrite,
	"PUT /economy/settlement":                  handlers.AnyRulesWrite,
	"POST /economy/offers":                     handlers.AnyRulesWrite,
	"POST /economy/valuables":                  handlers.AnyRulesWrite,
	"POST /economy/lifestyle-periods":          handlers.AnyRulesWrite,
	"POST /economy/inclusion-marks":            handlers.AnyRulesWrite,
	"DELETE /economy/records/{record}":         handlers.AnyRulesWrite,
	"POST /economy/magic-item-policy":          handlers.AnyRulesWrite,
	"POST /transport/animals":                  handlers.AnyRulesWrite,
	"POST /transport/drawn-vehicles":           handlers.AnyRulesWrite,
	"POST /transport/vessels":                  handlers.AnyRulesWrite,
	"POST /transport/barding":                  handlers.AnyRulesWrite,
	"POST /transport/vessels/{vessel}/berth":   handlers.AnyRulesWrite,
	"POST /transport/vessels/{vessel}/damage":  handlers.AnyRulesWrite,
	"DELETE /transport/records/{record}":       handlers.AnyRulesWrite,
	"POST /crafting/rulings":                   handlers.AnyRulesWrite,
	"POST /crafting/rulings/{ruling}/disclose": handlers.AnyRulesWrite,
	"DELETE /crafting/rulings/{ruling}":        handlers.AnyRulesWrite,
	"PUT /locations/{lid}/routes/{to}":         handlers.AnyRulesWrite,
	"POST /quests/{qid}/notes":                 handlers.LegacyRulesWrite,
	"DELETE /quests/{qid}/notes/{noteID}":      handlers.LegacyRulesWrite,
	"POST /action":                             handlers.AnyRulesWrite,
	"POST /action/confirm":                     handlers.AnyRulesWrite,
	"POST /saves":                              handlers.LegacyRulesWrite,
	"POST /start-over":                         handlers.LegacyRulesWrite,
	"POST /journal/chapters":                   handlers.AnyRulesWrite,
	"POST /journal/entries":                    handlers.LegacyRulesWrite,
	"DELETE /journal/entries/{eid}":            handlers.LegacyRulesWrite,
	"POST /journal/summarize":                  handlers.LegacyRulesWrite,

	"POST /character/teleportation-circle/floors": handlers.AnyRulesWrite,
	"POST /rulings/faith-recipients":              handlers.AnyRulesWrite,
	"POST /rulings/medicine-helper":               handlers.AnyRulesWrite,
	"POST /rulings/potion-helper":                 handlers.AnyRulesWrite,
	"POST /rulings/healers-kit-helper":            handlers.AnyRulesWrite,
	"DELETE /economy/magic-item-offer/{record}":   handlers.AnyRulesWrite,
	"POST /economy/magic-item-offer":              handlers.AnyRulesWrite,

	"PUT /transport/vessels/{vessel}/berth-location": handlers.AnyRulesWrite,

	"PUT /transport/vessels/{vessel}/deckhands":    handlers.AnyRulesWrite,
	"DELETE /transport/vessels/{vessel}/deckhands": handlers.AnyRulesWrite,

	"PUT /transport/vessels/{vessel}/deck-identity": handlers.AnyRulesWrite,

	"PUT /transport/vessels/{vessel}/gangway-access": handlers.AnyRulesWrite,

	"PUT /rulings/bandit-admission":    handlers.AnyRulesWrite,
	"PUT /rulings/bandit-disclosure":   handlers.AnyRulesWrite,
	"PUT /rulings/local-route/reveal":  handlers.AnyRulesWrite,
	"PUT /rulings/local-route/connect": handlers.AnyRulesWrite,
}

// campaignWrites walks router and returns "METHOD pattern" for each campaign
// route that is not a read, with the pattern relative to the campaign subtree.
func campaignWrites(t *testing.T, router chi.Routes, base string) []string {
	t.Helper()
	var writes []string
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if pattern, ok := strings.CutPrefix(route, base); ok && method != http.MethodGet && method != http.MethodHead {
			writes = append(writes, method+" "+pattern)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return writes
}

func undeclaredWrites(t *testing.T, router chi.Routes, base string, routes *handlers.CampaignRoutes) []string {
	t.Helper()
	var missing []string
	for _, write := range campaignWrites(t, router, base) {
		method, pattern, _ := strings.Cut(write, " ")
		if _, ok := routes.DeclaredRule(method, pattern); !ok {
			missing = append(missing, write)
		}
	}
	return missing
}

func TestCampaignWriteRoutesDeclareRules(t *testing.T) {
	logger := log.New(io.Discard)
	router := chi.NewRouter()
	routes := registerAPIRoutes(logger, router, &handlers.CampaignHandlers{Logger: logger}, &handlers.CharacterHandlers{}, &handlers.WorldHandlers{}, &handlers.ActionHandlers{},
		handlers.NewStartupHandlers(nil, nil, logger, nil), nil, uuid.New(), config.Config{}, nil, nil, nil)

	policyPath := campaignBase + "/economy/magic-item-policy"
	if !router.Match(chi.NewRouteContext(), http.MethodGet, strings.ReplaceAll(policyPath, "{id}", uuid.NewString())) {
		t.Fatalf("authenticated policy read not registered: %s", policyPath)
	}
	if _, ok := routes.DeclaredRule(http.MethodGet, "/economy/magic-item-policy"); ok {
		t.Fatal("policy read has a write rule")
	}

	if missing := undeclaredWrites(t, router, campaignBase, routes); len(missing) > 0 {
		t.Fatalf("campaign write routes registered without a write rule (register them through handlers.CampaignRoutes): %q", missing)
	}
	writes := campaignWrites(t, router, campaignBase)
	for _, write := range writes {
		method, pattern, _ := strings.Cut(write, " ")
		got, _ := routes.DeclaredRule(method, pattern)
		if want, ok := campaignWriteRules[write]; !ok {
			t.Errorf("%s: new campaign write route; add it and its rule (%s) to campaignWriteRules", write, got)
		} else if got != want {
			t.Errorf("%s: declared %s, want %s", write, got, want)
		}
	}
	for write := range campaignWriteRules {
		if !slices.Contains(writes, write) {
			t.Errorf("%s: listed in campaignWriteRules but not registered", write)
		}
	}
}

// refusedByRules reports whether the legacy rules guard answered the request.
func refusedByRules(rec *httptest.ResponseRecorder) bool {
	return rec.Code == http.StatusConflict && strings.Contains(rec.Body.String(), domain.ErrLegacyRulesMutation.Error())
}

func srdOwnershipFixture(t *testing.T) (http.Handler, uuid.UUID, uuid.UUID) {
	t.Helper()
	h, q, _, owner, _, campaignID := ownershipFixture(t)
	row := q.campaigns[db.ToPgUUID(campaignID)]
	row.RulesVersion = string(domain.RulesVersionSRD521)
	q.campaigns[db.ToPgUUID(campaignID)] = row
	return h, owner, campaignID
}

func TestCampaignWriteRulesApplyToSRDCampaigns(t *testing.T) {
	h, owner, campaignID := srdOwnershipFixture(t)
	base := "/api/v1/campaigns/" + campaignID.String()
	for write, rule := range campaignWriteRules {
		method, pattern, _ := strings.Cut(write, " ")
		for _, key := range []string{"lid", "to", "qid", "noteID", "eid", "record", "vessel", "ruling"} {
			pattern = strings.ReplaceAll(pattern, "{"+key+"}", uuid.NewString())
		}
		// An open route may fail later on this fixture's missing services; only
		// the guard's own answer matters here.
		rec := ownershipRequest(t, h, owner, method, base+pattern, `{`)
		if want := rule == handlers.LegacyRulesWrite; refusedByRules(rec) != want {
			t.Errorf("%s (%s): got %d %s", write, rule, rec.Code, rec.Body.String())
		}
	}
}

func TestCampaignWriteRulesFailClosed(t *testing.T) {
	h, owner, campaignID := srdOwnershipFixture(t)
	base := "/api/v1/campaigns/" + campaignID.String()
	for _, tc := range []struct{ method, path string }{
		// A method with no route on a path that has an open one.
		{"DELETE", "/character/name"}, {"PATCH", "/action/confirm"}, {"PUT", "/character/fall"},
		// Paths with no route, including ones shaped like open routes.
		{"POST", "/unknown"}, {"POST", "/economy/unknown"}, {"POST", "/other/character/fall"}, {"POST", "/character/fall/"},
		// Encoded slashes in a parameter used to make the decoded path look like
		// an open route.
		{"POST", "/quests/x%2Fcampaigns%2Fy%2Feconomy/notes"},
		{"DELETE", "/quests/q/notes/x%2Fcampaigns%2Fy%2Feconomy%2Frecords%2Fz"},
		{"DELETE", "/journal/entries/x%2Fcampaigns%2Fy%2Feconomy%2Frecords%2Fz"},
	} {
		if rec := ownershipRequest(t, h, owner, tc.method, base+tc.path, `{`); !refusedByRules(rec) {
			t.Errorf("%s %s: got %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	// Reads pass, with or without an upgrade header. HEAD with one does not.
	for _, tc := range []struct {
		method, upgrade string
		refused         bool
	}{{"GET", "", false}, {"GET", "websocket", false}, {"HEAD", "", false}, {"HEAD", "websocket", true}} {
		req := httptest.NewRequest(tc.method, base, nil)
		req.Header.Set("Authorization", "Bearer "+ownershipToken(t, owner))
		req.Header.Set("Upgrade", tc.upgrade)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if refusedByRules(rec) != tc.refused {
			t.Errorf("%s upgrade=%q: got %d %s", tc.method, tc.upgrade, rec.Code, rec.Body.String())
		}
	}
}

// A route added straight to the chi router, without a rule, is reported by the
// route walk and stays closed to SRD campaigns.
func TestCampaignRouteWithoutDeclaredRule(t *testing.T) {
	_, q, _, owner, _, campaignID := ownershipFixture(t)
	row := q.campaigns[db.ToPgUUID(campaignID)]
	row.RulesVersion = string(domain.RulesVersionSRD521)
	q.campaigns[db.ToPgUUID(campaignID)] = row
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

	campaignH := &handlers.CampaignHandlers{Queries: q, Logger: log.New(io.Discard)}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(owner).Authenticate)
	var routes *handlers.CampaignRoutes
	router.Route("/campaigns/{id}", func(subtree chi.Router) {
		routes = campaignH.CampaignRoutes(subtree)
		routes.Post("/declared", handlers.AnyRulesWrite, ok)
		routes.Route("/nested", func(nested *handlers.CampaignRoutes) {
			nested.Put("/declared/{key}", handlers.AnyRulesWrite, ok)
		})
		subtree.Post("/undeclared", ok)
	})

	if got := undeclaredWrites(t, router, "/campaigns/{id}", routes); !slices.Equal(got, []string{"POST /undeclared"}) {
		t.Fatalf("undeclared writes = %q", got)
	}
	for path, want := range map[string]int{"POST /declared": 204, "PUT /nested/declared/a": 204, "POST /undeclared": 409} {
		method, suffix, _ := strings.Cut(path, " ")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+campaignID.String()+suffix, nil))
		if rec.Code != want {
			t.Errorf("%s: got %d %s", path, rec.Code, rec.Body.String())
		}
	}
}
