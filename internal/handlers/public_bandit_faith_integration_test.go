//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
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
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/saves"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/google/uuid"
)

func TestIntegrationPublicFaithOnJoinedBandit(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	provider := &namedBanditOpening{creationProvider{t: t}}
	dice := &fallFaces{}
	e, err := engine.New(testPool, provider, config.LLMConfig{}, engine.WithActionDice(dice))
	must(err)
	cfg := config.Config{}
	cfg.Server.JWTSecret = "isolated-signed-faith-bandit"
	r := server.NewRouterWithProvider(log.New(io.Discard), e, q, provider, testPool, testUserID, cfg, saves.NewStore(testPool))
	owner, err := auth.GenerateToken(testUserID, cfg.Server.JWTSecret, time.Hour)
	must(err)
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
	body := map[string]any{"name": "Faith on a joined Bandit", "profile": map[string]any{"genre": "fantasy", "tone": "hopeful", "themes": []string{}}, "character_profile": map[string]any{"name": "Mira", "concept": "Human Cleric", "background": "Acolyte"}, "rules_version": "srd-5.2.1", "rules_mode": "crunch"}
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

	action := root + "/action/confirm"
	confirm := func(p game.ActionPreview, target uuid.UUID, status int) *httptest.ResponseRecorder {
		t.Helper()
		return call(http.MethodPost, action, owner, engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetID: target}, status)
	}
	faith := func() game.ActionPreview {
		var p game.ActionPreview
		path := root + "/character/action-preview?" + (url.Values{"kind": {srd521.SpellCast}, "actor_id": {actor.String()}, "entry_id": {"shield-of-faith"}, "slot_level": {"1"}}).Encode()
		must(json.Unmarshal(call(http.MethodGet, path, owner, nil, 200).Body.Bytes(), &p))
		return p
	}
	hasBandit := func(p game.ActionPreview) bool {
		for _, target := range p.Targets {
			if target.ID == npc {
				return true
			}
		}
		return false
	}
	disclosure := root + "/rulings/bandit-disclosure"
	var reveal game.BanditDisclosureChoice
	must(json.Unmarshal(call(http.MethodGet, disclosure+"?actor_id="+actor.String()+"&name=Guard", owner, nil, 200).Body.Bytes(), &reveal))
	call(http.MethodPut, disclosure, owner, game.BanditDisclosureDeclaration{ActorID: actor, LocationID: scene, Name: reveal.Name, Revision: reveal.Revision}, 204)
	var opts game.BanditAdmissionScene
	must(json.Unmarshal(call(http.MethodGet, rule+"?actor_id="+actor.String(), owner, nil, 200).Body.Bytes(), &opts))
	if len(opts.Candidates) != 1 || opts.Candidates[0].ID != npc {
		t.Fatalf("native admission: %+v", opts)
	}
	yes, feet := true, 60
	call(http.MethodPut, rule, owner, game.BanditAdmissionDeclaration{ActorID: actor, LocationID: scene, NPCID: npc, Revision: opts.Candidates[0].Revision, Admit: &yes, Distance: &feet, Visible: &yes, Cover: "none", Light: "bright", Obscurement: "none", ClearGround: &yes, FreshUninjured: &yes}, 204)
	if hasBandit(faith()) {
		t.Fatal("pending Bandit selectable outside initiative")
	}
	dice.faces = []int{20, 1}
	confirm(preview(combat.EncounterStart, ""), npc, 200)
	first := faith()
	if !first.Available || !hasBandit(first) {
		t.Fatalf("joined Bandit not offered within 60 feet: %+v", first)
	}
	confirm(preview(combat.EncounterRetreat, ""), uuid.Nil, 200)
	if p := faith(); !p.Available || hasBandit(p) {
		t.Fatalf("65-foot target available or legacy self blocked: %+v", p)
	}
	confirm(first, npc, 409)
	confirm(preview(combat.EncounterApproach, ""), uuid.Nil, 200)
	p := faith()
	if !p.Available || !hasBandit(p) {
		t.Fatalf("return to 60 not recognized: %+v", p)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetID: npc}
	before := campaignSnapshot(t, campaign)
	drop := rejectWrite(t, "session_logs", "INSERT")
	rec := do(http.MethodPost, action, owner, req)
	drop()
	if rec.Code < 400 || campaignSnapshot(t, campaign) != before {
		t.Fatal("failed history write committed action")
	}
	result := call(http.MethodPost, action, owner, req, 200)
	enc, err := game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	if enc == nil || enc.Budget.BonusAction || !enc.Budget.SpellSlotSpent || !enc.Budget.Action {
		t.Fatalf("wrong cast budget: %+v", enc)
	}
	clock, err := game.ReadSpellClock(ctx, testPool, campaign)
	must(err)
	effect, err := game.ReadFaithEffect(ctx, testPool, campaign, npc, clock)
	must(err)
	if effect == nil || effect.ID != req.ActionID || effect.CasterID != actor || effect.ExpiresAt-clock != 600 {
		t.Fatalf("wrong native linked effect: %+v", effect)
	}
	_, holder, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
	must(err)
	sheet, err := srd521.Project(holder.Stats, holder.Level, holder.HP, holder.MaxHP, holder.Experience)
	must(err)
	var stored struct {
		Build srd521.Build `json:"srd521"`
	}
	must(json.Unmarshal(holder.Stats, &stored))
	if stored.Build.Casting == nil || stored.Build.Casting.Slots != 1 || sheet.Spellcasting == nil || sheet.Concentration == nil || sheet.Concentration.RecipientID != npc.String() {
		t.Fatal("no exact concentration source")
	}
	post := campaignSnapshot(t, campaign)
	replay := call(http.MethodPost, action, owner, req, 200)
	if !jsonEqual(t, result.Body.Bytes(), replay.Body.Bytes()) || campaignSnapshot(t, campaign) != post {
		t.Fatal("same ID changed state")
	}
	if p := faith(); p.Available {
		t.Fatalf("already-spent budget admitted a second cast: %+v", p)
	}

	// Approach along the same native path, ending turns only when the actual
	// movement budget is exhausted. A fixed low Bandit die prevents a loss of
	// concentration from contaminating the AC witness.
	for tries := 0; enc.DistanceTo(npc) > 5 && tries < 20; tries++ {
		walk := preview(combat.EncounterApproach, "")
		if walk.Available {
			confirm(walk, uuid.Nil, 200)
		} else {
			dice.faces = []int{1}
			confirm(preview(combat.EncounterEndTurn, ""), uuid.Nil, 200)
		}
		enc, err = game.ReadEncounter(ctx, testPool, campaign)
		must(err)
	}
	if enc == nil || enc.DistanceTo(npc) != 5 {
		t.Fatal("native approach did not reach unarmed distance")
	}
	block, _, err := srd521.BanditRecord()
	must(err)
	attack := preview(combat.EncounterUnarmed, srd521.UnarmedDamage)
	if !attack.Available {
		t.Fatalf("native Unarmed Strike not reachable: %+v", attack)
	}
	face := block.AC - srd521.UnarmedModifier(sheet, "strength").Value
	dice.faces = []int{face}
	hpBefore := enc.FocusFoe().HP
	rolled := confirm(attack, npc, 200)
	enc, err = game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	var summary struct {
		Narrative string `json:"narrative"`
	}
	must(json.Unmarshal(rolled.Body.Bytes(), &summary))
	if !strings.Contains(summary.Narrative, fmt.Sprintf("miss (total %d), 0 bludgeoning damage", block.AC)) || enc.FocusFoe().HP != hpBefore {
		t.Fatalf("ordinary attack at printed AC was not stopped by live +2: %s", rolled.Body.String())
	}

}
