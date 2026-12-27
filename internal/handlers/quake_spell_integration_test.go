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
	"github.com/jackc/pgx/v5"
)

const earthquake = srd521.EarthquakeSpell

// shakes casts Earthquake with these answers. What they leave out isn't there.
func (s sceneTable) shakes(answers game.SceneAnswers, faces ...int) string {
	s.t.Helper()
	all := game.SceneAnswers{"fissures": {"no"}, "structures": {}}
	for field, value := range answers {
		all[field] = value
	}
	return outcomes(s.trip(earthquake, 8, all, faces...))
}

// building is the answer that names one structure.
func building(what, hp, height string, near ...string) game.SceneAnswers {
	return game.SceneAnswers{"structures": {"1"}, "what_1": {what}, "hp_1": {hp}, "height_1": {height}, "near_1": near}
}

// The ground throws down whoever fails a Dexterity save as the spell is cast and at the
// end of each of the caster's turns, and it is Difficult Terrain (#1304).
func TestIntegrationEarthquakeShakes(t *testing.T) {
	s := travelTable(t, "druid", earthquake)
	s.meets("Rex", "Ulf")
	s.against(60, map[string]string{"Bram": "zombie", "Rex": "zombie", "Ulf": "zombie"})
	s.refused(castIntent(earthquake, 8), "needs a ruled circle")
	has(t, s.shakes(game.SceneAnswers{"inside": {"Bram", "Rex"}}, 1, 20), "an intense tremor rips through the ruled 100-foot-radius circle of ground, Difficult Terrain while you concentrate",
		"ruled in it: Bram, Rex", "Bram: fails the Dexterity save and falls Prone", "Rex: succeeds on the Dexterity save and keeps its footing")
	lies := func(want ...string) {
		t.Helper()
		for _, name := range []string{"Bram", "Rex", "Ulf", "me"} {
			if got := s.actor2(s.names[name]).IsProne(); got != slices.Contains(want, name) {
				t.Errorf("%s lies on the ground: %t", name, got)
			}
		}
	}
	lies("Bram")
	// Nothing happens at the start of anyone's turn, nor at the end of the zombies' turns.
	told := s.ends(1, 20)
	has(t, told, "Your Earthquake shakes the ground. Bram fails the Dexterity save and stays Prone. Rex succeeds on the Dexterity save and keeps its footing.")
	s.far(map[string]int{"Bram": 55, "Rex": 50, "Ulf": 40})
	// The caster is on the ground too. The spell ends when they fall.
	s.stands(earthquake, 8, game.SceneAnswers{"inside": {"Rex", "me"}, "structures": {}})
	told = s.ends(1, 1)
	has(t, told, "Rex fails the Dexterity save and falls Prone. New Druid fails the Dexterity save and falls Prone and loses its Concentration.")
	// What the tremor does is told before the turns that follow it.
	if tremor, stands := strings.Index(told, "Your Earthquake shakes"), strings.Index(told, "Rex stands up from Prone."); tremor < 0 || stands < tremor {
		t.Fatal(told)
	}
	lies("me")
	if s.encounter().Zone != nil || s.concentrationOf() != nil {
		t.Fatalf("the ground still shakes: %+v", s.encounter().Zone)
	}
	if told = s.passesTurn(); strings.Contains(told, "Earthquake") {
		t.Fatal(told)
	}
}

// The caster falls as the spell begins, and nothing is left of it.
func TestIntegrationEarthquakeUnderItsCaster(t *testing.T) {
	s := travelTable(t, "druid", earthquake)
	s.against(60, map[string]string{"Bram": "zombie"})
	has(t, s.shakes(game.SceneAnswers{"inside": {"me", "Bram"}, "fissures": {"yes"}, "under": {"Bram"}}, 1, 1), "Bram: fails the Dexterity save and falls Prone", "New Druid: fails the Dexterity save and falls Prone and loses its Concentration")
	if s.encounter().Zone != nil || s.concentrationOf() != nil {
		t.Fatalf("the ground still shakes: %+v", s.encounter().Zone)
	}
	if told := s.ends(); strings.Contains(told, "fissure") || strings.Contains(told, "Earthquake") {
		t.Fatal(told)
	}
}

// 1d6 fissures open at the end of the turn on which the spell is cast, and never again
// (#1305). Whoever falls in is out of reach until it has climbed out.
func TestIntegrationEarthquakeFissures(t *testing.T) {
	s := travelTable(t, "druid", earthquake, srd521.StarryWispSpell)
	s.meets("Rex", "Ulf")
	s.against(60, map[string]string{"Bram": "zombie", "Rex": "zombie", "Ulf": "zombie"})
	inside := []string{"Bram", "Rex", "Ulf"}
	form := s.shown(castIntent(earthquake, 8)).SceneForm
	for _, f := range form.Fields {
		if f.ID == "under" && (len(f.Options) != 3 || !f.Player) {
			t.Fatalf("a fissure can open under %+v", f.Options)
		}
	}
	told := s.shakes(game.SceneAnswers{"inside": inside, "fissures": {"yes"}, "under": {"Rex", "Bram", "Ulf"}}, 20, 20, 20)
	if strings.Contains(told, "fissure") {
		t.Fatal(told)
	}
	hp := s.hp(s.names["Rex"])
	told = s.ends(append([]int{20, 20, 20, 2, 7, 3, 1}, append(falls(7), 20)...)...)
	has(t, told, "Earthquake 2 fissures open from edge to edge of the area, 10 feet wide and 70, 30 feet deep.", "Rex fails the Dexterity save and falls 70 feet into a fissure and takes 7 Bludgeoning damage, landing Prone.", "Bram succeeds on the Dexterity save and moves with the edge of a fissure.")
	if rex := s.actor2(s.names["Rex"]); rex.HP != hp-7 || !s.encounter().Swallowed(rex.ID) {
		t.Fatalf("%+v", rex)
	}
	// On its turn it stands up and climbs, with its action too: a Speed of 20 takes it 15 feet.
	has(t, told, "Rex climbs 15 feet and is still 55 feet down in the fissure.")
	targets := s.previewIntent(castIntent(srd521.StarryWispSpell, 0)).Targets
	if len(targets) != 2 || slices.ContainsFunc(targets, func(a game.ActionTarget) bool { return a.ID == s.names["Rex"] }) {
		t.Fatalf("in reach: %+v", targets)
	}
	// The ground shakes down there too, and no other fissure opens.
	for _, want := range []string{"Rex climbs 20 feet and is still 35 feet down", "Rex climbs 20 feet and is still 15 feet down", "Rex climbs 15 feet, out of the fissure."} {
		told = s.ends(20, 20, 20)
		has(t, told, want, "Rex succeeds on the Dexterity save and keeps its footing.")
		if strings.Contains(told, "open from edge") {
			t.Fatal(told)
		}
	}
	if s.encounter().Swallowed(s.names["Rex"]) || s.feet("Rex") != 60 {
		t.Fatalf("Rex is %d feet away: %+v", s.feet("Rex"), s.actor2(s.names["Rex"]))
	}
}

// A structure takes 50 damage from each tremor. When it collapses it falls on whoever is
// within half its height, and buries whoever fails the save (#1306).
func TestIntegrationEarthquakeBringsDownABuilding(t *testing.T) {
	s := travelTable(t, "druid", earthquake)
	s.meets("Rex", "Ulf")
	s.against(80, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear", "Ulf": "brown-bear"})
	answers := building("old mill", "100", "40", "Bram", "Rex")
	answers["inside"] = []string{"Rex", "Ulf"}
	form := s.shown(castIntent(earthquake, 8)).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"inside": {}, "fissures": {"no"}, "structures": {"1"}, "what_1": {"old mill"}, "hp_1": {"2001"}, "height_1": {"40"}, "near_1": {}}, "2000")
	has(t, s.shakes(answers, 20, 20), "Old mill: takes 50 Bludgeoning damage and has 50 Hit Points left")
	hp := s.hp(s.names["Bram"])
	told := s.ends(append(append([]int{20, 20}, falls(12)...), 1, 20, 16)...)
	has(t, told, "Old mill takes 50 Bludgeoning damage and collapses: 12 Bludgeoning damage to whoever is within 20 feet of it, or half on a successful save.",
		"Bram fails the Dexterity save and takes 12 Bludgeoning damage, falls Prone and is buried in the rubble, Restrained until it makes a DC 20 Strength (Athletics) check as an action.",
		"Rex succeeds on the Dexterity save and takes 6 Bludgeoning damage.", "Bram takes its action to dig itself out of the rubble with a Strength (Athletics) check and fails.")
	if s.hp(s.names["Bram"]) != hp-12 || s.hp(s.names["Rex"]) != hp-6 || s.hp(s.names["Ulf"]) != hp || !s.actor2(s.names["Bram"]).IsProne() || s.actor2(s.names["Rex"]).IsProne() || s.feet("Bram") != 80 || s.feet("Rex") != 60 {
		t.Fatalf("Bram: %+v", s.actor2(s.names["Bram"]))
	}
	// Nothing is left to collapse.
	told = s.ends(20, 20, 17)
	has(t, told, "Bram takes its action and digs itself out of the rubble with a Strength (Athletics) check.")
	if strings.Contains(told, "ill takes") || s.actor2(s.names["Bram"]).Has(srd521.ConditionRestrained) {
		t.Fatal(told)
	}
}

// The rubble can bury the caster, who digs with Strength (Athletics) and nothing else.
func TestIntegrationEarthquakeBuriesTheCaster(t *testing.T) {
	s := travelTable(t, "druid", earthquake)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,strength}','14') WHERE id=$1`, s.actor)
	s.against(80, map[string]string{"Bram": "zombie"})
	s.exec(`UPDATE player_characters SET hp=60 WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 60); return nil })
	answers := building("écurie", "50", "10", "me")
	answers["inside"] = []string{}
	told := s.shakes(answers, append(falls(12), 1, 20)...)
	has(t, told, "Écurie: takes 50 Bludgeoning damage and collapses: 12 Bludgeoning damage to whoever is within 5 feet of it", "New Druid: fails the Dexterity save and takes 12 Bludgeoning damage, falls Prone and is buried in the rubble, Restrained until it makes a DC 20 Strength (Athletics) check as an action. Concentration maintained after damage.")
	escape := func(skill string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterEscape, Skill: skill}
	}
	s.ends()
	// Boon of Fate makes a failed check wait.
	s.exec(`UPDATE player_characters SET stats=replace(stats::text,$2::text,'"boon-of-fate"')::jsonb WHERE id=$1`, s.actor, `"`+srd521.FeatBoonOfTheNightSpirit+`"`)
	s.refused(escape("acrobatics"), "Webs, grasping plants, rubble and ice are escaped with a Strength (Athletics) check.")
	p := s.previewIntent(escape("athletics"))
	if !strings.Contains(strings.Join(p.Options, " "), "a DC 20 Strength (Athletics) check digs you out of the rubble.") {
		t.Fatalf("%+v", p.Options)
	}
	has(t, s.roll(s.request(p, uuid.Nil), 1).Narrative, "you stay held until then")
	has(t, s.featureTable.act(combat.EncounterRollChoice, srd521.RollAccept, uuid.Nil).Narrative, "you are still buried in the rubble")
	s.ends()
	has(t, s.roll(s.request(s.previewIntent(escape("athletics")), uuid.Nil), 20).Narrative, "you dig yourself out of the rubble")
	if me := s.actor2(s.actor); me.Has(srd521.ConditionRestrained) || !me.IsProne() {
		t.Fatalf("%+v", me.Conditions)
	}
}

// Outside a fight the first tremor is played at once, with the fissures.
func TestIntegrationEarthquakeOutsideAFight(t *testing.T) {
	s := travelTable(t, "druid", earthquake)
	s.meets("Rex")
	s.near(20, "Bram", "Rex")
	answers := building("watchtower", "120", "30", "Rex")
	answers["inside"], answers["fissures"], answers["under"] = []string{"Bram", "me"}, []string{"yes"}, []string{"Bram"}
	told := s.shakes(answers, 1, 20, 1, 2, 1, 1, 1)
	has(t, told, "Bram: fails the Dexterity save and falls Prone", "Watchtower: takes 50 Bludgeoning damage and has 70 Hit Points left; it takes as much again every 6 seconds and collapses after 12",
		"Earthquake: 1 fissure opens from edge to edge of the area, 10 feet wide and 20 feet deep", "Bram: fails the Dexterity save and falls 20 feet into a fissure and takes 2 Bludgeoning damage")
	// A fight that starts now keeps what the first tremor left.
	s.enlists(30, "Bram")
	if zone := s.encounter().Zone; zone == nil || zone.Spell != earthquake || !slices.Contains(zone.Members, s.names["Bram"]) {
		t.Fatalf("%+v", zone)
	}
	for _, f := range s.shown(castIntent(earthquake, 8)).SceneForm.Fields {
		if f.ID == "hp_1" && !slices.Equal(f.Value, []string{"70"}) || f.ID == "fissures" {
			t.Fatalf("%+v", f)
		}
	}
}
