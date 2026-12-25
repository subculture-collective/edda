//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// goes has the caster use a live spell on the target whose name has these words.
func (s sceneTable) goes(entry, name string, faces ...int) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(entry, 0))
	names := []string{}
	for _, target := range p.Targets {
		if strings.Contains(target.Label, name) {
			return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, target.ID), faces...)))
		}
		names = append(names, target.Label)
	}
	s.t.Fatalf("%s (%s) reaches %q, not %q", entry, p.Reason, names, name)
	return ""
}

// Control Water does one thing at a time. A whirlpool batters who is in it until they
// swim out, and a wave can turn vehicles over.
func TestIntegrationControlWater(t *testing.T) {
	s := travelTable(t, "druid", srd521.ControlWaterSpell)
	whirl := srd521.ControlWaterSpell + ":" + srd521.WaterWhirl
	s.refused(castIntent(whirl, 4), "Say what you want to do with Control Water")
	form := s.shown(castIntent(whirl, 4)).SceneForm
	if last := form.Fields[1].Label; !strings.Contains(last, "at least 50 feet square and 25 feet deep") {
		t.Fatalf("the storyteller is asked %q", last)
	}
	s.must(s.answer(form, game.SceneAnswers{"what": {"The puddle in the yard"}, "possible": {"no"}, "why": {"It is an inch deep"}}))
	s.refused(castIntent(whirl, 4), "It is an inch deep")
	lake := game.SceneAnswers{"what": {"The lake under the jetty"}, "possible": {"yes"}}
	has(t, outcomes(s.trip(whirl, 4, lake)), "“The lake under the jetty”. The caster controls the water", "A whirlpool turns in the middle of the area")
	if s.concentrationOf() == nil {
		t.Fatal("the caster doesn't concentrate on it")
	}
	s.mustTell("Call spring_ward for each creature that enters the whirlpool or is still in it after 6 seconds, and with the effect swim-away for one that takes an action to swim away. For the character's own check, call request_check with DC ")

	// The wight has Strength +2 and no Athletics. The caster's DC is 17.
	pool := "Control Water"
	has(t, s.springsOn(pool, "", []string{"Bram"}, 8, 8, 1), "Bram fails the Strength save", "takes 16 Bludgeoning damage")
	has(t, s.springsOn(pool, "", []string{"Bram"}, 8, 8, 20), "succeeds on the Strength save", "takes 8 Bludgeoning damage")
	has(t, s.springsOn(pool, srd521.WhirlpoolSwim, []string{"Bram"}, 2), "Bram fails the Strength (Athletics) check (4 against DC ")
	has(t, s.springsOn(pool, srd521.WhirlpoolSwim, []string{"Bram"}, 20), "succeeds on the Strength (Athletics) check (22 against DC ", "It pulls away and can swim off.")
	bram := s.warded("Bram")
	s.wontSpring(tools.WardSpring{Spell: pool, Effect: "stairs", Creatures: bram}, "leave effect out for Control Water, or make it swim-away")
	s.wontSpring(tools.WardSpring{Spell: pool, Effect: srd521.WhirlpoolSwim, Character: true}, "the player rolls that check: call request_check with DC ")
	s.wontSpring(tools.WardSpring{Spell: pool, Vehicles: 2}, "Control Water does nothing to vehicles")

	// A later use changes the effect, and takes no slot.
	wave := srd521.ControlWaterSpell + ":again-" + srd521.WaterWave
	again := s.shown(castIntent(wave, 0)).SceneForm
	if got := again.Fields[0].Value; len(got) != 1 || got[0] != "The lake under the jetty" {
		t.Fatalf("the form starts from %q", got)
	}
	has(t, outcomes(s.trip(wave, 0, game.SceneAnswers{"what": {"The lake, toward the harbor"}, "possible": {"yes"}})), "“The lake, toward the harbor”", "A wave 20 feet tall travels")
	if live := s.storyMagic(); len(live) != 1 || live[0].Choice != srd521.WaterWave || live[0].What != "The lake, toward the harbor" {
		t.Fatalf("live: %+v", live)
	}
	s.mustTell("The wave comes every 6 seconds. When it strikes vehicles, call spring_ward with how many")
	s.wontSpring(tools.WardSpring{Spell: pool, Creatures: bram}, "the wave strikes vehicles")
	out, err := s.springs(tools.WardSpring{Spell: pool, Vehicles: 2}, 25, 26)
	s.must(err)
	has(t, out, "Vehicle 1 rolls 25 on the d100 (1 to 25): it capsizes", "Vehicle 2 rolls 26 on the d100 (1 to 25): it stays upright")

	// A trench does nothing to anybody by itself.
	s.trip(srd521.ControlWaterSpell+":again-"+srd521.WaterPart, 0, lake)
	s.wontSpring(tools.WardSpring{Spell: pool, Creatures: bram}, "no ward or Contingency that something can set off")
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: pool, Reason: "Dispel Magic"}); err != nil {
		t.Fatal(err)
	}
	if s.concentrationOf() != nil || len(s.storyMagic()) != 0 {
		t.Fatalf("still there: %+v", s.storyMagic())
	}
}

// In a fight the player says who is in the whirlpool, and turns it into a wave with a
// Magic action.
func TestIntegrationControlWaterInAFight(t *testing.T) {
	s := travelTable(t, "druid", srd521.ControlWaterSpell)
	s.against(30, map[string]string{"Bram": "wight"})
	lake := game.SceneAnswers{"what": {"The river at the ford"}, "possible": {"yes"}}
	s.trip(srd521.ControlWaterSpell+":"+srd521.WaterWhirl, 4, lake)
	pool := srd521.ControlWaterSpell + ":" + srd521.StorySpring
	s.refused(castIntent(pool, 0), "Say who gets into your whirlpool, and ask the storyteller")
	form := s.shown(castIntent(pool, 0)).SceneForm
	if form.Title != "Who is in your whirlpool" {
		t.Fatalf("title %q", form.Title)
	}
	s.must(s.answer(form, game.SceneAnswers{"what": {"It wades across"}, "possible": {"yes"}, "who": {"Bram"}}))
	hp := s.hp(s.names["Bram"])
	has(t, s.goes(pool, "Control Water", 8, 8, 1), "the whirlpool takes them in: “It wades across”", "Bram: fails the Strength save")
	if got := s.hp(s.names["Bram"]); got != hp-16 {
		t.Fatalf("%d Hit Points, then %d", hp, got)
	}
	wave := srd521.ControlWaterSpell + ":again-" + srd521.WaterWave
	s.must(s.answer(s.shown(castIntent(wave, 0)).SceneForm, lake))
	s.refused(castIntent(wave, 0), "")
	has(t, s.ends(1, 1), "")
	if e := s.encounter(); !e.Active().Player {
		t.Fatalf("%s acts", e.Active().Name)
	}
	s.trip(wave, 0, lake)
	if s.encounter().Budget.Action {
		t.Fatal("the wave took no action")
	}
	has(t, s.ends(1, 1), "The wave of Control Water comes again.")
	s.refused(castIntent(pool, 0), "")
}

// A Faithful Hound bites whoever the storyteller says is near it.
func TestIntegrationFaithfulHound(t *testing.T) {
	s := travelTable(t, "wizard", srd521.FaithfulHoundSpell)
	yard := game.SceneAnswers{"what": {"At the door. The password is Ember"}, "possible": {"yes"}}
	has(t, outcomes(s.trip(srd521.FaithfulHoundSpell, 4, yard)), "A phantom watchdog that only the caster can see", "It lasts 8 hours.")
	s.mustTell("Call spring_ward when an enemy of the character is within 5 feet of the hound, once every 6 seconds")
	has(t, s.springsOn("Faithful Hound", "", []string{"Bram"}, 8, 8, 8, 8, 1), "Bram fails the Dexterity save", "takes 32 Force damage")
	has(t, s.springsOn("Faithful Hound", "", []string{"Bram"}, 8, 8, 8, 8, 20), "Bram succeeds on the Dexterity save")
	has(t, s.follow(srd521.FaithfulHoundSpell+":"+srd521.StoryHound), "goes where you send it, up to 30 feet")
	if live := s.storyMagic(); len(live) != 1 || live[0].Ward.Sprung != 0 {
		t.Fatalf("live: %+v", live)
	}

	// It joins a fight beside the caster.
	s.exec(`UPDATE npcs SET hp=82 WHERE id=$1`, s.names["Bram"])
	s.against(30, map[string]string{"Bram": "wight"})
	s.goes(srd521.FaithfulHoundSpell+":"+srd521.StoryHound, "Beside Bram")
	if s.encounter().Budget.Action {
		t.Fatal("moving the hound took no action")
	}
	hp := s.hp(s.names["Bram"])
	// The wight misses twice, and the hound rolls four 1s.
	has(t, s.ends(1, 1, 1, 1, 1, 1, 1), "Your hound bites Bram, which fails the Dexterity save")
	if got := s.hp(s.names["Bram"]); got != hp-4 {
		t.Fatalf("%d Hit Points, then %d", hp, got)
	}
}

// In a fight the hound appears beside a creature, and stays behind when that one walks
// away.
func TestIntegrationFaithfulHoundInAFight(t *testing.T) {
	s := travelTable(t, "wizard", srd521.FaithfulHoundSpell)
	s.against(60, map[string]string{"Bram": "wolf"})
	near := s.feet("Bram")
	here := game.SceneAnswers{"what": {"Right here"}, "possible": {"yes"}, "beside": {"me"}}
	has(t, outcomes(s.trip(srd521.FaithfulHoundSpell, 4, here)), "It stands beside you.")
	if near <= 5 {
		t.Fatalf("Bram is %d feet away already", near)
	}
	hp := s.hp(s.names["Bram"])
	// The wolf runs at the caster and misses, and the hound bites it.
	has(t, s.ends(1, 1, 1, 1, 1, 1), "Your hound bites Bram")
	if s.feet("Bram") != 5 || s.hp(s.names["Bram"]) != hp-4 {
		t.Fatalf("%d feet away with %d of %d Hit Points", s.feet("Bram"), s.hp(s.names["Bram"]), hp)
	}
	s.follow(srd521.FaithfulHoundSpell + ":" + srd521.StoryEnd)
	if out := s.ends(1); strings.Contains(out, "Your hound") {
		t.Fatalf("it still bites: %s", out)
	}
}

// Creatures can see through a projected image, and any damage ends it.
func TestIntegrationProjectImage(t *testing.T) {
	s := travelTable(t, "wizard", srd521.ProjectImageSpell)
	s.refused(castIntent(srd521.ProjectImageSpell, 7), "a statuette of yourself you own recorded at 5 GP or more")
	s.component(srd521.SelfStatuetteID, 5)
	hall := game.SceneAnswers{"what": {"The throne hall in Vell, where it bows"}, "possible": {"yes"}}
	has(t, outcomes(s.trip(srd521.ProjectImageSpell, 7, hall)), "“The throne hall in Vell, where it bows”", "An illusory copy of the caster appears")
	if left := s.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.SelfStatuetteID); left != 1 {
		t.Fatalf("%d statuettes left", left)
	}
	s.mustTell("Call spring_ward for a creature that takes the time to examine the image, and end_magic when the image takes any damage")
	has(t, s.follow(srd521.ProjectImageSpell+":"+srd521.StoryImage), "moves up to 60 feet, and gestures, speaks and behaves as you like")

	// Bram can be where the image is, far away. A wight has Intelligence +0.
	s.exec(`UPDATE npcs SET location_id=NULL WHERE id=$1`, s.names["Bram"])
	has(t, s.springsOn("Project Image", "", []string{"Bram"}, 2), "Bram fails the Intelligence (Investigation) check (2 against DC ")
	has(t, s.springsOn("Project Image", "", []string{"Bram"}, 20), "succeeds on the Intelligence (Investigation) check (20 against DC ", "It sees that the image is an illusion")
	s.mustTell("Bram saw that it is an illusion")
	has(t, s.springsOn("Project Image", "", []string{"Bram"}), "Bram saw through it already.")
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Project Image", Reason: "an arrow hits it"}); err != nil || len(s.storyMagic()) != 0 || s.concentrationOf() != nil {
		t.Fatalf("still there: %v, %+v", err, s.storyMagic())
	}

	s.exec(`UPDATE npcs SET location_id=(SELECT current_location_id FROM player_characters WHERE id=$2) WHERE id=$1`, s.names["Bram"], s.actor)
	s.against(30, map[string]string{"Bram": "wight"})
	s.trip(srd521.ProjectImageSpell, 7, hall)
	s.ends(1, 1)
	s.follow(srd521.ProjectImageSpell + ":" + srd521.StoryImage)
	if s.encounter().Budget.Action {
		t.Fatal("directing the image took no action")
	}
	s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
}
