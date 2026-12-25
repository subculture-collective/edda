package game

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestCalmEmotionsRuling(t *testing.T) {
	location, a, b := uuid.New(), uuid.New(), uuid.New()
	ruling := func(spell string, change func(map[string]any)) []byte {
		fields := map[string]any{"profile": areaProfile, "location_id": location, "hidden": false, "distance_feet": 40, "clear_path": true, "size_feet": 20, "creature_ids": []uuid.UUID{a, b}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
		change(fields)
		raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{spell: fields}})
		return raw
	}
	calm, _ := srd521.CohortSpellByID(srd521.CalmEmotionsSpell)
	unsaid, ok := ReadAreaRuling(ruling(calm.ID, func(map[string]any) {}), &location, calm, 2)
	if !ok || unsaid.Calmed != nil || !unsaid.Calms(a, true) || unsaid.Calms(a, false) {
		t.Fatalf("the caster didn't say: %+v %t", unsaid, ok)
	}
	chosen, ok := ReadAreaRuling(ruling(calm.ID, func(f map[string]any) { f["calmed_ids"] = []uuid.UUID{b} }), &location, calm, 2)
	if !ok || !slices.Equal(chosen.Calmed, []uuid.UUID{b}) || chosen.Calms(a, true) || !chosen.Calms(b, false) {
		t.Fatalf("a choice for each: %+v %t", chosen, ok)
	}
	nobody, ok := ReadAreaRuling(ruling(calm.ID, func(f map[string]any) { f["calmed_ids"] = []uuid.UUID{} }), &location, calm, 2)
	if !ok || nobody.Calmed == nil || nobody.Calms(a, true) {
		t.Fatalf("everybody Indifferent: %+v %t", nobody, ok)
	}
	if _, ok := ReadAreaRuling(ruling(calm.ID, func(f map[string]any) { f["calmed_ids"] = []uuid.UUID{uuid.New()} }), &location, calm, 2); ok {
		t.Error("someone outside the Sphere")
	}
	fog, _ := srd521.CohortSpellByID(srd521.FogCloudSpell)
	if _, ok := ReadAreaRuling(ruling(fog.ID, func(f map[string]any) { f["calmed_ids"] = []uuid.UUID{a} }), &location, fog, 1); ok {
		t.Error("Fog Cloud calms nobody")
	}
	options := []SceneOption{{ID: a.String(), Label: "Bram"}, {ID: b.String(), Label: "Rex"}}
	for _, c := range []struct {
		calmed []uuid.UUID
		want   string
	}{
		{[]uuid.UUID{b}, " The spell keeps Rex from being Charmed or Frightened. It can make Bram Indifferent."},
		{[]uuid.UUID{}, " It can make Bram and Rex Indifferent."},
		{[]uuid.UUID{a, b}, " The spell keeps Bram and Rex from being Charmed or Frightened."},
	} {
		if got := calmText(options, AreaRuling{Creatures: []uuid.UUID{a, b}, Calmed: c.calmed}); got != c.want {
			t.Error(got)
		}
	}
}
