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
	storm         = srd521.StormOfVengeanceSpell
	stormNext     = storm + ":" + srd521.NextTurn
	wave          = srd521.TsunamiSpell
	waveNext      = wave + ":" + srd521.NextTurn
	callLightning = srd521.CallLightningSpell
)

// healthy gives the caster all their Hit Points, and each of these foes 200.
func (s sceneTable) healthy(foes ...string) {
	s.t.Helper()
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.sturdy(foes...)
}

// hurt is how many of its 200 Hit Points a foe has lost.
func (s sceneTable) hurt(name string) int { return 200 - s.hp(s.names[name]) }

// nextTurn lets the next turn of a spell come outside a fight.
func (s sceneTable) nextTurn(entry string, faces ...int) string {
	s.t.Helper()
	return outcomes(s.trip(entry, 0, nil, faces...))
}

// weather has the storyteller rule the weather of the whole scene.
func (s sceneTable) weather(mode string) {
	s.t.Helper()
	scene, err := s.rulings().RulingScene(s.t.Context(), s.campaign, testUserID, s.actor)
	s.must(err)
	form, whole := s.sheetLocation(), true
	_, err = s.rulings().DeclareWeather(s.t.Context(), s.campaign, testUserID, game.WeatherDeclaration{Actor: s.actor, Location: form, Revision: scene.WeatherRevision, Mode: mode, WholeScene: &whole})
	s.must(err)
}

func (s sceneTable) sheetLocation() uuid.UUID {
	s.t.Helper()
	return uuid.MustParse(s.text(`SELECT current_location_id::text FROM player_characters WHERE id=$1`, s.actor))
}

// A Storm of Vengeance deafens with its thunder and does something else on each later turn
// of its caster, ten in all (#2349).
func TestIntegrationStormOfVengeanceInAFight(t *testing.T) {
	s := travelTable(t, "druid", storm)
	s.meets("Rex", "Ulf")
	s.against(80, map[string]string{"Bram": "brown-bear", "Rex": "skeleton", "Ulf": "zombie"})
	s.healthy("Bram", "Rex", "Ulf")
	sling := s.wields("sling", "Sling")
	s.ammunition("bullets-sling", "Sling bullets", 20)
	s.refused(castIntent(storm, 9), "needs a ruled circle")
	told := outcomes(s.trip(storm, 9, game.SceneAnswers{"inside": {"Bram", "Rex"}}, 3, 4, 1, 20))
	has(t, told, "Bram: fails the Constitution save: takes 7 thunder damage; it has the Deafened condition until the spell ends", "Rex: succeeds on the Constitution save: no damage;", "a churning storm cloud with a 300-foot radius hangs above the ruled point for up to 1 minute", "ruled under it: Bram, Rex")
	deaf := func(name string) bool {
		actor := s.actor2(s.names[name])
		return actor.Has(srd521.ConditionDeafened)
	}
	if !deaf("Bram") || deaf("Rex") {
		t.Fatal("the thunder deafened the wrong creatures")
	}
	s.refused(castIntent(stormNext, 0), "In a fight the spell's next turn comes at the start of yours.")

	// Turn 2: acid for everyone under the cloud, with no saving throw. No die is higher
	// than its highest face when the d20s show 20.
	told = s.all(20)
	has(t, told, "Your Storm of Vengeance: acidic rain falls, 24 Acid damage to whoever is under the cloud.", "Bram takes 24 Acid damage.", "Rex takes 24 Acid damage.")
	if s.hurt("Bram") != 31 || s.hurt("Rex") != 24 || s.hurt("Ulf") != 0 {
		t.Fatalf("Bram %d, Rex %d, Ulf %d", s.hurt("Bram"), s.hurt("Rex"), s.hurt("Ulf"))
	}
	// The caster chooses whom the bolts of turn 3 strike.
	s.healthy("Bram", "Rex", "Ulf")
	form := s.live()[game.SceneSubject{Spell: storm, SlotLevel: 9}]
	if !slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "bolts" && f.Player && len(f.Options) == 3 }) {
		t.Fatalf("%+v", form.Fields)
	}
	s.stands(storm, 9, game.SceneAnswers{"inside": {"Bram", "Rex"}, "bolts": {"Bram"}})
	has(t, s.all(20), "six bolts of lightning strike from the cloud, 60 Lightning damage to each creature they hit, or half on a successful save.", "Bram succeeds on the Dexterity save and takes 30 Lightning damage.")
	if s.hurt("Bram") != 30 || s.hurt("Rex") != 0 {
		t.Fatalf("Bram %d, Rex %d", s.hurt("Bram"), s.hurt("Rex"))
	}
	s.healthy("Bram", "Rex", "Ulf")
	s.stands(storm, 9, game.SceneAnswers{"inside": {"Bram", "Rex", "me"}})
	has(t, s.all(20), "hailstones rain down, 12 Bludgeoning damage to whoever is under the cloud.", "Bram takes 12 Bludgeoning damage.", "New Druid takes 12 Bludgeoning damage. Concentration maintained after damage.")
	if zone := s.encounter().Zone; zone.Stage != 4 || zone.Rule().Difficult || zone.Rule().Obscurement != "" {
		t.Fatalf("%+v", zone)
	}

	// The wind blows from turn 5. Nobody shoots in it, and a skeleton draws its sword.
	s.healthy("Bram", "Rex", "Ulf")
	before := s.feet("Rex")
	has(t, s.all(20), "gusts and freezing rain sweep the area, 6 Cold damage to whoever is under the cloud; until the spell ends the area is Difficult Terrain and Heavily Obscured, and nobody there can make a ranged attack with a weapon.")
	if zone := s.encounter().Zone; zone.Stage != 5 || !zone.Rule().Difficult || zone.Rule().Obscurement != srd521.ObscurementHeavy || s.feet("Rex") != before {
		t.Fatalf("%+v; Rex is %d feet away", zone, s.feet("Rex"))
	}
	s.refused(attackIntent(sling), "The storm's wind makes attacks with ranged and thrown weapons impossible there.")
	s.healthy("Bram", "Rex", "Ulf")
	told = s.all(20)
	has(t, told, "Rex moved 15 feet closer", "gusts and freezing rain sweep the area, 6 Cold damage to whoever is under the cloud.")
	if strings.Contains(told, "Shortbow") {
		t.Fatal(told)
	}
	// A minute after the cast it is over, and everyone hears again.
	for turn := 7; turn <= 10; turn++ {
		s.healthy("Bram", "Rex", "Ulf")
		has(t, s.all(20), "Your Storm of Vengeance: gusts and freezing rain")
	}
	if !deaf("Bram") {
		t.Fatal("Bram hears again before the spell ends")
	}
	s.healthy("Bram", "Rex", "Ulf")
	told = s.all(20)
	has(t, told, "Storm of Vengeance expired.")
	if strings.Contains(told, "freezing rain") || s.encounter().Zone != nil || deaf("Bram") {
		t.Fatalf("%s %+v", told, s.encounter().Zone)
	}
}

// The thunder can break its caster's own Concentration. Then no storm follows, and nobody
// stays deafened by it.
func TestIntegrationStormOfVengeanceUnderItsCaster(t *testing.T) {
	s := travelTable(t, "druid", storm)
	s.against(80, map[string]string{"Bram": "zombie"})
	s.healthy("Bram")
	receipt := s.trip(storm, 9, game.SceneAnswers{"inside": {"me", "Bram"}}, 6, 6, 1, 1, 1)
	told := outcomes(receipt)
	has(t, told, "Bram: fails the Constitution save: takes 12 thunder damage", "New Druid: fails the Constitution save: takes 12 thunder damage", "Storm of Vengeance: ends at once: you lose your Concentration")
	bram := s.actor2(s.names["Bram"])
	if receipt.After != nil || s.concentrationOf() != nil || s.encounter().Zone != nil || bram.Has(srd521.ConditionDeafened) || strings.Contains(told, "Deafened") {
		t.Fatalf("%s: %+v", told, s.encounter().Zone)
	}
	if told = s.passesTurn(); strings.Contains(told, "Storm of Vengeance") {
		t.Fatal(told)
	}
}

// Outside a fight the caster lets the turns of the storm come one by one.
func TestIntegrationStormOfVengeanceOutsideAFight(t *testing.T) {
	s := travelTable(t, "druid", storm)
	s.meets("Rex")
	s.near(100, "Bram", "Rex", "Ash")
	s.exec(`UPDATE player_characters SET hp=max_hp`)
	start := s.clock()
	has(t, outcomes(s.trip(storm, 9, game.SceneAnswers{"inside": {"Bram", "Ash"}}, 1, 1, 20, 1)), "Bram: succeeds", "Ash: fails the Constitution save: takes 2 thunder damage")
	if !s.under("Ash", srd521.ConditionDeafened) {
		t.Fatal("Ash still hears")
	}
	p := s.previewIntent(castIntent(stormNext, 0))
	has(t, strings.Join(p.Options, " "), "Turn 2: acidic rain falls. Each of these takes 4d6 Acid damage:")
	ash := s.characterHP("Ash")
	has(t, s.nextTurn(stormNext, 1, 2, 3, 4), "Storm of Vengeance: acidic rain falls, 10 Acid damage to whoever is under the cloud", "Ash: takes 10 Acid damage", "Bram: takes 10 Acid damage")
	if s.characterHP("Ash") != ash-10 || s.clock() != start+6 {
		t.Fatalf("Ash has %d of %d at %d", s.characterHP("Ash"), ash, s.clock()-start)
	}
	// Who the lightning strikes has to be said first.
	s.refused(castIntent(stormNext, 0), "Choose first whom the lightning strikes.")
	s.must(s.answer(s.shown(castIntent(stormNext, 0)).SceneForm, game.SceneAnswers{"inside": {"Bram", "Ash"}, "bolts": {"Ash"}}))
	has(t, strings.Join(s.previewIntent(castIntent(stormNext, 0)).Options, " "), "Turn 3: six bolts of lightning strike from the cloud and hit Ash. Each takes 10d6 Lightning damage, or half as much with a DC 17 Dexterity saving throw.")
	told := s.nextTurn(stormNext, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 20)
	has(t, told, "Ash: succeeds on the Dexterity save and takes 5 Lightning damage")
	if strings.Contains(told, "Bram") {
		t.Fatal(told)
	}
	s.nextTurn(stormNext, 1, 1)
	has(t, s.nextTurn(stormNext, 3), "gusts and freezing rain sweep the area, 3 Cold damage to whoever is under the cloud; until the spell ends the area is Difficult Terrain")
	// A fight that starts now begins in the wind.
	for turn := 6; turn <= 9; turn++ {
		s.nextTurn(stormNext, 1)
	}
	s.enlists(80, "Bram")
	if zone := s.encounter().Zone; zone == nil || zone.Stage != 9 || !zone.Rule().Difficult || !s.encounter().StormWind(s.names["Bram"]) {
		t.Fatalf("%+v", zone)
	}
}

// The tenth turn is the last, and the deafness goes with the storm.
func TestIntegrationStormOfVengeanceEnds(t *testing.T) {
	s := travelTable(t, "druid", storm)
	s.near(100, "Ash")
	s.exec(`UPDATE player_characters SET hp=max_hp`)
	s.trip(storm, 9, game.SceneAnswers{"inside": {"Ash"}}, 1, 1, 1)
	s.must(s.answer(s.live()[game.SceneSubject{Spell: storm, SlotLevel: 9}], game.SceneAnswers{"inside": {"Ash"}, "bolts": {}}))
	s.nextTurn(stormNext, 1, 1, 1, 1)
	has(t, s.nextTurn(stormNext, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1), "six bolts of lightning strike from the cloud and hit no creature")
	s.nextTurn(stormNext, 1, 1)
	for turn := 5; turn <= 10; turn++ {
		s.nextTurn(stormNext, 1)
	}
	s.refused(castIntent(stormNext, 0), "Storm of Vengeance has no turn left.")
	if !s.under("Ash", srd521.ConditionDeafened) {
		t.Fatal("Ash hears again too soon")
	}
	s.passes(60)
	if s.under("Ash", srd521.ConditionDeafened) || s.concentrationOf() != nil {
		t.Fatal("the storm is over, and Ash is still deafened")
	}
	s.refused(castIntent(stormNext, 0), "You have no live Storm of Vengeance.")
}

// A Tsunami rolls away from its caster with whoever is in it, and each of the caster's
// later turns takes 50 feet of its height and a die of its damage (#1424).
func TestIntegrationTsunamiInAFight(t *testing.T) {
	s := travelTable(t, "druid", wave)
	s.meets("Rex", "Ulf")
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram", "Rex", "Ulf"}, "distance_feet": {"60"}, s.block("Bram"): {"Zombie"}, s.block("Rex"): {"Roc"}, s.block("Ulf"): {"Zombie"}}))
	told := outcomes(s.trip(wave, 8, game.SceneAnswers{"inside": {"Bram", "Rex"}, "size_feet": {"200"}, "wave_height": {"150"}}, 1, 1, 1, 1, 1, 1, 1, 20))
	has(t, told, "Bram: fails the Strength save: takes 6 bludgeoning damage", "Rex: succeeds on the Strength save: takes 3 bludgeoning damage", "a wall of water 200 feet long, 150 feet high and 50 feet thick rises at the ruled point for up to 6 rounds")
	for name, slug := range map[string]string{"Bram": "zombie", "Rex": "roc", "Ulf": "zombie"} {
		s.disclose(name)
		s.admit(slug, s.names[name], 60, "none")
	}
	s.fight(s.names["Bram"])
	s.healthy("Bram", "Rex", "Ulf")
	if zone := s.encounter().Zone; zone == nil || zone.Stage != 1 || len(zone.Members) != 2 {
		t.Fatalf("%+v", zone)
	}
	told = s.all(1)
	has(t, told, "Bram fails a Strength (Athletics) check and can't move in the wave on this turn.",
		"Your Tsunami: the wave rolls 50 feet farther away from you, with whoever is in it, 50 Bludgeoning damage to each Huge or smaller creature in it that fails its save.",
		"Bram is carried 50 feet farther away from you, fails the Strength save and takes 50 Bludgeoning damage.", "is too big for the wave to hurt.")
	if s.hurt("Bram") != 50 || s.hurt("Rex") != 0 || s.hurt("Ulf") != 0 || s.feet("Bram") != 110 {
		t.Fatalf("Bram %d at %d feet, Rex %d, Ulf %d", s.hurt("Bram"), s.feet("Bram"), s.hurt("Rex"), s.hurt("Ulf"))
	}
	// Whoever the wave reaches as it rolls saves once a turn, however often it is said.
	s.stands(wave, 8, game.SceneAnswers{"inside": {"Bram", "Rex"}})
	s.healthy("Bram", "Rex", "Ulf")
	s.stands(wave, 8, game.SceneAnswers{"inside": {"Bram", "Ulf"}})
	told = s.all(1)
	has(t, told, "The wave reaches Ulf: it fails the Strength save and takes 50 Bludgeoning damage.", "The wave is 100 feet high now.", "40 Bludgeoning damage to each Huge or smaller creature", "Bram is carried 50 feet farther away from you, fails the Strength save and takes 40 Bludgeoning damage.")
	if s.hurt("Bram") != 40 || s.hurt("Ulf") != 90 {
		t.Fatalf("Bram %d, Ulf %d", s.hurt("Bram"), s.hurt("Ulf"))
	}
	s.healthy("Bram", "Rex", "Ulf")
	has(t, s.all(20), "The wave is 50 feet high now.", "30 Bludgeoning damage to each Huge or smaller creature", "Bram succeeds on a Strength (Athletics) check and can swim in the wave on this turn.")
	if s.hurt("Bram") != 0 {
		t.Fatalf("Bram lost %d", s.hurt("Bram"))
	}
	s.healthy("Bram", "Rex", "Ulf")
	has(t, s.all(1), "The wave has no height left, and Tsunami ends.")
	if s.encounter().Zone != nil || s.concentrationOf() != nil {
		t.Fatalf("%+v", s.encounter().Zone)
	}
}

// Its caster swims as everyone else does: whoever fails the check stays where they are.
func TestIntegrationTsunamiAroundItsCaster(t *testing.T) {
	s := travelTable(t, "druid", wave)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.near(60, "Bram")
	s.trip(wave, 8, game.SceneAnswers{"inside": {"me"}, "size_feet": {"300"}, "wave_height": {"300"}}, 1, 1, 1, 1, 1, 1, 20, 20)
	s.enlists(60, "Bram")
	s.healthy("Bram")
	told := s.all(20)
	has(t, told, "New Druid succeeds on the Strength save and takes no damage.", "New Druid succeeds on a Strength (Athletics) check (", "against DC 17) and can swim in the wave on this turn.")
	if s.feet("Bram") != 60 || s.encounter().Budget.Movement == 0 {
		t.Fatalf("Bram is %d feet away: %+v", s.feet("Bram"), s.encounter().Budget)
	}
	// Water costs as much movement as Difficult Terrain.
	left := s.encounter().Budget.Movement
	s.steps(combat.EncounterApproach, 1)
	if got := s.encounter().Budget.Movement; got != left-10 {
		t.Fatalf("a step of 5 feet cost %d", left-got)
	}
	// The next save fails, the caster keeps its Concentration, and it can't swim.
	s.healthy("Bram")
	told = s.ends(1, 1, 1, 1, 1, 1, 1, 20, 1)
	has(t, told, "New Druid fails the Strength save and takes 4 Bludgeoning damage. Concentration maintained after damage.", "New Druid fails a Strength (Athletics) check (", "against DC 17) and can't move in the wave on this turn.")
	s.refused(game.ActionIntent{Kind: combat.EncounterApproach}, "insufficient movement")
}

// Outside a fight the storyteller says on each turn who is in the wave or in its way.
func TestIntegrationTsunamiOutsideAFight(t *testing.T) {
	s := travelTable(t, "druid", wave)
	s.meets("Rex")
	s.near(100, "Bram", "Rex", "Ash")
	s.exec(`UPDATE player_characters SET hp=max_hp`)
	start := s.clock()
	s.mustRefuse(s.shown(castIntent(wave, 8)).SceneForm, game.SceneAnswers{"inside": {}, "size_feet": {"301"}, "wave_height": {"100"}}, "from 1 to 300")
	s.trip(wave, 8, game.SceneAnswers{"inside": {"Ash"}, "size_feet": {"300"}, "wave_height": {"100"}}, 1, 1, 1, 1, 1, 1, 20)
	if got := s.clock() - start; got != 60 {
		t.Fatalf("the casting took %d seconds", got)
	}
	s.refused(castIntent(waveNext, 0), "The GM has to say who is in your Tsunami now.")
	s.must(s.answer(s.shown(castIntent(waveNext, 0)).SceneForm, game.SceneAnswers{"inside": {"Ash", "Bram"}}))
	has(t, strings.Join(s.previewIntent(castIntent(waveNext, 0)).Options, " "), "Turn 2: the wave rolls 50 feet farther away from you.", "make a DC 17 Strength saving throw or take 5d10 Bludgeoning damage: ", "Then it is 50 feet high.")
	ash := s.characterHP("Ash")
	told := s.nextTurn(waveNext, 1, 1, 1, 1, 3, 1, 20)
	has(t, told, "Ash: fails the Strength save and takes 7 Bludgeoning damage", "Bram: succeeds on the Strength save and takes no damage", "Tsunami: the wave is 50 feet high now")
	if s.characterHP("Ash") != ash-7 || s.clock() != start+66 {
		t.Fatalf("Ash has %d of %d", s.characterHP("Ash"), ash)
	}
	s.refused(castIntent(waveNext, 0), "The GM has to say who is in your Tsunami now.")
	s.must(s.answer(s.shown(castIntent(waveNext, 0)).SceneForm, game.SceneAnswers{"inside": {}}))
	has(t, s.nextTurn(waveNext, 1, 1, 1, 1), "the wave has no height left, and the spell ends")
	if s.concentrationOf() != nil {
		t.Fatal("the caster still concentrates")
	}
	s.refused(castIntent(waveNext, 0), "You have no live Tsunami.")
}

// Lightning called outdoors in a storm deals 1d10 more, and so do the later bolts (#904).
func TestIntegrationCallLightningInAStorm(t *testing.T) {
	s := travelTable(t, "druid", callLightning)
	s.weather(srd521.HeavyRain)
	s.against(60, map[string]string{"Bram": "brown-bear"})
	s.healthy("Bram")
	form := s.shown(castIntent(callLightning, 3)).SceneForm
	if !slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "storm" && slices.Equal(f.Value, []string{"yes"}) }) {
		t.Fatalf("%+v", form.Fields)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bram"}, "storm": {"yes"}}))
	has(t, strings.Join(s.previewIntent(castIntent(callLightning, 3)).Options, " "), "You are outdoors in a storm: each bolt deals 1d10 more.")
	receipt := s.trip(callLightning, 3, nil, 1, 2, 3, 4, 1)
	has(t, outcomes(receipt), "Bram: fails the Dexterity save: takes 10 lightning damage", "lightning from the storm around you strikes the ruled point and everything within 5 feet of it, with 1d10 more damage")
	s.passesTurn()
	// The storm that the caster took control of stays theirs when the weather clears.
	s.weather(srd521.ClearPrecipitation)
	s.must(s.answer(s.shown(castIntent(callLightning+":"+srd521.CohortRepeat, 0)).SceneForm, game.SceneAnswers{"inside": {"Bram"}}))
	if receipt = s.trip(callLightning+":"+srd521.CohortRepeat, 0, nil, 1, 2, 3, 4, 1); receipt.Total != 10 || len(receipt.Dice) != 4 {
		t.Fatalf("%+v", receipt)
	}
}

// Without a storm the spell deals its usual 3d10, and nobody is asked while the sky is
// clear.
func TestIntegrationCallLightningWithoutAStorm(t *testing.T) {
	s := travelTable(t, "druid", callLightning)
	s.against(60, map[string]string{"Bram": "brown-bear"})
	s.healthy("Bram")
	receipt := s.trip(callLightning, 3, game.SceneAnswers{"inside": {"Bram"}, "storm": {"no"}}, 1, 2, 3, 1)
	if receipt.Total != 6 || strings.Contains(outcomes(receipt), "1d10 more") {
		t.Fatalf("%+v", receipt)
	}
	// Heavy rain that is ruled later opens the question again for a new cast.
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	s.passesTurn()
	s.weather(srd521.HeavyRain)
	s.refused(castIntent(callLightning, 3), "The GM has to say whether you are outdoors in a storm.")
}
