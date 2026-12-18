//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	states "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationViciousMockeryPrivateHearing(t *testing.T) {
	ctx := context.Background()
	e := newBardEnv(t, "Private Vicious Mockery", bardOptions{level: 17, charisma: 16}, srd521.ViciousMockerySpell, "cure-wounds")
	rival := startWaveEncounter(t, e, false)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira, target: rival}, faces: &fallFaces{}}
	routerFor := func(user uuid.UUID) http.Handler {
		q := states.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Queries: q, Logger: logger, Engine: e.engine()}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger, Pool: testPool}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			cr := owner.CampaignRoutes(r)
			cr.Get("/action", action.GetActionReceipt)
			cr.Get("/character/action-preview", character.PreviewAction)
		})
		return router
	}
	// The foe has a clear attack path, but the caster cannot see. A private
	// explicit heard contact is necessary, not inferred from its distance.
	blinded := srd521.ConditionInstance{ID: "blind-fixture", Condition: srd521.ConditionBlinded, Source: srd521.SourceID("blindness-deafness")}
	deafened := srd521.ConditionInstance{ID: "deaf-fixture", Condition: srd521.ConditionDeafened, Source: srd521.SourceID("blindness-deafness")}
	setConditions := func(instances ...srd521.ConditionInstance) {
		e.mutateEncounter(func(enc *combat.Encounter) {
			for i := range enc.Actors {
				if enc.Actors[i].Player {
					enc.Actors[i].Conditions.Instances = instances
				}
			}
		})
	}
	setConditions(blinded)
	intent := e.spell(srd521.ViciousMockerySpell, 0)
	if p := e.prepare(intent); p.Available || len(p.Targets) != 0 {
		t.Fatalf("unheard target offered %+v", p)
	}
	d, clear := 5, true
	decl := game.HearingDeclaration{ListenerID: e.mira, LocationID: e.location, NPCID: rival, DistanceFeet: &d, ClearSoundPath: &clear}
	declare := func() uuid.UUID {
		token, err := e.engine().DeclareHearingContact(ctx, e.campaign, testUserID, decl)
		e.must(err)
		return token
	}
	token := declare()
	p := e.prepare(intent)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != token || p.Encounter != nil || strings.Contains(e.encode(p), rival.String()) || strings.Contains(e.encode(p), "Rival") {
		t.Fatalf("private preview %+v", p)
	}
	req := e.request(intent, token)
	forged := req
	forged.TargetID = rival
	if _, err := e.engine().ConfirmAction(ctx, e.campaign, forged); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("raw target accepted", err)
	}
	e.must(e.engine().RevokeHearingContact(ctx, e.campaign, testUserID, e.mira, token))
	if _, err := e.engine().ConfirmAction(ctx, e.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("revoked contact accepted", err)
	}
	setConditions(blinded, deafened)
	declare()
	if p = e.prepare(intent); p.Available || len(p.Targets) != 0 {
		t.Fatalf("deaf heard target %+v", p)
	}
	setConditions(blinded)
	token = declare()
	// Another spell cannot use a hearing token as a general target.
	other := e.request(e.spell("cure-wounds", 1), e.mira)
	other.TargetID = token
	if _, err := e.engine().ConfirmAction(ctx, e.campaign, other); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("cross-source token accepted", err)
	}
	before := campaignSnapshot(t, e.campaign)
	p = e.prepare(intent)
	terminal, err := e.engine().PreviewSpellCohort(engine.WithActor(ctx, e.mira), e.campaign, srd521.ViciousMockerySpell, 0)
	e.must(err)
	if !reflect.DeepEqual(terminal.Targets, p.Targets) || terminal.ExpectedRevision != p.ExpectedRevision || campaignSnapshot(t, e.campaign) != before {
		t.Fatal("preview mismatch")
	}
	previewURL := "/campaigns/" + e.campaign.String() + "/character/action-preview?actor_id=" + e.mira.String() + "&kind=spell-cast&entry_id=vicious-mockery"
	httpPreview := httptest.NewRecorder()
	routerFor(testUserID).ServeHTTP(httpPreview, httptest.NewRequest("GET", previewURL, nil))
	var decoded game.ActionPreview
	if httpPreview.Code != 200 || json.Unmarshal(httpPreview.Body.Bytes(), &decoded) != nil || !reflect.DeepEqual(decoded.Targets, p.Targets) || decoded.ExpectedRevision != p.ExpectedRevision || strings.Contains(httpPreview.Body.String(), rival.String()) || strings.Contains(httpPreview.Body.String(), "Rival") {
		t.Fatal("HTTP preview leaked or differed", httpPreview.Code, httpPreview.Body.String())
	}
	foreignCampaign := newBardEnv(t, "Foreign mockery", bardOptions{level: 17, charisma: 16}, srd521.ViciousMockerySpell)
	foreignTarget := foreignCampaign.creature("Other creature", 50, 5, "none")
	foreignReq := foreignCampaign.request(foreignCampaign.spell(srd521.ViciousMockerySpell, 0), foreignTarget)
	foreignReq.TargetID = token
	if _, err := foreignCampaign.engine().ConfirmAction(ctx, foreignCampaign.campaign, foreignReq); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("cross-campaign token accepted", err)
	}
	req = e.request(intent, token)
	faces := []int{6, 6, 6, 6, 3}
	stages := append(slices.Clone(actionStages), [2]string{"npcs", "UPDATE"}, [2]string{"srd521_private_encounter_snapshots", "INSERT"})
	f.rollsBack(req, faces, stages...)
	req, result := f.races(req, faces...)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.Total != 24 || len(r.Dice) != 4 || r.SlotLevel != 0 || len(r.Results) != 1 || r.Results[0].TargetID != "" || r.Results[0].Target != "Audible contact" || r.Results[0].HPBefore != nil || r.Results[0].HPAfter != nil || e.hp(rival) != "176" {
		t.Fatalf("receipt %+v", r)
	}
	if !slices.Contains(e.encounter().Mocked, rival) || !slices.Contains(e.encounter().PrivateMocked, rival) {
		t.Fatal("authorized rider not persisted privately")
	}
	public := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn})
	if public.Encounter != nil && (len(public.Encounter.Mocked) != 0 || len(public.Encounter.PrivateMocked) != 0) {
		t.Fatal("private pending rider leaked")
	}
	if strings.Contains(strings.Join(public.Options, " "), "Vicious Mockery") {
		t.Fatal("private pending rider leaked in preview")
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), rival.String()) || strings.Contains(string(raw), "Rival") || strings.Contains(string(raw), `"encounter"`) {
		t.Fatal("public cast result leaked private source")
	}
	var history, attempt string
	e.must(testPool.QueryRow(ctx, `SELECT row_to_json(l)::text FROM session_logs l WHERE campaign_id=$1 AND turn_number=$2`, e.campaign, result.TurnNumber).Scan(&history))
	e.must(testPool.QueryRow(ctx, `SELECT row_to_json(a)::text FROM turn_attempts a WHERE id=$1`, req.ActionID).Scan(&attempt))
	for _, text := range []string{history, attempt} {
		if strings.Contains(text, rival.String()) || strings.Contains(text, "Rival") || strings.Contains(text, `"encounter"`) {
			t.Fatal("private cast history leaked")
		}
	}
	if count := f.number("SELECT count(*) FROM srd521_private_encounter_snapshots WHERE campaign_id=$1 AND action_id=$2", e.campaign, req.ActionID); count != 1 {
		t.Fatal(count)
	}
	// Authenticate the actual reconnect endpoint; its input and result reveal
	// neither raw identity nor the private listener token.
	url := "/campaigns/" + e.campaign.String() + "/action?action_id=" + req.ActionID.String()
	rec := httptest.NewRecorder()
	routerFor(testUserID).ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Audible contact") || strings.Contains(rec.Body.String(), token.String()) || strings.Contains(rec.Body.String(), rival.String()) || strings.Contains(rec.Body.String(), "Rival") {
		t.Fatal("reconnect leaked or missing", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routerFor(uuid.New()).ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
	if rec.Code != 404 {
		t.Fatal("foreign receipt", rec.Code)
	}
	// An intervening ordinary movement keeps the private pending association
	// in the same private state owner, never in its returned or persisted history.
	move := f.act(combat.EncounterMove, "", uuid.Nil)
	if !slices.Contains(e.encounter().PrivateMocked, rival) {
		t.Fatal("intervening action lost private rider")
	}
	moveBytes, _ := json.Marshal(move)
	if strings.Contains(string(moveBytes), rival.String()) || strings.Contains(string(moveBytes), `"encounter"`) || strings.Contains(string(moveBytes), "private_mocked") {
		t.Fatal("intervening action leaked association")
	}
	if count := f.number("SELECT count(*) FROM srd521_private_encounter_snapshots WHERE campaign_id=$1 AND action_id=$2", e.campaign, move.ActionID); count != 1 {
		t.Fatal("missing intervening private state")
	}
	f.replays(req, result)
	// Restore the private encounter snapshot as the current encounter, resolve
	// the actual next attack, and consume the source rider exactly once.
	turn := e.endTurnWith(3)
	if !strings.Contains(e.encode(turn), "Vicious Mockery") || slices.Contains(e.encounter().Mocked, rival) {
		t.Fatalf("next attack %+v", turn.NPC)
	}
	turn = e.endTurnWith(3)
	if strings.Contains(e.encode(turn), "Vicious Mockery") {
		t.Fatal("rider repeated")
	}
	// An independently successful Wisdom save spends the action with no damage
	// and no mockery rider, even in the private target mode.
	token = declare()
	hp := e.hp(rival)
	success := receiptAs[srd521.CohortCastReceipt](t, f.roll(e.request(intent, token), 6, 6, 6, 6, 20))
	if e.hp(rival) != hp || slices.Contains(e.encounter().Mocked, rival) || !strings.Contains(success.Results[0].Outcome, "succeeds") || strings.Contains(success.Results[0].Outcome, "Disadvantage") {
		t.Fatalf("successful private save %+v", success)
	}
}

func TestIntegrationViciousMockeryNextAllyAttack(t *testing.T) {
	e := newBardEnv(t, "Mockery group attack", bardOptions{level: 17, charisma: 16}, srd521.ViciousMockerySpell)
	rival := e.creature("Mocked wolf", 100, 30, "none")
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira, target: rival}, faces: &fallFaces{}}
	ally := f.addNPC("Hound", 40)
	f.wolfFacts(rival, 100, 30, "foe", ally)
	f.wolfFacts(ally, 40, 30, "ally")
	f.spellRuled(rival)
	f.act(combat.EncounterStart, "", rival, 18, 1, 1)
	req := f.request(f.previewIntent(e.spell(srd521.ViciousMockerySpell, 0)), rival)
	f.roll(req, 1, 1, 1, 1, 3)
	if !slices.Contains(f.encounter().Mocked, rival) {
		t.Fatal("mocked not stored")
	}
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 2, 15, 2)
	attacks := npcReceipts(t, turn)
	if len(attacks) == 0 || attacks[0].TargetID != ally.String() || !slices.Contains(attacks[0].SourceIDs, srd521.ViciousMockerySource) || slices.Contains(f.encounter().Mocked, rival) {
		t.Fatalf("ally next attack %+v", attacks)
	}
}

func TestIntegrationViciousMockeryPrivateExpiryWithoutAttack(t *testing.T) {
	e := newBardEnv(t, "Mockery expires after no attack", bardOptions{level: 17, charisma: 16}, srd521.ViciousMockerySpell)
	rival := startWaveEncounter(t, e, false)
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			a := &enc.Actors[i]
			if a.Player {
				a.Instances = append(a.Instances, srd521.ConditionInstance{ID: "blind-fixture", Condition: srd521.ConditionBlinded, Source: srd521.SourceID("blindness-deafness")})
			} else if a.ID == rival {
				a.Incapacitated = true
			}
		}
	})
	d, clear := 5, true
	token, err := e.engine().DeclareHearingContact(context.Background(), e.campaign, testUserID, game.HearingDeclaration{ListenerID: e.mira, LocationID: e.location, NPCID: rival, DistanceFeet: &d, ClearSoundPath: &clear})
	e.must(err)
	e.cast(srd521.ViciousMockerySpell, 0, token)
	if !slices.Contains(e.encounter().PrivateMocked, rival) {
		t.Fatal("private rider missing")
	}
	turn := e.endTurnWith(3)
	if len(turn.NPC) != 0 || len(e.encounter().Mocked) != 0 || len(e.encounter().PrivateMocked) != 0 {
		t.Fatal("unspent rider outlived turn")
	}
}
