//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	gust     = srd521.GustOfWindSpell
	gustTurn = gust + ":" + srd521.GustTurn
)

// blows casts Gust of Wind along a Line with these creatures and this many protected
// flames in it.
func (s sceneTable) blows(flames string, inside []string, faces ...int) string {
	s.t.Helper()
	return outcomes(s.trip(gust, 2, game.SceneAnswers{"inside": inside, "protected_flames": {flames}}, faces...))
}

// far names how far these creatures of the fight are from the caster.
func (s sceneTable) far(want map[string]int) {
	s.t.Helper()
	for name, feet := range want {
		if got := s.feet(name); got != feet {
			s.t.Errorf("%s is %d feet away, not %d", name, got, feet)
		}
	}
}

// The wind pushes whoever fails the Strength save, at the cast and at the end of a turn
// in the Line, and slows whoever comes closer (#1061).
func TestIntegrationGustOfWind(t *testing.T) {
	s := travelTable(t, "wizard", gust)
	s.meets("Rex", "Ulf")
	s.against(20, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear", "Ulf": "brown-bear"})
	told := s.blows("3", []string{"Bram", "Rex"}, 50, 51, 100, 1, 20)
	has(t, told, "blasts from you while you concentrate; it disperses gas and vapor and puts out candles and other unprotected flames; ruled in it: Bram, Rex; protected flames that go out: 1 of 3 (d100: 50 51 100; 50 or less)",
		"Bram: fails the Strength save and is pushed 15 feet away from you: the distance is now 35 feet", "Rex: succeeds on the Strength save and stands firm")
	s.far(map[string]int{"Bram": 35, "Rex": 20, "Ulf": 20})
	// A bear with a Speed of 40 feet comes 20 feet closer against the wind. Ulf is outside
	// the Line and isn't slowed or pushed.
	told = s.passesTurn()
	has(t, told, "Bram moved 20 feet closer; target distance is now 15 feet.", "Rex moved 15 feet closer; target distance is now 5 feet.", "Ulf moved 15 feet closer; target distance is now 5 feet.",
		"Bram fails the Strength save against Gust of Wind (turn-end). It is pushed 15 feet away from you: the distance is now 30 feet.", "Rex fails the Strength save against Gust of Wind (turn-end). It is pushed 15 feet away from you: the distance is now 20 feet.")
	s.far(map[string]int{"Bram": 30, "Rex": 20, "Ulf": 5})
	if strings.Contains(told, "Ulf fails") {
		t.Fatal(told)
	}
	// Whoever saves stands firm at the end of its turn too, and one that the wind can't push
	// off is slowed all the same.
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 102); return nil })
	told = s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 20).Narrative
	has(t, told, "Bram moved 20 feet closer; target distance is now 10 feet.", "Bram succeeds on the Strength save against Gust of Wind (turn-end). It stands firm.")
	s.far(map[string]int{"Bram": 10, "Rex": 5, "Ulf": 5})
}

// Sculpt Spells keeps a creature in the Line where it is, at the cast and on later turns,
// but it still walks against the wind.
func TestIntegrationGustOfWindIsSculpted(t *testing.T) {
	s := travelTable(t, "wizard", gust)
	s.meets("Rex")
	s.against(40, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	told := outcomes(s.trip(gust+"+sculpt-spells="+s.names["Rex"].String(), 2, game.SceneAnswers{"inside": {"Bram", "Rex"}, "protected_flames": {"0"}}, 1))
	has(t, told, "Bram: fails the Strength save and is pushed 15 feet away from you: the distance is now 55 feet", "Rex: succeeds on the Strength save (Sculpt Spells) and stands firm")
	told = s.passesTurn()
	has(t, told, "Rex moved 20 feet closer; target distance is now 20 feet.", "Bram fails the Strength save against Gust of Wind (turn-end).")
	if strings.Contains(told, "Rex fails") || strings.Contains(told, "Rex succeeds") {
		t.Fatal(told)
	}
	s.far(map[string]int{"Bram": 50, "Rex": 20})
}

// A Bonus Action on a later turn turns the wind to whoever the storyteller says stands in
// its way then (#1061).
func TestIntegrationGustOfWindTurns(t *testing.T) {
	s := travelTable(t, "wizard", gust)
	s.meets("Rex")
	s.against(40, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.blows("0", []string{"Bram"}, 1)
	s.refused(castIntent(gustTurn, 0), "not on the turn you cast the spell")
	s.passesTurn()
	s.refused(castIntent(gustTurn, 0), "The GM has to say who stands in the Line")
	form := s.shown(castIntent(gustTurn, 0)).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"inside": {"Rex"}, "protected_flames": {"21"}}, "20")
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Rex"}, "protected_flames": {"1"}}))
	members := func(want string) {
		t.Helper()
		zone := s.encounter().Zone
		if zone == nil || len(zone.Members) != 1 || zone.Members[0] != s.names[want] {
			t.Fatalf("the wind blows at %+v, not at %s", zone, want)
		}
	}
	// The answer alone turns nothing.
	members("Bram")
	p := s.previewIntent(castIntent(gustTurn, 0))
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || !strings.Contains(strings.Join(p.Options, " "), "In the Line: Rex.") {
		t.Fatalf("%+v", p)
	}
	feet := s.feet("Rex")
	has(t, outcomes(s.trip(gustTurn, 0, nil, 7)), "the wind turns and blows along another Line from you", "ruled in it: Rex; protected flames that go out: 1 of 1 (d100: 7; 50 or less)")
	members("Rex")
	if e := s.encounter(); e.Budget.BonusAction || !e.Budget.Action || s.feet("Rex") != feet {
		t.Fatalf("%+v with Rex %d feet away, not %d", e.Budget, s.feet("Rex"), feet)
	}
	if again := s.shown(castIntent(gustTurn, 0)); again.Available {
		t.Fatal("it turns twice in a turn")
	}
	told := s.passesTurn()
	has(t, told, "Rex fails the Strength save against Gust of Wind (turn-end).")
	if strings.Contains(told, "Bram fails") {
		t.Fatal(told)
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	s.refused(castIntent(gustTurn, 0), "no live Gust of Wind")
}

// Outside a fight the push is told, and a burning thing in the Line goes out.
func TestIntegrationGustOfWindOutsideAFight(t *testing.T) {
	s := travelTable(t, "wizard", gust)
	s.near(20, "Bram")
	torch := s.flammable("Torch")
	s.flammable("Crate")
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$2],'"lit"') WHERE id=$1`, torch, game.BurningKey)
	form := s.shown(castIntent(gust, 2)).SceneForm
	for _, f := range form.Fields {
		if f.ID == "objects" && (len(f.Options) != 1 || f.Options[0].ID != torch.String()) {
			t.Fatalf("the wind can put out %+v", f.Options)
		}
	}
	told := outcomes(s.trip(gust, 2, game.SceneAnswers{"inside": {"Bram"}, "objects": {torch.String()}, "protected_flames": {"0"}}, 1))
	has(t, told, "Bram: fails the Strength save and is pushed 15 feet away from you", "Torch: stops burning")
	if strings.Contains(told, "the distance is now") || s.burns("Torch") {
		t.Fatal(told)
	}
	// In a fight that starts later they can turn it at once.
	s.enlists(30, "Bram")
	s.refused(castIntent(gustTurn, 0), "The GM has to say who stands in the Line")
	if zone := s.encounter().Zone; zone == nil || zone.Spell != gust {
		t.Fatalf("no wind in the fight: %+v", zone)
	}
}

// Thunderwave pushes each foe that fails its save, and its new distance counts.
func TestIntegrationThunderwavePushesInAFight(t *testing.T) {
	s := travelTable(t, "wizard", srd521.ThunderwaveSpell)
	s.meets("Rex")
	s.against(10, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	told := outcomes(s.trip(srd521.ThunderwaveSpell, 1, game.SceneAnswers{"inside": {"Bram", "Rex"}}, 1, 1, 1, 20))
	has(t, told, "Bram: fails the Constitution save: takes 5 thunder damage; it is pushed 10 feet away from you: the distance is now 20 feet")
	if strings.Count(told, "is pushed") != 1 {
		t.Fatal(told)
	}
	s.far(map[string]int{"Bram": 20, "Rex": 10})
}
