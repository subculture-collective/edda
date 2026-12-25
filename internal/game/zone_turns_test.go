package game

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The answers on who travels over the thorns of a Spike Growth count only when they fit
// together, and for no other spell.
func TestSpikeGrowthRuling(t *testing.T) {
	location, a, b, c := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	read := func(id string, storm *StormRuling) (AreaRuling, bool) {
		spell, _ := srd521.CohortSpellByID(id)
		area := map[string]any{"profile": areaProfile, "location_id": location, "hidden": false, "distance_feet": 60, "clear_path": true, "size_feet": 20, "creature_ids": []uuid.UUID{a, b}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}, "storm": storm}
		raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{id: area}})
		return ReadAreaRuling(raw, &location, spell, max(spell.Level, 2))
	}
	good := StormRuling{Turn: 1, Walks: []uuid.UUID{a, b}, Feet: 15, Searches: []uuid.UUID{b}}
	if r, ok := read(srd521.SpikeGrowthSpell, &good); !ok || r.Storm.Feet != 15 || len(r.Storm.Searches) != 1 {
		t.Fatalf("%+v %t", r, ok)
	}
	if _, ok := read(srd521.SpikeGrowthSpell, &StormRuling{Turn: 1}); !ok {
		t.Error("nobody has to move")
	}
	for name, change := range map[string]func(*StormRuling){
		"somebody else walks":           func(s *StormRuling) { s.Walks = []uuid.UUID{a, c} },
		"one walks twice":               func(s *StormRuling) { s.Walks = []uuid.UUID{a, b, b} },
		"one searches and doesn't walk": func(s *StormRuling) { s.Walks = []uuid.UUID{a} },
		"nobody said how far":           func(s *StormRuling) { s.Feet = 0 },
		"too short a step":              func(s *StormRuling) { s.Feet = 4 },
		"too far":                       func(s *StormRuling) { s.Feet = srd521.ThornFeetMost + 1 },
		"a wave":                        func(s *StormRuling) { s.Height = 50 },
		"lightning":                     func(s *StormRuling) { s.Bolts = []uuid.UUID{a} },
	} {
		s := good
		if change(&s); s.valid(srd521.SpikeGrowthSpell, []uuid.UUID{a, b}) {
			t.Errorf("%s: %+v", name, s)
		}
	}
	if _, ok := read(srd521.StinkingCloudSpell, &StormRuling{Turn: 1}); !ok {
		t.Error("a cloud keeps the turn of its answer")
	}
	if _, ok := read(srd521.StinkingCloudSpell, &good); ok {
		t.Error("a cloud has no thorns")
	}
}

func TestZoneTurnOption(t *testing.T) {
	bram, tam := CohortTarget{ID: uuid.New(), Name: "Bram"}, CohortTarget{ID: uuid.New(), Name: "Tam"}
	for _, c := range []struct {
		spell  string
		slot   int
		ruling AreaRuling
		inside []CohortTarget
		want   string
	}{
		{srd521.StinkingCloudSpell, 3, AreaRuling{}, nil, "6 seconds pass. Each creature in the area makes a DC 15 Constitution saving throw. One that fails has the Poisoned condition for those 6 seconds and can't take an action or a Bonus Action: nobody."},
		{srd521.BladeBarrierSpell, 6, AreaRuling{}, []CohortTarget{bram}, "6 seconds pass. Each creature in the area makes a DC 15 Dexterity saving throw. One that fails takes 6d10 Force damage, or half as much on a success: Bram."},
		{srd521.IncendiaryCloudSpell, 8, AreaRuling{}, []CohortTarget{bram, tam}, "6 seconds pass. The cloud rolls 10 feet farther away from you. Each creature in the area makes a DC 15 Dexterity saving throw. One that fails takes 10d8 Fire damage, or half as much on a success: Bram and Tam."},
		{srd521.WebSpell, 2, AreaRuling{Anchor: srd521.WebUnanchored}, []CohortTarget{bram}, "6 seconds pass. Nothing holds the webs: they collapse, and the spell ends."},
		{srd521.SpikeGrowthSpell, 2, AreaRuling{Storm: &StormRuling{Turn: 1}}, []CohortTarget{bram}, "6 seconds pass. Nobody moves over the thorns."},
		{srd521.SpikeGrowthSpell, 2, AreaRuling{Storm: &StormRuling{Turn: 1, Walks: []uuid.UUID{tam.ID}, Feet: 12, Searches: []uuid.UUID{tam.ID}}}, []CohortTarget{bram, tam}, "6 seconds pass. Each creature that travels over the thorns takes 2d4 Piercing damage for every 5 feet, 4d4 for 12 feet: Tam. First searching the ground: Tam. One that succeeds on a DC 15 Wisdom (Perception or Survival) check notices the thorns and stays off them."},
	} {
		spell, _ := srd521.CohortSpellByID(c.spell)
		p := &CohortPlan{Spell: spell, RepeatSlot: c.slot, Turn: 2, Area: &CohortArea{Ruling: c.ruling, Creatures: c.inside}}
		if got := p.turnOption(15); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.spell, got, c.want)
		}
	}
}

// Every spell whose turns the player lets come tells so in its rules text or lists the use.
func TestSpellTextsKnowTheTurnsOutsideAFight(t *testing.T) {
	for _, id := range []string{srd521.BlackTentaclesSpell, srd521.EntangleSpell, srd521.IceStormSpell, srd521.SpikeGrowthSpell, srd521.StinkingCloudSpell, srd521.SunburstSpell, srd521.VitriolicSphereSpell, srd521.WebSpell} {
		if text := cohortRules[id]; !strings.Contains(strings.ToLower(text), "outside a fight") || strings.Contains(text, "Encounter only") {
			t.Errorf("%s: %s", id, text)
		}
	}
}
