//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// fills answers a form with what it offers already, and these values instead of some.
func (s sceneTable) fills(form *game.SceneForm, values game.SceneAnswers) {
	s.t.Helper()
	if form == nil {
		s.t.Fatal("no form")
	}
	all := game.SceneAnswers{}
	for _, f := range form.Fields {
		if len(f.Value) > 0 {
			all[f.ID] = f.Value
		}
	}
	for id, v := range values {
		all[id] = v
	}
	s.must(s.answer(form, all))
}

// lays casts a lasting area outside a fight on these creatures.
func (s sceneTable) lays(spell string, slot int, values game.SceneAnswers, faces ...int) string {
	s.t.Helper()
	s.refill()
	cast := castIntent(spell, slot)
	s.fills(s.shown(cast).SceneForm, values)
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(s.previewIntent(cast), s.actor), faces...)))
}

// waits says who is in the area as 6 more seconds pass, lets them pass, and returns what
// the player read before and after.
func (s sceneTable) waits(spell string, values game.SceneAnswers, faces ...int) (string, string) {
	s.t.Helper()
	next := castIntent(spell+":"+srd521.NextTurn, 0)
	form := s.shown(next).SceneForm
	if form == nil || !form.Needed {
		s.t.Fatalf("%s doesn't ask who is there: %+v", spell, form)
	}
	s.fills(form, values)
	p := s.previewIntent(next)
	if !p.Available || len(p.Costs) != 0 {
		s.t.Fatalf("%s: %+v", spell, p)
	}
	clock := s.clock()
	got := outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, p.Targets[0].ID), faces...)))
	if s.clock() != clock+srd521.NextTurnSeconds {
		s.t.Fatalf("%d seconds passed", s.clock()-clock)
	}
	return strings.Join(p.Options, " "), got
}

// The webs catch whoever is in them while time passes, let go of whoever leaves them, and
// collapse when nothing holds them.
func TestIntegrationWebOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.WebSpell}, []string{"Bram", "Tam"})
	s.holdsFocus()
	web := srd521.WebSpell
	s.refused(castIntent(web+":"+srd521.NextTurn, 0), "")
	s.lays(web, 2, game.SceneAnswers{"inside": {"Bram", "Tam"}, "anchor": {srd521.WebAnchored}})
	s.mustHold("")
	s.refused(castIntent(web+":"+srd521.NextTurn, 0), "The GM has to say who is in your Web now.")
	// Bram is caught and would get free after 2 minutes. Tam isn't caught.
	says, got := s.waits(web, game.SceneAnswers{"inside": {"Bram", "Tam"}}, fails(1+20, 20, 20)...)
	has(t, says, "6 seconds pass. Each creature in the area makes a DC 17 Dexterity saving throw. One that fails has the Restrained condition: Bram and Tam.")
	has(t, got, "Bram: fails the Dexterity save; it has the Restrained condition and tries to break free about every 6 seconds of game time", "Tam: succeeds on the Dexterity save; nothing happens to it")
	s.mustHold("web Bram")
	s.mustTell("Web")
	// Its answer is a turn old now.
	s.refused(castIntent(web+":"+srd521.NextTurn, 0), "The GM has to say who is in your Web now.")
	// The webs don't catch Bram twice.
	s.waits(web, game.SceneAnswers{"inside": {"Bram"}})
	s.mustHold("web Bram")
	_, got = s.waits(web, game.SceneAnswers{"inside": {}})
	has(t, got, "Bram: is no longer in the webs and is no longer Restrained by them", "nobody is in it")
	s.mustHold("")
	// The story can free whoever is caught, and the webs stay.
	s.waits(web, game.SceneAnswers{"inside": {"me"}}, fails(1+20, 20)...)
	s.mustHold("web " + s.name())
	s.storyEnds("Web", s.name(), "A friend cuts it out")
	s.mustHold("")
	if c := s.concentrationOf(); c == nil || c.Spell != web || s.under("me", srd521.ConditionRestrained) {
		t.Fatalf("the webs are gone: %+v", c)
	}
}

// Nothing holds these webs, so they collapse on the caster's next turn.
func TestIntegrationUnanchoredWebOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.WebSpell}, []string{"Bram"})
	s.holdsFocus()
	s.lays(srd521.WebSpell, 2, game.SceneAnswers{"inside": {"Bram"}, "anchor": {srd521.WebUnanchored}})
	says, got := s.waits(srd521.WebSpell, game.SceneAnswers{"inside": {"Bram"}})
	has(t, says, "Nothing holds the webs: they collapse, and the spell ends.")
	has(t, got, "Web: nothing holds the webs: they collapse, and the spell ends")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("still concentrating: %+v", c)
	}
	s.mustHold("")
}

// Clouds, walls and tentacles do to whoever is in them on each turn what they do in a
// fight.
func TestIntegrationWizardAreasGoOnOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.StinkingCloudSpell, srd521.CloudkillSpell, srd521.WallOfFireSpell, srd521.BlackTentaclesSpell, srd521.SleetStormSpell}, []string{"Bram", "Tam"})
	s.holdsFocus()
	both := game.SceneAnswers{"inside": {"Bram", "Tam"}}
	healthy := func() { s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign) }
	healthy()

	s.lays(srd521.StinkingCloudSpell, 3, both)
	says, got := s.waits(srd521.StinkingCloudSpell, both, 1, 20)
	has(t, says, "Each creature in the area makes a DC 17 Constitution saving throw. One that fails has the Poisoned condition for those 6 seconds and can't take an action or a Bonus Action: Bram and Tam.")
	has(t, got, "Bram: fails the Constitution save; it has the Poisoned condition for those 6 seconds", "Tam: succeeds on the Constitution save; nothing happens to it")

	s.lays(srd521.CloudkillSpell, 5, both, fails(5, 1, 1)...)
	healthy()
	says, got = s.waits(srd521.CloudkillSpell, both, slices.Concat(fails(1), fails(4, 5), fails(0, 20), fails(4, 5))...)
	has(t, says, "The cloud rolls 10 feet farther away from you.", "One that fails takes 5d8 Poison damage, or half as much on a success")
	has(t, got, "Cloudkill: it rolls 10 feet farther away from you", "Bram: fails the Constitution save; takes 9 Poison damage", "Tam: succeeds on the Constitution save; takes 4 Poison damage")
	if a, b := s.hp(s.names["Bram"]), s.hp(s.names["Tam"]); a != 191 || b != 196 {
		t.Fatalf("Bram has %d and Tam %d", a, b)
	}

	// Tam only stands by the hot side.
	wall := game.SceneAnswers{"inside": {"Bram"}, "near": {"Tam"}}
	s.lays(srd521.WallOfFireSpell, 4, wall, fails(5, 1)...)
	healthy()
	says, got = s.waits(srd521.WallOfFireSpell, wall, fails(10)...)
	has(t, says, "Each creature in the wall or by its hot side takes 5d8 Fire damage: Bram and Tam.")
	has(t, got, "Bram: takes 5 Fire damage", "Tam: takes 5 Fire damage")

	// The tentacles crush whom they hold again, and hold nobody twice.
	s.lays(srd521.BlackTentaclesSpell, 4, game.SceneAnswers{"inside": {"Bram"}}, fails(3+1+10)...)
	says, got = s.waits(srd521.BlackTentaclesSpell, both, slices.Concat(fails(1), fails(3), fails(1), fails(3), fails(1, 20))...)
	has(t, says, "One that fails takes 3d6 Bludgeoning damage and has the Restrained condition")
	s.mustHold("black-tentacles Bram, black-tentacles Tam")
	_, got = s.waits(srd521.BlackTentaclesSpell, both, 20, 20)
	has(t, got, "Bram: succeeds on the Strength save; takes no damage")
	// Tam breaks free as these 6 seconds end, and is caught again at once.
	_, got = s.waits(srd521.BlackTentaclesSpell, both, slices.Concat(fails(0, 20), fails(1), fails(3), fails(7))...)
	has(t, got, "Tam: breaks free of the tentacles with a Strength (Athletics) check", "Tam: fails the Strength save; takes 3 Bludgeoning damage; it has the Restrained condition")
	s.mustHold("black-tentacles Bram, black-tentacles Tam")

	// The caster slips in its own Sleet Storm.
	s.lays(srd521.SleetStormSpell, 3, both)
	s.mustTell("Freezing sleet fills a 40-foot-tall, 20-foot-radius Cylinder.")
	s.mustHold("")
	_, got = s.waits(srd521.SleetStormSpell, game.SceneAnswers{"inside": {"me", "Bram"}}, 1, 1)
	has(t, got, "Bram: fails the Dexterity save; it falls Prone", s.name()+": fails the Dexterity save; it falls Prone and loses its Concentration")
	if c := s.concentrationOf(); c != nil || !s.under("me", srd521.ConditionProne) {
		t.Fatalf("concentration %+v", c)
	}
}

// So do the druid's light, fire, wind, insects and thorns.
func TestIntegrationDruidAreasGoOnOutsideAFight(t *testing.T) {
	s := heldTable(t, "druid", "Bandit", []string{srd521.MoonbeamSpell, srd521.FlamingSphereSpell, srd521.GustOfWindSpell, srd521.InsectPlagueSpell, srd521.WallOfThornsSpell}, []string{"Bram"})
	s.holdsFocus()
	s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
	inside := game.SceneAnswers{"inside": {"Bram"}}
	for _, area := range []struct {
		spell      string
		slot       int
		cast, next []int
		says, got  string
	}{
		{srd521.MoonbeamSpell, 2, fails(3), fails(3), "makes a DC 17 Constitution saving throw. One that fails takes 2d10 Radiant damage, or half as much on a success: Bram.", "Bram: fails the Constitution save; takes 2 Radiant damage"},
		{srd521.FlamingSphereSpell, 3, nil, fails(4), "Each creature within 5 feet of the sphere makes a DC 17 Dexterity saving throw. One that fails takes 3d6 Fire damage", "Bram: fails the Dexterity save; takes 3 Fire damage"},
		{srd521.GustOfWindSpell, 2, fails(1), fails(1), "makes a DC 17 Strength saving throw. One that fails is pushed 15 feet away from you: Bram.", "Bram: fails the Strength save; it is pushed 15 feet away from you"},
		{srd521.InsectPlagueSpell, 5, fails(5), fails(5), "takes 4d10 Piercing damage", "Bram: fails the Constitution save; takes 4 Piercing damage"},
		{srd521.WallOfThornsSpell, 6, fails(8), fails(8), "takes 7d8 Slashing damage", "Bram: fails the Dexterity save; takes 7 Slashing damage"},
	} {
		s.lays(area.spell, area.slot, inside, area.cast...)
		says, got := s.waits(area.spell, inside, area.next...)
		has(t, says, area.says)
		has(t, got, area.got)
	}
}

// The thorns of a Spike Growth hurt whoever the storyteller says walks over them, unless
// it searches the ground first and notices them.
func TestIntegrationSpikeGrowthOutsideAFight(t *testing.T) {
	s := heldTable(t, "druid", "Bandit", []string{srd521.SpikeGrowthSpell}, []string{"Bram", "Tam"})
	s.holdsFocus()
	s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
	thorns := srd521.SpikeGrowthSpell
	s.lays(thorns, 2, game.SceneAnswers{"inside": {"Bram"}})
	both := []string{"Bram", "Tam"}

	says, got := s.waits(thorns, game.SceneAnswers{"inside": both, "walks": {"Bram"}, "thorn_feet": {"20"}}, fails(7, 4)...)
	has(t, says, "6 seconds pass. Each creature that travels over the thorns takes 2d4 Piercing damage for every 5 feet, 8d4 for 20 feet: Bram.")
	has(t, got, "Spike Growth: 6 seconds pass", "Bram: travels 20 feet over the thorns and takes 11 Piercing damage")
	if a, b := s.hp(s.names["Bram"]), s.hp(s.names["Tam"]); a != 189 || b != 200 {
		t.Fatalf("Bram has %d and Tam %d", a, b)
	}

	// A bandit has no skill for it.
	says, got = s.waits(thorns, game.SceneAnswers{"inside": both, "walks": both, "searches": both, "thorn_feet": {"5"}}, 16, 1, 1, 17)
	has(t, says, "2d4 for 5 feet: Bram and Tam. First searching the ground: Bram and Tam. One that succeeds on a DC 17 Wisdom (Perception or Survival) check notices the thorns and stays off them.")
	has(t, got, "Bram: searches the ground and notices nothing; travels 5 feet over the thorns and takes 2 Piercing damage", "Tam: searches the ground, notices the thorns and stays off them")

	_, got = s.waits(thorns, game.SceneAnswers{"inside": both, "walks": {}})
	has(t, got, "6 seconds pass, and nobody moves over the thorns")

	// Its own thorns can break the caster's Concentration.
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	_, got = s.waits(thorns, game.SceneAnswers{"inside": {"me"}, "walks": {"me"}, "thorn_feet": {"5"}}, 1, 1, 1)
	has(t, got, s.name()+": travels 5 feet over the thorns and takes 2 Piercing damage")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("still concentrating: %+v", c)
	}
}

// In a fight a push over the thorns hurts as walking does.
func TestIntegrationSpikeGrowthHurtsWhoeverIsPushed(t *testing.T) {
	s := travelTable(t, "druid", srd521.SpikeGrowthSpell, srd521.ThunderwaveSpell)
	s.against(10, map[string]string{"Bram": "brown-bear"})
	s.sturdy("Bram")
	s.lands(srd521.SpikeGrowthSpell, 2, game.SceneAnswers{"inside": {"Bram"}})
	has(t, s.ends(1, 1, 1, 1), "Bram travels 5 feet in the Spike Growth and takes 2 piercing damage.")
	s.refill()
	was := s.hp(s.names["Bram"])
	got := s.roll(s.request(s.previewIntent(castIntent(srd521.ThunderwaveSpell, 1)), s.actor), fails(1+2+4)...).Narrative
	has(t, got, "pushed 10 feet", "Bram travels 5 feet in the Spike Growth")
	if s.feet("Bram") != 15 || strings.Count(got, "in the Spike Growth") != 2 || was-s.hp(s.names["Bram"]) != 2+4 {
		t.Fatalf("Bram is %d feet away and lost %d: %s", s.feet("Bram"), was-s.hp(s.names["Bram"]), got)
	}
}
