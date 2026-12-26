//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationDispelLowEndsOnlyKnownRecipientLinks(t *testing.T) {
	e := newClericEnv(t, "Dispel Magic", clericOptions{level: 5, wisdom: 16}, srd521.DispelMagicLow)
	low, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	e.must(err)
	stats, err := low.Stats()
	e.must(err)
	blesser := e.character("Bless caster", stats, 1, 10, 0)
	faith := e.character("Shield caster", stats, 1, 10, 0)
	other := e.character("Earlier Bless caster", stats, 1, 10, 0)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting,isolated_bless}','true'),'{srd521,casting,isolated_recipient_effects}','true') WHERE id=ANY($1)`, []uuid.UUID{blesser, faith, other})
	for _, caster := range []uuid.UUID{blesser, other} {
		e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties) VALUES($1,$2,'Holy Symbol','misc','common','{"srd521_id":"holy-symbol","value_gp":5}')`, e.campaign, caster)
	}
	guard := e.creature("Known guard", 30, 30, "none")
	safe := e.creature("Unenchanted guard", 30, 30, "none")
	object := e.creature("Ruled object", 30, 30, "none")
	e.exec(`UPDATE npcs SET properties=properties||'{"srd521_object":{}}' WHERE id=$1`, object)
	facts := func(profile string, actors ...uuid.UUID) string {
		return e.encode(map[string]any{"profile": profile, "actor_ids": actors, "location_id": e.location, "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none"})
	}
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_bless',$2::jsonb,'srd521_faith',$3::jsonb) WHERE id=$1`, guard, facts("bless-isolated-v1", blesser, other), facts("shield-of-faith-isolated-v1", faith))
	cast := func(actor uuid.UUID, spell string, target uuid.UUID, ids ...uuid.UUID) engine.PreparedAction {
		t.Helper()
		p := e.prepare(game.ActionIntent{ActorID: actor, Kind: srd521.SpellCast, EntryID: spell, SlotLevel: 1})
		if !p.Available {
			t.Fatalf("initial cast: %+v", p)
		}
		r := engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetID: target, TargetIDs: ids}
		e.confirm(r)
		return r
	}
	earlier := cast(other, srd521.BlessSpell, uuid.Nil, guard)
	bless := cast(blesser, srd521.BlessSpell, uuid.Nil, guard, blesser)
	shield := cast(faith, "shield-of-faith", guard)
	r := e.request(e.spell(srd521.DispelMagicLow, 3), guard)
	if p := e.prepare(r.Intent); !p.Available || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == object }) {
		t.Fatalf("preview: %+v", p)
	}
	wrong := r
	wrong.ActionID, wrong.TargetID = uuid.New(), uuid.New()
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, wrong); err == nil {
		t.Fatal("foreign creature admitted")
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,cast_slot_level}','4') WHERE id=$1`, blesser)
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, r); err == nil {
		t.Fatal("stale higher-level link admitted")
	}
	// A higher-level spell can be tried, at the cost of an ability check. The receipt of a
	// casting says the level that its caster's record leaves out. A casting that Edda knows
	// nothing of can't be tried.
	if p := e.prepare(r.Intent); !slices.ContainsFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == guard && x.UnavailableReason == "" }) {
		t.Fatalf("level 4 link refused: %+v", p)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,cast_slot_level}','0') WHERE id=$1`, blesser)
	if p := e.prepare(r.Intent); !slices.ContainsFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == guard && x.UnavailableReason == "" }) {
		t.Fatalf("the level of the receipt was not read: %+v", p)
	}
	castID := func(id string) {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,id}',to_jsonb($2::text)) WHERE id=$1`, blesser, id)
	}
	castID(uuid.NewString())
	p := e.prepare(r.Intent)
	if !slices.ContainsFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == guard && x.UnavailableReason != "" }) {
		t.Fatalf("unknown link not refused: %+v", p)
	}
	fresh := r
	fresh.ActionID, fresh.ExpectedRevision = uuid.New(), p.ExpectedRevision
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, fresh); err == nil {
		t.Fatal("explicitly unsupported link accepted")
	}
	castID(bless.ActionID.String())

	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,cast_slot_level}','1') WHERE id=$1`, blesser)
	r = e.request(e.spell(srd521.DispelMagicLow, 3), guard)
	before := campaignSnapshot(t, e.campaign)
	revert := rejectHistory(t, "spell effects ended on this target")
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, r); err == nil {
		revert()
		t.Fatal("simulated history failure succeeded")
	}
	revert()
	if campaignSnapshot(t, e.campaign) != before {
		t.Fatal("effects or costs escaped rollback")
	}
	racer := r
	racer.ActionID = uuid.New()
	type confirmed struct {
		request engine.PreparedAction
		result  *engine.TurnResult
		err     error
	}
	outcomes := make(chan confirmed, 2)
	for _, request := range []engine.PreparedAction{r, racer} {
		en := e.engine()
		go func() {
			result, err := en.ConfirmAction(t.Context(), e.campaign, request)
			outcomes <- confirmed{request, result, err}
		}()
	}
	first, second := <-outcomes, <-outcomes
	if first.err != nil {
		first, second = second, first
	}
	if first.err != nil || second.err == nil {
		t.Fatalf("competing confirmations: %v / %v", first.err, second.err)
	}
	r, got := first.request, first.result
	c := receiptAs[srd521.CohortCastReceipt](t, got)
	ids := map[string]bool{}
	for _, d := range c.Dispelled {
		if d.RecipientID != guard.String() {
			t.Fatalf("wrong recipient %+v", d)
		}
		ids[d.CastID] = true
	}
	if len(ids) != 3 || !ids[earlier.ActionID.String()] || !ids[bless.ActionID.String()] || !ids[shield.ActionID.String()] ||
		c.SlotsAfter+1 != c.SlotsBefore || e.dice.calls != 0 {
		t.Fatalf("effect and cost receipt: %+v", c)
	}
	if replay := receiptAs[srd521.CohortCastReceipt](t, e.confirm(r)); !slices.Equal(replay.Dispelled, c.Dispelled) {
		t.Fatalf("replay %+v", replay)
	}
	remaining := e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,concentration,recipient_ids}','') FROM player_characters WHERE id=$1`, blesser)
	var kept []string
	e.must(json.Unmarshal([]byte(remaining), &kept))
	if !slices.Equal(kept, []string{blesser.String()}) {
		t.Fatalf("lost unrelated Bless recipient: %s", remaining)
	}
	if x := e.scalar(`SELECT count(*)::text FROM concentration_recipients WHERE recipient_id=$1`, guard); x != "0" {
		t.Fatalf("guard still has %s links", x)
	}
	noEffect := e.cast(srd521.DispelMagicLow, 3, safe)
	if len(noEffect.Dispelled) != 0 || noEffect.SlotsAfter != noEffect.SlotsBefore-1 || !strings.Contains(noEffect.Reason, "no eligible") {
		t.Fatalf("legal empty cast: %+v", noEffect)
	}
}
