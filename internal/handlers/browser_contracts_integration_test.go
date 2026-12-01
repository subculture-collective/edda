//go:build integration

package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// contractDir holds real server replies. The browser tests' fake API replies
// are checked against their shapes by frontend/tests/contracts.test.ts.
const contractDir = "../../frontend/tests/contracts"

var (
	contractUUID     = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	contractTime     = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$`)
	contractRevision = regexp.MustCompile(`^([a-z0-9-]+-v\d+):[0-9a-f]{16,}$`)
)

// stableContract replaces the values that differ between runs, so a golden file
// changes only when the reply does. supported_scope is prose that grows with
// most rules changes and has no shape to check.
func stableContract(t *testing.T, raw []byte) []byte {
	t.Helper()
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("decode reply %s: %v", raw, err)
	}
	ids := map[string]string{}
	var walk func(key string, value any) any
	walk = func(key string, value any) any {
		switch v := value.(type) {
		case map[string]any:
			keys := make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			slices.Sort(keys) // number IDs in the order the file prints them
			for _, k := range keys {
				v[k] = walk(k, v[k])
			}
		case []any:
			for i := range v {
				v[i] = walk(key, v[i])
			}
		case string:
			switch {
			case key == "supported_scope":
				return "(prose omitted from the contract)"
			case contractTime.MatchString(v):
				return "2026-01-01T12:00:00Z"
			case contractRevision.MatchString(v):
				return contractRevision.ReplaceAllString(v, "$1:stable")
			}
			return contractUUID.ReplaceAllStringFunc(v, func(id string) string {
				if _, ok := ids[id]; !ok {
					ids[id] = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(ids)+1)
				}
				return ids[id]
			})
		}
		return value
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(walk("", value)); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestIntegrationBrowserContracts compares real replies from the production
// router with the golden files. UPDATE_CONTRACTS=1 rewrites them; see
// docs/browser-test-contracts.md.
func TestIntegrationBrowserContracts(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	update := os.Getenv("UPDATE_CONTRACTS") != ""
	var written []string

	// call sends one request as user and returns the successful reply.
	call := func(user uuid.UUID, e engine.GameEngine, method, path, body string, status int) []byte {
		t.Helper()
		router := server.NewRouterWithProvider(log.New(io.Discard), e, q, nil, testPool, user, config.Config{}, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body)))
		if rec.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	golden := func(name string, reply []byte) {
		t.Helper()
		written = append(written, name+".json")
		path, got := filepath.Join(contractDir, name+".json"), stableContract(t, reply)
		if update {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		want, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is out of date (%v). Run `task contracts:update`, review the diff, then update the browser fixtures until `pnpm test` passes. Server reply:\n%s", path, err, got)
		}
	}
	// confirm sends a preview's own intent and revision back, as the web does.
	confirm := func(user uuid.UUID, e engine.GameEngine, campaignPath string, preview []byte) []byte {
		t.Helper()
		var prepared struct {
			Available        bool            `json:"available"`
			Intent           json.RawMessage `json:"intent"`
			ExpectedRevision string          `json:"expected_revision"`
		}
		if err := json.Unmarshal(preview, &prepared); err != nil || !prepared.Available {
			t.Fatalf("preview is not available: %v %s", err, preview)
		}
		body, err := json.Marshal(map[string]any{"action_id": uuid.New(), "intent": prepared.Intent, "expected_revision": prepared.ExpectedRevision})
		if err != nil {
			t.Fatal(err)
		}
		return call(user, e, http.MethodPost, campaignPath+"/action/confirm", string(body), http.StatusOK)
	}
	newEngine := func(faces ...int) *engine.Engine {
		t.Helper()
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(&fallFaces{faces: faces}))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	// A separate user keeps other tests' campaigns out of the campaign list.
	created, err := q.CreateUser(ctx, "browser-contracts-"+uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	user := dbutil.FromPgtype(created.ID)
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE created_by=$1`, created.ID)
		_, _ = testPool.Exec(ctx, `DELETE FROM users WHERE id=$1`, created.ID)
	})
	addCharacter := func(campaignID uuid.UUID, stats []byte, hp, maxHP int32) string {
		t.Helper()
		pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: dbutil.ToPgtype(campaignID), UserID: created.ID, Name: "Mira", Stats: stats, Hp: hp, MaxHp: maxHP, Level: 1, Status: "active", Abilities: []byte(`[]`)})
		if err != nil {
			t.Fatal(err)
		}
		return dbutil.FromPgtype(pc.ID).String()
	}

	var legacy struct {
		ID uuid.UUID `json:"id"`
	}
	reply := call(user, nil, http.MethodPost, "/campaigns", `{"name":"Adventure","description":"An isolated adventure","genre":"fantasy","tone":"hopeful","themes":["discovery"]}`, http.StatusCreated)
	if err := json.Unmarshal(reply, &legacy); err != nil {
		t.Fatal(err)
	}
	legacyPath := "/campaigns/" + legacy.ID.String()
	golden("campaign-list", call(user, nil, http.MethodGet, "/campaigns", "", http.StatusOK))
	golden("campaign", call(user, nil, http.MethodGet, legacyPath, "", http.StatusOK))
	addCharacter(legacy.ID, []byte(`{}`), 10, 10)
	golden("character", call(user, nil, http.MethodGet, legacyPath+"/character", "", http.StatusOK))

	srd, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "SRD", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: created.ID})
	if err != nil {
		t.Fatal(err)
	}
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	if err != nil {
		t.Fatal(err)
	}
	actor := addCharacter(dbutil.FromPgtype(srd.ID), fighter, 12, 12)
	srdPath := "/campaigns/" + dbutil.FromPgtype(srd.ID).String()
	golden("character-srd", call(user, nil, http.MethodGet, srdPath+"/character", "", http.StatusOK))
	preview := call(user, nil, http.MethodGet, srdPath+"/character/action-preview?actor_id="+actor+"&kind=ability-check&skill=athletics", "", http.StatusOK)
	golden("action-preview-ability-check", preview)
	golden("action-confirm-ability-check", confirm(user, newEngine(12), srdPath, preview))

	// The 0 HP receipt the web once never got, while its faked browser test
	// passed (PR #2226).
	down := newZeroFixture(t)
	down.dropByFall("contract-fall")
	// One earlier failure: the server omits a zero count, and the contract has to
	// carry both.
	if _, _, err := down.confirmWith(down.preview(srd521.DeathSave, "", ""), 5); err != nil {
		t.Fatal(err)
	}
	downPath := "/campaigns/" + down.campaign.String()
	preview = call(testUserID, nil, http.MethodGet, downPath+"/character/action-preview?actor_id="+down.actor.String()+"&kind=death-save", "", http.StatusOK)
	golden("action-preview-death-save", preview)
	golden("action-confirm-death-save", confirm(testUserID, newEngine(14), downPath, preview))

	// A one-time creation choice, whose receipt the web shows on its own.
	choiceCampaign, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Creation choice", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: created.ID})
	if err != nil {
		t.Fatal(err)
	}
	choices, err := os.ReadFile("../rules/srd521/testdata/creation_choice.json")
	if err != nil {
		t.Fatal(err)
	}
	chooser := addCharacter(dbutil.FromPgtype(choiceCampaign.ID), choices, 14, 14)
	choicePath := "/campaigns/" + dbutil.FromPgtype(choiceCampaign.ID).String()
	preview = call(user, nil, http.MethodGet, choicePath+"/character/action-preview?actor_id="+chooser+"&kind=starting-equipment&entry_id=a", "", http.StatusOK)
	golden("action-preview-starting-equipment", preview)
	golden("action-confirm-starting-equipment", confirm(user, newEngine(), choicePath, preview))

	entries, err := os.ReadDir(contractDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !slices.Contains(written, entry.Name()) {
			t.Errorf("%s/%s: no scenario writes this file; delete it or add its scenario", contractDir, entry.Name())
		}
	}
}
