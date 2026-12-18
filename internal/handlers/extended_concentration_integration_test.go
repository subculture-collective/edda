//go:build integration

package handlers_test

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationExtendedConcentrationOwner(t *testing.T) {
	f := newMetamagicTable(t, []string{"extended-spell", "distant-spell", "subtle-spell", "quickened-spell"}, "fog-cloud", "haste")
	f.refused(castIntent("haste+extended-spell", 3), "supported duration")
	area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 20, "creature_ids": []uuid.UUID{}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"fog-cloud": area}))
	p := f.cast("fog-cloud+extended-spell", 1)
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	c := f.savedBuild().Casting.Concentration
	if c == nil || c.ID != request.ActionID.String() || !c.Extended || c.ExpiresAt-c.StartedAt != 7200 || r.Metamagic.Cost("extended-spell") != 1 || f.sorceryPoints() != "9/10" {
		t.Fatalf("extended Fog Cloud %+v, %+v", r, c)
	}
}
