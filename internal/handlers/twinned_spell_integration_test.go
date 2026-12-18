//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationTwinnedHoldUsesPaidAndEffectiveLevels(t *testing.T) {
	f := newMetamagicTable(t, []string{"twinned-spell", "subtle-spell", "distant-spell", "careful-spell"}, "hold-person", "fireball")
	var second uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,'Second priest',11,true,$2,'{}') RETURNING id`, f.campaign, f.location()).Scan(&second))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)
		SELECT $1::uuid,MAX(turn_number)+1,'Arrive','game_action','A creature waits.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, []uuid.UUID{second})
	f.spellRuled(second)
	for _, target := range []uuid.UUID{f.target, second} {
		f.exec(`UPDATE npcs SET hp=11,properties=properties||jsonb_build_object('srd521_target',$2::jsonb||'{"encounter_group":"priests"}'::jsonb) WHERE id=$1`, target, rosterRuling(t, f.actor, srd521.FoePriestAcolyte, 5))
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1, 1)
	f.refused(castIntent("fireball+twinned-spell", 3), "not played")
	f.refused(castIntent("hold-person+twinned-spell", 9), "higher-level additional creature")
	p := f.cast("hold-person", 2)
	if !p.Available || p.MaxTargets > 1 || len(p.Targets) != 2 {
		t.Fatalf("ordinary Hold Person: %+v", p)
	}
	before := campaignSnapshot(t, f.campaign)
	slots := f.resources(f.sheet())
	const entry = "hold-person+twinned-spell"
	p, err := f.engine().PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, entry, 2)
	f.must(err)
	if !p.Available || p.MaxTargets != 2 || len(p.Targets) != 2 || !strings.Contains(strings.Join(p.Options, " "), "effective level 3") ||
		!slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) ||
		slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) ||
		!slices.Contains(p.Costs, game.ActionCost{ResourceID: "sorcery-points", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("twinned preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target, f.target}
	if _, err := f.engine().ConfirmAction(t.Context(), f.campaign, request); err == nil {
		t.Fatal("the same creature was accepted twice")
	}
	request = f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target, uuid.New()}
	if _, err := f.engine().ConfirmAction(t.Context(), f.campaign, request); err == nil {
		t.Fatal("an unoffered object or creature was accepted")
	}
	request = f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target, second}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','true') WHERE id=$1`, second)
	if _, err := f.engine().ConfirmAction(t.Context(), f.campaign, request); err == nil {
		t.Fatal("stale approval hit a no-longer-offered target")
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','false') WHERE id=$1`, second)
	request = f.request(f.cast(entry, 2), uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target, second}
	f.rollsBack(request, []int{2, 3}, actionStages...)
	request, result := f.races(request, 2, 3)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotLevel != 2 || r.SlotsAfter != r.SlotsBefore-1 || r.Metamagic == nil || r.Metamagic.EffectiveLevel != 3 ||
		r.Metamagic.Total != 1 || f.sorceryPoints() != "9/10" || len(r.Results) != 2 {
		t.Fatalf("twinned receipt: %+v", r)
	}
	afterSlots := f.resources(f.sheet())
	if slots["spell-slot-2"] == "" || slots["spell-slot-3"] == "" ||
		afterSlots["spell-slot-2"] != "2/3" || afterSlots["spell-slot-3"] != slots["spell-slot-3"] {
		t.Fatalf("wrong paid slot tier: before=%v after=%v", slots, afterSlots)
	}
	for _, id := range request.TargetIDs {
		if !f.actor2(id).Has(srd521.ConditionParalyzed) {
			t.Fatalf("target %s was not held", id)
		}
	}
}
