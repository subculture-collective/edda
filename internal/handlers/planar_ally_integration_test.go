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

const (
	planarAlly = srd521.PlanarAllySpell
	bargain    = planarAlly + ":" + srd521.StoryBargain
	sendHome   = planarAlly + ":" + srd521.StoryEnd
)

// answered is what comes to a Planar Ally.
func answered(name, block, feet string) game.SceneAnswers {
	return game.SceneAnswers{"what": {"The Lady of Dawn"}, "possible": {"yes"}, "block": {block}, "name": {name}, "distance_feet": {feet}}
}

// allyTable is a cleric with this much gold whom Vesh has just come to, a Couatl.
func allyTable(t *testing.T, gold int, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "cleric", append(spells, planarAlly)...)
	s.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_gold',$2::int) WHERE player_character_id=$1 AND quantity>0 AND properties ? 'srd521_gold'`, s.actor, gold)
	has(t, outcomes(s.trip(planarAlly, 6, answered("Vesh", "Couatl", "30"))), "Vesh: appears 30 feet from you. It is a Celestial, and it waits to hear what you ask of it")
	s.made("Vesh")
	return s
}

// haggles is a bargain with the character's only ally.
func (s sceneTable) haggles(what, unit, count, gp string) game.SceneAnswers {
	s.t.Helper()
	return game.SceneAnswers{"of": {s.servant(planarAlly).Cast.String()}, "what": {what}, "goes": {"along"}, "possible": {"yes"}, "unit": {unit}, "count": {count}, "gp": {gp}}
}

// gone says that a creature lives, in no place of the story, and serves nobody.
func (s sceneTable) gone(name string) bool {
	s.t.Helper()
	return s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND location_id IS NULL AND NOT COALESCE(properties,'{}'::jsonb) ?| ARRAY['srd521_summon','srd521_target']`, s.names[name]) == 1 && len(s.storyMagic()) == 0
}

// The storyteller says whether anything comes, and what. It is free to do as it likes.
func TestIntegrationPlanarAllyComes(t *testing.T) {
	s := travelTable(t, "cleric", planarAlly)
	cast := castIntent(planarAlly, 6)
	s.refused(cast, "Say whom you beseech, and ask the storyteller what answers.")
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || len(form.Fields) != 6 || len(form.StatBlocks) < 30 {
		t.Fatalf("%+v", form)
	}
	no := game.SceneAnswers{"what": {"The Lady of Dawn"}, "possible": {"no"}, "why": {"The Lady is angry with you"}}
	s.must(s.answer(form, no))
	s.refused(cast, "The storyteller says that nothing comes: The Lady is angry with you.")
	s.mustRefuse(s.shown(cast).SceneForm, answered("Vesh", "Brown Bear", "30"), "Planar Ally brings a Celestial, an Elemental or a Fiend.")
	s.mustRefuse(s.shown(cast).SceneForm, answered("Vesh", "Couatl", "61"), "")

	before := s.clock()
	has(t, outcomes(s.trip(planarAlly, 6, answered("Vesh", "Couatl", "30"))), "“The Lady of Dawn”", "Vesh: appears 30 feet from you. It is a Celestial, and it waits to hear what you ask of it")
	if s.clock() != before+600 || s.slotsSpent(6) != 1 {
		t.Fatalf("%d seconds, %d slots", s.clock()-before, s.slotsSpent(6))
	}
	s.made("Vesh")
	if m := s.servant(planarAlly); m.Until != 0 || m.Servant.ID != s.names["Vesh"] || m.Servant.Block != "couatl" || s.hp(s.names["Vesh"]) != 60 || s.serves("Vesh", planarAlly) {
		t.Fatalf("%+v with %d Hit Points", m, s.hp(s.names["Vesh"]))
	}
	s.mustBe(s.whereabouts("Bram", "Vesh"), "Bram", "Vesh")
	has(t, s.shownMagic(planarAlly), "Vesh waits to hear what you ask of it", "it stays here when you leave")
	if strings.Contains(s.shownMagic(planarAlly), "Couatl") {
		t.Fatal("the player reads its stat block")
	}
	s.mustTell("has called Vesh with Planar Ally, a Celestial (stat block Couatl) that this being sent: “The Lady of Dawn”. It is under no compulsion, and nobody commands it")
	s.mustTell("It goes home to its own plane for good with end_magic, at once if the two can't agree")
	// Edda knows what it is, and nobody has to say so. It is no ally in a fight yet.
	s.attends("Vesh", 30)
	if strings.Contains(s.tells(), "Your servants") {
		t.Fatal("it serves already")
	}

	// It stays when the character leaves, and comes home without a bargain.
	s.passes(day)
	if m := s.servant(planarAlly); m.Until != 0 {
		t.Fatalf("%+v", m)
	}
	has(t, s.follow(sendHome), "Vesh goes back to its home plane")
	if !s.gone("Vesh") {
		t.Fatalf("still here: %+v", s.storyMagic())
	}
	s.refused(cast, "Say whom you beseech, and ask the storyteller what answers.")
}

// The two agree on a service for a price. The ally does it, and goes home when its time is
// over.
func TestIntegrationPlanarAllyBargains(t *testing.T) {
	s := allyTable(t, 3500)
	ask := castIntent(bargain, 0)
	const say = "Say which service you ask for, and ask the storyteller what your ally wants for it."
	s.refused(ask, say)
	form := s.shown(ask).SceneForm
	if form == nil || !form.Needed || len(form.Fields) != 9 || len(form.Fields[0].Options) != 1 {
		t.Fatalf("%+v", form)
	}
	of := s.haggles("", "", "", "")["of"]
	s.must(s.answer(form, game.SceneAnswers{"of": of, "what": {"Storm the gates of Dis"}, "goes": {"along"}, "possible": {"no"}, "why": {"It would be its death"}}))
	s.refused(ask, "Vesh doesn't agree: It would be its death. Ask for something else, or send it home.")
	s.mustRefuse(s.shown(ask).SceneForm, s.haggles("Guide us", "days", "11", "0"), "A service counted in days lasts 10 at most.")
	s.mustRefuse(s.shown(ask).SceneForm, s.haggles("Guide us", "hours", "25", "0"), "A service counted in hours lasts 24 at most.")

	s.must(s.answer(s.shown(ask).SceneForm, s.haggles("Guide us through the Ashlands", "hours", "4", "4000")))
	s.refused(ask, "Vesh asks for 4000 GP, and you have 3500 GP.")
	price := s.haggles("Guide us through the Ashlands", "hours", "3", "3000")
	price["wants"] = []string{"A gift to the shrine at Lorn"}
	s.must(s.answer(s.shown(ask).SceneForm, price))
	p := s.previewIntent(ask)
	if !p.Available {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Vesh serves you for up to 3 hours: “Guide us through the Ashlands”. It wants 3000 GP and “A gift to the shrine at Lorn” for that. You pay the gold now, and have 500 GP left.")
	before, slots := s.clock(), s.slotsSpent(6)
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))), "Vesh: agrees to serve you for up to 3 hours: “Guide us through the Ashlands”. It gets 3000 GP and “A gift to the shrine at Lorn” for that")
	if s.purse() != "500" || s.clock() != before || s.slotsSpent(6) != slots {
		t.Fatalf("%s GP left after %d seconds", s.purse(), s.clock()-before)
	}
	if m := s.servant(planarAlly); m.Until != before+3*3600 || !s.serves("Vesh", planarAlly) || m.What != "Guide us through the Ashlands" {
		t.Fatalf("%+v", m)
	}
	has(t, s.shownMagic(planarAlly), "Vesh serves you", "3 hours", "Guide us through the Ashlands")
	s.mustTell("has the service of Vesh through Planar Ally, a Celestial (stat block Couatl), for 3 hours more. They agreed on this: “Guide us through the Ashlands”. It got 3000 GP and “A gift to the shrine at Lorn” for it. It is here, and goes along with the character")
	if s.lists(bargain) {
		t.Fatal("a second bargain")
	}

	// It goes along, and home when the three hours are over.
	from := uuid.MustParse(s.text(`SELECT current_location_id::text FROM player_characters WHERE id=$1`, s.actor))
	s.goesTo(s.actor, "The moor")
	moor := uuid.MustParse(s.text(`SELECT current_location_id::text FROM player_characters WHERE id=$1`, s.actor))
	s.must(game.SettleStoryMove(t.Context(), testPool, s.campaign, s.actor, &from, moor))
	s.mustBe("me at The moor, Vesh at The moor", "Vesh")
	s.passes(3*3600 - 60)
	if !s.serves("Vesh", planarAlly) {
		t.Fatal("the service ended early")
	}
	s.passes(60)
	if !s.gone("Vesh") || s.hp(s.names["Vesh"]) != 60 {
		t.Fatalf("still here: %+v", s.storyMagic())
	}
}

// The storyteller answers for the being and for its ally, and never for the player.
func TestIntegrationStorytellerPlaysAPlanarAlly(t *testing.T) {
	s := travelTable(t, "cleric", planarAlly)
	teller := &sceneTeller{replies: []map[string]any{
		{"possible": "yes", "block": "Couatl", "name": "Vesh", "distance_feet": 30},
		{"possible": "yes", "unit": "hours", "count": 2, "gp": 0, "wants": "A song at the shrine"},
	}}
	cast := castIntent(planarAlly, 6)
	s.must(s.asks(teller, s.shown(cast).SceneForm, game.SceneAnswers{"what": {"The Lady of Dawn"}}, ""))
	has(t, teller.question(), "Whom you beseech", "The Lady of Dawn", "does it send help?", "The creature's own name", "a Celestial, an Elemental or a Fiend loyal to that being")
	has(t, s.ruled(), "The storyteller ruled that Vesh, a Celestial, answers your Planar Ally.")
	p := s.previewIntent(cast)
	if !p.Available {
		t.Fatalf("%+v", p)
	}
	s.roll(s.request(p, p.Targets[0].ID))
	s.made("Vesh")

	ask := castIntent(bargain, 0)
	of := []string{s.servant(planarAlly).Cast.String()}
	s.must(s.asks(teller, s.shown(ask).SceneForm, game.SceneAnswers{"of": of, "what": {"Find the lost bell"}, "goes": {"stays"}}, ""))
	has(t, teller.question(), "Find the lost bell", "does it agree to that for a price?", "100 for each minute, 1000 for each hour or 10000 for each day")
	has(t, s.ruled(), "The storyteller ruled that Vesh does this for “A song at the shrine”: “Find the lost bell”. It serves up to 2 hours.")
	s.trip(bargain, 0, nil)
	if m := s.servant(planarAlly); m.Until != s.clock()+2*3600 || !s.summonOf(s.names["Vesh"]).Stays {
		t.Fatalf("%+v", m)
	}
}

// An ally can stay behind, and serve for nothing. The story or its caster sends it home, and
// no Dispel Magic does.
func TestIntegrationPlanarAllyServesForNothing(t *testing.T) {
	s := allyTable(t, 10, srd521.DispelMagicLow)
	free := s.haggles("Watch over the shrine", "days", "10", "0")
	free["goes"] = []string{"stays"}
	has(t, outcomes(s.trip(bargain, 0, free)), "agrees to serve you for up to 10 days: “Watch over the shrine”. It gets nothing for that")
	if m := s.servant(planarAlly); m.Until != s.clock()+10*day || s.purse() != "10" {
		t.Fatalf("%+v", m)
	}
	s.mustTell("It is here, and stays here when the character leaves")
	s.attends("Vesh", 30)
	s.dispels(3, "Vesh", 20)
	if !s.serves("Vesh", planarAlly) {
		t.Fatal("Dispel Magic takes an ally away")
	}
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Planar Ally", Which: "Vesh", Reason: "the shrine is safe"}); err != nil {
		t.Fatal(err)
	}
	if !s.gone("Vesh") {
		t.Fatalf("still here: %+v", s.storyMagic())
	}
}

// An ally that dies serves nobody any longer, whether it has agreed to anything or not.
func TestIntegrationPlanarAllyDies(t *testing.T) {
	for _, agreed := range []bool{false, true} {
		s := allyTable(t, 10)
		if agreed {
			s.trip(bargain, 0, s.haggles("Guard me", "hours", "1", "0"))
		}
		s.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, s.names["Vesh"])
		s.passes(60)
		if len(s.storyMagic()) != 0 {
			t.Fatalf("%+v", s.storyMagic())
		}
	}
}

// An ally can be bound, whether it has agreed to anything or not, and is no ally then.
func TestIntegrationPlanarBindingOnAnAlly(t *testing.T) {
	for _, agreed := range []bool{false, true} {
		s := allyTable(t, 10, planarBinding)
		s.exec(`UPDATE items SET quantity=9 WHERE id=$1`, s.component(srd521.BindingJewelID, srd521.BindingJewelMinGP))
		if agreed {
			s.trip(bargain, 0, s.haggles("Guard me", "hours", "5", "0"))
		}
		s.attends("Vesh", 30)
		has(t, outcomes(s.trip(planarBinding, 5, obeys("Vesh", "Guard me"), 1)), "Vesh: fails its Charisma saving throw. It is bound to serve you")
		if live := s.storyMagic(); len(live) != 1 || live[0].Spell != planarBinding || live[0].Until != s.clock()+day || !s.serves("Vesh", planarBinding) {
			t.Fatalf("agreed %v: %+v", agreed, live)
		}
	}
}

// In a fight an ally is on its caster's side once the two have agreed, with an Initiative
// of its own.
func TestIntegrationPlanarAllyInAFight(t *testing.T) {
	s := allyTable(t, 10)
	s.trip(bargain, 0, s.haggles("Fight beside me", "hours", "1", "0"))
	s.meets("Foe")
	s.admit("brown-bear", s.names["Foe"], 30, "none")
	start := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	has(t, strings.Join(start.Options, " "), "Vesh serves you and fights on your side: it has its own initiative.")
	s.confirm(s.request(start, s.names["Foe"]), 2)
	if !s.encounter().IsAlly(s.names["Vesh"]) {
		t.Fatalf("%+v", s.encounter().Actors)
	}
	s.refused(castIntent(sendHome, 0), "That waits until the fight is over.")
	s.featureTable.act(combat.EncounterCommandUndead, planarAlly+":attack", uuid.Nil)
	has(t, s.misses()+s.misses(), "Vesh attacks Foe: ")
	s.featureTable.act(combat.EncounterCommandUndead, planarAlly+":dodge", uuid.Nil)
	has(t, s.misses(), "Vesh takes the Dodge action")

	// Its time is up in the middle of the fight.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic,0,until}',to_jsonb($2::int)) WHERE id=$1`, s.actor, s.clock()+7)
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_summon,controlled_until}',to_jsonb($2::int)) WHERE id=$1`, s.names["Vesh"], s.clock()+7)
	told := ""
	for range 3 {
		told += s.misses()
	}
	if strings.Count(told, "Vesh goes back to its home plane.") != 1 || !s.gone("Vesh") || s.encounter().Status != "active" || s.encounter().IsAlly(s.names["Vesh"]) {
		t.Fatalf("%s: %+v", told, s.storyMagic())
	}
	if s.hp(s.names["Vesh"]) != 60 {
		t.Fatalf("it went home with %d Hit Points", s.hp(s.names["Vesh"]))
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: planarAlly + ":attack"}, "No creature that serves you")
}
