//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	beadBursts  = srd521.DelayedBlastSpell + ":" + srd521.BeadExplode
	beadTouched = srd521.DelayedBlastSpell + ":" + srd521.BeadTouch
)

// stands has the storyteller say who is where in a live area.
func (s sceneTable) stands(spell string, slot int, values game.SceneAnswers) {
	s.t.Helper()
	form := s.live()[game.SceneSubject{Spell: spell, SlotLevel: slot}]
	if form == nil {
		s.t.Fatalf("%s has no live form: %+v", spell, s.live())
	}
	s.must(s.answer(form, values))
}

// flammable puts an object that burns 20 feet from the caster.
func (s sceneTable) flammable(name string) uuid.UUID {
	s.t.Helper()
	id := uuid.New()
	s.exec(`INSERT INTO npcs(id,campaign_id,name,hp,location_id,properties) VALUES($1,$2,$3,1,$4,$5)`, id, s.campaign, name, s.location(), []byte(s.encode(map[string]any{"srd521_object": map[string]any{
		"profile": "object-v1", "actor_ids": []uuid.UUID{s.actor}, "location_id": s.location(), "hidden": false, "distance_feet": 20, "line_of_sight": true, "cover": "none", "armor_class": 10, "flammable": true, "attended": false}})))
	s.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1::uuid,COALESCE(MAX(turn_number),0)+1,'Look','game_action','It stands there.',ARRAY[$2::uuid] FROM session_logs WHERE campaign_id=$1`, s.campaign, id)
	s.names[name] = id
	return id
}

func (s sceneTable) burns(name string) bool {
	return s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ? $2`, s.names[name], game.BurningKey) == 1
}

// A conjured spirit seizes whoever starts its turn beside it or enters its space,
// one creature at a time, and holds it until it breaks free.
func TestIntegrationConjureElementalSeizes(t *testing.T) {
	s := travelTable(t, "druid", srd521.ConjureElementalSpell)
	s.meets("Rex")
	s.against(20, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	fire := srd521.ConjureElementalSpell + ":elemental-fire"
	s.refused(castIntent(fire, 6), "")
	form := s.shown(castIntent(fire, 6)).SceneForm
	if form.Title != "Where the spirit appears" || len(form.Fields) != 1 {
		t.Fatalf("form %+v", form)
	}
	has(t, outcomes(s.trip(fire, 6, game.SceneAnswers{"near": {"Rex"}})), "a Large spirit that deals fire damage appears", "9d8 damage and Restrained on a failure")

	// Rex starts its turn beside the spirit, and can't leave it. Bram comes on.
	ones := func(n int, more ...int) []int { return append(slices.Repeat([]int{1}, n), more...) }
	told := s.ends(ones(1+9, 1, 1)...)
	has(t, told, "Rex fails the Dexterity save against the elemental spirit. It takes 9 fire damage. The spirit holds it: it is Restrained")
	if held := s.encounter().Seized(); held != s.names["Rex"] || s.feet("Rex") != 20 {
		t.Fatalf("the spirit holds %s, %d feet away: %s", held, s.feet("Rex"), told)
	}
	// While it holds Rex, Bram can walk through its space.
	s.stands(srd521.ConjureElementalSpell, 6, game.SceneAnswers{"inside": {"Bram"}, "near": {"Rex"}})
	told = s.ends(ones(2+5, 1, 1)...)
	has(t, told, "Rex fails the Dexterity save against the elemental spirit (Restrained gives Disadvantage). It takes 5 fire damage.")
	if strings.Contains(told, "Bram fails") {
		t.Fatalf("it seized a second creature: %s", told)
	}
	// Rex breaks free, and the spirit seizes Bram, who is still in its space.
	told = s.ends(append([]int{20, 20, 1, 1}, ones(1+9, 1, 1, 1, 1)...)...)
	has(t, told, "Rex succeeds on the Dexterity save against the elemental spirit", "It breaks free", "Bram fails the Dexterity save")
	if held := s.encounter().Seized(); held != s.names["Bram"] || s.feet("Rex") != 5 {
		t.Fatalf("the spirit holds %s, and Rex is %d feet away: %s", held, s.feet("Rex"), told)
	}
	// Its caster can spare a creature, and ending the spell frees whoever it holds.
	spare := s.previewIntent(castIntent(srd521.ConjureElementalSpell+":"+srd521.ConjuredSpare, 0))
	if len(spare.Targets) != 2 {
		t.Fatalf("spares %+v", spare)
	}
	has(t, s.goes(srd521.ConjureElementalSpell+":"+srd521.ConjuredSpare, "Rex"), "forces no save from it")
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if e := s.encounter(); e.Zone != nil || slices.ContainsFunc(e.Actors, func(a combat.EncounterActor) bool { return a.Has(srd521.ConditionRestrained) }) {
		t.Fatalf("somebody is still held: %+v", e.Actors)
	}
}

// A bead grows with each of its caster's turns and explodes when the caster ends the
// spell.
func TestIntegrationDelayedBlastFireballInAFight(t *testing.T) {
	s := travelTable(t, "wizard", srd521.DelayedBlastSpell, srd521.WebSpell)
	s.flammable("Haystack")
	s.against(40, map[string]string{"Bram": "wight"})
	bram := s.names["Bram"]
	hp := s.hp(bram)
	has(t, outcomes(s.trip(srd521.DelayedBlastSpell, 8, game.SceneAnswers{"inside": {"Bram"}, "objects": {"Haystack"}})), "a glowing bead hangs at the ruled point", "13d6 damage so far", "Bram")
	if s.hp(bram) != hp || s.burns("Haystack") || s.concentrationOf() == nil {
		t.Fatalf("the bead already did something: %d of %d", s.hp(bram), hp)
	}
	s.refused(castIntent(srd521.WebSpell, 2), "Make it explode first")
	s.refused(game.ActionIntent{Kind: srd521.EndConcentration}, "Make it explode first")
	told := s.passesTurn()
	if z := s.encounter().Zone; z == nil || z.Grown != 1 {
		t.Fatalf("the bead grew to %+v: %s", z, told)
	}
	before := s.hp(bram)
	burst := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(castIntent(beadBursts, 0)), s.actor), append(slices.Repeat([]int{1}, 14), 1)...)))
	has(t, burst, "the bead explodes: 14d6 fire damage, 17 in all", "fails the Dexterity save: takes 17 fire damage", "starts burning")
	if s.hp(bram) != before-17 || !s.burns("Haystack") || s.concentrationOf() != nil || s.encounter().Zone != nil || s.encounter().Bead != nil {
		t.Fatalf("Bram went from %d to %d: %+v", before, s.hp(bram), s.encounter())
	}
}

// A bead whose time runs out in a fight explodes there, and still spares whom
// Sculpt Spells protected at the cast.
func TestIntegrationDelayedBlastFireballRunsOut(t *testing.T) {
	s := travelTable(t, "wizard", srd521.DelayedBlastSpell)
	s.meets("Rex")
	s.flammable("Haystack")
	s.against(40, map[string]string{"Bram": "wight", "Rex": "wight"})
	bram, rex := s.names["Bram"], s.names["Rex"]
	s.trip(srd521.DelayedBlastSpell+"+sculpt-spells="+rex.String(), 7, game.SceneAnswers{"inside": {"Bram", "Rex"}, "objects": {"Haystack"}})
	safe, before := s.hp(rex), 0
	var told string
	for turns := 0; s.encounter().Zone != nil; turns++ {
		if turns > 10 {
			t.Fatalf("the bead still hangs there after %d turns: %s", turns, told)
		}
		before = s.hp(bram)
		told = s.passesTurn()
	}
	has(t, told, "Delayed Blast Fireball ends, and its bead explodes: 22d6 fire damage, 135 in all.", "Bram fails the Dexterity save: takes 135 fire damage", "Rex succeeds on the Dexterity save (Sculpt Spells): no damage", "Haystack starts burning")
	if strings.Count(told, "bead explode") != 1 || s.hp(bram) != max(0, before-135) || s.hp(rex) != safe || !s.burns("Haystack") || s.concentrationOf() != nil || s.encounter().Bead != nil {
		t.Fatalf("Bram went from %d to %d and Rex from %d to %d: %s", before, s.hp(bram), safe, s.hp(rex), told)
	}
}

// A caster who loses Concentration sets the bead off, and can be caught in it.
func TestIntegrationDelayedBlastFireballIsLost(t *testing.T) {
	s := travelTable(t, "wizard", srd521.DelayedBlastSpell)
	s.against(40, map[string]string{"Bram": "wight"})
	s.trip(srd521.DelayedBlastSpell, 7, game.SceneAnswers{"inside": {"Bram", "me"}})
	s.ends(19, 1, 1)
	told := s.featureTable.act(combat.EncounterDecline, "", uuid.Nil, slices.Repeat([]int{1}, 18)...).Narrative
	has(t, told, "Concentration lost after damage", "Delayed Blast Fireball ends, and its bead explodes: 13d6 fire damage, 16 in all", "Bram fails the Dexterity save: takes 16 fire damage. ", "fails the Dexterity save: takes 16 fire damage. Dropped to 0 HP")
	if s.concentrationOf() != nil || s.encounter().Zone != nil || s.characterHP("me") != 0 {
		t.Fatalf("after the explosion: %+v", s.encounter())
	}
}

// A creature that touches the bead can carry it off or set it off.
func TestIntegrationDelayedBlastFireballIsTouched(t *testing.T) {
	s := travelTable(t, "wizard", srd521.DelayedBlastSpell)
	s.flammable("Haystack")
	bram := s.names["Bram"]
	cast := func() {
		t.Helper()
		s.trip(srd521.DelayedBlastSpell, 7, game.SceneAnswers{"inside": {}, "objects": {}})
	}
	touch := func(answers game.SceneAnswers, faces ...int) string {
		t.Helper()
		return outcomes(s.trip(beadTouched, 0, answers, faces...))
	}
	s.refused(castIntent(beadTouched, 0), "You have no live bead")
	// Outside a fight, who is here comes before who is in the area.
	form := s.shown(castIntent(srd521.DelayedBlastSpell, 7)).SceneForm
	if form == nil || form.Title != "Who is with you" {
		t.Fatalf("the first question: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"here": {"Ash", "Bram"}, "distance_feet": {"30"}, s.block("Bram"): {"Wight"}}))
	cast()
	s.refused(castIntent(beadTouched, 0), "Say who touches the bead")
	safe := s.characterHP("Ash")
	has(t, touch(game.SceneAnswers{"toucher": {"Ash"}, "then": {"leaves"}, "inside": {}, "objects": {}}, 20), "Ash: touches the bead and succeeds on the Dexterity save", "the bead stays where it is")
	has(t, touch(game.SceneAnswers{"toucher": {"Ash"}, "then": {"throws"}, "hits": {"no"}, "inside": {}, "objects": {}, "landing": {"Bram"}, "landing_objects": {"Haystack"}}, 20), "then throws it: the bead comes to rest without exploding", "Bram")
	if s.concentrationOf() == nil || s.characterHP("Ash") != safe || s.burns("Haystack") {
		t.Fatal("the bead exploded")
	}
	// It now hangs beside Bram, who fumbles it.
	form = s.live()[game.SceneSubject{Spell: srd521.DelayedBlastSpell, SlotLevel: 7}]
	if form == nil || !slices.Equal(form.Fields[0].Value, []string{bram.String()}) {
		t.Fatalf("around the bead: %+v", form)
	}
	before := s.hp(bram)
	told := touch(game.SceneAnswers{"toucher": {"Bram"}, "then": {"leaves"}, "inside": {}, "objects": {"Haystack"}}, append([]int{1}, append(slices.Repeat([]int{1}, 12), 1)...)...)
	has(t, told, "Bram: touches the bead and fails the Dexterity save: the bead explodes", "12d6 fire damage", "Bram: fails the Dexterity save: takes")
	if s.concentrationOf() != nil || s.hp(bram) >= before || !s.burns("Haystack") {
		t.Fatalf("Bram went from %d to %d: %s", before, s.hp(bram), told)
	}
	s.refused(castIntent(beadTouched, 0), "You have no live bead")

	// Thrown at somebody, it explodes where it lands.
	s.exec(`UPDATE npcs SET hp=40 WHERE id=$1`, bram)
	cast()
	told = touch(game.SceneAnswers{"toucher": {"Ash"}, "then": {"throws"}, "hits": {"yes"}, "inside": {}, "objects": {}, "landing": {"Bram"}, "landing_objects": {}}, append([]int{20}, append(slices.Repeat([]int{1}, 12), 1)...)...)
	has(t, told, "the bead strikes something and explodes there", "the thrown bead explodes: 12d6 fire damage, 15 in all", "Bram: fails the Dexterity save: takes 15 fire damage")
	if s.concentrationOf() != nil || s.hp(bram) != 25 || s.characterHP("Ash") != safe {
		t.Fatalf("Bram has %d and Ash %d: %s", s.hp(bram), s.characterHP("Ash"), told)
	}
}
