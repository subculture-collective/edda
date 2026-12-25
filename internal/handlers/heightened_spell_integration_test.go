//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationHeightenedHoldRepeatsOnlyForTheNamedCreature(t *testing.T) {
	f := newMetamagicTable(t, []string{"heightened-spell", "subtle-spell", "distant-spell", "careful-spell"}, "hold-person", "stinking-cloud")
	var second uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,'Second priest',11,true,$2,'{}') RETURNING id`, f.campaign, f.location()).Scan(&second))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)
		SELECT $1::uuid,MAX(turn_number)+1,'Arrive','game_action','A creature waits.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, []uuid.UUID{second})
	f.spellRuled(second)
	for _, target := range []uuid.UUID{f.target, second} {
		f.exec(`UPDATE npcs SET hp=11,properties=properties||jsonb_build_object('srd521_target',$2::jsonb||'{"encounter_group":"priests"}'::jsonb) WHERE id=$1`, target, rosterRuling(t, f.actor, srd521.FoePriestAcolyte, 5))
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1, 1)
	f.refused(castIntent("stinking-cloud+heightened-spell="+f.target.String(), 3), "complete save lifecycle")
	bare := "hold-person+heightened-spell"
	p := f.cast(bare, 3)
	if p.Available || p.Reason != game.HeightenedHoldTargetReason || len(p.Targets) != 2 {
		t.Fatalf("Heightened target selection: %+v", p)
	}
	f.refused(castIntent(bare+"="+f.target.String()+","+second.String(), 3), game.HeightenedHoldTargetReason)
	f.refused(castIntent(bare+"="+uuid.New().String(), 3), game.HeightenedHoldTargetReason)
	entry := bare + "=" + f.target.String()
	before := campaignSnapshot(t, f.campaign)
	p, err := f.engine().PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, entry, 3)
	f.must(err)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "sorcery-points", Amount: 2}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("inert preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{second}
	if _, err := f.engine().ConfirmAction(t.Context(), f.campaign, request); err == nil {
		t.Fatal("selected Heightened creature was absent from the cast")
	}
	request = f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target, second}
	f.rollsBack(request, []int{20, 2, 3}, actionStages...)
	request, result := f.races(request, 20, 2, 3)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(r.Results) != 2 || !r.Results[0].Heightened || r.Results[1].Heightened || !strings.Contains(r.Results[0].Outcome, "Paralyzed") ||
		r.Metamagic == nil || r.Metamagic.Total != 2 || f.sorceryPoints() != "8/10" || len(f.encounter().Afflictions) != 2 || slices.ContainsFunc(f.encounter().Afflictions, func(a combat.Affliction) bool { return a.Heightened != (a.TargetID == f.target) }) {
		t.Fatalf("cast receipt %+v or hold %+v", r, f.encounter().Afflictions)
	}
	repeats := func(rolls ...int) []srd521.AreaSaveReceipt {
		t.Helper()
		result := f.act(combat.EncounterEndTurn, "", uuid.Nil, rolls...)
		var saves []srd521.AreaSaveReceipt
		for _, tool := range result.AppliedToolCalls {
			var payload struct {
				Saves []srd521.AreaSaveReceipt `json:"spell_area_saves"`
			}
			f.must(json.Unmarshal(tool.Result, &payload))
			saves = append(saves, payload.Saves...)
		}
		return saves
	}
	for i := range 2 {
		saves := repeats(3, 3, 3)
		if len(saves) != 2 {
			t.Fatalf("round %d repeat saves: %+v", i, saves)
		}
		for _, save := range saves {
			named := save.CreatureID == f.target.String()
			if save.CastID != request.ActionID.String() || save.Success || (len(save.Dice) == 2) != named ||
				slices.Contains(save.SourceIDs, srd521.HeightenedSpellSource) != named {
				t.Fatalf("round %d wrong cast/recipient: %+v", i, save)
			}
		}
	}
	for _, save := range repeats(20, 20, 20) {
		if !save.Success {
			t.Fatalf("save did not end this creature's hold: %+v", save)
		}
	}
	if len(f.encounter().Afflictions) != 0 {
		t.Fatal("Hold or Heightened saved after every recipient escaped")
	}
}
