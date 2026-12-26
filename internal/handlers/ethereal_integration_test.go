//go:build integration

package handlers_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// resilientSphere reaches creatures that are no one's characters.
const resilientSphere = "resilient-sphere"

// ethereal are the names of those a live Etherealness of the caster holds.
func (s sceneTable) ethereal() string {
	s.t.Helper()
	var out []string
	for _, m := range s.storyMagic() {
		for _, one := range m.Ethereal {
			out = append(out, one.Name)
		}
	}
	return strings.Join(out, ", ")
}

// beside rules that Ash and these creatures stand beside the caster, and are
// willing.
func (s sceneTable) beside(names ...string) {
	s.t.Helper()
	all := append([]string{"Ash"}, names...)
	here := game.SceneAnswers{"here": all, "touch": all, "distance_feet": {"5"}, "willing": names}
	for _, name := range names {
		here[s.block(name)] = []string{"commoner"}
	}
	s.must(s.answer(s.form(companySubject), here))
}

// emptyHands puts away what the caster holds, for Somatic components.
func (s sceneTable) emptyHands() {
	s.t.Helper()
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
}

// Etherealness takes the caster to the Ethereal Plane, where they and the plane
// beside it can't affect each other.
func TestIntegrationEtherealness(t *testing.T) {
	s := travelTable(t, "wizard", srd521.EtherealnessSpell, srd521.TeleportSpell, door, srd521.BlinkSpell, resilientSphere, "mage-armor")
	s.beside("Bram")
	home := s.whereabouts()
	cast := castIntent(srd521.EtherealnessSpell, 7)
	p := s.previewIntent(cast)
	if form := s.shown(cast).SceneForm; !p.Available || form != nil {
		t.Fatalf("a level 7 slot takes nobody along: %+v, %+v", p, form)
	}
	s.exec(`UPDATE locations SET properties=COALESCE(properties,'{}')||'{"srd521_plane":"the Astral Plane"}' WHERE id=(SELECT current_location_id FROM player_characters WHERE id=$1)`, s.actor)
	s.refused(cast, "The Ethereal Plane doesn't border the Astral Plane, where you are.")
	s.refused(castIntent(srd521.BlinkSpell, 3), "The Ethereal Plane doesn't border the Astral Plane, where you are.")
	s.exec(`UPDATE locations SET properties=properties-'srd521_plane' WHERE id=(SELECT current_location_id FROM player_characters WHERE id=$1)`, s.actor)

	reaches := func() [2]bool {
		return [2]bool{s.offers("mage-armor", 1, "Ash"), s.offers(resilientSphere, 4, "Bram")}
	}
	if got := reaches(); got != [2]bool{true, true} {
		t.Fatalf("before: Ash and Bram are in reach: %v", got)
	}
	request := s.request(s.previewIntent(castIntent(resilientSphere, 4)), s.names["Bram"])

	s.roll(s.request(s.previewIntent(castIntent(srd521.BlinkSpell, 3)), s.actor))
	r := s.trip(srd521.EtherealnessSpell, 7, nil)
	if got := outcomes(r); !strings.Contains(got, "Border Ethereal") {
		t.Fatalf("cast: %s", got)
	}
	if s.ethereal() != s.name() || len(s.storyMagic()) != 1 || s.whereabouts() != home {
		t.Fatalf("on the Ethereal Plane: %s; %+v", s.ethereal(), s.storyMagic())
	}

	// Neither side reaches the other.
	s.refill()
	s.refused(castIntent(srd521.EtherealnessSpell, 7), "on the Ethereal Plane already")
	s.refused(castIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, 7), "End Etherealness first")
	s.refused(castIntent(door, 4), "End Etherealness first")
	s.refused(game.ActionIntent{Kind: combat.EncounterStart}, "You are on the Ethereal Plane.")
	p = s.previewIntent(castIntent(resilientSphere, 4))
	if got := reaches(); got != [2]bool{} || !p.Available || !s.offers(resilientSphere, 4, "me") {
		t.Fatalf("from the Ethereal Plane: %v, %+v", got, p)
	}
	request.ExpectedRevision = p.ExpectedRevision
	if _, err := s.featureEngine().ConfirmAction(t.Context(), s.campaign, request); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("Bram was reached from the Ethereal Plane: %v", err)
	}

	// Ending it needs the spot, and whether that is free.
	end := castIntent(srd521.EtherealnessSpell+":"+srd521.StoryEnd, 0)
	s.refused(end, "Say where you come back")
	form := s.shown(end).SceneForm
	if form == nil || slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "who" }) {
		t.Fatalf("the form: %+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"where": {"Inside the vault"}, "free": {"no"}}, "")
	teller := &sceneTeller{replies: []map[string]any{{"free": "no", "feet": 5}}}
	s.must(s.asks(teller, form, game.SceneAnswers{"where": {"Inside the vault"}}, ""))
	if q := teller.question(); !strings.Contains(q, "Inside the vault") {
		t.Fatalf("the storyteller was asked:\n%s", q)
	}
	if p := s.previewIntent(end); !strings.Contains(strings.Join(p.Options, " "), "is put 5 feet away and takes 10 Force damage") {
		t.Fatalf("preview: %+v", p.Options)
	}
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	hp := s.characterHP("me")
	p = s.previewIntent(end)
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))
	if got := outcomes(r); got != "Etherealness: is over. You come back here: “Inside the vault”; "+s.name()+": the space isn't free. Put 5 feet away, takes 10 Force damage" {
		t.Fatalf("back: %s", got)
	}
	if s.characterHP("me") != hp-10 || len(s.storyMagic()) != 0 {
		t.Fatalf("%d Hit Points of %d, %+v", s.characterHP("me"), hp, s.storyMagic())
	}
	if got := reaches(); got != [2]bool{true, true} {
		t.Fatalf("back among the others: %v", got)
	}
}

// A higher slot takes willing creatures along. One who goes to another plane
// leaves the spell.
func TestIntegrationEtherealnessTakesTheCompanyAlong(t *testing.T) {
	s := travelTable(t, "wizard", srd521.EtherealnessSpell, srd521.PlaneShiftSpell, resilientSphere, "mage-armor")
	s.meets("Tam")
	s.beside("Bram", "Tam")
	s.component(srd521.ForkedRodID, 250)
	cast := castIntent(srd521.EtherealnessSpell, 8)
	form := s.shown(cast).SceneForm
	if form == nil {
		t.Fatal("nobody is asked along")
	}
	s.mustRefuse(form, game.SceneAnswers{"who": {"Ash", "Hound", "Bram"}, "near": {"Bram"}}, "")
	r := s.trip(srd521.EtherealnessSpell, 8, game.SceneAnswers{"who": {"Ash", "Bram"}, "near": {"Bram"}})
	if got := outcomes(r); !strings.Contains(got, "With you: Ash, Bram.") {
		t.Fatalf("cast: %s", got)
	}
	if s.ethereal() != s.name()+", Ash, Bram" {
		t.Fatalf("on the Ethereal Plane: %s", s.ethereal())
	}
	// They reach each other there, and Tam stayed behind.
	s.refill()
	if ash, bram, tam := s.offers("mage-armor", 1, "Ash"), s.offers(resilientSphere, 4, "Bram"), s.offers(resilientSphere, 4, "Tam"); !ash || !bram || tam {
		t.Fatalf("in reach: Ash %v, Bram %v, Tam %v", ash, bram, tam)
	}

	// Plane Shift takes Ash and the caster out of it, and leaves Bram.
	s.trip(srd521.PlaneShiftSpell, 7, game.SceneAnswers{"to": {"other"}, "what": {"The Feywild"}, "who": {"Ash"}, "possible": {"yes"}, "place": {"The Summer Court"}, "sees": {"Lanterns."}, "plane": {"Feywild"}})
	if s.ethereal() != "Bram" {
		t.Fatalf("still on the Ethereal Plane: %s, want Bram", s.ethereal())
	}
	s.mustBe("me at The Summer Court, Ash at The Summer Court", "Ash")

	// Whoever stands in the way of coming back is named.
	s.trip(srd521.EtherealnessSpell, 8, game.SceneAnswers{"who": {"Ash"}})
	end := castIntent(srd521.EtherealnessSpell+":"+srd521.StoryEnd, 0)
	s.must(s.answer(s.shown(end).SceneForm, game.SceneAnswers{"where": {"The throne room"}, "free": {"no"}, "who": {"Ash"}, "feet": {"5"}}))
	hp := s.characterHP("me")
	p := s.previewIntent(end)
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))
	if got := outcomes(r); got != "Etherealness: is over. You come back here: “The throne room”; Ash: the space isn't free. Put 5 feet away, takes 10 Force damage" || s.characterHP("Ash") != 30 || s.characterHP("me") != hp {
		t.Fatalf("back: %s; Ash %d", got, s.characterHP("Ash"))
	}
}

// Etherealness takes its caster out of a fight, and nobody starts one with them.
func TestIntegrationEtherealnessLeavesAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.EtherealnessSpell)
	s.emptyHands()
	s.ambush()
	p := s.previewIntent(castIntent(srd521.EtherealnessSpell, 7))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "You leave the fight.") {
		t.Fatalf("%+v", p)
	}
	if got := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.actor)))); !strings.Contains(got, "You are out of the fight.") {
		t.Fatalf("cast: %s", got)
	}
	if enc := s.encounter(); enc.Status != "completed" || !enc.Departed || s.ethereal() != s.name() {
		t.Fatalf("the fight is %s", enc.Status)
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterStart}, "You are on the Ethereal Plane.")
}

// A blinking caster rolls as each turn ends. While they are away their foes find
// nobody.
func TestIntegrationBlinkInAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.BlinkSpell)
	s.emptyHands()
	s.ambush()
	bones := s.names["Bones"]
	p := s.previewIntent(castIntent(srd521.BlinkSpell, 3))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Edda rolls the d6") {
		t.Fatalf("%+v", p)
	}
	s.roll(s.request(p, s.actor))

	hp := s.characterHP("me")
	result := s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 4)
	if !strings.Contains(result.Narrative, "Blink: d6 4. You vanish onto the Ethereal Plane") || !strings.Contains(result.Narrative, "You are back from the Ethereal Plane") {
		t.Fatalf("away: %s", result.Narrative)
	}
	enc := s.encounter()
	if enc.Round != 2 || !enc.Active().Player || enc.Away(s.actor) || !enc.Budget.Returned || s.characterHP("me") != hp {
		t.Fatalf("round %d, %+v", enc.Round, enc.Budget)
	}

	// They pick the space before anything else.
	back := castIntent(srd521.BlinkSpell+":"+srd521.StoryBlinkBack, 0)
	s.refused(back, "The storyteller has to say how far")
	s.must(s.answer(s.shown(back).SceneForm, game.SceneAnswers{"distance_feet": {"10"}, "from:Bones": {"30"}}))
	p = s.previewIntent(back)
	if !p.Available || len(p.Costs) != 0 {
		t.Fatalf("%+v", p)
	}
	s.roll(s.request(p, p.Targets[0].ID))
	if enc = s.encounter(); enc.DistanceTo(bones) != 30 || enc.Budget.Returned || !enc.Budget.Action || enc.Budget.Moved != 0 {
		t.Fatalf("%d feet away, %+v", enc.DistanceTo(bones), enc.Budget)
	}
	s.refused(back, "first thing on a turn")

	// A low roll leaves them where they are, and the foe attacks.
	result = s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 3, 1)
	if !strings.Contains(result.Narrative, "Blink: d6 3. You stay where you are.") {
		t.Fatalf("still here: %s", result.Narrative)
	}
	if enc = s.encounter(); enc.Budget.Returned || enc.Round != 3 {
		t.Fatalf("round %d, %+v", enc.Round, enc.Budget)
	}
}

// Time Stop gives turns in a row until something done in them touches somebody
// else.
func TestIntegrationTimeStopInAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.TimeStopSpell)
	s.hold("fire-bolt")
	s.emptyHands()
	if got := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(castIntent(srd521.TimeStopSpell, 9)), s.actor), 2))); got != "Time Stop: time stops for everyone but you. You take 3 turns in a row, about 18 seconds. Say in the story what you do" {
		t.Fatalf("outside a fight: %s", got)
	}
	s.refill()
	s.ambush()
	bones := s.names["Bones"]
	p := s.previewIntent(castIntent(srd521.TimeStopSpell, 9))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Your turns follow this one.") {
		t.Fatalf("%+v", p)
	}
	if got := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.actor), 3))); !strings.Contains(got, "You take 4 turns in a row after this one.") {
		t.Fatalf("cast: %s", got)
	}
	result := s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil)
	if !strings.Contains(result.Narrative, "Time stands still for the others, and you take another turn. 3 more follow.") {
		t.Fatalf("the first: %s", result.Narrative)
	}
	enc := s.encounter()
	if enc.Round != 1 || !enc.Active().Player || !enc.TimeStopped() || !enc.Budget.Action {
		t.Fatalf("round %d, %+v, %+v", enc.Round, enc.TimeStop, enc.Budget)
	}
	s.featureTable.act(combat.EncounterApproach, "", uuid.Nil)
	result = s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil)
	if enc = s.encounter(); !strings.Contains(result.Narrative, "2 more follow.") || !enc.TimeStopped() {
		t.Fatalf("a step ended it: %s", result.Narrative)
	}
	// A hit ends it. The turn goes on, and then Bones acts.
	bolt := s.previewIntent(castIntent("fire-bolt", 0))
	result = s.roll(s.request(bolt, bones), 15, 1, 1, 1, 1)
	if enc = s.encounter(); !strings.Contains(result.Narrative, "Time Stop ends: what you did affects Bones.") || enc.TimeStop != nil || !enc.Active().Player || enc.Budget.Action {
		t.Fatalf("a hit: %s", result.Narrative)
	}
	s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if enc = s.encounter(); enc.Round != 2 || !enc.Active().Player {
		t.Fatalf("round %d, %s", enc.Round, enc.Active().Name)
	}
}
