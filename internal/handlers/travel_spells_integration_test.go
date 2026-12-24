//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// travelTable is a level 20 caster at the test's own location with a friend of
// the owner's, a hound a spell summoned, and Bram, whom the story made.
func travelTable(t *testing.T, class string, spells ...string) sceneTable {
	t.Helper()
	s := storyMagicTable(t, class)
	for _, id := range spells {
		s.hold(id)
	}
	s.party("Ash", 40, 40)
	// Ash has a whole sheet, for the damage of a mishap. The one the tests act
	// with is the last-made character's.
	s.exec(`UPDATE player_characters a SET stats=p.stats,max_hp=p.max_hp,created_at=a.created_at-interval '1 day' FROM player_characters p WHERE a.id=$1 AND p.id=$2`, s.names["Ash"], s.actor)
	s.meets("Hound", "Bram")
	hound, _, err := srd521.NewSteed("fey", s.actor.String(), uuid.NewString(), 2, 9, 17)
	s.must(err)
	s.exec(`UPDATE npcs SET hp=11,properties=jsonb_build_object('srd521_summon',$2::jsonb) WHERE id=$1`, s.names["Hound"], hound)
	return s
}

// trip answers where a spell goes, and casts it with these dice.
func (s sceneTable) trip(entry string, slot int, values game.SceneAnswers, faces ...int) srd521.CohortCastReceipt {
	s.t.Helper()
	s.refill()
	cast := castIntent(entry, slot)
	if values != nil {
		form := s.shown(cast).SceneForm
		if form == nil {
			s.t.Fatalf("%s asks nothing", entry)
		}
		s.must(s.answer(form, values))
	}
	p := s.previewIntent(cast)
	if !p.Available {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	return receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, p.Targets[0].ID), faces...))
}

// whereabouts are the names of the places of the caster and the others.
func (s sceneTable) whereabouts(names ...string) string {
	s.t.Helper()
	var out []string
	for _, name := range append([]string{"me"}, names...) {
		var at string
		s.must(testPool.QueryRow(s.t.Context(), `SELECT l.name FROM locations l WHERE l.id=COALESCE((SELECT current_location_id FROM player_characters WHERE id=$1),(SELECT location_id FROM npcs WHERE id=$1))`, s.names[name]).Scan(&at))
		out = append(out, name+" at "+at)
	}
	return strings.Join(out, ", ")
}

func (s sceneTable) mustBe(want string, names ...string) {
	s.t.Helper()
	if at := s.whereabouts(names...); at != want {
		s.t.Fatalf("%s, want %s", at, want)
	}
}

// ambush starts a fight with Bones, 20 feet away.
func (s sceneTable) ambush() {
	s.t.Helper()
	s.meets("Bones")
	s.admit("skeleton", s.names["Bones"], 20, "none")
	s.fight(s.names["Bones"])
}

func outcomes(r srd521.CohortCastReceipt) string {
	var out []string
	for _, x := range r.Results {
		out = append(out, x.Target+": "+x.Outcome)
	}
	return strings.Join(out, "; ")
}

// Teleport takes the caster and whoever is willing to a place the player names.
func TestIntegrationTeleportTakesTheCompanyAlong(t *testing.T) {
	s := travelTable(t, "wizard", srd521.TeleportSpell)
	mill := s.place("The mill", "building")
	s.names["mill"] = mill
	s.exec(`INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'A secret vault','building')`, s.campaign)
	s.exec(`INSERT INTO locations(campaign_id,name,location_type,player_known,properties) VALUES($1,'The Summer Court','city',true,'{"srd521_plane":"the Feywild"}')`, s.campaign)
	cast := castIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, 7)
	s.refused(cast, "Say where Teleport goes, and ask the storyteller whether it can.")

	form := s.shown(cast).SceneForm
	field := func(id string) game.SceneField {
		i := slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == id })
		if i < 0 {
			t.Fatalf("no %s in %+v", id, form)
		}
		return form.Fields[i]
	}
	labels := func(id string) (out []string) {
		for _, o := range field(id).Options {
			out = append(out, o.Label)
		}
		slices.Sort(out)
		return out
	}
	if to := strings.Join(labels("to"), ", "); to != "Another place, The mill" {
		t.Fatalf("destinations: %s", to)
	}
	// Bram's will is the storyteller's. The others come along if asked.
	if who, near := strings.Join(labels("who"), ", "), strings.Join(labels("near"), ", "); who != "Ash, Bram, Hound" || near != "Bram" {
		t.Fatalf("who %s, near %s", who, near)
	}

	p := &sceneTeller{replies: []map[string]any{{"near": []any{}, "possible": "yes", "familiar": "Very familiar"}}}
	s.must(s.asks(p, form, game.SceneAnswers{"to": {mill.String()}, "who": {s.names["Ash"].String(), s.names["Hound"].String(), s.names["Bram"].String()}}, ""))
	if q := p.question(); !strings.Contains(q, "- Where to: The mill (visited)") || !strings.Contains(q, "Options: Bram.") || strings.Contains(q, "- place:") || !strings.Contains(q, "False destination (the place doesn't exist, or no longer does)") {
		t.Fatalf("the storyteller was asked:\n%s", q)
	}
	if said := s.ruled(); said != "The storyteller ruled that Teleport can go to The mill. You want to take Ash, Hound and Bram along." {
		t.Fatalf("history: %s", said)
	}
	after := s.previewIntent(cast)
	if rules := strings.Join(after.Options, " "); !strings.Contains(rules, "It goes to The mill. Very familiar: a mishap on 1–5, a similar place on 6–13, off target on 14–24 and there on 25–100. With you: Ash and Hound. Not close enough or not willing, so staying behind: Bram.") {
		t.Fatalf("preview: %s", rules)
	}
	from := strings.TrimPrefix(s.whereabouts(), "me at ")

	// A mishap hurts each traveller by dice of its own, and the table is rolled
	// again.
	hp := s.characterHP("me")
	request := s.request(after, s.actor)
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(request, 5, 1, 2, 3, 10, 10, 10, 2, 2, 2, 25))
	if got := outcomes(r); got != "Teleportation Outcome: d100 5: a mishap. The journey hurts, and the table is rolled again; "+
		s.name()+": takes 6 Force damage; Ash: takes 30 Force damage; Hound: takes 6 Force damage; "+
		"Teleport: d100 25: on target. You are at The mill with Ash, Hound" {
		t.Fatalf("outcome: %s", got)
	}
	if s.characterHP("me") != hp-6 || s.characterHP("Ash") != 10 || s.hp(s.names["Hound"]) != 5 {
		t.Fatalf("Hit Points: %d of %d, Ash %d, Hound %d", s.characterHP("me"), hp, s.characterHP("Ash"), s.hp(s.names["Hound"]))
	}
	s.mustBe("me at The mill, Ash at The mill, Hound at The mill, Bram at "+from, "Ash", "Hound", "Bram")
	if left := s.shown(cast).SceneForm; left == nil || !left.Needed {
		t.Fatal("the answer outlived the casting")
	}
	s.mustRefuse(s.shown(cast).SceneForm, game.SceneAnswers{"to": {"other"}, "what": {"The mill"}, "possible": {"yes"}, "familiar": {srd521.FamiliarVery}, "place": {"The Mill"}, "sees": {"A mill."}}, "The character is at The mill already.")
}

// A place that is new to the story gets a name, and a poor roll ends beside it or
// at one like it.
func TestIntegrationTeleportOutcomes(t *testing.T) {
	s := travelTable(t, "wizard", srd521.TeleportSpell)
	entry := srd521.TeleportSpell + ":" + srd521.TeleportCreatures
	tower := game.SceneAnswers{"to": {"other"}, "what": {"My old master's tower"}, "who": {}, "possible": {"yes"}, "familiar": {srd521.FamiliarCasual}, "place": {"Hollin's Tower"}, "sees": {"A round room full of dust."}, "similar": {"The Lamp Tower"}}
	places := func(name string) int {
		return s.number(`SELECT count(*)::int FROM locations WHERE campaign_id=$1 AND name=$2 AND player_known`, s.campaign, name)
	}

	r := s.trip(entry, 7, tower, 53, 4, 6, 7)
	if got := outcomes(r); got != "Teleport: d100 53: off target. You are 10 miles north of Hollin's Tower" {
		t.Fatalf("off target: %s", got)
	}
	s.mustBe("me at 10 miles north of Hollin's Tower")
	if places("Hollin's Tower") != 1 || s.number(`SELECT count(*)::int FROM location_connections c JOIN player_characters p ON p.current_location_id=c.from_location_id WHERE p.id=$1 AND c.to_location_id=(SELECT id FROM locations WHERE campaign_id=$2 AND name='Hollin''s Tower') AND c.bidirectional`, s.actor, s.campaign) != 1 {
		t.Fatal("the tower has no way to it")
	}

	// Nobody is out there to come along.
	delete(tower, "who")
	r = s.trip(entry, 7, tower, 43)
	if got := outcomes(r); got != "Teleport: d100 43: not where you meant to go, but at the closest place like it: The Lamp Tower" {
		t.Fatalf("a similar place: %s", got)
	}
	s.mustBe("me at The Lamp Tower")

	// The tower of the first casting is the tower of this one.
	delete(tower, "similar")
	r = s.trip(entry, 7, tower, 54)
	if got := outcomes(r); got != "Teleport: d100 54: on target. You are at Hollin's Tower" || places("Hollin's Tower") != 1 {
		t.Fatalf("on target: %s, %d towers", got, places("Hollin's Tower"))
	}

	// Nobody tells the player that a destination is false.
	fake := game.SceneAnswers{"to": {"other"}, "what": {"The city of glass"}, "possible": {"yes"}, "familiar": {srd521.FamiliarFalse}, "place": {"Glass"}, "sees": {"Nothing."}}
	s.refill()
	s.must(s.answer(s.shown(castIntent(entry, 7)).SceneForm, fake))
	p := s.previewIntent(castIntent(entry, 7))
	form := s.shown(castIntent(entry, 7)).SceneForm
	if text := strings.Join(p.Options, " ") + s.ruled() + s.encode(form.Fields[len(form.Fields)-4].Value); strings.Contains(strings.ToLower(text), "false") || !strings.Contains(text, "Viewed once or described: a mishap on 1–43") {
		t.Fatalf("shown: %s", text)
	}
	if i := slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "familiar" }); len(form.Fields[i].Value) != 0 {
		t.Fatalf("the form says %v", form.Fields[i].Value)
	}
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.actor), 100))
	if got := outcomes(r); got != "Teleport: d100 100: not where you meant to go, but at the closest place like it: A place much like Glass" || places("Glass") != 0 {
		t.Fatalf("a false destination: %s, %d places", got, places("Glass"))
	}
}

// The storyteller can say no, and nine is one too many.
func TestIntegrationTeleportRefusals(t *testing.T) {
	s := travelTable(t, "wizard", srd521.TeleportSpell)
	cast := castIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, 7)
	crowd := []string{"Ash", "Hound", "Bram"}
	for i := range 6 {
		name := fmt.Sprintf("Friend %d", i)
		s.party(name, 9, 9)
		crowd = append(crowd, name)
	}
	answers := game.SceneAnswers{"to": {"other"}, "what": {"The moon"}, "who": crowd, "near": {"Bram"}, "possible": {"no"}, "why": {"You have only seen it from afar"}}
	form := s.shown(cast).SceneForm
	s.mustRefuse(form, answers, "At most 8 others can come along.")
	answers["who"] = crowd[1:]
	s.must(s.answer(form, answers))
	s.refused(cast, "The storyteller says that can't be done: You have only seen it from afar.")
	if said := s.ruled(); !strings.Contains(said, "The GM ruled that Teleport can't go to “The moon”. You have only seen it from afar.") {
		t.Fatalf("history: %s", said)
	}
	s.mustRefuse(s.shown(cast).SceneForm, game.SceneAnswers{"to": {"other"}, "what": {"The moon"}, "who": {}, "possible": {"yes"}, "familiar": {srd521.FamiliarOnce}}, "Name the new place, and say what the character finds there.")
	// An answer given elsewhere doesn't count here.
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"to": {"other"}, "what": {"The moon"}, "who": {}, "possible": {"yes"}, "familiar": {srd521.FamiliarOnce}, "place": {"The Moon"}, "sees": {"Grey dust."}}))
	if !s.previewIntent(cast).Available {
		t.Fatalf("%+v", s.previewIntent(cast))
	}
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, s.place("The yard", "town"))
	s.refused(cast, "Say where Teleport goes")
}

// An object goes without its caster.
func TestIntegrationTeleportSendsAnObject(t *testing.T) {
	s := travelTable(t, "wizard", srd521.TeleportSpell)
	here := s.whereabouts()
	entry := srd521.TeleportSpell + ":" + srd521.TeleportObject
	values := game.SceneAnswers{"thing": {"The iron chest"}, "to": {"other"}, "what": {"The vault under the mill"}, "possible": {"yes"}, "familiar": {srd521.FamiliarVery}}
	if got := outcomes(s.trip(entry, 7, values, 24, 5, 5, 1)); got != "The iron chest: d100 24: off target. It is 10 miles east of The vault under the mill" {
		t.Fatalf("off target: %s", got)
	}
	if got := outcomes(s.trip(entry, 7, values, 1, 3, 3, 3, 100)); got != "Teleportation Outcome: d100 1: a mishap. The journey hurts, and the table is rolled again; The iron chest: takes 9 Force damage; The iron chest: d100 100: on target. It is at The vault under the mill" {
		t.Fatalf("a mishap: %s", got)
	}
	s.mustBe(here)
}

// The Helm of Teleportation casts it for someone with no spells, for a charge.
func TestIntegrationHelmOfTeleportation(t *testing.T) {
	s := travelTable(t, "rogue")
	mill := s.place("The mill", "building")
	helm := s.spellItem(srd521.HelmOfTeleportationID)
	cast := chargeIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, helm, 0)
	s.refused(cast, "Say where Teleport goes, and ask the storyteller whether it can.")
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"to": {mill.String()}, "who": {"Ash"}, "possible": {"yes"}, "familiar": {srd521.FamiliarVery}}))
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(cast), s.actor), 100))
	if got := outcomes(r); got != "Teleport: d100 100: on target. You are at The mill with Ash" || !strings.Contains(r.Reason, "The Helm of Teleportation spends 1 charge and has 2 left.") || s.charges(helm) != 2 {
		t.Fatalf("%s: %s, %d charges", got, r.Reason, s.charges(helm))
	}
	s.mustBe("me at The mill, Ash at The mill", "Ash")
}

// Plane Shift needs a rod attuned to the plane it goes to.
func TestIntegrationPlaneShift(t *testing.T) {
	s := travelTable(t, "wizard", srd521.PlaneShiftSpell)
	cast := castIntent(srd521.PlaneShiftSpell, 7)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	s.refused(cast, "Plane Shift needs a forked metal rod")
	rod := s.component(srd521.ForkedRodID, 249)
	s.refused(cast, "Plane Shift needs a forked metal rod")
	s.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','250') WHERE id=$1`, rod)
	s.refused(cast, "Say where Plane Shift goes")

	form := s.shown(cast).SceneForm
	if !strings.Contains(form.Help, "Your character is at "+home+", on the Material Plane. Planes in this story so far: Material Plane. The story hasn't said yet which plane the character's forked metal rod is attuned to.") {
		t.Fatalf("help: %s", form.Help)
	}
	court := game.SceneAnswers{"to": {"other"}, "what": {"The queen's court in the Feywild"}, "who": {"Ash", "Bram"}, "near": {"Bram"}, "possible": {"yes"}, "place": {"The Summer Court"}, "sees": {"Lanterns in the trees."}, "plane": {"the Material Plane"}}
	s.mustRefuse(form, court, "The character is on the Material Plane already.")
	court["plane"] = []string{"the Feywild"}
	r := s.trip(srd521.PlaneShiftSpell, 7, court)
	if got := outcomes(r); got != "Forked metal rod: it is attuned to the Feywild; Plane Shift: you are on the Feywild now, in or near The Summer Court with Ash, Bram" {
		t.Fatalf("there: %s", got)
	}
	s.mustBe("me at The Summer Court, Ash at The Summer Court, Bram at The Summer Court, Hound at "+home, "Ash", "Bram", "Hound")
	if s.number(`SELECT count(*)::int FROM items WHERE id=$1 AND quantity=1 AND properties->>'srd521_plane'='Feywild'`, rod) != 1 {
		t.Fatal("the rod")
	}

	// The same rod doesn't lead back, and Teleport doesn't cross planes.
	s.names["home"] = uuid.MustParse(s.word(`SELECT id::text FROM locations WHERE campaign_id=$1 AND name=$2`, s.campaign, home))
	s.exec(`UPDATE locations SET player_known=true WHERE id=$1`, s.names["home"])
	s.refill()
	back := game.SceneAnswers{"to": {"home"}, "who": {"Ash"}, "possible": {"yes"}}
	s.must(s.answer(s.shown(cast).SceneForm, back))
	s.refused(cast, "You need a forked metal rod attuned to the Material Plane. The character's forked metal rods are attuned to the Feywild.")
	s.component(srd521.ForkedRodID, 300)
	if got := outcomes(s.trip(srd521.PlaneShiftSpell, 7, nil)); got != "Forked metal rod: it is attuned to the Material Plane; Plane Shift: you are on the Material Plane now, in or near "+home+" with Ash" {
		t.Fatalf("back: %s", got)
	}
	s.mustBe("me at "+home+", Ash at "+home+", Bram at The Summer Court", "Ash", "Bram")
}

func (s sceneTable) word(sql string, args ...any) (out string) {
	s.t.Helper()
	s.must(testPool.QueryRow(s.t.Context(), sql, args...).Scan(&out))
	return out
}

func (s sceneTable) name() string {
	s.t.Helper()
	return s.word(`SELECT name FROM player_characters WHERE id=$1`, s.actor)
}

// Transport via Plants opens a way for a minute, and Tree Stride another.
func TestIntegrationWaysThroughPlants(t *testing.T) {
	s := travelTable(t, "druid", srd521.TransportPlantsSpell, srd521.TreeStrideSpell)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	link := game.SceneAnswers{"thing": {"The oak here, and the oak at the ford"}, "to": {"other"}, "what": {"The ford"}, "possible": {"yes"}, "place": {"Harrow Ford"}, "sees": {"Brown water, and an oak."}}
	r := s.trip(srd521.TransportPlantsSpell, 6, link)
	if got := outcomes(r); !strings.Contains(got, "“The oak here, and the oak at the ford”. It leads to Harrow Ford.") {
		t.Fatalf("the link: %s", got)
	}
	s.mustBe("me at " + home)
	if live := s.shownMagic(srd521.TransportPlantsSpell); !strings.Contains(live, "(to Harrow Ford)") {
		t.Fatalf("on the sheet: %q", live)
	}
	step := srd521.TransportPlantsSpell + ":" + srd521.StoryStep
	s.refused(castIntent(step, 0), "Say who comes along with Transport via Plants first.")
	before := s.resources()
	form := s.shown(castIntent(step, 0)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"who": {"Hound", "Bram"}, "near": {}}))
	if said := s.follow(step); said != "you step into the plant and out of the other. You are at Harrow Ford with Hound" || s.resources() != before {
		t.Fatalf("a step: %s", said)
	}
	s.mustBe("me at Harrow Ford, Hound at Harrow Ford, Ash at "+home+", Bram at "+home, "Hound", "Ash", "Bram")
	if s.shownMagic(srd521.TransportPlantsSpell) != "" {
		t.Fatal("the plant came along")
	}

	// The way closes after a minute.
	link["what"], link["place"], link["thing"] = []string{"The grove"}, []string{"The Grove"}, []string{"The oak at the ford, and one in the grove"}
	s.trip(srd521.TransportPlantsSpell, 6, link)
	s.passes(60)
	s.refused(castIntent(step, 0), "")

	s.trip(srd521.TreeStrideSpell, 5, nil)
	stride := srd521.TreeStrideSpell + ":" + srd521.StoryStride
	s.refused(castIntent(stride, 0), "ask the storyteller whether it can be done")
	s.must(s.answer(s.shown(castIntent(stride, 0)).SceneForm, words("The oak across the river")))
	if said := s.follow(stride); said != "“The oak across the river”. You step into the tree and out of the other" {
		t.Fatalf("a stride: %s", said)
	}
	s.mustBe("me at Harrow Ford")
	s.refused(castIntent(stride, 0), "ask the storyteller whether it can be done")
}

// Word of Recall goes to the place it was prepared in, and only there.
func TestIntegrationWordOfRecall(t *testing.T) {
	s := travelTable(t, "cleric", srd521.WordOfRecallSpell)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	back := srd521.WordOfRecallSpell + ":" + srd521.RecallReturn
	s.refused(castIntent(back, 6), "Prepare a sanctuary first")
	if got := outcomes(s.trip(srd521.WordOfRecallSpell+":"+srd521.RecallPrepare, 6, nil)); got != "Word of Recall: "+home+" is your sanctuary now" {
		t.Fatalf("prepared: %s", got)
	}
	s.refill()
	s.refused(castIntent(back, 6), "You are in your sanctuary already.")
	yard := s.place("The yard", "town")
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE campaign_id=$1`, s.campaign, yard)
	s.exec(`UPDATE npcs SET location_id=$2 WHERE campaign_id=$1 AND id<>$3`, s.campaign, yard, s.names["Bram"])
	if caps := s.sheet().Capabilities; !slices.ContainsFunc(caps, func(c srd521.Capability) bool { return c.Label == "Word of Recall takes you to "+home }) {
		t.Fatalf("the sheet says nothing of the sanctuary: %+v", caps)
	}
	s.refused(castIntent(back, 6), "Say who comes along with Word of Recall first.")

	// Nobody here needs the storyteller's word, so nobody asks the storyteller.
	p := &sceneTeller{}
	s.must(s.asks(p, s.shown(castIntent(back, 6)).SceneForm, game.SceneAnswers{"who": {s.names["Ash"].String()}}, ""))
	if said := s.ruled(); len(p.asked) != 0 || said != "Ash will come along with Word of Recall." {
		t.Fatalf("asked %d times: %s", len(p.asked), said)
	}
	if got := outcomes(s.trip(back, 6, nil)); got != "Word of Recall: you are at once at "+home+" with Ash" {
		t.Fatalf("back: %s", got)
	}
	s.mustBe("me at "+home+", Ash at "+home+", Hound at The yard", "Ash", "Hound")
}

// A spell that takes the caster away ends the fight. The foe is undefeated, and
// what the caster threw is gone.
func TestIntegrationTeleportLeavesAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.TeleportSpell)
	cast := castIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, 7)
	mill := game.SceneAnswers{"to": {"other"}, "what": {"The mill"}, "possible": {"yes"}, "familiar": {srd521.FamiliarCircle}, "place": {"The mill"}, "sees": {"Flour dust."}}
	s.must(s.answer(s.shown(cast).SceneForm, mill))
	if !s.previewIntent(cast).Available {
		t.Fatalf("before the fight: %+v", s.previewIntent(cast))
	}
	s.ambush()
	// The fight makes the answer stale.
	s.refused(cast, "Say where Teleport goes")
	daggers := s.item("Daggers", `{"srd521_id":"dagger","srd521_thrown":2}`, true)
	s.exec(`UPDATE items SET quantity=3 WHERE id=$1`, daggers)
	last := s.item("Handaxe", `{"srd521_id":"handaxe","srd521_thrown":1}`, true)
	xp := s.number(`SELECT experience FROM player_characters WHERE id=$1`, s.actor)
	s.must(s.answer(s.shown(cast).SceneForm, mill))
	p := s.previewIntent(cast)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "You leave the fight. What you threw and haven't picked up stays behind.") {
		t.Fatalf("%+v", p)
	}
	result := s.roll(s.request(p, s.actor), 1)
	if got := outcomes(receiptAs[srd521.CohortCastReceipt](t, result)); got != "Teleport: d100 1: on target. You are at The mill, out of the fight" || !strings.Contains(result.Narrative, "What you threw stays behind where you fought.") {
		t.Fatalf("%s; %s", got, result.Narrative)
	}
	if enc := s.encounter(); enc.Status != "completed" || !enc.Departed {
		t.Fatalf("the fight is %s", enc.Status)
	}
	if s.number(`SELECT quantity FROM items WHERE id=$1 AND equipped`, daggers) != 1 || s.number(`SELECT quantity FROM items WHERE id=$1 AND NOT equipped`, last) != 0 {
		t.Fatal("thrown weapons came along")
	}
	if s.number(`SELECT experience FROM player_characters WHERE id=$1`, s.actor) != xp || s.hp(s.names["Bones"]) == 0 {
		t.Fatal("leaving a fight wins nothing")
	}
	s.mustBe("me at The mill")
}

// In a fight a stride takes 10 feet of movement once a turn, and ends where the
// storyteller says.
func TestIntegrationTreeStrideInAFight(t *testing.T) {
	s := newSceneTable(t, "druid", 8, false, nil)
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	s.hold(srd521.TreeStrideSpell)
	s.ambush()
	s.roll(s.request(s.previewIntent(castIntent(srd521.TreeStrideSpell, 5)), s.actor))
	stride := castIntent(srd521.TreeStrideSpell+":"+srd521.StoryStride, 0)
	form := s.shown(stride).SceneForm
	values := words("The elm on the far bank")
	values["distance_feet"], values["from:Bones"] = []string{"300"}, []string{"310"}
	s.must(s.answer(form, values))
	p := s.previewIntent(stride)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0] != (game.ActionCost{ResourceID: "movement", Amount: 10}) {
		t.Fatalf("%+v", p)
	}
	left := s.encounter().Budget.Movement
	s.roll(s.request(p, p.Targets[0].ID))
	enc := s.encounter()
	if feet := enc.DistanceTo(s.names["Bones"]); feet != 310 || enc.Budget.Movement != left-10 || enc.Status != "active" {
		t.Fatalf("%d feet away, %d movement of %d left", feet, enc.Budget.Movement, left)
	}
	values["distance_feet"], values["from:Bones"] = []string{"300"}, []string{"20"}
	s.must(s.answer(s.shown(stride).SceneForm, values))
	s.refused(stride, "once on each of your turns")
}
