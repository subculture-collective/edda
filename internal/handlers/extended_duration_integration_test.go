//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationExtendedNonConcentration(t *testing.T) {
	f := newMetamagicTable(t, []string{"extended-spell", "distant-spell", "subtle-spell", "quickened-spell"}, "see-invisibility", "fire-bolt", "water-breathing")
	f.refused(castIntent("fire-bolt+extended-spell", 0), "1 minute or more")
	p := f.cast("see-invisibility+extended-spell", 2)
	if !p.Available {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.Metamagic == nil || r.Metamagic.Cost("extended-spell") != 1 || f.sorceryPoints() != "9/10" || r.After != nil {
		t.Fatalf("receipt: %+v points %s", r, f.sorceryPoints())
	}
	var raw []byte
	if err := testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	effects, err := srd521.DecodeRangerEffects(raw)
	capRequest := f.request(f.cast("water-breathing+extended-spell", 3), uuid.Nil)
	capRequest.TargetIDs = []uuid.UUID{f.actor}
	r = receiptAs[srd521.CohortCastReceipt](t, f.roll(capRequest))
	if r.Metamagic == nil || r.Metamagic.Cost("extended-spell") != 1 || f.sorceryPoints() != "8/10" {
		t.Fatalf("cap cast %+v", r)
	}
	var capped []byte
	if err := testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&capped); err != nil {
		t.Fatal(err)
	}
	capEffects, capErr := srd521.DecodeRangerEffects(capped)
	if capErr != nil || !slices.ContainsFunc(capEffects, func(e srd521.RangerEffect) bool {
		return e.Spell == "water-breathing" && e.Extended && e.ExpiresAt-e.StartedAt == 86400
	}) {
		t.Fatalf("cap effects %+v, %v", capEffects, capErr)
	}
	if err != nil || len(effects) != 1 || !effects[0].Extended || effects[0].ExpiresAt-effects[0].StartedAt != 7200 {
		t.Fatalf("effects %+v, %v", effects, err)
	}
}
