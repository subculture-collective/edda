//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	wellStep = srd521.WellOfManyWorldsID + ":" + srd521.StoryStep
	wellSend = srd521.WellOfManyWorldsID + ":" + srd521.StorySend
	wellFold = srd521.WellOfManyWorldsID + ":" + srd521.StoryFold
)

// plans confirms the casting on the character with these dice and returns its receipt.
func (s sceneTable) plans(intent game.ActionIntent, faces ...int) srd521.CohortCastReceipt {
	s.t.Helper()
	p := s.previewIntent(intent)
	if !p.Available {
		s.t.Fatalf("%s: %s", intent.EntryID, p.Reason)
	}
	target := s.actor
	if len(p.Targets) > 0 {
		target = p.Targets[0].ID
	}
	return receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, target), faces...))
}

// #2357 I46: a Rogue without spells answers a hit with the Shield of a Cube of Force, for a
// charge, and it can halve the damage with Uncanny Dodge instead. The other faces work on
// its turn.
func TestIntegrationCubeOfForce(t *testing.T) {
	f, _ := newRogueTable(t, 13)
	cube := f.spellItem(srd521.CubeOfForceID)
	e := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, dice: &cohortDice{face: 3}}
	startWaveEncounter(t, e, false)
	hp := e.playerHP()
	shield := e.scrollReaction(combat.EncounterShield, cube)
	e.denied(shield, "")
	hit := e.hitPlayer(13)
	if enc := e.encounter(); !enc.ShieldPending() || !enc.UncannyDodgePending() {
		t.Fatalf("no window: %+v; %+v", enc.Reaction.Pending, hit)
	}
	p := e.prepare(shield)
	want := []game.ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: "item-charge:" + cube.String(), Amount: 1}}
	if !p.Available || !slices.Equal(p.Costs, want) {
		t.Fatalf("shield: %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Cast Shield from the Cube of Force at level 1. It takes 1 charge of the 10 left, no spell slot and no component.", "so 14 to 19 against this attack; the hit becomes a miss")
	if dodge := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterUncannyDodge}); !dodge.Available {
		t.Fatalf("dodge: %+v", dodge)
	}
	request := e.request(shield)
	e.failsWhole(request, reactionStages...)
	cast := e.confirmRaced(request)
	if cast.Spell != srd521.ShieldSpell || cast.Reason != "Shield (Reaction; 1 charge of the Cube of Force). The Cube of Force spends 1 charge and has 9 left." || e.playerHP() != hp || f.charges(cube) != 9 {
		t.Fatalf("cast: %q, %d of %d Hit Points, %d charges", cast.Reason, e.playerHP(), hp, f.charges(cube))
	}

	// Declined, or answered with Uncanny Dodge, the cube keeps its charges.
	e.hitPlayer(13)
	declined := e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	has(t, declined.Narrative, "Uncanny Dodge declined. No reaction spent; the waiting hit resolves.")
	if e.encounter().ShieldPending() || f.charges(cube) != 9 {
		t.Fatalf("declined: %d charges; %s", f.charges(cube), declined.Narrative)
	}

	// Shield is a Reaction. The cube's other faces take a Magic action.
	if casts := f.casts(cube); !slices.Contains(casts, srd521.ShieldSpell) || !slices.Contains(casts, srd521.WallOfForceSpell) {
		t.Fatalf("the cube offers %q", casts)
	}
}

// A Cubic Gate opens a Gate or casts Plane Shift, only to a plane that one of its sides leads to.
func TestIntegrationCubicGate(t *testing.T) {
	s := travelTable(t, "rogue")
	cube := s.spellItem(srd521.CubicGateID)
	s.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_planes',$2::text[]) WHERE id=$1`, cube, []string{srd521.MaterialPlane, "Plane of Fire", srd521.Feywild, "Shadowfell", "Limbo", "Hades"})
	shift := chargeIntent(srd521.PlaneShiftSpell, cube, 0)
	s.refused(shift, "Say where Plane Shift goes")
	form := s.shown(shift).SceneForm
	if !strings.Contains(form.Help, "The sides of the Cubic Gate are keyed to the Material Plane, the Plane of Fire, the Feywild, the Shadowfell, Limbo and Hades, and it goes nowhere else.") || strings.Contains(form.Help, "rod") {
		t.Fatalf("help: %s", form.Help)
	}
	court := game.SceneAnswers{"to": {"other"}, "what": {"The queen's court"}, "who": {"Ash", "Bram"}, "near": {"Bram"}, "possible": {"yes"}, "place": {"The Summer Court"}, "sees": {"Lanterns in the trees."}, "plane": {"Arborea"}}
	s.mustRefuse(form, court, "No side of the Cubic Gate is keyed to that plane.")
	court["plane"] = []string{"the Feywild"}
	s.must(s.answer(form, court))
	if got := outcomes(s.plans(shift)); got != "Plane Shift: you are in the Feywild now, in or near The Summer Court with Ash, Bram" || s.charges(cube) != 2 {
		t.Fatalf("there: %s, %d charges", got, s.charges(cube))
	}
	s.mustBe("me at The Summer Court, Ash at The Summer Court, Bram at The Summer Court", "Ash", "Bram")

	// A Gate from the cube needs no diamond. Its later uses are the character's.
	open := chargeIntent(gateOpen, cube, 0)
	form = s.shown(open).SceneForm
	waste := game.SceneAnswers{"thing": {"By the throne"}, "wide": {"10"}, "to": {"other"}, "what": {"The caves of Hades"}, "possible": {"yes"}, "place": {"The Grey Waste"}, "sees": {"Ash and dust."}, "plane": {"the Abyss"}}
	s.mustRefuse(form, waste, "No side of the Cubic Gate is keyed to that plane.")
	waste["plane"] = []string{"Hades"}
	s.must(s.answer(form, waste))
	if got := outcomes(s.plans(open)); !strings.HasPrefix(got, "Gate: “10 feet across, By the throne”. It leads to The Grey Waste.") || s.charges(cube) != 1 {
		t.Fatalf("the portal: %s, %d charges", got, s.charges(cube))
	}
	s.must(s.answer(s.shown(castIntent(gateStep, 0)).SceneForm, game.SceneAnswers{"who": {"Ash"}}))
	if said := s.follow(gateStep); said != "you go through the front of the portal. You are in Hades now, in or near The Grey Waste with Ash" {
		t.Fatalf("through: %s", said)
	}
}

// An Amulet of the Planes asks for a check. A failure takes everybody near, and nobody chooses
// where to.
func TestIntegrationAmuletOfThePlanes(t *testing.T) {
	s := travelTable(t, "barbarian")
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	shift := chargeIntent(srd521.PlaneShiftSpell, s.spellItem(srd521.AmuletOfThePlanesID), 0)
	court := game.SceneAnswers{"to": {"other"}, "what": {"The queen's court"}, "who": {"Ash"}, "near": {}, "possible": {"yes"}, "place": {"The Summer Court"}, "sees": {"Lanterns in the trees."}, "plane": {"the Feywild"}, "caught": {"Ash", "Bram"}}
	s.must(s.answer(s.shown(shift).SceneForm, court))
	has(t, strings.Join(s.previewIntent(shift).Options, " "), "Make a DC 15 Intelligence (Arcana) check first. On a failure it casts nothing: you and each creature and object within 15 feet of you go to a random place, most often on the plane you named.")
	r := s.plans(shift, 2, 95)
	if got := outcomes(r); got != "Plane Shift: 1d100 shows 95. You are at a random place on the Astral Plane now, called Somewhere on the Astral Plane with Ash, Bram. Everybody within 15 feet of you came along, willing or not" || !strings.Contains(r.Reason, "vs DC 15 fails.") {
		t.Fatalf("astray: %s; %s", got, r.Reason)
	}
	s.mustBe("me at Somewhere on the Astral Plane, Ash at Somewhere on the Astral Plane, Bram at Somewhere on the Astral Plane, Hound at "+home, "Ash", "Bram", "Hound")

	// It has no charges. A check that succeeds casts the spell.
	s.must(s.answer(s.shown(shift).SceneForm, court))
	r = s.plans(shift, 20)
	if got := outcomes(r); got != "Plane Shift: you are in the Feywild now, in or near The Summer Court with Ash" || !strings.Contains(r.Reason, "vs DC 15 succeeds.") {
		t.Fatalf("there: %s; %s", got, r.Reason)
	}
	s.mustBe("me at The Summer Court, Ash at The Summer Court, Bram at Somewhere on the Astral Plane", "Ash", "Bram")

	// The first row of the table is a random place on the plane that was named.
	s.exec(`UPDATE locations SET player_known=true WHERE campaign_id=$1`, s.campaign)
	s.names["home"] = uuid.MustParse(s.word(`SELECT id::text FROM locations WHERE campaign_id=$1 AND name=$2`, s.campaign, home))
	s.must(s.answer(s.shown(shift).SceneForm, game.SceneAnswers{"to": {"home"}, "who": {}, "possible": {"yes"}, "caught": {}}))
	if got := outcomes(s.plans(shift, 2, 60)); got != "Plane Shift: 1d100 shows 60. You are at a random place on the Material Plane now, called Somewhere on the Material Plane" {
		t.Fatalf("near home: %s", got)
	}
}

// In a fight the failure takes along whoever stands within 15 feet, friend or foe, and the
// character is out of it.
func TestIntegrationAmuletOfThePlanesInAFight(t *testing.T) {
	s := travelTable(t, "barbarian")
	shift := chargeIntent(srd521.PlaneShiftSpell, s.spellItem(srd521.AmuletOfThePlanesID), 0)
	s.meets("Bones", "Rattle")
	s.admit("skeleton", s.names["Bones"], 10, "none")
	s.admit("skeleton", s.names["Rattle"], 20, "none")
	s.fight(s.names["Bones"])
	form := s.shown(shift).SceneForm
	if form == nil {
		t.Fatalf("%+v", s.shown(shift))
	}
	for _, field := range form.Fields {
		if field.ID == "caught" {
			t.Fatal("the fight knows who is near")
		}
	}
	s.must(s.answer(form, game.SceneAnswers{"to": {"other"}, "what": {"The queen's court"}, "who": {}, "possible": {"yes"}, "place": {"The Summer Court"}, "sees": {"Lanterns in the trees."}, "plane": {"the Feywild"}}))
	if got := outcomes(s.plans(shift, 2, 85, 7)); got != "Plane Shift: 1d100 shows 85, and the second die 7. You are at a random place in the Nine Hells now, called Somewhere in the Nine Hells with Bones, out of the fight. Everybody within 15 feet of you came along, willing or not" || s.encounter().Status == "active" {
		t.Fatalf("astray: %s, the fight is %s", got, s.encounter().Status)
	}
	s.mustBe("me at Somewhere in the Nine Hells, Bones at Somewhere in the Nine Hells, Rattle at Gate", "Bones", "Rattle")
}

// A Well of Many Worlds leads where the storyteller wants. It stays open both ways until
// somebody folds the cloth where it lies.
func TestIntegrationWellOfManyWorlds(t *testing.T) {
	s := travelTable(t, "rogue")
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	open := chargeIntent(srd521.WellOfManyWorldsID, s.spellItem(srd521.WellOfManyWorldsID), 0)
	s.refused(open, "Say where you lay the cloth, and have the storyteller decide where the portal leads.")
	leads := game.SceneAnswers{"thing": {"The tavern floor"}, "to": {"other"}, "possible": {"yes"}, "place": {"The Drowned City"}, "sees": {"Green water behind glass."}, "plane": {"the Plane of Water"}}
	s.must(s.answer(s.shown(open).SceneForm, leads))
	shown := strings.Join(s.previewIntent(open).Options, " ")
	has(t, shown, "Use the Well of Many Worlds, which casts no spell.", "You said: “The tavern floor”. It is 6 feet across.", "The storyteller has decided where it leads. You find out when it opens.")
	if strings.Contains(shown, "Drowned") {
		t.Fatalf("the player reads where it leads: %s", shown)
	}
	r := s.plans(open, 5)
	if got := outcomes(r); !strings.HasPrefix(got, "Well of Many Worlds: “6 feet across, The tavern floor”. It leads to The Drowned City. Through the portal: “Green water behind glass.”.") || !strings.Contains(r.Reason, "The Well of Many Worlds can't open another portal for 5 hours.") {
		t.Fatalf("open: %s; %s", got, r.Reason)
	}
	if live := s.shownMagic(srd521.WellOfManyWorldsID); live != "Well of Many Worlds: 6 feet across, The tavern floor (to The Drowned City)" {
		t.Fatalf("on the sheet: %q", live)
	}
	s.mustTell("has laid open the Well of Many Worlds: “6 feet across, The tavern floor”, which leads to The Drowned City.")
	s.refused(open, "Your Well of Many Worlds lies open at "+home+". Fold it up there first.")

	s.must(s.answer(s.shown(castIntent(wellSend, 0)).SceneForm, game.SceneAnswers{"who": {"Bram"}, "near": {"Bram"}}))
	if said := s.follow(wellSend); said != "Bram went through, to The Drowned City. You stay where you are" {
		t.Fatalf("sent: %s", said)
	}
	s.must(s.answer(s.shown(castIntent(wellStep, 0)).SceneForm, game.SceneAnswers{"who": {"Ash"}}))
	if said := s.follow(wellStep); said != "you go through the portal. You are on the Plane of Water now, in or near The Drowned City with Ash" {
		t.Fatalf("through: %s", said)
	}
	s.mustBe("me at The Drowned City, Ash at The Drowned City, Bram at The Drowned City", "Ash", "Bram")

	// The cloth lies at home, so it can't be folded from here. The portal doesn't close by itself.
	s.refused(castIntent(wellFold, 0), "No Well of Many Worlds of yours is there for that.")
	s.passes(3 * 24 * 3600)
	s.must(s.answer(s.shown(castIntent(wellStep, 0)).SceneForm, game.SceneAnswers{"who": {}}))
	if said := s.follow(wellStep); said != "you go through the portal. You are on the Material Plane now, in or near "+home {
		t.Fatalf("back: %s", said)
	}
	if said := s.follow(wellFold); said != "the cloth is folded up, and the portal is closed" {
		t.Fatalf("folded: %s", said)
	}
	if live := s.shownMagic(srd521.WellOfManyWorldsID); live != "" {
		t.Fatalf("still open: %s", live)
	}

	// Opened again, it rests from then on, however soon it is folded.
	s.must(s.answer(s.shown(open).SceneForm, game.SceneAnswers{"thing": {"The tavern floor"}, "to": {"other"}, "possible": {"yes"}, "place": {"A dead moon"}, "sees": {"Black sky."}, "plane": {"the Astral Plane"}}))
	if got := outcomes(s.plans(open, 2)); !strings.Contains(got, "It leads to A dead moon.") {
		t.Fatalf("again: %s", got)
	}
	s.follow(wellFold)
	s.refused(open, "Your Well of Many Worlds can't open another portal for 2 hours.")
	s.passes(2 * 3600)
	s.refused(open, "Say where you lay the cloth")
}

// The storyteller gives a Cubic Gate without naming its planes: they are rolled, and the
// storyteller reads them from then on.
func TestIntegrationStoryGivesACubicGate(t *testing.T) {
	f := newPurseFixture(t)
	f.exec(`UPDATE player_characters SET level=17 WHERE id=$1`, f.actor)
	f.say("What lies on the altar?", tells("A small carnelian cube.", gives("Cubic Gate", 1)))
	given := f.has("Cubic Gate")
	if len(given) != 1 {
		t.Fatalf("given: %+v", given)
	}
	var properties struct {
		Planes []string `json:"srd521_planes"`
	}
	f.must(json.Unmarshal([]byte(given[0].properties), &properties))
	if len(properties.Planes) != 6 || properties.Planes[0] != srd521.MaterialPlane {
		t.Fatalf("the sides: %q", properties.Planes)
	}
	f.say("I turn it over.", tells("Each side is a different red."))
	if !slices.ContainsFunc(f.model.systems, func(s string) bool {
		return strings.Contains(s, "its sides are keyed to "+srd521.SidesText(properties.Planes))
	}) {
		t.Fatal("the storyteller doesn't read the sides")
	}
}

// Somebody in the story can fold the cloth up too. While it lies open, the character can't sell
// or give it away.
func TestIntegrationStoryFoldsTheWell(t *testing.T) {
	f := newPurseFixture(t)
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties) VALUES($1,$2,'Well of Many Worlds','misc','legendary','{"srd521_id":"well-of-many-worlds","srd521_open":true,"srd521_ready_at":99999}')`, f.campaign, f.actor)
	_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	city, err := game.MakePlace(t.Context(), testPool, f.campaign, game.TripPlace{Name: "The Drowned City", Plane: "Plane of Water"}, "Green water.")
	f.must(err)
	f.must(game.SaveStoryMagic(t.Context(), testPool, f.campaign, f.actor, []game.StoryMagic{{Cast: uuid.New(), Spell: srd521.WellOfManyWorldsID, Location: *pc.CurrentLocationID, Place: "The hall", At: now, What: "6 feet across, The floor", To: &city}}))
	f.refused(takes("Well of Many Worlds", 1))
	f.say("Does the thief see the portal?", tells("The thief kicks the cloth into a ball.", ends("Well of Many Worlds", "")))
	if open := f.has("Well of Many Worlds"); len(open) != 1 || strings.Contains(open[0].properties, "srd521_open") || !strings.Contains(open[0].properties, "srd521_ready_at") {
		t.Fatalf("the cloth: %+v", open)
	}
	_, pc, err = game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	if live := game.StoryMagicOn(pc.Stats, pc.CurrentLocationID, now); len(live) != 0 {
		t.Fatalf("still open: %+v", live)
	}
}
