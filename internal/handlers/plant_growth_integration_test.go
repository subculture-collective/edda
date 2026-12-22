//go:build integration

package handlers_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// plants states the normal plants around a point distance feet away.
func (e *circleEnv) plants(distance int, areas, crops []any) {
	e.t.Helper()
	e.setStat("srd521_plant_growth", map[string]any{"profile": "plant-growth-v1", "location_id": e.location, "point_distance_feet": distance, "areas": areas, "crops": crops})
}

// #1073: Plant Growth's overgrowth. Each foot through the chosen normal plants
// costs 4 feet of movement; excluded areas and scenes without plants are free.
func TestIntegrationPlantGrowthOvergrowth(t *testing.T) {
	const spell = srd521.PlantGrowthSpell
	setup := func(t *testing.T, name string) (*circleEnv, uuid.UUID, uuid.UUID) {
		t.Helper()
		e := newRangerEnv(t, name, spell)
		return e, uuid.New(), uuid.New()
	}
	area := func(id uuid.UUID, name string, occupants ...uuid.UUID) any {
		return map[string]any{"id": id, "name": name, "occupants": append([]uuid.UUID{}, occupants...)}
	}

	t.Run("no plants, no overgrowth", func(t *testing.T) {
		e, meadow, _ := setup(t, "Plant Growth barren")
		e.unavailable(spell, 3, "ruled normal plants")
		e.plants(150, []any{}, []any{})
		e.unavailable(spell, 3, "ruled normal plants")
		e.plants(155, []any{area(meadow, "Meadow", e.mira)}, []any{})
		e.unavailable(spell, 3, "ruled normal plants")
		if strings.ReplaceAll(e.slotsLeft(), " ", "") != e.slots {
			t.Fatalf("slots %s", e.slotsLeft())
		}
	})

	step := func(e *circleEnv) (int, string) {
		p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove})
		enc := e.encounter()
		return enc.MoveCost(), strings.Join(p.Options, "\n")
	}

	t.Run("an excluded area stays ordinary", func(t *testing.T) {
		e, meadow, hedge := setup(t, "Plant Growth excluded")
		startWaveEncounter(t, e, false)
		e.plants(40, []any{area(meadow, "Meadow", e.mira), area(hedge, "Hedge")}, []any{})
		e.cast(spell, 3, hedge)
		e.endTurnWith(3)
		cost, options := step(e)
		enc := e.encounter()
		if len(enc.Overgrown) != 0 || cost != 5 || strings.Contains(options, "Overgrown") {
			t.Fatalf("cost %d overgrown %v: %s", cost, enc.Overgrown, options)
		}
	})

	t.Run("overgrown plants cost four feet a foot", func(t *testing.T) {
		e, meadow, hedge := setup(t, "Plant Growth overgrown")
		rival := startWaveEncounter(t, e, false)
		e.plants(40, []any{area(meadow, "Meadow", e.mira), area(hedge, "Hedge", rival)}, []any{})
		req := e.request(e.spell(spell, 3), meadow)
		first := e.confirm(req)
		if !sameTurnResult(first, e.confirm(req)) {
			t.Fatal("the retry returned another receipt")
		}
		enc := e.encounter()
		if len(enc.Overgrown) != 1 || enc.Overgrown[0] != e.mira || e.concentrating() != "" {
			t.Fatalf("%v", enc.Overgrown)
		}
		plain := *enc
		plain.Overgrown = nil
		cost, options := step(e)
		if cost != 4*plain.MoveCost() || !strings.Contains(options, "Overgrown plants") {
			t.Fatalf("cost %d against %d: %s", cost, plain.MoveCost(), options)
		}
		// Leaving the plants, as the ruling then says, costs the ordinary step.
		e.plants(40, []any{area(meadow, "Meadow"), area(hedge, "Hedge", rival)}, []any{})
		e.endTurnWith(3)
		if cost, _ := step(e); cost != plain.MoveCost() {
			t.Fatalf("outside: %d", cost)
		}
	})
}

// #1074: enrichment takes eight hours and doubles a crop's harvest for a year,
// once.
func TestIntegrationPlantGrowthEnrichment(t *testing.T) {
	const spell, entry = srd521.PlantGrowthSpell, srd521.PlantGrowthSpell + ":" + srd521.PlantEnrichment
	e := newRangerEnv(t, "Plant Growth enrichment", spell)
	e.unavailable(entry, 3, "ruled food plants")
	wheat, meadow := uuid.New(), uuid.New()
	// Plants with no food crop can be overgrown but not enriched.
	e.plants(40, []any{map[string]any{"id": meadow, "name": "Meadow", "occupants": []any{}}}, []any{})
	e.unavailable(entry, 3, "ruled food plants")
	e.plants(40, []any{}, []any{map[string]any{"id": wheat, "name": "Wheat", "harvest_pounds": 300}})
	enriched := func() []srd521.EnrichedCrop {
		var crops []srd521.EnrichedCrop
		raw := e.scalar(`SELECT coalesce(stats->'srd521_enriched_crops','[]')::text FROM player_characters WHERE id=$1`, e.mira)
		e.must(json.Unmarshal([]byte(raw), &crops))
		return crops
	}
	p := e.prepare(e.spell(entry, 3))
	if !p.Available || len(p.Costs) == 0 || len(enriched()) != 0 {
		t.Fatalf("%+v", p)
	}
	e.setClock(1000)
	req := e.request(e.spell(entry, 3), e.mira)
	first := e.confirm(req)
	r := receiptAs[srd521.CohortCastReceipt](t, first)
	if !sameTurnResult(first, e.confirm(req)) {
		t.Fatal("the retry returned another receipt")
	}
	crops := enriched()
	if r.TimeAfter != 1000+8*3600 || len(crops) != 1 || crops[0].NormalPounds != 300 || crops[0].HarvestPounds != 600 || crops[0].ExpiresAt != r.TimeAfter+365*86400 {
		t.Fatalf("%+v %+v", r, crops)
	}
	// A second casting within the year adds nothing.
	e.refill()
	again := e.cast(entry, 3, e.mira)
	if !strings.Contains(again.Results[0].Outcome, "gains nothing more") || len(enriched()) != 1 || enriched()[0].CastID != crops[0].CastID {
		t.Fatalf("%+v %+v", again, enriched())
	}
	// After the year it gains again, still doubled and no more.
	e.refill()
	e.setClock(crops[0].ExpiresAt)
	e.cast(entry, 3, e.mira)
	if got := enriched(); len(got) != 2 || got[1].HarvestPounds != 600 {
		t.Fatalf("%+v", got)
	}
	// Eight hours can't be spent in a fight.
	e.refill()
	startWaveEncounter(t, e, false)
	if p := e.prepare(e.spell(entry, 3)); p.Available {
		t.Fatalf("in a fight: %+v", p)
	}
}

// #1082: while Speak with Plants lasts, plant Difficult Terrain can be made
// ordinary and ordinary ground with plants Difficult; it all returns after.
func TestIntegrationSpeakWithPlantsTerrain(t *testing.T) {
	const spell = srd521.SpeakWithPlantsSpell
	part, tangle := spell+":"+srd521.PlantsPart, spell+":"+srd521.PlantsTangle
	e := newRangerEnv(t, "Speak with Plants terrain", spell)
	e.unavailable(part, 0, "cast Speak with Plants first")
	rival := startWaveEncounter(t, e, false)
	briars, lawn, far := uuid.New(), uuid.New(), uuid.New()
	e.plants(0, []any{
		map[string]any{"id": briars, "name": "Briars", "occupants": []any{e.mira}, "difficult": true, "in_emanation": true},
		map[string]any{"id": lawn, "name": "Lawn", "occupants": []any{rival}, "in_emanation": true},
		map[string]any{"id": far, "name": "Far hedge", "occupants": []any{}, "difficult": true},
	}, []any{})
	step := func() int {
		e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove})
		enc := e.encounter()
		return enc.MoveCost()
	}
	e.cast(spell, 3, e.mira)
	if got := step(); got != 10 {
		t.Fatalf("briars before: %d", got)
	}
	p := e.prepare(e.spell(part, 0))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != briars || len(p.Costs) != 0 {
		t.Fatalf("part: %+v", p)
	}
	req := e.request(e.spell(part, 0), briars)
	first := e.confirm(req)
	if !sameTurnResult(first, e.confirm(req)) || step() != 5 {
		t.Fatalf("parted: %d", step())
	}
	p = e.prepare(e.spell(tangle, 0))
	if !p.Available || len(p.Targets) != 2 {
		t.Fatalf("tangle: %+v", p)
	}
	e.cast(tangle, 0, lawn)
	if enc := e.encounter(); len(enc.Tangled) != 1 || enc.Tangled[0] != rival || !enc.Difficult(rival) {
		t.Fatalf("tangled: %v", enc.Tangled)
	}
	// Ten minutes later the ground is as it was.
	now := e.scalar(`SELECT stats#>>'{srd521_plant_speech,expires_at}' FROM player_characters WHERE id=$1`, e.mira)
	expires, err := strconv.Atoi(now)
	e.must(err)
	e.setClock(expires)
	e.unavailable(part, 0, "cast Speak with Plants first")
	e.endTurnWith(3)
	if enc := e.encounter(); len(enc.Tangled) != 1 || enc.Tangled[0] != e.mira || step() != 10 {
		t.Fatalf("after: %v %d", enc.Tangled, step())
	}
}
