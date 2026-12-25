//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/saves"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/google/uuid"
)

// The opening prose makes the exact name available to the ordinary GM,
// but produces no trusted structured disclosure, as on the native path.
type namedBanditOpening struct{ creationProvider }

func (p *namedBanditOpening) Complete(ctx context.Context, messages []llm.Message, tools []llm.Tool) (*llm.Response, error) {
	result, err := p.creationProvider.Complete(ctx, messages, tools)
	if err == nil && p.calls == 2 {
		result.Content = `{"narrative":"The ledger at the gate names someone called Guard.","choices":["Wait","Enter"]}`
	}
	return result, err
}

func TestIntegrationSignedBanditAdmissionIntoInitiative(t *testing.T) {
	for _, tc := range []struct{ concept, background string }{
		{"Human Fighter", "Soldier"}, {"Human Cleric", "Acolyte"},
	} {
		t.Run(tc.background, func(t *testing.T) {
			ctx := t.Context()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			q := statedb.New(testPool)
			p := &namedBanditOpening{creationProvider{t: t}}
			dice := &fallFaces{}
			e, err := engine.New(testPool, p, config.LLMConfig{}, engine.WithActionDice(dice))
			must(err)
			cfg := config.Config{}
			cfg.Server.JWTSecret = "isolated-signed-bandit-admission"
			r := server.NewRouterWithProvider(log.New(io.Discard), e, q, p, testPool, testUserID, cfg, saves.NewStore(testPool))
			owner, err := auth.GenerateToken(testUserID, cfg.Server.JWTSecret, time.Hour)
			must(err)
			outsider, err := q.CreateUser(ctx, t.Name()+uuid.NewString())
			must(err)
			foreign, err := auth.GenerateToken(dbutil.FromPgtype(outsider.ID), cfg.Server.JWTSecret, time.Hour)
			must(err)
			t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", outsider.ID) })
			do := func(method, path, token string, b any) *httptest.ResponseRecorder {
				raw, err := json.Marshal(b)
				must(err)
				req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				return rec
			}
			call := func(method, path, token string, b any, status int) *httptest.ResponseRecorder {
				t.Helper()
				rec := do(method, path, token, b)
				if rec.Code != status {
					t.Fatalf("%s %s: got %d want %d: %s", method, path, rec.Code, status, rec.Body.String())
				}
				return rec
			}
			body := map[string]any{"name": "Bandit admission " + tc.background, "profile": map[string]any{"genre": "fantasy", "tone": "hopeful", "themes": []string{}}, "character_profile": map[string]any{"name": "Mira", "concept": tc.concept, "background": tc.background}, "rules_version": "srd-5.2.1", "rules_mode": "crunch"}
			var created struct {
				Campaign struct{ ID uuid.UUID } `json:"campaign"`
			}
			must(json.Unmarshal(call(http.MethodPost, "/api/v1/campaigns/start/world", owner, body, 200).Body.Bytes(), &created))
			campaign := created.Campaign.ID
			t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), "DELETE FROM campaigns WHERE id=$1", campaign) })
			var actor, scene, npc uuid.UUID
			must(testPool.QueryRow(ctx, `SELECT id,current_location_id FROM player_characters WHERE campaign_id=$1`, campaign).Scan(&actor, &scene))
			must(testPool.QueryRow(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND name='Guard' AND alive AND hp IS NULL AND location_id=$2`, campaign, scene).Scan(&npc))
			root := "/api/v1/campaigns/" + campaign.String()
			rule := root + "/rulings/bandit-admission"
			if opening := call(http.MethodGet, root+"/history", owner, nil, 200); !strings.Contains(opening.Body.String(), "someone called Guard") {
				t.Fatalf("ordinary GM name was not available from the opening: %s", opening.Body.String())
			}
			lists := func() game.BanditAdmissionScene {
				t.Helper()
				var result game.BanditAdmissionScene
				rec := call(http.MethodGet, rule+"?actor_id="+actor.String(), owner, nil, 200)
				if rec.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("cached ruling")
				}
				must(json.Unmarshal(rec.Body.Bytes(), &result))
				return result
			}
			if result := lists(); len(result.Candidates) != 0 {
				t.Fatalf("undisclosed offered: %+v", result)
			}
			disclosure := root + "/rulings/bandit-disclosure"
			query := func(name string) string {
				return disclosure + "?" + (url.Values{"actor_id": {actor.String()}, "name": {name}}).Encode()
			}
			absent := call(http.MethodGet, query("Unknown"), owner, nil, 404)
			if absent.Body.String() != call(http.MethodGet, query("goblin"), owner, nil, 404).Body.String() {
				t.Fatal("unrecognized names distinguished")
			}
			call(http.MethodGet, query("Guard"), foreign, nil, 404)
			if tc.background == "Soldier" {
				// Independently exercise adverse worlds; neither is the public success witness.
				_, err := testPool.Exec(ctx, `UPDATE npcs SET properties='{"hidden":true}'::jsonb WHERE id=$1`, npc)
				must(err)
				if got := call(http.MethodGet, query("Guard"), owner, nil, 404); got.Body.String() != absent.Body.String() {
					t.Fatal("hidden NPC existence escaped")
				}
				_, err = testPool.Exec(ctx, `UPDATE npcs SET properties='{}'::jsonb WHERE id=$1`, npc)
				must(err)
				var duplicate uuid.UUID
				must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id) VALUES($1,'Guard',$2) RETURNING id`, campaign, scene).Scan(&duplicate))
				if got := call(http.MethodGet, query("Guard"), owner, nil, 404); got.Body.String() != absent.Body.String() {
					t.Fatal("ambiguous match escaped")
				}
				_, err = testPool.Exec(ctx, `DELETE FROM npcs WHERE id=$1`, duplicate)
				must(err)
			}
			review := func() game.BanditDisclosureDeclaration {
				t.Helper()
				rec := call(http.MethodGet, query("Guard"), owner, nil, 200)
				if rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), npc.String()) {
					t.Fatal("review cache or raw identifier")
				}
				var view game.BanditDisclosureChoice
				must(json.Unmarshal(rec.Body.Bytes(), &view))
				if view.ActorID != actor || view.LocationID != scene || view.Name != "Guard" || view.Revision == "" {
					t.Fatalf("name-only review: %+v", view)
				}
				return game.BanditDisclosureDeclaration{ActorID: view.ActorID, LocationID: view.LocationID, Name: view.Name, Revision: view.Revision}
			}
			counts := func() (int, int, bool, *int) {
				t.Helper()
				var events, witnesses int
				var generic bool
				var hp *int
				must(testPool.QueryRow(ctx, `SELECT
                   (SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND llm_response='The GM introduces Guard.'),
                   (SELECT count(*) FROM srd521_bandit_disclosures WHERE campaign_id=$1 AND actor_id=$2),
                   EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND $3=ANY(npcs_involved)),
                   (SELECT hp FROM npcs WHERE id=$3)`, campaign, actor, npc).Scan(&events, &witnesses, &generic, &hp))
				return events, witnesses, generic, hp
			}
			reveal := review()
			if n, w, g, h := counts(); n != 0 || w != 0 || g || h != nil {
				t.Fatal("preview mutated witness, history, or HP")
			}
			call(http.MethodPut, disclosure, foreign, reveal, 404)
			if tc.background == "Soldier" {
				_, err = testPool.Exec(ctx, `CREATE FUNCTION fail_bandit_disclosure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.llm_response='The GM introduces Guard.' THEN RAISE EXCEPTION 'injected disclosure history failure'; END IF; RETURN NEW; END; $$;
                  CREATE TRIGGER fail_bandit_disclosure BEFORE INSERT ON session_logs FOR EACH ROW EXECUTE FUNCTION fail_bandit_disclosure()`)
				must(err)
				failure := do(http.MethodPut, disclosure, owner, reveal)
				_, err = testPool.Exec(ctx, `DROP TRIGGER fail_bandit_disclosure ON session_logs; DROP FUNCTION fail_bandit_disclosure()`)
				must(err)
				if failure.Code < 400 {
					t.Fatalf("history fault committed: %s", failure.Body.String())
				}
				if n, w, g, h := counts(); n != 0 || w != 0 || g || h != nil {
					t.Fatal("failed reveal persisted")
				}
			}
			call(http.MethodPut, disclosure, owner, reveal, 204)
			call(http.MethodPut, disclosure, owner, reveal, 204)
			if n, w, g, h := counts(); n != 1 || w != 1 || g || h != nil {
				t.Fatal("signed reveal replay changed more than one private witness and public line")
			}
			narrative := call(http.MethodGet, root+"/history", owner, nil, 200)
			if !strings.Contains(narrative.Body.String(), "The GM introduces Guard.") || strings.Contains(narrative.Body.String(), reveal.Revision) || strings.Contains(narrative.Body.String(), npc.String()) {
				t.Fatalf("name-only player history: %s", narrative.Body.String())
			}

			opts := lists()
			if opts.ActorID != actor || opts.LocationID != scene || len(opts.Candidates) != 1 || opts.Candidates[0].ID != npc || !opts.Candidates[0].NeedsFreshAttestation {
				t.Fatalf("choices: %+v", opts)
			}
			yes, no, feet := true, false, 5
			draft := game.BanditAdmissionDeclaration{ActorID: actor, LocationID: scene, NPCID: npc, Revision: opts.Candidates[0].Revision, Admit: &yes, Distance: &feet, Visible: &yes, Cover: "half", Light: "bright", Obscurement: "none", ClearGround: &yes}
			if rec := call(http.MethodPut, rule, owner, draft, 422); !strings.Contains(rec.Body.String(), "fresh and uninjured only when its Hit Points are uninitialized") {
				t.Fatalf("missing attestation diagnostic: %s", rec.Body.String())
			}
			var missingDraft int
			must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_bandit_admissions WHERE campaign_id=$1`, campaign).Scan(&missingDraft))
			if after := lists().Candidates[0]; missingDraft != 0 || after.Revision != draft.Revision || after.Admitted {
				t.Fatal("missing attestation changed the reviewed draft")
			}
			if n, w, g, h := counts(); n != 1 || w != 1 || g || h != nil {
				t.Fatal("missing attestation changed HP, witnesses or history")
			}
			draft.FreshUninjured = &yes
			call(http.MethodPut, rule, "", draft, 401)
			call(http.MethodPut, rule, foreign, draft, 404)
			call(http.MethodPut, rule, owner, draft, 204)
			call(http.MethodPut, rule, owner, draft, 409) // same request cannot re-arm or replace
			var currentHP *int
			var joined *uuid.UUID
			checkInit := func() {
				t.Helper()
				must(testPool.QueryRow(ctx, `SELECT n.hp,a.joined_encounter_id FROM npcs n JOIN srd521_bandit_admissions a ON a.npc_id=n.id AND a.campaign_id=n.campaign_id WHERE n.id=$1 AND a.actor_id=$2`, npc, actor).Scan(&currentHP, &joined))
			}
			checkInit()
			if currentHP != nil || joined != nil {
				t.Fatal("draft wrote HP or started initiative")
			}
			weapon := ""
			if tc.background == "Soldier" {
				var w uuid.UUID
				must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'='longsword' AND equipped`, campaign, actor).Scan(&w))
				weapon = w.String()
			}
			preview := func(kind, entry string) game.ActionPreview {
				t.Helper()
				v := url.Values{"kind": {kind}, "actor_id": {actor.String()}}
				if entry != "" {
					v.Set("entry_id", entry)
				}
				var p game.ActionPreview
				must(json.Unmarshal(call(http.MethodGet, root+"/character/action-preview?"+v.Encode(), owner, nil, 200).Body.Bytes(), &p))
				return p
			}
			if weapon != "" {
				attack := preview(srd521.MartialAttack, weapon)
				for _, tgt := range attack.Targets {
					if tgt.ID == npc {
						t.Fatal("pending Bandit entered standalone attack")
					}
				}
			}
			init := func() engine.PreparedAction {
				t.Helper()
				p := preview(combat.EncounterStart, weapon)
				if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != npc {
					t.Fatalf("initiative: %+v", p)
				}
				return engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetID: npc}
			}
			stale := init()
			rev := lists().Candidates[0].Revision
			revoke := game.BanditAdmissionDeclaration{ActorID: actor, LocationID: scene, NPCID: npc, Revision: rev, Admit: &no}
			call(http.MethodPut, rule, owner, revoke, 204)
			action := root + "/action/confirm"
			call(http.MethodPost, action, owner, stale, 409)
			if dice.calls != 0 {
				t.Fatal("revoked initiative rolled")
			}
			draft.Revision = lists().Candidates[0].Revision
			call(http.MethodPut, rule, owner, draft, 204)
			changed := init()
			_, err = testPool.Exec(ctx, `UPDATE npcs SET updated_at=clock_timestamp() WHERE id=$1`, npc)
			must(err)
			call(http.MethodPost, action, owner, changed, 409)
			if dice.calls != 0 {
				t.Fatal("stale NPC initiative rolled")
			}
			if got := lists(); len(got.Candidates) != 0 {
				t.Fatal("stale private introduction trusted")
			}
			call(http.MethodPut, disclosure, owner, reveal, 409)
			call(http.MethodPut, disclosure, owner, review(), 204)
			draft.Revision = lists().Candidates[0].Revision
			call(http.MethodPut, rule, owner, draft, 204)
			req := init()
			// Only this disposable campaign's initiative history is rejected.
			_, err = testPool.Exec(ctx, `CREATE FUNCTION fail_bandit_join() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.player_input='Confirm Initiative combat-start' THEN RAISE EXCEPTION 'injected Bandit history failure'; END IF; RETURN NEW; END; $$;
            CREATE TRIGGER fail_bandit_join BEFORE INSERT ON session_logs FOR EACH ROW EXECUTE FUNCTION fail_bandit_join()`)
			must(err)
			drop := func() {
				_, err := testPool.Exec(ctx, `DROP TRIGGER IF EXISTS fail_bandit_join ON session_logs; DROP FUNCTION IF EXISTS fail_bandit_join()`)
				must(err)
			}
			defer drop()
			dice.faces = []int{20, 1}
			failed := do(http.MethodPost, action, owner, req)
			if failed.Code < 400 {
				t.Fatalf("injected history failure committed: %s", failed.Body.String())
			}
			checkInit()
			if currentHP != nil || joined != nil {
				t.Fatal("failed initiative persisted HP or association")
			}
			drop()
			dice.faces = []int{20, 1}
			racing := req
			racing.ActionID = uuid.New()
			type attempt struct {
				request  engine.PreparedAction
				response *httptest.ResponseRecorder
			}
			finishes := make(chan attempt, 2)
			for _, candidate := range []engine.PreparedAction{req, racing} {
				go func(candidate engine.PreparedAction) {
					finishes <- attempt{candidate, do(http.MethodPost, action, owner, candidate)}
				}(candidate)
			}
			a1, a2 := <-finishes, <-finishes
			if a1.response.Code != 200 {
				a1, a2 = a2, a1
			}
			if a1.response.Code != 200 || a2.response.Code != 409 {
				t.Fatalf("initiative race: %d %s vs %d %s", a1.response.Code, a1.response.Body.String(), a2.response.Code, a2.response.Body.String())
			}
			first, req := a1.response, a1.request
			checkInit()
			if currentHP == nil || *currentHP != 11 || joined == nil {
				t.Fatalf("native HP/join missing: %v %v", currentHP, joined)
			}
			enc, err := game.ReadEncounter(ctx, testPool, campaign)
			must(err)
			if enc == nil || enc.ID != *joined || !enc.Living(npc) {
				t.Fatal("native opposing Bandit missing")
			}
			n := dice.calls
			second := call(http.MethodPost, action, owner, req, 200)
			if !jsonEqual(t, first.Body.Bytes(), second.Body.Bytes()) || dice.calls != n {
				t.Fatal("same-ID initiative rerolled")
			}
			if weapon != "" {
				a := preview(srd521.MartialAttack, weapon)
				if !a.Available || len(a.Targets) != 1 || a.Targets[0].ID != npc {
					t.Fatalf("joined Bandit missing from native attack: %+v", a)
				}

				dice.faces = []int{16, 1}
				attack := engine.PreparedAction{ActionID: uuid.New(), Intent: a.Intent, ExpectedRevision: a.ExpectedRevision, TargetID: npc}
				call(http.MethodPost, action, owner, attack, 200)
				checkInit()
				if currentHP == nil || *currentHP >= 11 || *currentHP < 1 {
					t.Fatalf("ordinary in-progress HP mutation missing: %v", currentHP)
				}
				end := preview(combat.EncounterEndTurn, "")
				// The starting Longsword applies Sap: its Bandit target must roll twice.
				dice.faces = []int{1, 1}
				priorRolls := dice.calls
				call(http.MethodPost, action, owner, engine.PreparedAction{ActionID: uuid.New(), Intent: end.Intent, ExpectedRevision: end.ExpectedRevision}, 200)
				if dice.calls != priorRolls+2 {
					t.Fatal("native Bandit missed without expected Sap disadvantage")
				}
				following := preview(srd521.MartialAttack, weapon)
				if !following.Available || len(following.Targets) != 1 || following.Targets[0].ID != npc {
					t.Fatalf("HP mutation orphaned native target: %+v", following)
				}
			}
			call(http.MethodGet, rule+"?actor_id="+actor.String(), owner, nil, 404) // cannot reauthor in combat
			for _, path := range []string{root + "/npcs", root + "/npcs/" + npc.String(), root + "/history", root + "/export/json"} {
				rec := call(http.MethodGet, path, owner, nil, 200)
				for _, secret := range []string{"joined_encounter_id", "fresh_uninjured", "bandit-admission-v1", draft.Revision} {
					if strings.Contains(rec.Body.String(), secret) {
						t.Fatalf("private ruling escaped in %s", path)
					}
				}
			}
			if weapon == "" {
				return
			}
			// #2066: the player spares the Bandit, which ends the fight, and can
			// still give it first aid where it lies.
			play := func(kind, entry string, target uuid.UUID, faces ...int) string {
				t.Helper()
				p := preview(kind, entry)
				if !p.Available {
					t.Fatalf("%s: %+v", kind, p)
				}
				dice.faces = faces
				return call(http.MethodPost, action, owner, engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetID: target}, 200).Body.String()
			}
			if p := preview(srd521.FirstAid, ""); p.Available || len(p.Targets) != 0 {
				t.Fatalf("first aid on a conscious Bandit: %+v", p)
			}
			play(srd521.MartialAttack, weapon+"+"+srd521.KnockOutOption, npc, 16, 8)
			enc, err = game.ReadEncounter(ctx, testPool, campaign)
			must(err)
			checkInit()
			if enc.Status != "completed" || *currentHP != 1 {
				t.Fatalf("after the knock-out: %s at %d Hit Points", enc.Status, *currentHP)
			}
			if p := preview(srd521.FirstAid, ""); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != npc {
				t.Fatalf("first aid on the spared Bandit: %+v", p)
			}
			if body := play(srd521.FirstAid, "", npc, 1); !strings.Contains(body, "It stays Unconscious.") {
				t.Fatalf("failed first aid: %s", body)
			}
			if body := play(srd521.FirstAid, "", npc, 20); !strings.Contains(body, "It wakes and stays Prone.") {
				t.Fatalf("first aid: %s", body)
			}
			if p := preview(srd521.FirstAid, ""); p.Available || len(p.Targets) != 0 {
				t.Fatalf("first aid on a woken Bandit: %+v", p)
			}
		})
	}
}
