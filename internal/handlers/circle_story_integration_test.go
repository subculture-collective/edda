//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const (
	circleStep  = srd521.TeleportCircleSpell + ":" + srd521.StoryStep
	circleSend  = srd521.TeleportCircleSpell + ":" + srd521.StorySend
	circleStudy = srd521.TeleportCircleSpell + ":" + srd521.TeleportCircleStudy
)

// learned are the two circles that a character knows with the spell.
func learned() game.SceneAnswers {
	return game.SceneAnswers{"first": {"The Temple of Dawn"}, "first_sees": {"A marble hall with a circle under the dome."}, "first_sigils": {"Ash, crown, three waves"},
		"second": {"The Guild of Lamps"}, "second_sees": {"A cellar full of copper lamps."}, "second_sigils": {"Lamp, key, lamp"}}
}

// A Teleportation Circle leads to a circle that the character knows, and whoever enters it
// within a round is there.
func TestIntegrationTeleportationCircleInTheStory(t *testing.T) {
	s := travelTable(t, "wizard", srd521.TeleportCircleSpell)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	cast, study := castIntent(srd521.TeleportCircleSpell, 5), castIntent(circleStudy, 0)
	s.component(srd521.TeleportCircleInk, 50)

	// The storyteller says which two circles came with the spell.
	s.refused(cast, "The storyteller hasn't said yet which two circles your character learned with this spell. Ask them.")
	form := s.shown(cast).SceneForm
	if !form.Needed || len(form.Fields) != 6 {
		t.Fatalf("%+v", form)
	}
	for field, bad := range map[string][2]string{
		"first_sees":    {"", "Say what is at The Temple of Dawn: the story doesn't have that place yet."},
		"second":        {"the temple of dawn", "Name two different places, each with sigils of its own."},
		"second_sigils": {"Ash, crown, three waves", "Name two different places, each with sigils of its own."},
	} {
		wrong := learned()
		wrong[field] = []string{bad[0]}
		s.mustRefuse(form, wrong, bad[1])
	}
	if s.number(`SELECT count(*)::int FROM locations WHERE campaign_id=$1 AND name='The Temple of Dawn'`, s.campaign) != 0 {
		t.Fatal("a refused answer left a place")
	}
	s.must(s.answer(form, learned()))
	if said := s.ruled(); said != "The GM ruled which circles the character learned with Teleportation Circle: the ones at The Temple of Dawn and at The Guild of Lamps." {
		t.Fatalf("history: %s", said)
	}

	// The player picks one of them, and the storyteller says whether there is room.
	s.refused(cast, "Say which circle the new one leads to, and ask the storyteller whether it can be drawn here.")
	form = s.shown(cast).SceneForm
	to := map[string]string{}
	for _, o := range form.Fields[0].Options {
		to[o.Label] = o.ID
	}
	if form.Title != "Where the circle leads" || len(to) != 2 || to["The Guild of Lamps"] == "" || !form.Fields[0].Player {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"to": {to["The Guild of Lamps"]}, "possible": {"no"}, "why": {"The floor is a bog"}}))
	s.refused(cast, "The storyteller says that can't be done: The floor is a bog.")
	lamps := game.SceneAnswers{"to": {to["The Guild of Lamps"]}, "possible": {"yes"}}
	s.must(s.answer(s.shown(cast).SceneForm, lamps))
	if said := s.ruled(); said != "The GM ruled that the character can draw a circle here that leads to The Guild of Lamps." {
		t.Fatalf("history: %s", said)
	}

	before := s.clock()
	r := s.trip(srd521.TeleportCircleSpell, 5, nil)
	if got := outcomes(r); !strings.Contains(got, "A portal is open in it until the end of your next turn") || s.clock()-before != 60 {
		t.Fatalf("the circle: %s", got)
	}
	if left := s.number(`SELECT COALESCE(sum(quantity),0)::int FROM items WHERE campaign_id=$1 AND properties->>'srd521_id'='rare-inks'`, s.campaign); left != 0 {
		t.Fatalf("the ink stays: %d", left)
	}
	if live := s.shownMagic(srd521.TeleportCircleSpell); !strings.Contains(live, "(to The Guild of Lamps)") || strings.Contains(live, "Dismiss") {
		t.Fatalf("on the sheet: %q", live)
	}

	// Others can use it, and the caster can stay.
	s.must(s.answer(s.shown(castIntent(circleSend, 0)).SceneForm, game.SceneAnswers{"who": {"Bram"}, "near": {"Bram"}}))
	if said := s.follow(circleSend); said != "Bram went through, to The Guild of Lamps. You stay where you are" {
		t.Fatalf("sent: %s", said)
	}
	s.must(s.answer(s.shown(castIntent(circleStep, 0)).SceneForm, game.SceneAnswers{"who": {"Ash"}}))
	if said := s.follow(circleStep); said != "you step into the circle. You are at The Guild of Lamps with Ash" {
		t.Fatalf("through: %s", said)
	}
	s.mustBe("me at The Guild of Lamps, Ash at The Guild of Lamps, Bram at The Guild of Lamps, Hound at "+home, "Ash", "Bram", "Hound")

	// It leads one way, and only one of the two circles is anywhere else now.
	s.refused(castIntent(circleStep, 0), "")
	s.refused(cast, "Say which circle the new one leads to")
	form = s.shown(cast).SceneForm
	if o := form.Fields[0]; len(o.Options) != 1 || o.Options[0].Label != "The Temple of Dawn" || len(o.Value) != 1 {
		t.Fatalf("%+v", o)
	}
	s.component(srd521.TeleportCircleInk, 50)
	s.must(s.answer(form, game.SceneAnswers{"to": {to["The Temple of Dawn"]}, "possible": {"yes"}}))
	s.trip(srd521.TeleportCircleSpell, 5, nil)
	s.later(6)
	if live := s.shownMagic(srd521.TeleportCircleSpell); live != "" {
		t.Fatalf("still open: %s", live)
	}
	s.refused(castIntent(circleStep, 0), "")

	// A new circle is learned from its sigils, wherever the character sees them.
	s.refused(study, "Say which circle your character studies, and ask the storyteller what sigils it shows.")
	form = s.shown(study).SceneForm
	page := game.SceneAnswers{"what": {"The drawing in the lamp maker's book"}, "possible": {"yes"}, "where": {"other"}, "sigils": {"Whale, whale, moon"}, "place": {"The Drowned Observatory"}, "sees": {"A tower under the sea."}, "plane": {"Material Plane"}}
	for field, bad := range map[string][2]string{
		"sigils": {"Lamp, key, lamp", "The character knows a circle with those sigils already. Every circle has its own."},
		"place":  {"the temple of dawn", "The character knows the circle at that place already. Name another place."},
		"sees":   {"", "Say what is at The Drowned Observatory: the story doesn't have that place yet."},
	} {
		wrong := game.SceneAnswers{}
		for k, v := range page {
			wrong[k] = v
		}
		wrong[field] = []string{bad[0]}
		s.mustRefuse(form, wrong, bad[1])
	}
	s.must(s.answer(form, game.SceneAnswers{"what": {"The rings in my cup"}, "possible": {"no"}, "why": {"They are wine stains"}}))
	s.refused(study, "The storyteller says that can't be done: They are wine stains.")
	s.must(s.answer(s.shown(study).SceneForm, page))
	if said := s.ruled(); said != "The GM ruled that “The drawing in the lamp maker's book” shows the sigils of a circle that the character doesn't know yet." {
		t.Fatalf("history: %s", said)
	}
	if shown := s.encode(s.shown(study)); strings.Contains(shown, "Whale") || strings.Contains(shown, "Observatory") {
		t.Fatalf("the player reads the sigils before studying them: %s", shown)
	}
	before = s.clock()
	if said := outcomes(s.trip(circleStudy, 0, nil)); !strings.Contains(said, "Whale, whale, moon") || s.clock()-before != 60 {
		t.Fatalf("studied: %s", said)
	}
	form = s.shown(cast).SceneForm
	if o := form.Fields[0]; len(o.Options) != 2 || o.Options[1].Label != "The Drowned Observatory" {
		t.Fatalf("%+v", o)
	}
}

// Nobody draws a circle in a fight, or from another plane than the circles are on.
func TestIntegrationTeleportationCircleNeedsTimeAndItsPlane(t *testing.T) {
	s := travelTable(t, "wizard", srd521.TeleportCircleSpell)
	cast := castIntent(srd521.TeleportCircleSpell, 5)
	s.component(srd521.TeleportCircleInk, 50)
	s.must(s.answer(s.shown(cast).SceneForm, learned()))
	s.exec(`UPDATE locations SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{srd521_plane}','"Astral Plane"') WHERE id=(SELECT current_location_id FROM player_characters WHERE id=$1)`, s.actor)
	s.refused(cast, "Your character knows no other teleportation circle on the Astral Plane.")
	if p := s.previewIntent(cast); p.SceneForm != nil {
		t.Fatalf("nothing to ask: %+v", p.SceneForm)
	}
	s.exec(`UPDATE locations SET properties=properties-'srd521_plane' WHERE id=(SELECT current_location_id FROM player_characters WHERE id=$1)`, s.actor)
	s.ambush()
	s.refused(cast, "One uninterrupted minute outside an encounter is required.")
	if p := s.previewIntent(cast); p.SceneForm != nil {
		t.Fatalf("asked in a fight: %+v", p.SceneForm)
	}
}

// The storyteller answers for the circles, too.
func TestIntegrationTeleportationCircleAskedOfTheStoryteller(t *testing.T) {
	s := travelTable(t, "wizard", srd521.TeleportCircleSpell)
	form := s.shown(castIntent(srd521.TeleportCircleSpell, 5)).SceneForm
	reply := map[string]any{}
	for field, given := range learned() {
		reply[field] = given[0]
	}
	teller := &sceneTeller{replies: []map[string]any{reply}}
	s.must(s.asks(teller, form, game.SceneAnswers{}, ""))
	if n := s.number(`SELECT count(*)::int FROM locations WHERE campaign_id=$1 AND name IN ('The Temple of Dawn','The Guild of Lamps') AND player_known`, s.campaign); n != 2 {
		t.Fatalf("%d places", n)
	}
	if said := s.ruled(); !strings.HasPrefix(said, "The storyteller ruled which circles the character learned") {
		t.Fatalf("history: %s", said)
	}
}
