package game

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestDaylightRulingAndLight(t *testing.T) {
	scene, near, far, object := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ruling := func(change map[string]any) map[string]any {
		r := map[string]any{"profile": daylightProfile, "location_id": scene, "hidden": false, "distance_feet": 30, "clear_path": true, "bright_ids": []uuid.UUID{near}, "dim_ids": []uuid.UUID{far}}
		for k, v := range change {
			if v == nil {
				delete(r, k)
				continue
			}
			r[k] = v
		}
		return r
	}
	stats := func(r map[string]any, effect *srd521.DaylightEffect) []byte {
		build := srd521.Build{Casting: &srd521.CastingBuild{SpellCohort: &srd521.SpellCohortFixture{Daylight: effect}}}
		raw, err := json.Marshal(map[string]any{daylightRulingKey: r, "srd521": build})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for name, change := range map[string]map[string]any{
		"beyond range":             {"distance_feet": 61},
		"no clear path":            {"clear_path": false},
		"hidden":                   {"hidden": true},
		"other scene":              {"location_id": uuid.New()},
		"named twice":              {"dim_ids": []uuid.UUID{near}},
		"object without cover":     {"object_id": object},
		"cover without object":     {"covered": false},
		"unknown fact":             {"bright_ids": nil},
		"extra fact":               {"sunlight": false},
		"not the Daylight profile": {"profile": "spell-area-v1"},
	} {
		if _, ok := ReadDaylightRuling(stats(ruling(change), nil), &scene); ok {
			t.Errorf("%s: ruling accepted", name)
		}
	}
	effect := &srd521.DaylightEffect{CastID: "cast", LocationID: scene.String(), StartedAt: 10, ExpiresAt: 10 + srd521.DaylightSeconds}
	lit := stats(ruling(nil), effect)
	for _, c := range []struct {
		name  string
		id    uuid.UUID
		level string
		now   int
		want  string
	}{
		{"bright band", near, combat.LightDark, 10, combat.LightBright},
		{"dim band is not bright", far, combat.LightDark, 10, combat.LightDim},
		{"never darker", far, combat.LightBright, 10, combat.LightBright},
		{"beyond 120 feet", uuid.New(), combat.LightDark, 10, combat.LightDark},
		{"an hour later", near, combat.LightDark, 10 + srd521.DaylightSeconds, combat.LightDark},
	} {
		if got := DaylightOn(lit, &scene, c.now, c.id, c.level); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	covered := stats(ruling(map[string]any{"object_id": object, "covered": true}), &srd521.DaylightEffect{CastID: "cast", LocationID: scene.String(), ObjectID: object.String(), StartedAt: 10, ExpiresAt: 10 + srd521.DaylightSeconds})
	if got := DaylightOn(covered, &scene, 10, near, combat.LightDark); got != combat.LightDark {
		t.Errorf("a covered object lit its surroundings: %q", got)
	}
	// A ruling for another origin than the casting's says nothing about it.
	moved := stats(ruling(map[string]any{"object_id": object, "covered": false}), effect)
	if got := DaylightOn(moved, &scene, 10, near, combat.LightDark); got != combat.LightDark {
		t.Errorf("another origin lit the scene: %q", got)
	}
}
