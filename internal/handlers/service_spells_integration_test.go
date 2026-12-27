//go:build integration

package handlers_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

const (
	planarBinding = srd521.PlanarBindingSpell
	simulacrum    = srd521.SimulacrumSpell
	order         = ":" + srd521.StoryOrder
	repair        = ":" + srd521.StoryRepair
)

// serviceTable is a wizard with the components of several castings.
func serviceTable(t *testing.T, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "wizard", append(spells, srd521.DispelMagicLow)...)
	s.exec(`UPDATE items SET quantity=9 WHERE id=ANY($1)`, []uuid.UUID{s.component(srd521.BindingJewelID, srd521.BindingJewelMinGP), s.component(srd521.RubyDustID, srd521.SimulacrumDustGP)})
	return s
}

// obeys answers whom the spell takes and what the servant is ordered to do.
func obeys(who, what string) game.SceneAnswers {
	return game.SceneAnswers{"of": {who}, "what": {what}, "goes": {"along"}, "possible": {"yes"}}
}

// servant is the caster's only servant of a spell.
func (s sceneTable) servant(spell string) game.StoryMagic {
	s.t.Helper()
	var out []game.StoryMagic
	for _, m := range s.storyMagic() {
		if m.Spell == spell && m.Servant != nil {
			out = append(out, m)
		}
	}
	if len(out) != 1 {
		s.t.Fatalf("%d servants of %s: %+v", len(out), spell, s.storyMagic())
	}
	return out[0]
}

// serves says whether a creature's row holds the bond of this spell.
func (s sceneTable) serves(name, spell string) bool {
	s.t.Helper()
	return s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND properties->'srd521_summon'->>'source'=$2`, s.names[name], spell) == 1
}

// attends has the storyteller say that a servant is this near. Edda knows what it is.
func (s sceneTable) attends(name string, feet int) {
	s.t.Helper()
	form := s.form(companySubject)
	if slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == s.block(name) }) {
		s.t.Fatalf("the form asks what %s is", name)
	}
	s.must(s.answer(form, game.SceneAnswers{"here": {name}, "distance_feet": {strconv.Itoa(feet)}}))
}

// Planar Binding holds a Celestial, an Elemental, a Fey or a Fiend that stays within 60
// feet for the hour of the casting and fails its save (#1628).
func TestIntegrationPlanarBindingTakesOneExtraplanarCreature(t *testing.T) {
	s := serviceTable(t, planarBinding)
	cast := castIntent(planarBinding, 5)
	s.meets("Pip")
	s.here("Sprite", 61, "Pip")
	s.refused(cast, "No Celestial, Elemental, Fey or Fiend you know of is within 60 feet of you.")
	s.here("Cat", 60, "Pip")
	s.refused(cast, "Pip is no Celestial, Elemental, Fey or Fiend, and Planar Binding binds only those.")
	s.here("Sprite", 60, "Pip")
	s.refused(cast, "Say which creature the spell binds and what you order it to do first, and ask the storyteller whether it stays in range.")
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || len(form.Fields) != 5 || len(form.Fields[0].Options) != 1 {
		t.Fatalf("%+v", form)
	}
	s.mustRefuse(form, obeys("Bram", "Guard me"), "")
	no := obeys("Pip", "Guard me")
	no["possible"], no["why"] = []string{"no"}, []string{"It flies off after ten minutes"}
	s.must(s.answer(form, no))
	s.refused(cast, "The storyteller says that can't be done: It flies off after ten minutes.")

	// It resists: the slot and the jewel are gone, and it stays as free as it was.
	before := s.clock()
	has(t, outcomes(s.trip(planarBinding, 5, obeys("Pip", "Guard me"), 20)), "Pip: succeeds on its Charisma saving throw and isn't bound")
	if s.left(srd521.BindingJewelID) != 8 || s.slotsSpent(5) != 1 || len(s.storyMagic()) != 0 || s.serves("Pip", planarBinding) || s.clock() != before+3600 {
		t.Fatalf("%d jewels, %d slots, %+v after %d", s.left(srd521.BindingJewelID), s.slotsSpent(5), s.storyMagic(), s.clock()-before)
	}
	s.refused(cast, "Say which creature the spell binds")

	s.here("Sprite", 60, "Pip")
	before = s.clock()
	has(t, outcomes(s.trip(planarBinding, 5, obeys("Pip", "Guard me"), 1)), "Pip: fails its Charisma saving throw. It is bound to serve you")
	if s.left(srd521.BindingJewelID) != 7 || !s.serves("Pip", planarBinding) || s.hp(s.names["Pip"]) != 10 {
		t.Fatalf("%d jewels, %d Hit Points", s.left(srd521.BindingJewelID), s.hp(s.names["Pip"]))
	}
	if m := s.servant(planarBinding); m.Until != before+3600+day || m.Servant.ID != s.names["Pip"] || m.What != "Guard me" {
		t.Fatalf("%+v", m)
	}
	has(t, s.shownMagic(planarBinding), "Guard me", "Pip serves you", "24 hours")
	s.mustTell("has bound Pip to its service with Planar Binding, for 24 hours more")
	s.mustTell("The spell makes it no friendlier")
	s.mustTell("Its order now: “Guard me”. It is here, and goes along with the character")
	if strings.Contains(s.tells(), "Your servants") || s.offers(planarBinding, 5, "Pip") {
		t.Fatal("Pip can be bound twice")
	}

	// It goes its own way when the day is over.
	s.passes(day - 60)
	if !s.serves("Pip", planarBinding) {
		t.Fatal("the binding ended early")
	}
	s.passes(60)
	if s.serves("Pip", planarBinding) || len(s.storyMagic()) != 0 || s.hp(s.names["Pip"]) != 10 {
		t.Fatalf("still bound: %+v", s.storyMagic())
	}
}

// A bound creature follows its last order, at the caster's side or away from it (#1629).
func TestIntegrationPlanarBindingOrders(t *testing.T) {
	s := serviceTable(t, planarBinding)
	home := s.whereabouts("Bram")
	s.meets("Pip")
	s.here("Sprite", 30, "Pip")
	s.trip(planarBinding, 5, obeys("Pip", "Guard me"), 1)
	m := s.servant(planarBinding)
	what := func(what, goes string) game.SceneAnswers {
		return game.SceneAnswers{"of": {m.Cast.String()}, "what": {what}, "goes": {goes}}
	}
	clock := s.clock()
	has(t, outcomes(s.trip(planarBinding+order, 0, what("Watch this door until I am back", "stays"))), "Pip: follows a new order: “Watch this door until I am back”")
	if s.clock() != clock || s.slotsSpent(5) != 0 {
		t.Fatal("an order takes time or a slot")
	}
	s.mustTell("Its order now: “Watch this door until I am back”. It is here, and stays here when the character leaves")

	// The story moves the character, and Pip stays at the door.
	from := s.text(`SELECT current_location_id::text FROM player_characters WHERE id=$1`, s.actor)
	walk := func() {
		t.Helper()
		here, moor := uuid.MustParse(from), uuid.Nil
		s.goesTo(s.actor, "The moor")
		moor = uuid.MustParse(s.text(`SELECT current_location_id::text FROM player_characters WHERE id=$1`, s.actor))
		s.must(game.SettleStoryMove(t.Context(), testPool, s.campaign, s.actor, &here, moor))
	}
	walk()
	s.mustBe("me at The moor, Hound at The moor, Pip at "+strings.TrimPrefix(strings.Split(home, ", ")[1], "Bram at "), "Hound", "Pip")
	s.mustTell("It is not here (npc_id " + s.names["Pip"].String() + "), but at ")
	s.mustTell("Once it has done all it was told, it travels to the character to say so")
	s.refused(castIntent(planarBinding+order, 0), "")
	// On another plane it goes back to where it was bound.
	s.exec(`UPDATE locations SET properties=COALESCE(properties,'{}'::jsonb)||jsonb_build_object($2::text,'Feywild') WHERE id=(SELECT location_id FROM npcs WHERE id=$1)`, s.names["Pip"], srd521.PlaneKey)
	s.mustTell("on another plane than the character. Once it has done all it was told, it goes back to where it was bound")
	s.exec(`UPDATE locations SET properties=properties-$2::text WHERE id=(SELECT location_id FROM npcs WHERE id=$1)`, s.names["Pip"], srd521.PlaneKey)

	// Back at the door, it is told to come along.
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, uuid.MustParse(from))
	s.trip(planarBinding+order, 0, what("Come along and say nothing", "along"))
	walk()
	s.mustBe("me at The moor, Pip at The moor", "Pip")

	// The caster lets it go.
	s.follow(planarBinding + ":" + srd521.StoryEnd)
	if s.serves("Pip", planarBinding) || len(s.storyMagic()) != 0 || s.hp(s.names["Pip"]) != 10 {
		t.Fatalf("still bound: %+v", s.storyMagic())
	}
}

// A willing creature makes no save. A new casting on a bound one replaces the old binding.
func TestIntegrationPlanarBindingOnAWillingCreature(t *testing.T) {
	s := serviceTable(t, planarBinding, polymorph)
	s.meets("Pip")
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Pip"}, "willing": {"Pip"}, "distance_feet": {"30"}, s.block("Pip"): {"Sprite"}}))
	has(t, outcomes(s.trip(planarBinding, 5, obeys("Pip", "Guard me"))), "Pip: is bound to serve you")
	first := s.servant(planarBinding)
	s.attends("Pip", 30)
	has(t, strings.Join(s.previewIntent(castIntent(polymorph+":frog", 4)).Options, " "), "Pip is a servant, and Edda can't give those another shape.")
	has(t, outcomes(s.trip(planarBinding, 6, obeys("Pip", "Guard the door"), 20)), "Pip: succeeds on its Charisma saving throw")
	if m := s.servant(planarBinding); m.Cast != first.Cast || m.What != "Guard me" {
		t.Fatalf("%+v", m)
	}
	s.attends("Pip", 30)
	s.trip(planarBinding, 6, obeys("Pip", "Guard the door"), 1)
	if m := s.servant(planarBinding); m.Cast == first.Cast || m.What != "Guard the door" || m.Until != s.clock()+10*day {
		t.Fatalf("%+v", m)
	}
}

// Travel from the character sheet takes the caster's creatures along, and leaves one behind
// that was told to stay.
func TestIntegrationTravelTakesServantsAlong(t *testing.T) {
	s := serviceTable(t, planarBinding, simulacrum)
	s.meets("Pip")
	s.here("Sprite", 30, "Pip")
	s.trip(planarBinding, 5, obeys("Pip", "Guard me"), 1)
	s.here("Commoner", 5, "Bram")
	stay := obeys("Bram", "Mind the shop")
	stay["goes"] = []string{"stays"}
	s.trip(simulacrum, 7, stay)
	copied := s.made("Simulacrum of Bram")
	s.exec(`INSERT INTO locations(campaign_id,name,player_known) VALUES($1,'The moor',true)`, s.campaign)
	s.exec(`INSERT INTO location_connections(from_location_id,to_location_id,bidirectional,campaign_id,srd521_route) SELECT p.current_location_id,l.id,true,$1,'{"profile":"travel-route-v1","distance_feet":5280,"terrain":"grassland","good_road":true}' FROM player_characters p, locations l WHERE p.id=$2 AND l.campaign_id=$1 AND l.name='The moor'`, s.campaign, s.actor)
	p := s.previewIntent(game.ActionIntent{Kind: srd521.TravelHour, EntryID: "normal"})
	if !p.Available || len(p.Targets) == 0 {
		t.Fatalf("%+v", p)
	}
	s.confirm(s.request(p, p.Targets[0].ID), 10)
	s.mustBe("me at The moor, Hound at The moor, Pip at The moor, Bram at Gate, "+copied+" at Gate", "Hound", "Pip", "Bram", copied)
}

// A higher slot binds for longer (#1630), and Dispel Magic or the story ends any binding.
func TestIntegrationPlanarBindingLasts(t *testing.T) {
	s := serviceTable(t, planarBinding)
	s.meets("Pip", "Nix")
	for slot, days := range map[int]int{5: 1, 6: 10, 7: 30, 8: 180, 9: 366} {
		s.here("Imp", 30, "Nix")
		s.trip(planarBinding, slot, obeys("Nix", "Fetch my book"), 1, 1)
		if m := s.servant(planarBinding); m.Until != s.clock()+days*day {
			t.Fatalf("a level %d slot binds for %d seconds", slot, m.Until-s.clock())
		}
		if s.summonOf(s.names["Nix"]).ControlledUntil != s.clock()+days*day {
			t.Fatalf("a level %d slot: %+v", slot, s.summonOf(s.names["Nix"]))
		}
		if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Planar Binding", Which: "Nix", Reason: "it found the true name"}); err != nil {
			t.Fatal(err)
		}
		if s.serves("Nix", planarBinding) || len(s.storyMagic()) != 0 {
			t.Fatal("still bound")
		}
	}
	// Two creatures serve at once, each for its own time.
	s.here("Imp", 30, "Nix")
	s.trip(planarBinding, 9, obeys("Nix", "Fetch my book"), 1, 1)
	s.here("Sprite", 30, "Pip")
	s.trip(planarBinding, 5, obeys("Pip", "Guard me"), 1)
	s.passes(day)
	if s.serves("Pip", planarBinding) || !s.serves("Nix", planarBinding) {
		t.Fatal("one binding ended the other")
	}
	s.passes(364 * day)
	if !s.serves("Nix", planarBinding) {
		t.Fatal("a year and a day ended early")
	}
	s.attends("Nix", 30)
	has(t, s.dispels(9, "Nix", 1), "ends on Nix")
	if s.serves("Nix", planarBinding) || len(s.storyMagic()) != 0 {
		t.Fatalf("still bound: %+v", s.storyMagic())
	}
}

// A bound creature fights on the caster's side with its own Initiative, as it was last
// told. Whoever ends the spell in the fight leaves it idle.
func TestIntegrationPlanarBindingInAFight(t *testing.T) {
	s := serviceTable(t, planarBinding)
	s.meets("Pip")
	s.here("Imp", 30, "Pip")
	// It has Magic Resistance.
	s.trip(planarBinding, 5, obeys("Pip", "Guard me"), 1, 1)
	s.meets("Foe")
	s.admit("brown-bear", s.names["Foe"], 30, "none")
	start := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	has(t, strings.Join(start.Options, " "), "Pip serves you and fights on your side: it has its own initiative.")
	s.confirm(s.request(start, s.names["Foe"]), 2)
	if !s.encounter().IsAlly(s.names["Pip"]) {
		t.Fatalf("%+v", s.encounter().Actors)
	}
	s.refused(castIntent(planarBinding+order, 0), "That waits until the fight is over. In a fight, tell your servant to attack or to dodge.")
	has(t, s.featureTable.act(combat.EncounterCommandUndead, planarBinding+":attack", uuid.Nil).Narrative, "Pip")
	has(t, s.misses()+s.misses(), "Pip attacks Foe: Sting")
	s.featureTable.act(combat.EncounterCommandUndead, planarBinding+":dodge", uuid.Nil)
	has(t, s.misses(), "Pip takes the Dodge action")
	s.featureTable.act(combat.EncounterCommandUndead, planarBinding+":attack", uuid.Nil)
	s.follow(planarBinding + ":" + srd521.StoryEnd)
	if s.serves("Pip", planarBinding) || len(s.storyMagic()) != 0 {
		t.Fatalf("still bound: %+v", s.storyMagic())
	}
	s.refill()
	s.refused(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: planarBinding + ":attack"}, "No creature that serves you through Planar Binding is in this encounter within 60 feet of you.")
	if told := s.misses() + s.misses(); strings.Contains(told, "Pip attacks") || s.encounter().Status != "active" {
		t.Fatal(told)
	}
}

// A binding whose time is up in the middle of a fight ends there too.
func TestIntegrationPlanarBindingRunsOutInAFight(t *testing.T) {
	s := serviceTable(t, planarBinding)
	s.meets("Pip")
	s.here("Sprite", 30, "Pip")
	s.trip(planarBinding, 5, obeys("Pip", "Guard me"), 1)
	s.besets("brown-bear", 30, 20, 1, 10)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic,0,until}',to_jsonb($2::int)) WHERE id=$1`, s.actor, s.clock()+7)
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_summon,controlled_until}',to_jsonb($2::int)) WHERE id=$1`, s.names["Pip"], s.clock()+7)
	for range 3 {
		s.misses()
	}
	if s.serves("Pip", planarBinding) || len(s.storyMagic()) != 0 || s.encounter().Status != "active" {
		t.Fatalf("still bound: %+v", s.storyMagic())
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: planarBinding + ":attack"}, "No creature that serves you")
}

// Simulacrum copies a Beast or a Humanoid that stays within 10 feet for the twelve hours,
// with the statistics it has at the end (#1972, #2004).
func TestIntegrationSimulacrumCopiesACreature(t *testing.T) {
	s := serviceTable(t, simulacrum)
	cast := castIntent(simulacrum, 7)
	s.here("Commoner", 11, "Bram")
	s.refused(cast, "No Beast or Humanoid you know of is within 10 feet of you. Edda can't copy a player's character.")
	s.here("Skeleton", 5, "Bram")
	s.refused(cast, "Bram is no Beast or Humanoid, and Simulacrum copies only those.")
	s.exec(`UPDATE npcs SET hp=4 WHERE id=$1`, s.names["Bram"])
	s.trains("Bram", "athletics")
	s.here("Commoner", 10, "Bram")
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || len(form.Fields) != 6 || len(form.Fields[0].Options) != 1 {
		t.Fatalf("%+v", form)
	}
	no := obeys("Bram", "Mind the shop")
	no["possible"], no["why"] = []string{"no"}, []string{"There is no snow in the desert"}
	s.must(s.answer(form, no))
	s.refused(cast, "The storyteller says that can't be done: There is no snow in the desert.")
	answers := obeys("Bram", "Mind the shop")
	answers["friends"] = []string{"Ash and Bram"}
	before := s.clock()
	has(t, outcomes(s.trip(simulacrum, 7, answers)), "Simulacrum of Bram: takes shape out of the snow: a Construct with AC 10 and 2 Hit Points")
	if s.clock() != before+12*3600 || s.left(srd521.RubyDustID) != 8 || s.slotsSpent(7) != 1 {
		t.Fatalf("%d seconds, %d pouches", s.clock()-before, s.left(srd521.RubyDustID))
	}
	copied := s.made("Simulacrum of Bram")
	if s.hp(s.names[copied]) != 2 || !s.serves(copied, simulacrum) || s.number(`SELECT disposition FROM npcs WHERE id=$1`, s.names[copied]) != 100 {
		t.Fatalf("%d Hit Points", s.hp(s.names[copied]))
	}
	if n := s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties->>'`+srd521.TrainingKey+`'='athletics'`, s.names[copied]); n != 1 {
		t.Fatal("the copy lost Bram's Training")
	}
	s.mustBe(s.whereabouts("Bram", copied), "Bram", copied)
	has(t, s.shownMagic(simulacrum), "Mind the shop", "of Bram, 2 of 2 Hit Points")
	s.mustTell("has a simulacrum of Bram, “Simulacrum of Bram”: a Construct made of snow, with the statistics Bram had then and 2 of 2 Hit Points")
	s.mustTell("It is Friendly to the character and to these: “Ash and Bram”")
	s.mustTell("It can't cast Simulacrum, gains no levels and takes no rests")

	// Bram's own fortunes change nothing about the copy, and the copy is no Humanoid.
	s.here("Knight", 5, "Bram")
	if sum := s.summonOf(s.names[copied]); sum.Kind != "commoner" || sum.MaxHP != 2 {
		t.Fatalf("%+v", sum)
	}
	s.attends(copied, 5)
	s.refused(cast, copied+" is no Beast or Humanoid, and Simulacrum copies only those.")

	// The next one ends the first (#1975).
	s.meets("Tom")
	s.here("Cat", 5, "Tom")
	has(t, outcomes(s.trip(simulacrum, 7, obeys("Tom", "Catch mice"))), "Simulacrum of Tom: takes shape out of the snow: a Construct with AC 12 and 1 Hit Points")
	if s.serves(copied, simulacrum) || s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, s.names[copied]) != 0 {
		t.Fatal("two simulacra")
	}
	if m := s.servant(simulacrum); m.Servant.Of != "Tom" || m.What != "Catch mice" {
		t.Fatalf("%+v", m)
	}
	tom := s.made("Simulacrum of Tom")
	s.attends(tom, 5)
	has(t, s.dispels(9, tom, 1), "ends on "+tom)
	if s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, s.names[tom]) != 0 || len(s.storyMagic()) != 0 {
		t.Fatalf("still there: %+v", s.storyMagic())
	}
}

// A simulacrum obeys (#1973). Only a repair right after its maker's Long Rest gives it
// Hit Points, for 100 GP each (#1974).
func TestIntegrationSimulacrumRepair(t *testing.T) {
	s := serviceTable(t, simulacrum)
	s.here("Knight", 5, "Bram")
	has(t, outcomes(s.trip(simulacrum, 7, obeys("Bram", "Hold the bridge"))), "a Construct with AC 18 and 26 Hit Points")
	copied := s.made("Simulacrum of Bram")
	m := s.servant(simulacrum)
	of := []string{m.Cast.String()}
	s.trip(simulacrum+order, 0, game.SceneAnswers{"of": of, "what": {"Hold the gate"}, "goes": {"stays"}, "friends": {"the guards"}})
	s.mustTell("Its order now: “Hold the gate”. It is here, and stays here when the character leaves")
	s.mustTell("Friendly to the character and to these: “the guards”")

	s.exec(`UPDATE npcs SET hp=20 WHERE id=$1`, s.names[copied])
	if s.lists(simulacrum + repair) {
		t.Fatal("a repair without a Long Rest")
	}
	s.passes(day)
	s.featureTable.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if s.hp(s.names[copied]) != 20 {
		t.Fatalf("a rest gives it %d Hit Points", s.hp(s.names[copied]))
	}
	if !s.lists(simulacrum + repair) {
		t.Fatal("no repair after a Long Rest")
	}
	form := s.shown(castIntent(simulacrum+repair, 0)).SceneForm
	if form == nil || len(form.Fields) != 2 {
		t.Fatalf("%+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"of": of, "points": {"7"}}, "")
	s.exec(`UPDATE items SET properties=properties||'{"srd521_gold":399}'::jsonb WHERE player_character_id=$1 AND quantity>0 AND properties ? 'srd521_gold'`, s.actor)
	s.must(s.answer(form, game.SceneAnswers{"of": of, "points": {"4"}}))
	s.refused(castIntent(simulacrum+repair, 0), "That takes components worth 400 GP, and you have 399")
	s.exec(`UPDATE items SET properties=properties||'{"srd521_gold":450}'::jsonb WHERE player_character_id=$1 AND quantity>0 AND properties ? 'srd521_gold'`, s.actor)
	p := s.previewIntent(castIntent(simulacrum+repair, 0))
	if !p.Available {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "You restore 4 Hit Points to Simulacrum of Bram for components worth 400 GP, bought from your coins.")
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))), "regains 4 Hit Points for components worth 400 GP, and has 24 of 26")
	if s.hp(s.names[copied]) != 24 || s.purse() != "50" {
		t.Fatalf("%d Hit Points and %s GP", s.hp(s.names[copied]), s.purse())
	}
	// Later in the day it is too late.
	s.passes(3600)
	if s.lists(simulacrum + repair) {
		t.Fatal("a repair an hour after the rest")
	}
	s.mustTell("Nothing heals it but the character's repair right after a Long Rest")
}

// In a fight a simulacrum shares its maker's Initiative, attacks as its original does, and
// melts at 0 Hit Points (#1973, #1975).
func TestIntegrationSimulacrumInAFight(t *testing.T) {
	s := serviceTable(t, simulacrum)
	s.here("Knight", 5, "Bram")
	s.trip(simulacrum, 7, obeys("Bram", "Protect me"))
	copied := s.made("Simulacrum of Bram")
	s.meets("Foe")
	s.admit("brown-bear", s.names["Foe"], 30, "none")
	start := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	has(t, strings.Join(start.Options, " "), copied+" serves you and fights on your side: it shares your Initiative")
	s.confirm(s.request(start, s.names["Foe"]), 2)
	s.refused(castIntent(simulacrum+order, 0), "That waits until the fight is over.")
	s.featureTable.act(combat.EncounterCommandUndead, simulacrum+":attack", uuid.Nil)
	has(t, s.misses()+s.misses(), copied+" attacks Foe: Greatsword")
	if a := s.actor2(s.names[copied]); a.HP != 26 {
		t.Fatalf("%+v", a)
	}
	id := s.names[copied]
	s.featureTable.act(combat.EncounterCommandUndead, simulacrum+":dodge", uuid.Nil)
	s.stand(copied)
	s.exec(`UPDATE npcs SET hp=2 WHERE id=$1`, id)
	has(t, s.all(19), "Foe attacks "+copied)
	if n := s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, id); n != 0 || len(s.storyMagic()) != 0 {
		t.Fatalf("still there with %s Hit Points: %+v", strconv.Itoa(s.hp(id)), s.storyMagic())
	}
}

// Nothing else mends a simulacrum: a healing spell does nothing for it (#1974).
func TestIntegrationSimulacrumIsNotHealed(t *testing.T) {
	s := travelTable(t, "bard", srd521.CureWoundsSpell, srd521.HealingWordSpell)
	cast := uuid.New()
	summon, _, err := srd521.NewSimulacrum("commoner", "medium", 8, s.actor.String(), cast.String())
	s.must(err)
	s.meets("Flake")
	facts, err := game.SummonTargetFacts(s.actor, game.CohortTarget{Distance: 5, Cover: "none"}, summon.Roster())
	s.must(err)
	s.exec(`UPDATE npcs SET hp=1,properties=jsonb_build_object('srd521_summon',$2::jsonb,'srd521_target',$3::jsonb) WHERE id=$1`, s.names["Flake"], summon, facts)
	s.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_story_magic',$2::jsonb) WHERE id=$1`, s.actor,
		[]game.StoryMagic{{Cast: cast, Spell: simulacrum, What: "Wait", Place: "Here", Servant: &game.ServantRecord{ID: s.names["Flake"], Name: "Flake", Of: "Bram"}}})
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
	s.attends("Flake", 5)
	has(t, s.at(srd521.CureWoundsSpell, 1, "Flake", 3), "Flake: can't regain Hit Points: only a repair after its maker's Long Rest mends a simulacrum")
	has(t, s.at(srd521.HealingWordSpell, 1, "Flake", 3), "can't regain Hit Points")
	if s.hp(s.names["Flake"]) != 1 {
		t.Fatalf("%d Hit Points", s.hp(s.names["Flake"]))
	}
}
