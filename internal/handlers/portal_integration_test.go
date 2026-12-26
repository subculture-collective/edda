//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	gateOpen = srd521.GateSpell + ":" + srd521.GateOpen
	gateName = srd521.GateSpell + ":" + srd521.GateName
	gateStep = srd521.GateSpell + ":" + srd521.StoryStep
	gateSend = srd521.GateSpell + ":" + srd521.StorySend
)

// brass is a Gate to a place on another plane that is new to the story.
func brass() game.SceneAnswers {
	return game.SceneAnswers{"thing": {"Before the altar, its front to the door"}, "wide": {"20"}, "to": {"other"}, "what": {"The great bazaar of the City of Brass"}, "possible": {"yes"},
		"place": {"The Brass Bazaar"}, "sees": {"Copper stalls under a burning sky."}, "plane": {"the Elemental Plane of Fire"}}
}

// A Gate links two places on two planes for a minute. Whoever goes through its front on
// either side is on the other.
func TestIntegrationGateLinksTwoPlanes(t *testing.T) {
	s := travelTable(t, "wizard", srd521.GateSpell)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	cast := castIntent(gateOpen, 9)
	s.refused(cast, "Gate needs a diamond you own recorded at 5000 GP or more.")
	diamond := s.component(srd521.RevivifyDiamondID, 4999)
	s.refused(cast, "Gate needs a diamond")
	s.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','5000') WHERE id=$1`, diamond)
	s.refused(cast, "Say where Gate goes, and ask the storyteller whether it can.")

	form := s.shown(cast).SceneForm
	if !strings.Contains(form.Help, "on the Material Plane. Planes in this story so far: Material Plane.") || strings.Contains(form.Help, "rod") {
		t.Fatalf("help: %s", form.Help)
	}
	for field, bad := range map[string][2]string{
		"wide":  {"21", "20"},
		"plane": {"the Material Plane", "The character is on the Material Plane already."},
		"sees":  {"", ""},
	} {
		wrong := brass()
		wrong[field] = []string{bad[0]}
		s.mustRefuse(form, wrong, bad[1])
	}

	// A ruler of that plane keeps the portal shut, and the player hears why.
	shut := brass()
	shut["possible"], shut["why"] = []string{"no"}, []string{"The sultan suffers no portals in his city"}
	s.must(s.answer(form, shut))
	s.refused(cast, "The storyteller says that can't be done: The sultan suffers no portals in his city.")

	r := s.trip(gateOpen, 9, brass())
	if got := outcomes(r); !strings.HasPrefix(got, "Gate: “20 feet across, Before the altar, its front to the door”. It leads to The Brass Bazaar. Through the portal: “Copper stalls under a burning sky.”.") {
		t.Fatalf("the portal: %s", got)
	}
	s.mustBe("me at " + home)
	if s.number(`SELECT count(*)::int FROM items WHERE id=$1 AND quantity=1`, diamond) != 1 {
		t.Fatal("the diamond is spent")
	}
	if live := s.shownMagic(srd521.GateSpell); !strings.Contains(live, "(to The Brass Bazaar)") {
		t.Fatalf("on the sheet: %q", live)
	}

	// The caster can stay while others go. Who does is the storyteller's word.
	s.refused(castIntent(gateSend, 0), "Say who goes through first.")
	form = s.shown(castIntent(gateSend, 0)).SceneForm
	if form.Title != "Who goes through" {
		t.Fatalf("%+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"who": {}}, "Say who goes through.")
	s.must(s.answer(form, game.SceneAnswers{"who": {"Bram"}, "near": {}}))
	s.refused(castIntent(gateSend, 0), "Nobody you named goes through now.")
	s.must(s.answer(s.shown(castIntent(gateSend, 0)).SceneForm, game.SceneAnswers{"who": {"Bram", "Ash"}, "near": {"Bram"}}))
	if said := s.follow(gateSend); said != "Ash, Bram went through, to The Brass Bazaar. You stay where you are" {
		t.Fatalf("sent: %s", said)
	}
	s.mustBe("me at "+home+", Ash at The Brass Bazaar, Bram at The Brass Bazaar, Hound at "+home, "Ash", "Bram", "Hound")

	// The caster goes through, keeps concentrating, and comes back.
	before := s.resources()
	s.must(s.answer(s.shown(castIntent(gateStep, 0)).SceneForm, game.SceneAnswers{"who": {"Hound"}}))
	if said := s.follow(gateStep); said != "you go through the front of the portal. You are on the Elemental Plane of Fire now, in or near The Brass Bazaar with Hound" || s.resources() != before {
		t.Fatalf("through: %s", said)
	}
	s.mustBe("me at The Brass Bazaar, Hound at The Brass Bazaar", "Hound")
	if live := s.shownMagic(srd521.GateSpell); !strings.Contains(live, "(to "+home+")") {
		t.Fatalf("on the other side: %q", live)
	}
	if told := s.tells(); !strings.Contains(told, "can go back through it to "+home) {
		t.Fatalf("the storyteller hears: %s", told)
	}
	s.must(s.answer(s.shown(castIntent(gateStep, 0)).SceneForm, game.SceneAnswers{"who": {}}))
	if said := s.follow(gateStep); said != "you go through the front of the portal. You are on the Material Plane now, in or near "+home {
		t.Fatalf("back: %s", said)
	}
	s.mustBe("me at "+home+", Hound at The Brass Bazaar", "Hound")

	// It closes after a minute.
	s.passes(60)
	if live := s.shownMagic(srd521.GateSpell); live != "" {
		t.Fatalf("still open: %s", live)
	}
	s.refused(castIntent(gateStep, 0), "")
	s.mustBe("me at " + home)
}

// In a fight the way to the portal costs movement, and going through leaves the fight.
func TestIntegrationGateLeavesAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.GateSpell)
	s.component(srd521.RevivifyDiamondID, 5000)
	s.ambush()
	r := s.trip(gateOpen, 9, brass())
	if got := outcomes(r); !strings.Contains(got, "It leads to The Brass Bazaar.") || s.encounter().Status != "active" {
		t.Fatalf("the portal: %s", got)
	}
	step := castIntent(gateStep, 0)
	s.refused(step, "Ask the storyteller how much movement it takes to go through the portal.")
	form := s.shown(step).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"steps": {"12"}}, "steps of 5 feet")
	s.must(s.answer(form, game.SceneAnswers{"steps": {"60"}}))
	s.refused(step, "insufficient movement")
	s.must(s.answer(s.shown(step).SceneForm, game.SceneAnswers{"steps": {"25"}}))
	p := s.previewIntent(step)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].Amount != 25 || !strings.Contains(strings.Join(p.Options, " "), "You leave the fight.") {
		t.Fatalf("%+v", p)
	}
	s.refused(castIntent(gateSend, 0), "That waits until the fight is over.")
	if said := s.follow(gateStep); said != "you go through the front of the portal. You are on the Elemental Plane of Fire now, in or near The Brass Bazaar, out of the fight" {
		t.Fatalf("through: %s", said)
	}
	s.mustBe("me at The Brass Bazaar")
}

// A Gate opened with a creature's name brings the creature, and gives no power over it.
func TestIntegrationGateBringsANamedCreature(t *testing.T) {
	s := travelTable(t, "cleric", srd521.GateSpell)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	s.component(srd521.RevivifyDiamondID, 5000)
	cast := castIntent(gateName, 9)
	s.refused(cast, "Say where Gate goes")
	named := func(name string) game.SceneAnswers {
		return game.SceneAnswers{"thing": {"In the yard"}, "wide": {"10"}, "what": {name}, "possible": {"yes"}, "sees": {"A white hall."}, "far": {"15"}}
	}
	form := s.shown(cast).SceneForm
	if form.Title != "Whom Gate brings" || len(form.StatBlocks) == 0 || slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "to" }) {
		t.Fatalf("%+v", form)
	}
	// Whoever is on this plane, dead or unknown to the rules stays where they are.
	s.mustRefuse(form, named("bram"), "Bram is on the Material Plane too, and the spell brings only a creature from another plane.")
	s.mustRefuse(form, named("ash"), "Ash is on the Material Plane too")
	s.meets("Old Tam")
	s.exec(`UPDATE npcs SET alive=false,hp=0 WHERE id=$1`, s.names["Old Tam"])
	form = s.shown(cast).SceneForm
	s.mustRefuse(form, named("old tam"), "Old Tam is dead in this story.")
	s.mustRefuse(form, named("Zerachiel"), "Say which stat block the creature has.")
	stranger := named("Zerachiel")
	stranger["block"] = []string{"Deva"}
	s.mustRefuse(form, stranger, "Name the new place, and say what the character finds there.")
	nick := named("The Old Wolf")
	nick["possible"], nick["why"] = []string{"no"}, []string{"Nothing answers to that"}
	s.must(s.answer(form, nick))
	s.refused(cast, "The storyteller says that can't be done: Nothing answers to that.")
	if said := s.ruled(); said != "The GM ruled that Gate doesn't open beside “The Old Wolf”. Nothing answers to that." {
		t.Fatalf("history: %s", said)
	}

	// A creature that is new to the story comes from the place the storyteller names. The
	// form the player reads says nothing of that.
	stranger["place"], stranger["plane"] = []string{"The Silver Hall"}, []string{"Mount Celestia"}
	s.must(s.answer(s.shown(cast).SceneForm, stranger))
	shown := s.encode(s.shown(cast))
	if strings.Contains(shown, "The Silver Hall") || strings.Contains(shown, "Mount Celestia") || strings.Contains(shown, "A white hall") {
		t.Fatalf("the player reads too much: %s", shown)
	}
	r := s.trip(gateName, 9, nil)
	if got := outcomes(r); !strings.Contains(got, "Gate: “10 feet across, In the yard”. It leads to The Silver Hall.") || !strings.HasSuffix(got, "Zerachiel: comes through the portal and stands 15 feet from you. You have no power over it, and it does as it likes") {
		t.Fatalf("brought: %s", got)
	}
	s.names["Zerachiel"] = uuid.MustParse(s.word(`SELECT id::text FROM npcs WHERE campaign_id=$1 AND name='Zerachiel' AND alive AND hp>0 AND NOT COALESCE(properties,'{}'::jsonb) ? 'srd521_summon'`, s.campaign))
	s.mustBe("me at "+home+", Zerachiel at "+home, "Zerachiel")

	// It can go back, and come again by the name the story knows.
	s.must(s.answer(s.shown(castIntent(gateSend, 0)).SceneForm, game.SceneAnswers{"who": {"Zerachiel"}, "near": {"Zerachiel"}}))
	if said := s.follow(gateSend); said != "Zerachiel went through, to The Silver Hall. You stay where you are" {
		t.Fatalf("home again: %s", said)
	}
	if s.number(`SELECT count(*)::int FROM locations WHERE campaign_id=$1 AND name='The Silver Hall' AND player_visited`, s.campaign) != 0 {
		t.Fatal("nobody of the party was there")
	}
	s.refill()
	s.must(s.answer(s.shown(cast).SceneForm, named(" zerachiel ")))
	// It left since: the answer no longer holds.
	s.exec(`UPDATE npcs SET location_id=NULL WHERE id=$1`, s.names["Zerachiel"])
	s.refused(cast, "Say the name again: things have changed since the storyteller answered.")
	s.exec(`UPDATE npcs SET location_id=(SELECT id FROM locations WHERE campaign_id=$2 AND name='The Silver Hall') WHERE id=$1`, s.names["Zerachiel"], s.campaign)
	r = s.trip(gateName, 9, nil)
	if got := outcomes(r); !strings.Contains(got, "Zerachiel: comes through the portal") || s.number(`SELECT count(*)::int FROM npcs WHERE campaign_id=$1 AND name='Zerachiel'`, s.campaign) != 1 {
		t.Fatalf("again: %s", got)
	}
	s.mustBe("me at "+home+", Zerachiel at "+home, "Zerachiel")
}
