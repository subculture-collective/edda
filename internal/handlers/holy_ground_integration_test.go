//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// groundTable is a level 20 Cleric with the components of the spells that ward the ground.
func groundTable(t *testing.T, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "cleric", spells...)
	s.component(srd521.RubyDustID, srd521.ForbiddanceDustMinGP)
	s.component(srd521.IncenseID, srd521.HallowIncenseMinGP)
	s.exec(`UPDATE items SET quantity=9 WHERE player_character_id=$1 AND properties->>'srd521_id'=ANY($2)`, s.actor, []string{srd521.RubyDustID, srd521.IncenseID})
	return s
}

// grounds casts a spell that wards the ground.
func (s sceneTable) grounds(entry string, slot int, values game.SceneAnswers) string {
	s.t.Helper()
	answers := game.SceneAnswers{"what": {"The chapel"}, "possible": {"yes"}, "feet": {"30"}, "kinds": {"undead"}}
	for id, v := range values {
		answers[id] = v
	}
	return outcomes(s.trip(entry, slot, answers))
}

// onGround has the storyteller say who is on the ground of a spell in a fight, and the
// player pass it on.
func (s sceneTable) onGround(spell string, answers game.SceneAnswers) string {
	s.t.Helper()
	entry := spell + ":" + srd521.StoryGround
	form := s.shown(castIntent(entry, 0)).SceneForm
	if form == nil {
		s.t.Fatalf("%s asks nothing: %+v", entry, s.shown(castIntent(entry, 0)))
	}
	s.must(s.answer(form, answers))
	p := s.previewIntent(castIntent(entry, 0))
	if !p.Available || len(p.Targets) != 1 {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, p.Targets[0].ID))))
}

// Forbiddance hurts the creatures it names, keeps teleports out, and lasts until
// dispelled once it was cast there on 30 days in a row.
func TestIntegrationForbiddanceWardsAPlace(t *testing.T) {
	s := groundTable(t, srd521.ForbiddanceSpell, srd521.PlaneShiftSpell)
	entry := srd521.ForbiddanceSpell + ":radiant"
	s.refused(castIntent(entry, 6), "Say what you want to do with Forbiddance")
	form := s.shown(castIntent(entry, 6)).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"what": {"The chapel"}, "possible": {"yes"}, "feet": {"100"}}, "Choose at least one type of creature that it hurts.")
	s.mustRefuse(form, game.SceneAnswers{"what": {"The chapel"}, "possible": {"yes"}, "feet": {"105"}, "kinds": {"undead"}}, "100")
	has(t, s.grounds(entry, 6, game.SceneAnswers{"feet": {"100"}, "kinds": {"undead", "fey"}}),
		"“The chapel”", "Nobody can teleport into it", "takes 5d10 Radiant damage", "It reaches 100 feet from its middle. It hurts Undead and Fey.", "It lasts 24 hours.")
	if left := s.left(srd521.RubyDustID); left != 9 {
		t.Fatalf("%d heaps of dust left", left)
	}
	s.mustTell("Call spring_ward for a creature of those types that enters without saying the password")
	p := s.shown(castIntent(srd521.PlaneShiftSpell, 7))
	if p.SceneForm == nil {
		t.Fatalf("Plane Shift: %+v", p)
	}
	has(t, p.SceneForm.Help, "a Forbiddance wards “The chapel”: nobody gets in there by teleportation or from another plane.")

	s.exec(`UPDATE npcs SET hp=NULL WHERE id=$1`, s.names["Bram"])
	mine := s.characterHP("me")
	has(t, s.springsOn("Forbiddance", "", []string{"Bram", "me"}, 1, 2, 3, 4, 5), "Bram is on the ground of the Forbiddance and takes 15 Radiant damage (67 Hit Points left).", "is no creature that the Forbiddance hurts")
	if s.characterHP("me") != mine || len(s.storyMagic()) != 1 {
		t.Fatalf("the caster has %d of %d Hit Points; %+v", s.characterHP("me"), mine, s.storyMagic())
	}

	s.passes(20 * 3600)
	form = s.shown(castIntent(entry, 6)).SceneForm
	has(t, form.Help, "There is a Forbiddance here already: “The chapel”, 100 feet around its middle.")
	i := slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "area" })
	if i < 0 || len(form.Fields[i].Options) != 2 || !strings.Contains(form.Fields[i].Options[1].Detail, "1 of 30 days in a row") {
		t.Fatalf("form %+v", form)
	}
	again := game.SceneAnswers{"area": {form.Fields[i].Options[1].ID}}
	has(t, s.grounds(entry, 6, again), "That is day 2 in a row of 30.")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_ward_days,0,days}','29') WHERE id=$1`, s.actor)
	s.passes(24 * 3600)
	has(t, s.grounds(entry, 6, again), "You have cast it here for 30 days in a row, so it lasts until dispelled.")
	if m, left := s.storyMagic(), s.left(srd521.RubyDustID); len(m) != 1 || m[0].Until != 0 || left != 8 {
		t.Fatalf("%d heaps of dust left, %+v", left, m)
	}
}

// In a fight a Forbiddance hurts a ghoul that comes in, and again when it ends its turn
// there, unless it said the password.
func TestIntegrationForbiddanceInAFight(t *testing.T) {
	s := groundTable(t, srd521.ForbiddanceSpell)
	s.grounds(srd521.ForbiddanceSpell+":necrotic", 6, nil)
	who := castIntent(srd521.ForbiddanceSpell+":"+srd521.StoryGround, 0)
	if p := s.shown(who); p.Available || p.SceneForm != nil {
		t.Fatalf("outside a fight: %+v", p)
	}
	// Its first turn takes it to 40 feet.
	s.against(70, map[string]string{"Bram": "ghoul"})
	s.refused(who, "Ask the storyteller who is on the ground of your Forbiddance.")
	form := s.shown(who).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"who-1": {"me"}, "password-1": {"Bram"}}, "Only a creature in the area can have said the password")
	has(t, s.onGround(srd521.ForbiddanceSpell, game.SceneAnswers{"who-1": {"me"}}), "On that ground: ")
	if body := s.characterBody(); strings.Contains(body, "srd521_ground") {
		t.Fatal("the character shows the storyteller's ruling")
	}

	has(t, s.ends(1, 1, 1, 1, 1, 2, 2, 2, 2, 2), "Bram enters the ground of the Forbiddance and takes 5 necrotic damage", "Bram ends its turn on the ground of the Forbiddance and takes 10 necrotic damage")
	if s.feet("Bram") != 10 || s.hp(s.names["Bram"]) != 7 {
		t.Fatalf("Bram has %d Hit Points, %d feet away", s.hp(s.names["Bram"]), s.feet("Bram"))
	}
	s.onGround(srd521.ForbiddanceSpell, game.SceneAnswers{"who-1": {"me", "Bram"}, "password-1": {"Bram"}})
	if told := s.all(1); strings.Contains(told, "Forbiddance") || s.hp(s.names["Bram"]) != 7 {
		t.Fatalf("Bram has %d Hit Points: %s", s.hp(s.names["Bram"]), told)
	}
}

// A Hallow keeps a mummy off its ground, and the mummy can't frighten whoever is on it.
func TestIntegrationHallowKeepsCreaturesOut(t *testing.T) {
	s := groundTable(t, srd521.HallowSpell)
	has(t, s.grounds(srd521.HallowSpell+":"+srd521.HallowTongues, 5, game.SceneAnswers{"feet": {"10"}, "who": {"humanoid", "beast"}}),
		"can't willingly enter it", "Undead can't enter. Tongues works on Humanoids and Beasts.")
	if left := s.left(srd521.IncenseID); left != 8 {
		t.Fatalf("%d sticks of incense left", left)
	}
	s.mustTell("Play that in the story: Edda rolls nothing for it outside a fight")
	s.wontSpring(tools.WardSpring{Spell: "Hallow", Creatures: []tools.WardedCreature{{NPCID: s.names["Bram"], StatBlock: "Mummy"}}}, "no ward or Contingency")
	s.passes(400 * day)
	s.against(30, map[string]string{"Bram": "mummy"})
	s.onGround(srd521.HallowSpell, game.SceneAnswers{"who-1": {"me"}})
	has(t, s.ends(), "The Hallow holds Bram back.", "Hallow keeps it from frightening you")
	if s.feet("Bram") != 15 {
		t.Fatalf("%d feet away", s.feet("Bram"))
	}
}

// What the extra effects of a Hallow do in a fight: fear on both sides, twice the damage
// from a Sacred Flame, half of a zombie's blow, and no teleport out.
func TestIntegrationHallowExtraEffects(t *testing.T) {
	s := groundTable(t, srd521.HallowSpell, srd521.SacredFlameSpell)
	for _, hallow := range []struct {
		choice string
		values game.SceneAnswers
	}{
		{srd521.HallowFear, game.SceneAnswers{"who": {"undead", "humanoid"}}},
		{srd521.HallowVulnerability, game.SceneAnswers{"who": {"undead"}, "type": {"radiant"}}},
		{srd521.HallowResistance, game.SceneAnswers{"who": {"humanoid"}, "type": {"bludgeoning"}}},
		{srd521.HallowInterference, game.SceneAnswers{"who": {"humanoid"}, "feet": {"25"}}},
	} {
		hallow.values["kinds"] = nil
		s.grounds(srd521.HallowSpell+":"+hallow.choice, 5, hallow.values)
	}
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.against(30, map[string]string{"Bram": "ogre-zombie"})
	frightened := func(name string) bool {
		return slices.ContainsFunc(s.encounter().Actors, func(a combat.EncounterActor) bool { return a.ID == s.names[name] && a.Has(srd521.ConditionFrightened) })
	}
	s.onGround(srd521.HallowSpell, game.SceneAnswers{"who-1": {"me", "Bram"}, "who-2": {"me", "Bram"}, "who-3": {"me", "Bram"}, "who-4": {"me"}})
	if !frightened("me") || !frightened("Bram") || s.feet("Bram") != 30 {
		t.Fatalf("%d feet away: %+v", s.feet("Bram"), s.encounter().Actors)
	}

	jaunt := game.ActionIntent{Kind: combat.EncounterCloudsJaunt}
	leap := s.shown(jaunt).SceneForm
	s.must(s.answer(leap, game.SceneAnswers{"distance_feet": {"30"}, "from:Bram": {"60"}}))
	s.refused(jaunt, "The Hallow lets you teleport neither in nor out.")

	was := s.hp(s.names["Bram"])
	flame := s.previewIntent(castIntent(srd521.SacredFlameSpell, 0))
	has(t, s.roll(s.request(flame, s.names["Bram"]), 1, 2, 2, 2, 2).Narrative, "Vulnerability to Radiant damage (Hallow) doubles 11 to 22.")
	if got := s.hp(s.names["Bram"]); got != was-22 {
		t.Fatalf("Bram has %d of %d Hit Points", got, was)
	}
	mine := s.characterHP("me")
	has(t, s.ends(20, 2), "Slam: miss (d20 2")
	// The caster lets the next blow land.
	s.all(19)
	s.featureTable.act(combat.EncounterDecline, "", uuid.Nil)
	if got := mine - s.characterHP("me"); got != 10 {
		t.Fatalf("a blow of 20 took %d Hit Points", got)
	}
	// Nobody carries the fear out of the fight.
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
	s.roll(s.request(s.previewIntent(castIntent(srd521.SacredFlameSpell, 0)), s.names["Bram"]), 1, 2, 2, 2, 2)
	if s.under("me", srd521.ConditionFrightened) {
		t.Fatal("the caster is still Frightened")
	}
}

// Hallow's Darkness hides whoever is in it from eyes that can't see in the dark.
func TestIntegrationHallowDarkness(t *testing.T) {
	s := groundTable(t, srd521.HallowSpell)
	has(t, s.grounds(srd521.HallowSpell+":"+srd521.HallowDarkness, 5, nil), "Darkness fills it.")
	s.against(60, map[string]string{"Bram": "wolf"})
	s.onGround(srd521.HallowSpell, game.SceneAnswers{"who-1": {"me"}})
	if light := s.encounter().Light; light == nil || light.Levels[s.actor] != combat.LightDark || light.Levels[s.names["Bram"]] != "" {
		t.Fatalf("light %+v", light)
	}
}
