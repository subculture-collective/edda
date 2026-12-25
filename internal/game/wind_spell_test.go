package game

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// gustRuling is a stored ruling on the Line of a Gust of Wind.
func gustRuling(location uuid.UUID, change func(map[string]any), inside ...uuid.UUID) map[string]any {
	fields := map[string]any{"profile": areaProfile, "location_id": location, "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 60, "creature_ids": inside, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}, "protected_flames": 2}
	if change != nil {
		change(fields)
	}
	return fields
}

func TestGustOfWindRuling(t *testing.T) {
	location, a := uuid.New(), uuid.New()
	spell, _ := srd521.CohortSpellByID(srd521.GustOfWindSpell)
	read := func(id string, change func(map[string]any)) (AreaRuling, bool) {
		raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{id: gustRuling(location, change, a)}})
		other, _ := srd521.CohortSpellByID(id)
		return ReadAreaRuling(raw, &location, other, spell.Level)
	}
	if r, ok := read(spell.ID, nil); !ok || r.Flames == nil || *r.Flames != 2 {
		t.Fatalf("%+v %t", r, ok)
	}
	// A ruling on the wind that already blows doesn't count the flames again.
	if r, ok := read(spell.ID, func(f map[string]any) { delete(f, "protected_flames") }); !ok || r.Flames != nil {
		t.Fatalf("without flames: %+v %t", r, ok)
	}
	for name, change := range map[string]func(map[string]any){
		"fewer than none":       func(f map[string]any) { f["protected_flames"] = -1 },
		"too many to roll":      func(f map[string]any) { f["protected_flames"] = 21 },
		"another length":        func(f map[string]any) { f["size_feet"] = 30 },
		"away from the caster":  func(f map[string]any) { f["distance_feet"] = 20 },
		"something else stated": func(f map[string]any) { f["top_feet"] = 10 },
	} {
		if r, ok := read(spell.ID, change); ok {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r, ok := read(srd521.LightningBoltSpell, func(f map[string]any) { f["size_feet"] = 100 }); ok {
		t.Errorf("another spell counts flames: %+v", r)
	}
}

func TestTheLineThatTheWindTurnsTo(t *testing.T) {
	location, a, b := uuid.New(), uuid.New(), uuid.New()
	cast := &srd521.AreaCast{CastID: uuid.NewString(), SlotLevel: 2}
	stats := func(change func(map[string]any)) []byte {
		turned := map[string]any{"profile": gustTurnProfile, "location_id": location, "cast_id": cast.CastID, "area": gustRuling(location, nil, b)}
		if change != nil {
			change(turned)
		}
		raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{srd521.GustOfWindSpell: gustRuling(location, nil, a)}, gustTurnKey: turned})
		return raw
	}
	r, ok := readGustTurn(stats(nil), &location, nil, cast)
	if !ok || !slices.Equal(r.Creatures, []uuid.UUID{b}) {
		t.Fatalf("%+v %t", r, ok)
	}
	// The wind blows along the first Line until it turns.
	spell, _ := srd521.CohortSpellByID(srd521.GustOfWindSpell)
	if now, ok := ReadAreaRuling(stats(nil), &location, spell, 2); !ok || !slices.Equal(now.Creatures, []uuid.UUID{a}) {
		t.Fatalf("the wind blows at %v", now.Creatures)
	}
	for name, change := range map[string]func(map[string]any){
		"another cast":    func(f map[string]any) { f["cast_id"] = uuid.NewString() },
		"another place":   func(f map[string]any) { f["location_id"] = uuid.New() },
		"another profile": func(f map[string]any) { f["profile"] = "srd521-gust-turn-v2" },
		"another area":    func(f map[string]any) { f["area"].(map[string]any)["size_feet"] = 30 },
	} {
		if r, ok := readGustTurn(stats(change), &location, nil, cast); ok {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if _, ok := readGustTurn(stats(nil), nil, nil, cast); ok {
		t.Error("nowhere")
	}
	if SpentScene(srd521.GustOfWindSpell, srd521.GustTurn) != gustTurnKey || SpentScene(srd521.GustOfWindSpell, "") == gustTurnKey {
		t.Error("the wrong ruling is spent")
	}
}
