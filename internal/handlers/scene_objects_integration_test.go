//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// places is the storyteller's call for things of the scene.
func places(objects ...map[string]any) llm.ToolCall {
	list := make([]any, len(objects))
	for i, o := range objects {
		list[i] = o
	}
	return uses(domain.PlaceObjectTool, map[string]any{"objects": list})
}

// aThing is a new thing, with what more says.
func aThing(name, material, size string, fragile bool, feet int, more map[string]any) map[string]any {
	o := map[string]any{"name": name, "made_of": material, "size": size, "fragile": fragile, "distance_feet": feet}
	for k, v := range more {
		o[k] = v
	}
	return o
}

// storyTurn plays a story turn with a scripted storyteller, and returns it with what the
// storyteller was told first.
func (f *featureTable) storyTurn(input string, replies ...llm.Response) (*engine.TurnResult, string) {
	f.t.Helper()
	model := &storyteller{replies: replies}
	e, err := engine.New(testPool, model, config.LLMConfig{}, engine.WithActionDice(f.faces))
	f.must(err)
	result, err := e.ProcessTurn(f.t.Context(), f.campaign, input)
	f.must(err)
	return result, model.systems[0]
}

// things places things in a story turn and returns their IDs by name.
func (f *featureTable) things(objects ...map[string]any) map[string]uuid.UUID {
	f.t.Helper()
	turn, _ := f.storyTurn("I look around.", tells("The room is full of odds and ends.", places(objects...)))
	var out struct {
		Objects []struct {
			ID   uuid.UUID `json:"object_id"`
			Name string    `json:"name"`
		} `json:"objects"`
	}
	if len(turn.AppliedToolCalls) != 1 || json.Unmarshal(turn.AppliedToolCalls[0].Result, &out) != nil || len(out.Objects) != len(objects) {
		f.t.Fatalf("placing: %+v", turn)
	}
	ids := map[string]uuid.UUID{}
	for _, o := range out.Objects {
		ids[o.Name] = o.ID
	}
	return ids
}

// unbroken is how many Hit Points a thing has.
func (f *featureTable) unbroken(id uuid.UUID) int {
	f.t.Helper()
	return f.number(`SELECT (properties->'srd521_object_body'->>'hp')::int FROM npcs WHERE id=$1`, id)
}

func aimsAt(p *game.ActionPreview, id uuid.UUID) bool {
	return slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == id })
}

// The storyteller puts things in a scene, and changes them later.
func TestIntegrationStoryPlacesThings(t *testing.T) {
	f := newStoryFixture(t)
	bottle := aThing("Green Bottle", "glass", "tiny", true, 20, map[string]any{"container": "bottle-glass", "pints": 1.5})
	turn := f.say("I look at the shelf.", tells("A bottle of green glass stands beside a coil of rope.", places(bottle, aThing("Frayed Rope", "rope", "small", true, 5, map[string]any{"flammable": true, "hit_points": "rolled"}))))
	if !slices.Contains(f.model.offered[0], domain.PlaceObjectTool) || !slices.Equal(applied(turn), []string{domain.PlaceObjectTool}) {
		t.Fatalf("placing turn: %+v", turn)
	}
	data, _ := json.Marshal(resultOf(t, turn, domain.PlaceObjectTool)["objects"])
	has(t, string(data), `"name":"Green Bottle"`, `"state":"new"`, `"distance_feet":20`)
	id := func(name string) (id uuid.UUID) {
		t.Helper()
		f.must(testPool.QueryRow(t.Context(), `SELECT id FROM npcs WHERE campaign_id=$1 AND name=$2`, f.campaign, name).Scan(&id))
		return id
	}
	glass, rope := id("Green Bottle"), id("Frayed Rope")

	// The storyteller reads them as things and not as people.
	f.say("I wait.", tells("Dust settles."))
	system := f.model.systems[0]
	has(t, system, "### Things Here", "- Green Bottle (object_id: "+glass.String()+"): glass, tiny, fragile, AC 13, 2 of 2 Hit Points, with 1.5 pints of liquid in it, 20 feet from the character\n", "- Frayed Rope (object_id: "+rope.String()+"): rope, small, fragile, AC 11, ", "5 feet from the character, catches fire easily")
	if strings.Contains(system, "(id: "+glass.String()+")") {
		t.Fatal("a bottle among the people")
	}
	people, err := statedb.New(testPool).ListNPCsByCampaign(t.Context(), dbutil.ToPgtype(f.campaign))
	f.must(err)
	for _, npc := range people {
		if npc.Name == "Green Bottle" || npc.Name == "Frayed Rope" {
			t.Fatalf("%s is among the people", npc.Name)
		}
	}
	if f.place(`SELECT id FROM npcs WHERE id=$1 AND (properties->'srd521_object_body'->>'max_hp')::int BETWEEN 1 AND 6`, rope) != rope {
		t.Fatal("the rope's Hit Points weren't rolled")
	}
	var known int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND $2=ANY(npcs_involved) AND $3=ANY(npcs_involved)`, f.campaign, glass, rope).Scan(&known))
	if known != 1 {
		t.Fatalf("known by %d turns", known)
	}

	// What the bottle can't hold, a second one of that name, and what isn't there are
	// refused, and nothing changes.
	before := campaignSnapshot(t, f.campaign)
	stands := `SELECT count(*)::text||string_agg(properties::text,'' ORDER BY id) FROM npcs WHERE campaign_id=$1`
	read := func() (all string) {
		f.must(testPool.QueryRow(t.Context(), stands, f.campaign).Scan(&all))
		return all
	}
	things := read()
	for _, call := range []llm.ToolCall{
		places(aThing("Blue Bottle", "glass", "tiny", true, 20, map[string]any{"container": "bottle-glass", "pints": 1.6})),
		places(aThing("green bottle", "glass", "tiny", true, 20, nil)),
		places(map[string]any{"object_id": uuid.NewString(), "gone": true}),
		places(map[string]any{"object_id": glass.String(), "pints": 2}),
		places(map[string]any{"object_id": glass.String(), "put_out": true}),
		places(aThing("Red Bottle", "glass", "tiny", true, 20, nil), map[string]any{"object_id": uuid.NewString(), "gone": true}),
		stages(map[string]any{"npc_id": glass.String(), "stat_block": "wolf"}),
	} {
		f.refused(call)
	}
	if read() != things || before == "" {
		t.Fatal("a refused thing was written")
	}

	// It is emptied and picked up, and then it is gone. Its history stays.
	f.say("I drink it.", tells("You drain the bottle.", places(map[string]any{"object_id": glass.String(), "distance_feet": 0, "pints": 0, "worn_or_carried": true, "description": "Empty now."})))
	f.say("I wait.", tells("Dust settles."))
	has(t, f.model.systems[0], "- Green Bottle (object_id: "+glass.String()+"): glass, tiny, fragile, AC 13, 2 of 2 Hit Points, empty, 0 feet from the character, worn or carried\n")
	f.say("I throw it away.", tells("It sinks into the canal.", places(map[string]any{"object_id": glass.String(), "gone": true})))
	f.say("I wait.", tells("Dust settles."))
	if system := f.model.systems[0]; strings.Contains(system, glass.String()) || !strings.Contains(system, rope.String()) {
		t.Fatal("the bottle isn't gone")
	}
	if id("Green Bottle") != glass {
		t.Fatal("the bottle was deleted")
	}
	// The name is free again.
	f.say("I look.", tells("Another bottle stands there.", places(aThing("Green Bottle", "glass", "tiny", true, 10, nil))))
}

// Spells break and light the things of a scene.
func TestIntegrationSpellsBreakPlacedThings(t *testing.T) {
	f := newSorcererTable(t, 5)
	f.entitleCasting([]string{srd521.FireBoltSpell, srd521.ShatterSpell}, nil)
	f.spellRuled(f.target)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	ids := f.things(
		aThing("Glass Bottle", "glass", "tiny", true, 20, nil),
		aThing("Stack of Papers", "paper", "tiny", false, 20, map[string]any{"flammable": true}),
		aThing("Crystal Orb", "crystal", "tiny", true, 20, map[string]any{"magical": true}),
		aThing("Lantern", "glass", "tiny", true, 20, map[string]any{"worn_or_carried": true, "flammable": true}),
		aThing("Oak Door Panel", "wood", "large", false, 20, nil),
		aThing("Distant Lamp", "glass", "tiny", true, 200, nil),
	)
	bottle, papers, orb, lantern, panel := ids["Glass Bottle"], ids["Stack of Papers"], ids["Crystal Orb"], ids["Lantern"], ids["Oak Door Panel"]
	bolt := func() *game.ActionPreview { return f.cast(srd521.FireBoltSpell, 0) }

	// A preview writes nothing, a write that fails leaves the bottle whole, and only one
	// of two casts at the same moment breaks it.
	before := campaignSnapshot(t, f.campaign)
	p := bolt()
	if !p.Available || !aimsAt(p, bottle) || !aimsAt(p, papers) || aimsAt(p, ids["Distant Lamp"]) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("Fire Bolt: %+v", p)
	}
	request := f.request(p, bottle)
	f.rollsBack(request, []int{15, 1, 1}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	request, result := f.races(request, 15, 1, 1)
	f.replays(request, result)
	if out := receiptAs[srd521.CohortCastReceipt](t, result).Results[0].Outcome; !strings.Contains(out, "takes 2 fire damage; it breaks") || f.unbroken(bottle) != 0 {
		t.Fatalf("bottle: %q, %d left", out, f.unbroken(bottle))
	}
	if p = bolt(); aimsAt(p, bottle) {
		t.Fatal("a broken bottle is offered")
	}

	// What catches fire burns, until somebody puts it out. What somebody carries doesn't.
	f.roll(f.request(p, papers), 15, 1, 1)
	f.roll(f.request(bolt(), lantern), 15, 1, 1)
	burning := func(id uuid.UUID) int {
		return f.number(`SELECT (properties ? 'srd521_burning')::int FROM npcs WHERE id=$1`, id)
	}
	if f.unbroken(papers) != 3 || burning(papers) != 1 || burning(lantern) != 0 {
		t.Fatalf("papers: %d left, burning %d, lantern burning %d", f.unbroken(papers), burning(papers), burning(lantern))
	}
	_, system := f.storyTurn("I stamp on the papers.", tells("You put the fire out.", places(map[string]any{"object_id": papers.String(), "put_out": true})))
	has(t, system, "3 of 5 Hit Points, 20 feet from the character, burning")
	if burning(papers) != 0 {
		t.Fatal("the papers still burn")
	}

	// A miss does nothing, and a sturdy door panel takes more than one bolt.
	f.roll(f.request(bolt(), panel), 2)
	f.roll(f.request(bolt(), panel), 15, 10, 10)
	if f.unbroken(panel) != 7 {
		t.Fatalf("panel: %d left", f.unbroken(panel))
	}

	// A magic item takes half damage, but a Potion doesn't.
	if f.unbroken(orb) != 2 {
		t.Fatal("the orb was damaged")
	}
	hits := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(bolt(), orb), 15, 1, 2)).Results[0].Outcome
	if !strings.Contains(hits, "takes 3 fire damage; its Resistance as a magic item lowers that to 1; it is damaged") || f.unbroken(orb) != 1 {
		t.Fatalf("orb: %q, %d left", hits, f.unbroken(orb))
	}
	potion := f.things(aThing("Blue Potion", "glass", "tiny", true, 20, map[string]any{"potion_or_scroll": true}))["Blue Potion"]
	f.roll(f.request(bolt(), potion), 15, 1, 1)
	if f.unbroken(potion) != 0 {
		t.Fatalf("potion: %d left", f.unbroken(potion))
	}
}

// The beams of one Eldritch Blast can hit the same thing, and one is enough to break it.
func TestIntegrationBeamsBreakAPlacedThing(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{}, "eldritch-blast", "chill-touch", "hex")
	bottle := f.things(aThing("Glass Bottle", "glass", "tiny", true, 20, nil))["Glass Bottle"]
	p := f.cast("eldritch-blast", 0)
	if !aimsAt(p, bottle) {
		t.Fatalf("Eldritch Blast: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{bottle, bottle}
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(request, 15, 3, 15, 3))
	if len(r.Results) != 2 || !strings.Contains(r.Results[0].Outcome, "takes 3 force damage; it breaks") || !strings.Contains(r.Results[1].Outcome, "is broken already") || f.unbroken(bottle) != 0 {
		t.Fatalf("beams: %+v", r.Results)
	}
	_, system := f.storyTurn("I step over the shards.", tells("Glass crunches."))
	if strings.Contains(system, "### Things Here") {
		t.Fatal("the storyteller still reads of a whole bottle")
	}
}

// Areas reach every thing in them in a fight too, but spare what is magical, worn or
// carried where the spell says so.
func TestIntegrationAreasBreakPlacedThings(t *testing.T) {
	s := travelTable(t, "wizard", srd521.ShatterSpell, srd521.ChainLightningSpell, srd521.FireballSpell)
	ids := s.things(
		aThing("Glass Bottle", "glass", "tiny", true, 60, nil),
		aThing("Oak Barrel", "wood", "medium", false, 60, map[string]any{"container": "barrel", "pints": 40, "flammable": true}),
		aThing("Crystal Orb", "crystal", "tiny", true, 60, map[string]any{"magical": true}),
		aThing("Lantern", "glass", "tiny", true, 60, map[string]any{"worn_or_carried": true}),
		aThing("Straw", "cloth", "large", false, 60, map[string]any{"flammable": true}),
	)
	for name, id := range ids {
		s.names[name] = id
	}
	s.against(60, map[string]string{"Bram": "brown-bear"})
	s.sturdy("Bram")
	left := func() (out []int) {
		for _, name := range []string{"Glass Bottle", "Oak Barrel", "Crystal Orb", "Lantern", "Straw"} {
			out = append(out, s.unbroken(ids[name]))
		}
		return out
	}
	// Three dice show 2, and Empowered Evocation adds 3.
	told := outcomes(s.trip(srd521.ShatterSpell, 2, game.SceneAnswers{"inside": {"Bram"}, "objects": {ids["Glass Bottle"].String(), ids["Oak Barrel"].String(), ids["Crystal Orb"].String(), ids["Lantern"].String()}}, 2, 2, 2, 10))
	has(t, told, "Glass Bottle: ", "it breaks", "Oak Barrel: ", "it is damaged")
	if got := left(); got[0] != 0 || got[1] != 9 || got[2] != 2 || got[3] != 2 || got[4] != 27 {
		t.Fatalf("Shatter: %v left; %s", got, told)
	}
	s.passesTurn()
	told = outcomes(s.trip(srd521.FireballSpell, 3, game.SceneAnswers{"inside": {"Bram"}, "objects": {ids["Straw"].String()}}, append(slices.Repeat([]int{2}, 8), 10)...))
	has(t, told, "Straw: starts burning")
	if !s.burns("Straw") {
		t.Fatal("the straw doesn't burn")
	}
	s.passesTurn()
	p := s.previewIntent(castIntent(srd521.ChainLightningSpell, 6))
	if !aimsAt(p, ids["Oak Barrel"]) || aimsAt(p, ids["Glass Bottle"]) {
		t.Fatalf("Chain Lightning: %+v", p)
	}
}

// Water halves Fire damage to a thing, and keeps it from burning.
func TestIntegrationThingsUnderwater(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.FireBoltSpell)
	sail := s.things(aThing("Torn Sail", "cloth", "large", false, 30, map[string]any{"flammable": true}))["Torn Sail"]
	s.names["Torn Sail"] = sail
	s.meets("Rusk")
	s.sinks(srd521.CalmWater, 30, map[string]string{"Rusk": "ogre"})
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	told := s.confirm(s.request(s.previewIntent(castIntent(srd521.FireBoltSpell, 0)), sail), 7).Narrative
	if s.burns("Torn Sail") {
		t.Fatalf("it burns: %s", told)
	}
	has(t, told, "takes 43 fire damage; the water around it lowers that to 21; it is damaged; it does not start burning")
	if s.unbroken(sail) != 6 {
		t.Fatalf("%d left: %s", s.unbroken(sail), told)
	}
}

// The service takes the dice of the turn, and only a character at a place has things.
func TestIntegrationThingsNeedAPlace(t *testing.T) {
	f := newStoryFixture(t)
	feet := 10
	vase := []tools.PlacedObject{{Name: "Vase", MadeOf: "glass", Size: "tiny", Fragile: true, Rolled: true, DistanceFeet: &feet}}
	service := game.NewStoryService(testPool)
	_, err := service.PlaceObjects(t.Context(), f.campaign, f.actor, vase, &fallFaces{faces: []int{4}})
	f.must(err)
	var hp int
	f.must(testPool.QueryRow(t.Context(), `SELECT (properties->'srd521_object_body'->>'hp')::int FROM npcs WHERE campaign_id=$1 AND name='Vase'`, f.campaign).Scan(&hp))
	if hp != 4 {
		t.Fatalf("rolled %d", hp)
	}
	_, err = testPool.Exec(t.Context(), `UPDATE player_characters SET current_location_id=NULL WHERE id=$1`, f.actor)
	f.must(err)
	vase[0].Name = "Jug"
	if _, err := service.PlaceObjects(t.Context(), f.campaign, f.actor, vase, &fallFaces{faces: []int{4}}); err == nil || !strings.Contains(err.Error(), "at no known place") {
		t.Fatalf("nowhere: %v", err)
	}
}
