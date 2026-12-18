//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationExtendedExactModes(t *testing.T) {
	f := newMetamagicTable(t, []string{"extended-spell", "distant-spell", "subtle-spell", "quickened-spell"}, "prestidigitation", "grease")
	for _, mode := range []string{"trinket", "sensory", "clean", "image"} {
		f.refused(castIntent("prestidigitation:"+mode+"+extended-spell", 0), "1 minute or more")
	}
	p := f.cast("prestidigitation:chill+extended-spell", 0)
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	effects := f.savedBuild().Casting.SpellCohort.Prestidigitation
	if len(effects) != 1 || effects[0].ExpiresAt-effects[0].StartedAt != 7200 || !effects[0].Extended || r.Metamagic.Cost("extended-spell") != 1 || !strings.Contains(r.Results[0].Outcome, "2 hours") {
		t.Fatalf("prestidigitation %+v, %+v", r, effects)
	}
	f.refused(castIntent("grease+extended-spell", 1), "tracks the Ground zone")
	area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 10, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"grease": area}))
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p = f.cast("grease+extended-spell", 1)
	request = f.request(p, f.actor)
	f.rollsBack(request, []int{20}, actionStages...)
	request, result = f.races(request, 20)
	f.replays(request, result)
	r = receiptAs[srd521.CohortCastReceipt](t, result)
	grounds := f.encounter().Ground
	if len(grounds) != 1 || grounds[0].EndsRound-grounds[0].Round != 20 || grounds[0].CastID != request.ActionID.String() || r.Metamagic.Cost("extended-spell") != 1 || r.After != nil {
		t.Fatalf("grease %+v, %+v", r, grounds)
	}
}
