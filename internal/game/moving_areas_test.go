package game

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// sphereRuling is a stored ruling on the area around a Flaming Sphere.
func sphereRuling(location uuid.UUID, inside, bright, dim []uuid.UUID) map[string]any {
	return map[string]any{"profile": areaProfile, "location_id": location, "hidden": false, "distance_feet": 30, "clear_path": true, "size_feet": srd521.FlamingSphereReach, "creature_ids": inside, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}, "bright_ids": bright, "dim_ids": dim}
}

func TestWhereALiveAreaMovesTo(t *testing.T) {
	location, a, b := uuid.New(), uuid.New(), uuid.New()
	cast := &srd521.AreaCast{CastID: uuid.NewString(), SlotLevel: 2}
	for _, tt := range []struct {
		id, choice string
		area       func(...uuid.UUID) map[string]any
	}{
		{srd521.GustOfWindSpell, srd521.GustTurn, func(in ...uuid.UUID) map[string]any { return gustRuling(location, nil, in...) }},
		{srd521.FlamingSphereSpell, srd521.SphereRoll, func(in ...uuid.UUID) map[string]any { return sphereRuling(location, in, []uuid.UUID{}, []uuid.UUID{}) }},
	} {
		spell, _ := srd521.CohortSpellByID(tt.id)
		stats := func(change func(map[string]any)) []byte {
			moved := map[string]any{"profile": areaMoveProfile, "location_id": location, "cast_id": cast.CastID, "area": tt.area(b)}
			if change != nil {
				change(moved)
			}
			raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{tt.id: tt.area(a)}, areaMoveKey: moved})
			return raw
		}
		m, ok := readAreaMove(stats(nil), &location, nil, spell, cast)
		if !ok || !slices.Equal(m.Area.Creatures, []uuid.UUID{b}) {
			t.Fatalf("%s: %+v %t", tt.id, m, ok)
		}
		// The area is where it was until it moves.
		if now, ok := ReadAreaRuling(stats(nil), &location, spell, 2); !ok || !slices.Equal(now.Creatures, []uuid.UUID{a}) {
			t.Fatalf("%s is at %v", tt.id, now.Creatures)
		}
		for name, change := range map[string]func(map[string]any){
			"another cast":        func(f map[string]any) { f["cast_id"] = uuid.NewString() },
			"another place":       func(f map[string]any) { f["location_id"] = uuid.New() },
			"another profile":     func(f map[string]any) { f["profile"] = "srd521-area-move-v2" },
			"another area":        func(f map[string]any) { f["area"].(map[string]any)["size_feet"] = 30 },
			"rammed but not near": func(f map[string]any) { f["rammed_id"] = a },
		} {
			if m, ok := readAreaMove(stats(change), &location, nil, spell, cast); ok {
				t.Errorf("%s, %s: %+v", tt.id, name, m)
			}
		}
		if _, ok := readAreaMove(stats(nil), nil, nil, spell, cast); ok {
			t.Errorf("%s: nowhere", tt.id)
		}
		if SpentScene(tt.id, tt.choice) != areaMoveKey || SpentScene(tt.id, "") == areaMoveKey {
			t.Errorf("%s: the wrong ruling is spent", tt.id)
		}
	}
}

func TestTheLightOfALiveArea(t *testing.T) {
	location, near, bright, dim, far := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	stats := func(spell string, area map[string]any) []byte {
		id := uuid.NewString()
		raw, _ := json.Marshal(map[string]any{
			"srd521":      map[string]any{"casting": map[string]any{"concentration": map[string]any{"id": id, "spell": spell, "started_at": 0, "expires_at": 60}, "spell_cohort": map[string]any{"area": map[string]any{"cast_id": id, "slot_level": 2}}}},
			spellAreasKey: map[string]any{spell: area}})
		return raw
	}
	sphere := stats(srd521.FlamingSphereSpell, sphereRuling(location, []uuid.UUID{near}, []uuid.UUID{bright}, []uuid.UUID{dim}))
	beam := sphereRuling(location, []uuid.UUID{near}, nil, nil)
	delete(beam, "bright_ids")
	delete(beam, "dim_ids")
	moon := stats(srd521.MoonbeamSpell, beam)
	for name, tt := range map[string]struct {
		stats []byte
		id    uuid.UUID
		now   int
		want  string
	}{
		"beside the sphere":     {sphere, near, 10, combat.LightBright},
		"in its Bright Light":   {sphere, bright, 10, combat.LightBright},
		"in its Dim Light":      {sphere, dim, 10, combat.LightDim},
		"beyond its light":      {sphere, far, 10, ""},
		"once it has gone out":  {sphere, near, 60, ""},
		"in the beam":           {moon, near, 10, combat.LightDim},
		"outside the beam":      {moon, far, 10, ""},
		"after the beam is out": {moon, near, 60, ""},
	} {
		if got, _ := AreaLight(tt.stats, &location, tt.now, tt.id); got != tt.want {
			t.Errorf("%s: %q, not %q", name, got, tt.want)
		}
	}
	if got := LitOn(sphere, &location, 10, dim, combat.LightDark); got != combat.LightDim {
		t.Errorf("darkness near the sphere is %s", got)
	}
	if got := LitOn(moon, &location, 10, near, combat.LightBright); got != combat.LightBright {
		t.Errorf("the beam darkens a bright room to %s", got)
	}
	// Nobody is in both kinds of light, and no other spell states them.
	spell, _ := srd521.CohortSpellByID(srd521.FlamingSphereSpell)
	both := stats(srd521.FlamingSphereSpell, sphereRuling(location, nil, []uuid.UUID{dim}, []uuid.UUID{dim}))
	if r, ok := ReadAreaRuling(both, &location, spell, 2); ok {
		t.Errorf("bright and dim at once: %+v", r)
	}
	fireball, _ := srd521.CohortSpellByID(srd521.FireballSpell)
	other := sphereRuling(location, nil, []uuid.UUID{bright}, nil)
	other["size_feet"] = 20
	if r, ok := ReadAreaRuling(stats(srd521.FireballSpell, other), &location, fireball, 3); ok {
		t.Errorf("a Fireball with light: %+v", r)
	}
}
