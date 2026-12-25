package game

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestEarthquakeRuling(t *testing.T) {
	location, a, b, c := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	spell, _ := srd521.CohortSpellByID(srd521.EarthquakeSpell)
	stored := func(change func(area map[string]any, quake *QuakeRuling)) []byte {
		quake := &QuakeRuling{Open: true, Under: []uuid.UUID{b}, Structures: []QuakeStructure{{What: "watchtower", HP: 80, Height: 40, Near: []uuid.UUID{a, c}}}}
		area := map[string]any{"profile": areaProfile, "location_id": location, "hidden": false, "distance_feet": 300, "clear_path": true, "size_feet": 100, "creature_ids": []uuid.UUID{a, b}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}, "quake": quake}
		if change != nil {
			change(area, quake)
		}
		raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{srd521.EarthquakeSpell: area}})
		return raw
	}
	r, ok := ReadAreaRuling(stored(nil), &location, spell, 8)
	if !ok || !slices.Equal(r.Quake.Under, []uuid.UUID{b}) || !slices.Equal(r.beside(), []uuid.UUID{c}) {
		t.Fatalf("%+v %t", r, ok)
	}
	for name, change := range map[string]func(map[string]any, *QuakeRuling){
		"nobody said what else is there": func(f map[string]any, _ *QuakeRuling) { delete(f, "quake") },
		"an unknown answer":              func(f map[string]any, _ *QuakeRuling) { f["quake"] = nil },
		"a fissure that doesn't open":    func(_ map[string]any, q *QuakeRuling) { q.Open = false },
		"a fissure outside the area":     func(_ map[string]any, q *QuakeRuling) { q.Under = []uuid.UUID{c} },
		"two fissures under one":         func(_ map[string]any, q *QuakeRuling) { q.Under = []uuid.UUID{b, b} },
		"a structure without a name":     func(_ map[string]any, q *QuakeRuling) { q.Structures[0].What = " " },
		"one that is down already":       func(_ map[string]any, q *QuakeRuling) { q.Structures[0].HP = 0 },
		"one of no height":               func(_ map[string]any, q *QuakeRuling) { q.Structures[0].Height = 0 },
		"one that counts someone twice":  func(_ map[string]any, q *QuakeRuling) { q.Structures[0].Near = []uuid.UUID{a, a} },
		"four structures": func(_ map[string]any, q *QuakeRuling) {
			q.Structures = slices.Repeat(q.Structures, mostStructures+1)
		},
		"a smaller area": func(f map[string]any, _ *QuakeRuling) { f["size_feet"] = 50 },
	} {
		if r, ok := ReadAreaRuling(stored(change), &location, spell, 8); ok {
			t.Errorf("%s: %+v", name, r.Quake)
		}
	}
	// No other spell takes such an answer.
	web, _ := srd521.CohortSpellByID(srd521.SpikeGrowthSpell)
	other := strings.Replace(strings.Replace(string(stored(func(f map[string]any, _ *QuakeRuling) { f["size_feet"], f["distance_feet"] = 20, 40 })), `"earthquake"`, `"spike-growth"`, 1), "", "", 1)
	if _, ok := ReadAreaRuling([]byte(other), &location, web, 2); ok {
		t.Error("Spike Growth takes an earthquake's answers")
	}
}

func TestEarthquakeAnswers(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	given := SceneAnswers{fieldFissures: {yes}, fieldUnder: {b.String(), a.String()}, fieldStructures: {"1", "3"},
		"what_1": {"old mill"}, "hp_1": {"60"}, "height_1": {"30"}, "near_1": {a.String()},
		"what_2": {"ghost"}, "what_3": {"wall"}, "hp_3": {"200"}, "height_3": {"12"}, "near_3": {}}
	mill, wall := QuakeStructure{What: "old mill", HP: 60, Height: 30, Near: []uuid.UUID{a}}, QuakeStructure{What: "wall", HP: 200, Height: 12, Near: []uuid.UUID{}}
	got := quakeAnswers(given, false, []uuid.UUID{a}, nil)
	if want := (&QuakeRuling{Open: true, Under: []uuid.UUID{a}, Structures: []QuakeStructure{mill, wall}}); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	// While the spell lasts nobody chooses anew where its fissures open.
	was := &QuakeRuling{Open: true, Under: []uuid.UUID{b, a}}
	if got := quakeAnswers(given, true, []uuid.UUID{b}, was); !got.Open || !slices.Equal(got.Under, []uuid.UUID{b}) || len(got.Structures) != 2 || len(was.Under) != 2 {
		t.Errorf("%+v from %+v", got, was)
	}
	if got := quakeAnswers(given, true, []uuid.UUID{b}, nil); got.Open || len(got.Under) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestEarthquakeText(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	name := func(id uuid.UUID) string { return map[uuid.UUID]string{a: "Bram", b: "Rex"}[id] }
	for want, q := range map[string]QuakeRuling{
		"": {},
		" Fissures open at the end of this turn, under nobody.":                                                 {Open: true},
		" Fissures open at the end of this turn, one under each of these while there are enough: Rex and Bram.": {Open: true, Under: []uuid.UUID{b, a}},
		" Écurie stands there, 41 feet high, with 80 Hit Points. Within 20 feet of it: Bram.":                   {Structures: []QuakeStructure{{What: "écurie", HP: 80, Height: 41, Near: []uuid.UUID{a}}}},
	} {
		if got := quakeText(name, &q); got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
}
