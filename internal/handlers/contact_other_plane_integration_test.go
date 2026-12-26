//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationContactOtherPlane(t *testing.T) {
	f := newWizardCastTable(t, srd521.ContactOtherPlaneSpell)
	ctx := context.Background()
	en := f.featureEngine()
	normal := castIntent("contact-other-plane", 5)
	ritual := castIntent("contact-other-plane:ritual", 0)
	f.refused(normal, "ask the storyteller")
	yes, no := true, false
	ruling := srd521.ContactRuling{Profile: srd521.ContactRulingProfile, EntityID: uuid.New(), EntityKind: "long-dead-sage", OtherPlane: &yes, Questions: []srd521.ContactQuestionRuling{}}
	for i := 0; i < 6; i++ {
		ruling.Questions = append(ruling.Questions, srd521.ContactQuestionRuling{ID: uuid.New(), Question: fmt.Sprintf("Question %d?", i+1), Answer: fmt.Sprintf("PRIVATE%d", i+1)})
	}
	ask := func(i int, slot int) game.ActionIntent {
		return castIntent("contact-other-plane:ask-"+ruling.Questions[i].ID.String(), slot)
	}
	ruling.OtherPlane = &no
	if err := en.SetContactRuling(ctx, f.campaign, testUserID, f.actor, ruling); err == nil {
		t.Fatal("same-plane entity")
	}
	ruling.OtherPlane = &yes
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/contact-plane", handlers.AnyRulesWrite, action.SetContactRuling)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	base := "/campaigns/" + f.campaign.String()
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	call := func(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		return r
	}
	body, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": ruling})
	if rec := call(foreign, "PUT", "/character/contact-plane", string(body)); rec.Code < 400 {
		t.Fatal("foreign ruling")
	}
	if rec := call(owner, "PUT", "/character/contact-plane", string(body)); rec.Code != 204 {
		t.Fatalf("owner %d %s", rec.Code, rec.Body)
	}
	f.refused(ask(0, 0), "No live")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(normal)
	raw, _ := json.Marshal(p)
	if !p.Available || strings.Contains(string(raw), "PRIVATE") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %s", raw)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, []int{15}, actionStages...)
	req, turn := f.races(req, 15)
	cast := receiptAs[srd521.CohortCastReceipt](t, turn)
	if cast.Contact == nil || cast.Contact.Save == nil || cast.Contact.Save.Outcome != "success" || cast.Contact.Window == nil || cast.Contact.Window.ExpiresAt-cast.TimeAfter != 60 || cast.TimeAfter-cast.TimeBefore != 60 || cast.SlotsAfter != cast.SlotsBefore-1 {
		t.Fatalf("cast: %+v", cast)
	}
	if replay, err := en.ConfirmAction(ctx, f.campaign, req); err != nil || !sameTurnResult(turn, replay) {
		t.Fatal("cast replay")
	}
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Question 1?") || strings.Contains(rec.Body.String(), "PRIVATE") {
		t.Fatalf("sheet: %d %s", rec.Code, rec.Body)
	}
	if p := f.previewIntent(castIntent("contact-other-plane", 0)); p.Available || !strings.Contains(p.Reason, ruling.Questions[0].ID.String()) || strings.Contains(p.Reason, "PRIVATE") {
		t.Fatalf("TUI choice discovery %+v", p)
	}
	f.refused(ask(0, 5), "spends no slot")
	staleQuestion := f.request(f.previewIntent(ask(0, 0)), f.actor)
	ruling.Questions[0].Answer = "PRIVATE-Revised"
	f.must(en.SetContactRuling(ctx, f.campaign, testUserID, f.actor, ruling))
	if _, err := en.ConfirmAction(ctx, f.campaign, staleQuestion); err == nil {
		t.Fatal("stale authorized answer committed")
	}
	for i := 0; i < 5; i++ {
		p := f.previewIntent(ask(i, 0))
		raw, _ := json.Marshal(p)
		if !p.Available || strings.Contains(string(raw), "PRIVATE") {
			t.Fatalf("question preview %d: %s", i, raw)
		}
		qreq := f.request(p, f.actor)
		var qturn *engine.TurnResult
		if i == 0 {
			f.rollsBack(qreq, nil, actionStages...)
			qreq, qturn = f.races(qreq)
		} else {
			qturn = f.roll(qreq)
		}
		q := receiptAs[srd521.CohortCastReceipt](t, qturn)
		if q.Contact == nil || q.Contact.Window == nil || q.Contact.Window.Asked != i+1 || q.Contact.Answer != ruling.Questions[i].Answer || q.SlotsBefore != q.SlotsAfter || q.TimeAfter != q.TimeBefore {
			t.Fatalf("question %+v", q)
		}
		if replay, err := en.ConfirmAction(ctx, f.campaign, qreq); err != nil || !sameTurnResult(qturn, replay) {
			t.Fatal("question replay")
		}
		if rec := call(owner, "GET", "/action?action_id="+qreq.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), q.Contact.Answer) {
			t.Fatal("private receipt")
		}
		if rec := call(foreign, "GET", "/action?action_id="+qreq.ActionID.String(), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "PRIVATE") {
			t.Fatal("foreign receipt")
		}
	}
	f.refused(ask(5, 0), "No live")
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, "PRIVATE") || strings.Contains(history, "Question 1?") {
		t.Fatal("public history disclosed question")
	}
	// Ritual success creates a fresh bounded minute; advancing authoritative
	// campaign time to its exact end prevents further questions.
	fresh := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(ritual), f.actor), 15))
	if fresh.TimeAfter-fresh.TimeBefore != 660 || fresh.SlotsBefore != fresh.SlotsAfter || fresh.Contact.Window == nil {
		t.Fatalf("ritual %+v", fresh)
	}
	end := fresh.Contact.Window.ExpiresAt
	f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, end/86400+1, (end/3600)%24, (end/60)%60, end%60)
	f.refused(ask(0, 0), "No live")
	// Real failed cast with a failed INT save and exactly six d6 Psychic damage.
	failed := f.request(f.previewIntent(normal), f.actor)
	f.rollsBack(failed, []int{1, 6, 6, 6, 6, 6, 6}, actionStages...)
	failed, failedTurn := f.races(failed, 1, 6, 6, 6, 6, 6, 6)
	fail := receiptAs[srd521.CohortCastReceipt](t, failedTurn)
	if fail.Contact == nil || fail.Contact.Save == nil || fail.Contact.Save.Outcome != "failure" || fail.Contact.RawDamage != 36 || len(fail.Contact.DamageDice) != 6 || fail.Contact.Damage != 36 || fail.Contact.Incapacitated == nil || fail.Contact.Window != nil {
		t.Fatalf("failed %+v", fail)
	}
	if replay, err := en.ConfirmAction(ctx, f.campaign, failed); err != nil || !sameTurnResult(failedTurn, replay) {
		t.Fatal("failed replay")
	}
	contactHeld := func() bool {
		var raw []byte
		f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
		c, err := srd521.DecodeConditions(raw)
		f.must(err)
		return c.HasFromSource(srd521.ConditionIncapacitated, srd521.ContactOtherPlaneSource)
	}
	if !contactHeld() {
		t.Fatal("missing source condition")
	}
	f.refused(ask(0, 0), "Incapacitated")
	// Short Rest cannot clear the source packet.
	short := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest})
	if !short.Available {
		t.Fatalf("short rest %+v", short)
	}
	f.roll(f.request(short, uuid.Nil))
	if !contactHeld() {
		t.Fatal("short rest removed condition")
	}
	// An independently applied source remains after the actual completed Long Rest.
	const other = "srd-5.2.1:content/spells/haste"
	tx, err := testPool.Begin(ctx)
	f.must(err)
	_, err = engine.ApplyConditionInstance(ctx, tx, f.campaign, f.actor, nil, srd521.ConditionInstance{ID: "independent-incap", Condition: srd521.ConditionIncapacitated, Source: other}, &cohortDice{face: 3})
	f.must(err)
	f.must(tx.Commit(ctx))
	p = f.previewIntent(game.ActionIntent{Kind: srd521.LongRest})
	if !p.Available {
		t.Fatalf("own long rest %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	if contactHeld() {
		t.Fatal("long rest did not clear")
	}
	var cRaw []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&cRaw))
	c, err := srd521.DecodeConditions(cRaw)
	f.must(err)
	if !c.HasFromSource(srd521.ConditionIncapacitated, other) {
		t.Fatal("independent source removed")
	}
	tx, err = testPool.Begin(ctx)
	f.must(err)
	_, err = engine.ExpireConditionInstance(ctx, tx, f.campaign, f.actor, nil, "independent-incap", other)
	f.must(err)
	f.must(tx.Commit(ctx))
	// A second failed casting is cured by an actual eligible Greater Restoration
	// selected-Exhaustion effect from another same-campaign Cleric.
	f.roll(f.request(f.previewIntent(normal), f.actor), 1, 6, 6, 6, 6, 6, 6)
	if !contactHeld() {
		t.Fatal("second failure missing")
	}
	clericStats := `{"srd521":{"class":"cleric","abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["insight","religion"],"armor":"none","hit_dice":11,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"cleric-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":["greater-restoration"],"slots":[4,3,3,3,2,1,0,0,0]}}}}`
	var cleric uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) VALUES($1,$2,'Cleric',$3::jsonb,80,80,85000,11,'active','[]',$4) RETURNING id`, f.campaign, testUserID, clericStats, f.location()).Scan(&cleric))
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Dust','misc','common',2,'{"srd521_id":"diamond-dust","value_gp":100}')`, f.campaign, cleric)
	target := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{cleric}, "location_id": f.location(), "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none", "willing": true}
	exhaustion := srd521.Exhaustion{Levels: []srd521.ExhaustionLevel{{ID: uuid.NewString(), Source: "srd-5.2.1:content/damage/exhaustion"}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521_spell_target}',$2::jsonb),'{srd521_exhaustion}',$3::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, target), encodeJSON(t, exhaustion))
	var resting uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) SELECT campaign_id,user_id,'Resting wizard',jsonb_build_object('srd521',((stats->'srd521') #- '{features,last_long_rest}') #- '{casting,last_long_rest}'),hp,max_hp,experience,level,'active','[]',current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&resting))
	camp, cp, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, resting, testUserID, false)
	f.must(err)
	otherRest, err := game.PrepareStoredAction(ctx, testPool, camp, cp, game.ActionIntent{ActorID: resting, Kind: srd521.LongRest}, false)
	f.must(err)
	if !otherRest.Preview.Available {
		t.Fatalf("other actor rest: %+v", otherRest.Preview)
	}
	_, err = en.ConfirmAction(ctx, f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: otherRest.Preview.ExpectedRevision, Intent: otherRest.Preview.Intent})
	f.must(err)
	if !contactHeld() {
		t.Fatal("other actor rest cleared contact")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_exhaustion}',$2::jsonb) WHERE id=$1`, cleric, encodeJSON(t, srd521.Exhaustion{Levels: []srd521.ExhaustionLevel{{ID: uuid.NewString(), Source: "srd-5.2.1:content/damage/exhaustion"}}}))
	camp, cp, err = game.ReadActionSnapshot(ctx, testPool, f.campaign, cleric, testUserID, false)
	f.must(err)
	unrelated, err := game.PrepareStoredAction(ctx, testPool, camp, cp, game.ActionIntent{ActorID: cleric, Kind: srd521.SpellCast, EntryID: "greater-restoration:exhaustion", SlotLevel: 5}, false)
	f.must(err)
	if !unrelated.Preview.Available {
		t.Fatalf("other recipient cure: %+v", unrelated.Preview)
	}
	_, err = en.ConfirmAction(ctx, f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: unrelated.Preview.ExpectedRevision, Intent: unrelated.Preview.Intent, TargetID: cleric})
	f.must(err)
	if !contactHeld() {
		t.Fatal("other target cure cleared contact")
	}
	camp, cp, err = game.ReadActionSnapshot(ctx, testPool, f.campaign, cleric, testUserID, false)
	f.must(err)
	stored, err := game.PrepareStoredAction(ctx, testPool, camp, cp, game.ActionIntent{ActorID: cleric, Kind: srd521.SpellCast, EntryID: "greater-restoration:exhaustion", SlotLevel: 5}, false)
	f.must(err)
	if !stored.Preview.Available {
		t.Fatalf("actual GR %+v", stored.Preview)
	}
	gr := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: stored.Preview.ExpectedRevision, Intent: stored.Preview.Intent, TargetID: f.actor}
	_, err = en.ConfirmAction(ctx, f.campaign, gr)
	f.must(err)
	if contactHeld() {
		t.Fatal("actual Greater Restoration failed to clear own source")
	}
}

func TestIntegrationContactOtherPlaneOrdinaryWarlock(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{}, srd521.ContactOtherPlaneSpell)
	ctx := context.Background()
	en := f.featureEngine()
	yes := true
	q := srd521.ContactQuestionRuling{ID: uuid.New(), Question: "Is it open?", Answer: "Yes"}
	r := srd521.ContactRuling{Profile: srd521.ContactRulingProfile, EntityID: uuid.New(), EntityKind: "knowledgeable-entity", OtherPlane: &yes, Questions: []srd521.ContactQuestionRuling{q}}
	f.must(en.SetContactRuling(ctx, f.campaign, testUserID, f.actor, r))
	f.refused(castIntent("contact-other-plane:patron", 5), "ask the storyteller")
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("contact-other-plane", 5)), f.actor), 20))
	if cast.Contact == nil || cast.Contact.Window == nil || cast.SlotsBefore != cast.SlotsAfter+1 || f.ledger().PactSlotsSpent != 1 {
		t.Fatalf("ordinary Pact slot %+v", cast)
	}
	result := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("contact-other-plane:ask-"+q.ID.String(), 0)), f.actor)))
	if result.Contact == nil || result.Contact.Answer != "Yes" || result.SlotsBefore != result.SlotsAfter || f.ledger().PactSlotsSpent != 1 {
		t.Fatalf("question %+v", result)
	}
	ritual := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("contact-other-plane:ritual", 0)), f.actor), 20))
	if ritual.Contact == nil || ritual.Contact.Window == nil || ritual.SlotsBefore != ritual.SlotsAfter || f.ledger().PactSlotsSpent != 1 {
		t.Fatalf("ordinary Ritual %+v", ritual)
	}
	// A live mental question spends no Magic action or turn's slot budget.
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	budget := f.encounter().Budget
	query := f.previewIntent(castIntent("contact-other-plane:ask-"+q.ID.String(), 0))
	if !query.Available {
		t.Fatalf("active question %+v", query)
	}
	f.roll(f.request(query, f.actor))
	after := f.encounter().Budget
	if budget.Action != after.Action || budget.BonusAction != after.BonusAction || budget.SpellSlotSpent != after.SpellSlotSpent {
		t.Fatal("question spent encounter budget")
	}
	dismiss := f.previewIntent(castIntent("contact-other-plane:"+srd521.ContactDismiss, 0))
	if !dismiss.Available {
		t.Fatalf("dismiss preview %+v", dismiss)
	}
	f.roll(f.request(dismiss, f.actor))
	after = f.encounter().Budget
	if budget.Action != after.Action || budget.BonusAction != after.BonusAction || budget.SpellSlotSpent != after.SpellSlotSpent {
		t.Fatal("dismiss spent encounter budget")
	}
	f.refused(castIntent("contact-other-plane:ask-"+q.ID.String(), 0), "No live")
}

func TestIntegrationContactPatron(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"pact_slots_spent": 2}, "eldritch-blast")
	ctx := context.Background()
	en := f.featureEngine()
	sheet := f.sheet()
	if !srd521.HasFeature(sheet, srd521.FeatureContactPatron) || !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.ContactOtherPlaneSpell && s.Prepared && s.SourceID == srd521.ContactPatronSource
	}) {
		t.Fatalf("missing always-prepared grant: %+v", sheet.Spellcasting)
	}
	if slices.Contains(f.savedBuild().Casting.SpellCohort.Spells, srd521.ContactOtherPlaneSpell) {
		t.Fatal("always-prepared spell consumed a preparation")
	}
	yes := true
	own, other := uuid.New(), uuid.New()
	q := srd521.ContactQuestionRuling{ID: uuid.New(), Question: "Is the gate open?", Answer: "Yes"}
	r := srd521.ContactRuling{Profile: srd521.ContactRulingProfile, EntityID: other, EntityKind: "knowledgeable-entity", OtherPlane: &yes, PatronID: &own, Questions: []srd521.ContactQuestionRuling{q}}
	cast := castIntent("contact-other-plane:patron", 0)
	f.must(en.SetContactRuling(ctx, f.campaign, testUserID, f.actor, r))
	f.refused(cast, "ask the storyteller")
	r.EntityID = own
	f.must(en.SetContactRuling(ctx, f.campaign, testUserID, f.actor, r))
	p := f.previewIntent(cast)
	if !p.Available || !slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return c.ResourceID == srd521.FeatureContactPatron && c.Amount == 1 }) || !slices.Contains(p.SourceIDs, srd521.ContactPatronSource) {
		t.Fatalf("patron preview %+v", p)
	}
	f.refused(castIntent("contact-other-plane:patron", 6), "level 5")
	f.refused(castIntent("contact-other-plane", 5), "No level 5")
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, turn := f.races(req)
	receipt := receiptAs[srd521.CohortCastReceipt](t, turn)
	if receipt.Contact == nil || !receipt.Contact.PatronAutomaticSuccess || receipt.Contact.Save != nil || receipt.Contact.PatronUses == nil || receipt.Contact.PatronUses.Before != 1 || receipt.Contact.PatronUses.After != 0 || receipt.Contact.Window == nil || receipt.SlotsBefore != 0 || receipt.SlotsAfter != 0 || receipt.TimeAfter-receipt.TimeBefore != 60 || !slices.Contains(receipt.SourceIDs, srd521.ContactPatronSource) || f.ledger().ContactPatronSpent != 1 || f.ledger().PactSlotsSpent != 2 {
		t.Fatalf("free patron receipt %+v", receipt)
	}
	if replay, err := en.ConfirmAction(ctx, f.campaign, req); err != nil || !sameTurnResult(turn, replay) {
		t.Fatal("patron replay")
	}
	f.refused(cast, "since your last Long Rest")
	result := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("contact-other-plane:ask-"+q.ID.String(), 0)), f.actor)))
	if result.Contact == nil || result.Contact.Answer != "Yes" {
		t.Fatalf("patron answer %+v", result)
	}
	// Ordinary Ritual contacts the same entity but rolls the real save and can fail.
	ordinary := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("contact-other-plane:ritual", 0)), f.actor), 1, 1, 1, 1, 1, 1, 1))
	if ordinary.Contact == nil || ordinary.Contact.PatronAutomaticSuccess || ordinary.Contact.Save == nil || ordinary.Contact.Save.Outcome != "failure" || ordinary.Contact.RawDamage != 6 || f.ledger().ContactPatronSpent != 1 {
		t.Fatalf("ordinary ritual %+v", ordinary)
	}
	short := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest})
	if !short.Available {
		t.Fatalf("short rest %+v", short)
	}
	f.roll(f.request(short, uuid.Nil))
	if f.ledger().ContactPatronSpent != 1 {
		t.Fatal("Short Rest recovered Contact Patron")
	}
	long := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest})
	if !long.Available {
		t.Fatalf("long rest %+v", long)
	}
	f.roll(f.request(long, uuid.Nil))
	if f.ledger().ContactPatronSpent != 0 {
		t.Fatal("completed Long Rest didn't recover Contact Patron")
	}
	f.roll(f.request(f.previewIntent(cast), f.actor))
	if f.ledger().ContactPatronSpent != 1 {
		t.Fatal("second day's use wasn't consumed")
	}
}
