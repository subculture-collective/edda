package game

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// gravityRuling is the stored ruling on the area of a Reverse Gravity.
func gravityRuling(location uuid.UUID, change func(map[string]any), inside ...uuid.UUID) []byte {
	fields := map[string]any{"profile": areaProfile, "location_id": location, "hidden": false, "distance_feet": 40, "clear_path": true, "size_feet": 50, "creature_ids": inside, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}, "near_ids": inside[:1], "top_feet": 60}
	if change != nil {
		change(fields)
	}
	raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{srd521.ReverseGravitySpell: fields}})
	return raw
}

func TestReverseGravityRuling(t *testing.T) {
	location, a, b := uuid.New(), uuid.New(), uuid.New()
	spell, _ := srd521.CohortSpellByID(srd521.ReverseGravitySpell)
	r, ok := ReadAreaRuling(gravityRuling(location, nil, a, b), &location, spell, 7)
	if !ok || !slices.Equal(r.Near, []uuid.UUID{a}) || r.Top == nil || *r.Top != 60 {
		t.Fatalf("%+v %t", r, ok)
	}
	for name, change := range map[string]func(map[string]any){
		"no ceiling is stated":       func(f map[string]any) { delete(f, "top_feet") },
		"an unknown ceiling":         func(f map[string]any) { f["top_feet"] = nil },
		"a ceiling on the ground":    func(f map[string]any) { f["top_feet"] = 0 },
		"above the area":             func(f map[string]any) { f["top_feet"] = 101 },
		"nobody was asked to grab":   func(f map[string]any) { delete(f, "near_ids") },
		"an outsider grabs hold":     func(f map[string]any) { f["near_ids"] = []uuid.UUID{uuid.New()} },
		"another area":               func(f map[string]any) { f["size_feet"] = 20 },
		"a point behind total cover": func(f map[string]any) { f["clear_path"] = false },
	} {
		if r, ok := ReadAreaRuling(gravityRuling(location, change, a, b), &location, spell, 7); ok {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// The caster can walk away from it.
	if _, ok := ReadAreaRuling(gravityRuling(location, func(f map[string]any) { f["distance_feet"] = 180 }, a, b), &location, spell, 7); !ok {
		t.Error("it ends when its caster walks away")
	}
	if got := gravityText(func(id uuid.UUID) string { return map[uuid.UUID]string{a: "Bram", b: "Rex"}[id] }, r); got != " Bram can reach something fixed there to hold on to. The ceiling is 60 feet up." {
		t.Error(got)
	}
	open := srd521.ReverseGravityHeight
	if got := gravityText(nil, AreaRuling{Top: &open}); got != " Nobody can reach something fixed there to hold on to. No ceiling is in the way." {
		t.Error(got)
	}
}

func TestWhoFallsWhenReverseGravityEnds(t *testing.T) {
	location, a, b := uuid.New(), uuid.New(), uuid.New()
	cast := &srd521.AreaCast{CastID: uuid.NewString(), SlotLevel: 7, Spared: []string{a.String()}}
	if ids, feet := GravityFalls(gravityRuling(location, nil, a, b), &location, cast); !slices.Equal(ids, []uuid.UUID{b}) || feet != 60 {
		t.Fatalf("%v fall %d feet", ids, feet)
	}
	elsewhere := uuid.New()
	if ids, _ := GravityFalls(gravityRuling(location, nil, a, b), &elsewhere, cast); len(ids) != 0 {
		t.Fatalf("%v fall in another place", ids)
	}
}

func TestLiveGravityIsTheSpellThatIsConcentratedOn(t *testing.T) {
	id := uuid.NewString()
	live := func(change func(*srd521.CastingBuild)) *srd521.CastingBuild {
		c := &srd521.CastingBuild{Concentration: &srd521.Concentration{ID: id, Spell: srd521.ReverseGravitySpell, StartedAt: 100, ExpiresAt: 160}, SpellCohort: &srd521.SpellCohortFixture{Area: &srd521.AreaCast{CastID: id, SlotLevel: 7}}}
		if change != nil {
			change(c)
		}
		return c
	}
	if LiveGravity(live(nil), 100) == nil || LiveGravity(live(nil), 159) == nil {
		t.Fatal("it doesn't last a minute")
	}
	if LiveGravity(live(nil), 160) != nil || LiveGravity(live(nil), 99) != nil || LiveGravity(nil, 100) != nil {
		t.Error("it lasts too long")
	}
	for name, change := range map[string]func(*srd521.CastingBuild){
		"no Concentration": func(c *srd521.CastingBuild) { c.Concentration = nil },
		"another spell":    func(c *srd521.CastingBuild) { c.Concentration.Spell = srd521.WebSpell },
		"another cast":     func(c *srd521.CastingBuild) { c.SpellCohort.Area.CastID = "other" },
		"no area":          func(c *srd521.CastingBuild) { c.SpellCohort.Area = nil },
		"no cohort":        func(c *srd521.CastingBuild) { c.SpellCohort = nil },
	} {
		if LiveGravity(live(change), 120) != nil {
			t.Errorf("%s: it lasts", name)
		}
	}
	web, _ := srd521.CohortSpellByID(srd521.WebSpell)
	fireball, _ := srd521.CohortSpellByID(srd521.FireballSpell)
	if !endsGravity(live(nil), web, "", 2, 120) || endsGravity(live(nil), fireball, "", 3, 120) || endsGravity(live(nil), web, "", 2, 160) {
		t.Error("the wrong spells end it")
	}
}
