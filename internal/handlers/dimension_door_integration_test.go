//go:build integration

package handlers_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const door = srd521.DimensionDoorSpell

// spot is a storyteller's answer that the way is open to a spot at to.
func spot(to, what string, who ...string) game.SceneAnswers {
	return game.SceneAnswers{"to": {to}, "what": {what}, "who": who, "near": {}, "possible": {"yes"}, "blocked": {"no"}}
}

// Dimension Door ends at the exact spot the player names: in a place they know, in one
// new to the story, or elsewhere in the same place. One willing creature comes along.
func TestIntegrationDimensionDoor(t *testing.T) {
	s := travelTable(t, "wizard", door)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	s.names["mill"], s.names["here"] = s.place("The mill", "building"), s.location()
	cast := castIntent(door, 4)
	s.refused(cast, "Say where Dimension Door goes, and ask the storyteller whether it can.")

	form := s.shown(cast).SceneForm
	to := form.Fields[slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "to" })]
	if len(to.Options) != 3 || to.Options[0].Label != "Another spot in this place" || to.Options[1].Label != "The mill" || to.Options[2].Label != "Another place" {
		t.Fatalf("destinations: %+v", to.Options)
	}
	s.mustRefuse(form, spot("mill", "The loft", "Ash", "Hound"), "Only one other can come along.")
	vague := spot("mill", "")
	delete(vague, "what")
	s.mustRefuse(form, vague, "")

	// The storyteller says whether the way is open. What they say of the spot is theirs.
	p := &sceneTeller{replies: []map[string]any{{"near": []any{}, "possible": "yes", "blocked": "yes"}}}
	s.must(s.asks(p, form, game.SceneAnswers{"to": {s.names["mill"].String()}, "what": {"The loft, 90 feet up"}, "who": {s.names["Ash"].String()}}, ""))
	if q := p.question(); !strings.Contains(q, "The loft, 90 feet up") || !strings.Contains(q, "Is that spot within 500 feet of the character") || !strings.Contains(q, "Is a creature in that spot, or do objects fill it completely?") {
		t.Fatalf("the storyteller was asked:\n%s", q)
	}
	if said := s.ruled(); said != "The storyteller ruled that Dimension Door can go to “The loft, 90 feet up”, at The mill. You want to take Ash along." {
		t.Fatalf("history: %s", said)
	}
	after := s.previewIntent(cast)
	if options := strings.Join(after.Options, " "); !after.Available || !strings.Contains(options, "It goes to “The loft, 90 feet up”, at The mill.") || strings.Contains(options, "taken") {
		t.Fatalf("%v: %s", after.Available, options)
	}
	for _, f := range s.shown(cast).SceneForm.Fields {
		if f.ID == "blocked" && len(f.Value) != 0 {
			t.Fatal("the form says that the spot is taken")
		}
	}
	if body := s.characterBody(); strings.Contains(body, "srd521_travel_ruling") || strings.Contains(body, "blocked") {
		t.Fatal("the character says that the spot is taken")
	}

	// Each traveller takes damage of their own, and stays. The slot is spent.
	mine, theirs := s.myHP(), s.characterHP("Ash")
	r := s.trip(door, 4, nil, 1, 2, 1, 1, 6, 6, 6, 6)
	if got := outcomes(r); got != "Dimension Door: “The loft, 90 feet up”. The space there is taken, so the teleportation fails and hurts. Everybody stays; "+s.name()+": takes 5 Force damage; Ash: takes 24 Force damage" {
		t.Fatalf("taken: %s", got)
	}
	if s.myHP() != mine-5 || s.characterHP("Ash") != theirs-24 || r.SlotsAfter != r.SlotsBefore-1 {
		t.Fatalf("%d of %d, Ash %d of %d, %d slots of %d", s.myHP(), mine, s.characterHP("Ash"), theirs, r.SlotsAfter, r.SlotsBefore)
	}
	s.mustBe("me at "+home+", Ash at "+home, "Ash")
	s.refill()
	s.refused(cast, "Say where Dimension Door goes")

	if got := outcomes(s.trip(door, 4, spot("mill", "The loft", "Ash"))); got != "Dimension Door: “The loft”. You are at once at The mill with Ash" {
		t.Fatalf("there: %s", got)
	}
	s.mustBe("me at The mill, Ash at The mill, Hound at "+home, "Ash", "Hound")

	// Elsewhere in the same place nobody else moves, and a reluctant creature stays.
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=ANY(ARRAY[$1,$3]::uuid[])`, s.actor, s.names["here"], s.names["Ash"])
	if got := outcomes(s.trip(door, 4, spot("here", "200 feet straight down", "Bram"))); got != "Dimension Door: “200 feet straight down”. You are there at once" {
		t.Fatalf("Bram won't: %s", got)
	}
	willing := spot("here", "Behind the well", "Bram")
	willing["near"] = []string{"Bram"}
	if got := outcomes(s.trip(door, 4, willing)); got != "Dimension Door: “Behind the well”. You are there at once, with Bram beside you" {
		t.Fatalf("Bram will: %s", got)
	}
	s.mustBe("me at "+home+", Bram at "+home, "Bram")

	// The storyteller can say no, and can name a place that is new.
	s.refill()
	no := spot("other", "The king's treasury")
	no["possible"], no["why"] = []string{"no"}, []string{"The palace is two miles away."}
	delete(no, "blocked")
	s.must(s.answer(s.shown(cast).SceneForm, no))
	s.refused(cast, "The storyteller says that can't be done: The palace is two miles away.")
	tower := spot("other", "The top of the old tower")
	tower["place"], tower["sees"] = []string{"The old tower"}, []string{"Rooks and a broken bell."}
	if got := outcomes(s.trip(door, 4, tower)); got != "Dimension Door: “The top of the old tower”. You are at once at The old tower" {
		t.Fatalf("new: %s", got)
	}
	s.mustBe("me at The old tower")
}

// In a fight Dimension Door can end elsewhere in the same fight, at the distances the
// storyteller gives, or take the caster out of it.
func TestIntegrationDimensionDoorInAFight(t *testing.T) {
	s := travelTable(t, "wizard", door, srd521.SummonDragonSpell)
	s.names["mill"], s.names["here"] = s.place("The mill", "building"), s.location()
	s.emptyHands()
	s.component(srd521.SummonDragonComponentID, srd521.SummonDragonComponentGP)
	s.ambush()
	s.calls("cold-fire", 5, 5)
	cast := castIntent(door, 4)
	refill := func() {
		s.passesTurn()
		s.refill()
	}
	refill()
	feet := func(name string) int { return s.encounter().DistanceTo(s.names[name]) }
	bones := strconv.Itoa(feet("Bones"))
	form := s.shown(cast).SceneForm
	wall := spot("here", "On top of the wall", "spirit")
	s.mustRefuse(form, wall, "Say how far away the spot is, and how far it is from everybody in the fight who stays.")
	wall["distance_feet"], wall["from:Bones"] = []string{"60"}, []string{"100"}
	s.mustRefuse(form, wall, "Bones stands "+bones+" feet from you, so it can't be 100 feet from a space 60 feet away.")
	wall["from:Bones"] = []string{"60"}
	s.must(s.answer(form, wall))
	p := s.previewIntent(cast)
	if options := strings.Join(p.Options, " "); !p.Available || !strings.Contains(options, "It goes to “On top of the wall”.") || !strings.Contains(options, "The space is 60 feet away; Bones is then 60 feet away and New Wizard's Draconic Spirit is then 5 feet away.") || strings.Contains(options, "leave the fight") {
		t.Fatalf("%s %s", p.Reason, options)
	}
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))
	if got := outcomes(r); got != "Dimension Door: “On top of the wall”. You are there at once, with New Wizard's Draconic Spirit beside you; Bones is now 60 feet away and New Wizard's Draconic Spirit is now 5 feet away" {
		t.Fatalf("there: %s", got)
	}
	if e := s.encounter(); e.Status != "active" || feet("Bones") != 60 || feet("spirit") != 5 || e.Budget.Action {
		t.Fatalf("%s, Bones at %d, the spirit at %d", e.Status, feet("Bones"), feet("spirit"))
	}

	// Alone, the ally is left behind, and its distance is needed too.
	refill()
	alone := spot("here", "Back at the gate")
	alone["distance_feet"], alone["from:Bones"] = []string{"100"}, []string{"100"}
	s.mustRefuse(s.shown(cast).SceneForm, alone, "how far it is from everybody in the fight who stays")
	alone["from:spirit"] = []string{"105"}
	s.must(s.answer(s.shown(cast).SceneForm, alone))
	if !s.previewIntent(cast).Available {
		t.Fatalf("%+v", s.previewIntent(cast))
	}
	// The distances hold only while nobody moves.
	stands := feet("Bones") + 5
	s.moves("Bones", stands, "none")
	s.refused(cast, "The storyteller has to say how far that spot is from each creature in the fight.")
	if form := s.shown(cast).SceneForm; form == nil || !form.Needed {
		t.Fatal("the form isn't asked again")
	}

	// A spot that is taken hurts, and nobody moves.
	alone["blocked"] = []string{"yes"}
	s.must(s.answer(s.shown(cast).SceneForm, alone))
	hp := s.myHP()
	p = s.previewIntent(cast)
	if options := strings.Join(p.Options, " "); !p.Available || strings.Contains(options, "taken") {
		t.Fatalf("%s %s", p.Reason, options)
	}
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 1, 1, 1, 1, 20))
	if got := outcomes(r); !strings.Contains(got, "Everybody stays; ") || !strings.Contains(got, ": takes 4 Force damage") {
		t.Fatalf("taken: %s", got)
	}
	if s.myHP() != hp-4 || feet("Bones") != stands || s.encounter().Status != "active" {
		t.Fatalf("%d of %d HP, Bones at %d", s.myHP(), hp, feet("Bones"))
	}

	// Another place ends the fight for the caster.
	refill()
	s.must(s.answer(s.shown(cast).SceneForm, spot("mill", "The loft")))
	p = s.previewIntent(cast)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "You leave the fight.") {
		t.Fatalf("%s %+v", p.Reason, p.Options)
	}
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))
	if got := outcomes(r); got != "Dimension Door: “The loft”. You are at once at The mill, out of the fight" {
		t.Fatalf("away: %s", got)
	}
	if e := s.encounter(); e.Status != "completed" || !e.Departed {
		t.Fatalf("the fight is %s", e.Status)
	}
	s.mustBe("me at The mill")
}

// Failing to arrive can break the caster's Concentration, and a Forcecage keeps them
// from leaving at all.
func TestIntegrationDimensionDoorGoesWrong(t *testing.T) {
	s := wallTable(t, door, srd521.ForcecageSpell, "detect-magic")
	s.names["here"] = s.location()
	home := s.whereabouts()
	s.refill()
	p := s.previewIntent(castIntent("detect-magic", 1))
	s.roll(s.request(p, p.Targets[0].ID))
	if s.concentrationOf() == nil {
		t.Fatal("no Concentration")
	}
	taken := spot("here", "The vault below")
	taken["blocked"] = []string{"yes"}
	r := s.trip(door, 4, taken, 1, 1, 1, 1, 1)
	if s.concentrationOf() != nil || r.After != nil {
		t.Fatalf("Concentration on %+v; %s", s.concentrationOf(), outcomes(r))
	}

	s.near(20, "Bram")
	s.wall(srd521.ForcecageSpell+":"+srd521.CageBars, 7, game.SceneAnswers{"who": {s.actor.String()}})
	out := outcomes(s.trip(door, 4, spot("here", "Outside the bars"), 1))
	has(t, out, "fails the Charisma save", "the Forcecage holds you")
	if s.shut() == "" {
		t.Fatalf("free: %s", out)
	}
	has(t, outcomes(s.trip(door, 4, spot("here", "Outside the bars"), 20)), "“Outside the bars”. You are there at once")
	if s.shut() != "" {
		t.Fatalf("inside: %q", s.shut())
	}
	s.mustBe(home)
}
