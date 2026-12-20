//go:build integration

package handlers_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationWardingBondDismissesAfterActionWithoutTouchingAnotherCaster(t *testing.T) {
	e := newCircleEnv(t, "Two independent Warding Bonds")
	var otherCaster, otherTarget uuid.UUID
	for _, other := range []struct {
		from uuid.UUID
		name string
		to   *uuid.UUID
	}{{e.mira, "Other caster", &otherCaster}, {e.bram, "Other target", &otherTarget}} {
		e.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
   SELECT campaign_id,user_id,$2,stats,hp,max_hp,level,experience,'active',current_location_id,abilities
   FROM player_characters WHERE id=$1 RETURNING id`, other.from, other.name).Scan(other.to))
	}
	ruling := e.targetRuling(5, "none", true)
	ruling["actor_ids"] = []uuid.UUID{otherCaster}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, otherTarget, e.encode(ruling))
	for _, actor := range []uuid.UUID{e.mira, e.bram, otherCaster, otherTarget} {
		e.ring(actor, 50)
	}
	e.cast("warding-bond", 2, e.bram)
	e.confirm(e.request(game.ActionIntent{ActorID: otherCaster, Kind: srd521.SpellCast, EntryID: "warding-bond", SlotLevel: 2}, otherTarget))
	bond := func(id uuid.UUID) string {
		return e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,warding_bond,cast_id}' FROM player_characters WHERE id=$1`, id)
	}
	own, independent := bond(e.mira), bond(otherCaster)
	if own == "" || independent == "" || own == independent {
		t.Fatal("expected distinct real bonds")
	}
	startWaveEncounter(t, e, false)
	if p := e.prepare(e.spell("warding-bond", 2)); p.Available || !strings.Contains(p.Reason, "outside encounters only") {
		t.Fatalf("initial cast became available: %+v", p)
	}
	e.action(combat.EncounterDodge)
	enc := e.encounter()
	budget, reaction := enc.Budget, enc.Reaction.Available
	if enc.Budget.Action {
		t.Fatal("the actual Dodge did not spend the action")
	}
	intent := e.spell("warding-bond:end", 0)
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(intent)
	if !p.Available || len(p.Costs) != 0 || before != campaignSnapshot(t, e.campaign) {
		t.Fatalf("own no-action dismissal should still be available: %+v", p)
	}
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
	req := e.request(intent, e.mira)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	if r := receiptAs[srd521.CohortCastReceipt](t, result); r.Choice != srd521.CohortEnd || r.SlotLevel != 0 || r.SlotsBefore != r.SlotsAfter {
		t.Fatalf("charged or wrong dismissal: %+v", r)
	}
	if after := e.encounter(); bond(e.mira) != "" || bond(otherCaster) != independent || !reflect.DeepEqual(after.Budget, budget) || after.Reaction.Available != reaction || e.prepare(intent).Available {
		t.Fatal("dismissal changed unrelated source or action, or remained available")
	}
}

func TestIntegrationWardingBondCannotDismissDuringLiveLethargy(t *testing.T) {
	e := newCircleEnv(t, "Warding Bond and live Haste lethargy")
	e.entitle(srd521.HasteSpell)
	e.ring(e.mira, 50)
	e.ring(e.bram, 50)
	e.cast("warding-bond", 2, e.bram)
	startWaveEncounter(t, e, false)
	intent := e.spell("warding-bond:end", 0)
	stale := e.request(intent, e.mira)
	e.cast("haste", 3, e.mira)
	e.action(srd521.EndConcentration)
	if !e.actorOf(e.mira).IsIncapacitated() {
		t.Fatal("real Haste ending did not apply encounter Incapacitated")
	}
	if p := e.prepare(intent); p.Available || !strings.Contains(p.Reason, "Incapacitated") {
		t.Fatalf("dismissal ignored live Incapacitated: %+v", p)
	}
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale dismissal: %v", err)
	}
	if e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,warding_bond,target_id}' FROM player_characters WHERE id=$1`, e.mira) != e.bram.String() {
		t.Fatal("blocked dismissal cleared bond")
	}
}
