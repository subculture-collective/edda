//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// within5 has the storyteller say that these bandits stand next to the caster.
func (s sceneTable) within5(names ...string) {
	s.t.Helper()
	here := game.SceneAnswers{"here": names, "distance_feet": {"5"}}
	for _, name := range names {
		here[s.block(name)] = []string{"Bandit"}
	}
	s.must(s.answer(s.form(companySubject), here))
}

// What the attack cantrips leave on a creature lasts about 6 seconds outside a fight, and
// a fight that starts meanwhile takes it over.
func TestIntegrationAfterEffectsOutsideAFight(t *testing.T) {
	spells := []string{srd521.RayOfFrostSpell, srd521.ShockingGraspSpell, srd521.ChillTouchSpell, srd521.RayOfSicknessSpell, srd521.MagicMissileSpell, srd521.DispelMagicLow}
	s := heldTable(t, "wizard", "Bandit", spells, []string{"Bram", "Tam"})
	s.holdsFocus()
	s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
	s.within5("Bram", "Tam")
	has(t, s.held(srd521.RayOfFrostSpell, 0, 15, "Bram"), "its Speed is 10 feet lower for the next 6 seconds")
	s.mustHold("ray-of-frost Bram")
	s.mustTell("Ray of Frost")
	s.mustTell("It still affects Bram")
	s.mustTell("Speed of whoever it affects is 10 feet lower")
	if p := s.previewIntent(castIntent(srd521.RayOfFrostSpell+":"+srd521.StoryEnd, 0)); p.Available {
		t.Fatalf("the caster can dismiss it: %+v", p)
	}
	has(t, s.held(srd521.ShockingGraspSpell, 0, 15, "Bram"), "it can't make Opportunity Attacks for the next 6 seconds")
	has(t, s.held(srd521.ChillTouchSpell, 0, 15, "Bram"), "it can't regain Hit Points for the next 6 seconds")
	has(t, s.held(srd521.RayOfSicknessSpell, 1, 15, "Bram"), "it has the Poisoned condition for the next 6 seconds")
	s.mustHold("ray-of-frost Bram, shocking-grasp Bram, chill-touch Bram, ray-of-sickness Bram")
	if p, target := s.effect(3, "Bram"); target != nil {
		if got := s.dispels(3, "Bram", 20); strings.Contains(got, "ends on Bram") {
			t.Fatalf("Dispel Magic ends an instantaneous spell's effect: %s; %+v", got, p)
		}
	}
	// A miss leaves nothing.
	s.later(6)
	s.mustHold("")
	if got := s.held(srd521.RayOfFrostSpell, 0, 1, "Bram"); !strings.Contains(got, "no additional effect") {
		t.Fatal(got)
	}
	s.mustHold("")

	s.exec(`UPDATE npcs SET hp=300 WHERE campaign_id=$1`, s.campaign)
	// A fight that starts within the 6 seconds takes the effects over.
	for _, spell := range []string{srd521.RayOfFrostSpell, srd521.ShockingGraspSpell, srd521.ChillTouchSpell} {
		s.held(spell, 0, 15, "Bram")
	}
	s.held(srd521.RayOfSicknessSpell, 1, 15, "Bram")
	s.exec(`UPDATE npcs SET hp=11 WHERE campaign_id=$1`, s.campaign)
	s.joins("Bram", "bandit")
	s.fight(s.names["Bram"])
	enc, bram := s.encounter(), s.names["Bram"]
	first := enc.Active().Player
	if s.holding() != "" || !enc.HealingBlocked(bram) || !enc.FocusFoe().Has(srd521.ConditionPoisoned) || enc.FocusFoe().SlowedFeet > 0 == first {
		t.Fatalf("in the fight: holding %q, timed %+v, slowed %d, the caster is first: %t", s.holding(), enc.Timed, enc.FocusFoe().SlowedFeet, first)
	}
	s.all(2)
	s.all(2)
	if enc := s.encounter(); enc.HealingBlocked(bram) || enc.FocusFoe().Has(srd521.ConditionPoisoned) || enc.FocusFoe().SlowedFeet > 0 {
		t.Fatalf("two rounds later: %+v", enc.Timed)
	}
}

// Whoever a Chill Touch hit can't be healed for 6 seconds.
func TestIntegrationChillTouchBlocksHealingOutsideAFight(t *testing.T) {
	s := heldTable(t, "cleric", "Bandit", []string{srd521.CureWoundsSpell, srd521.MassHealSpell}, []string{"Bram"})
	s.emptyHands()
	s.within5("Bram")
	s.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, s.names["Bram"])
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic}',jsonb_build_array(jsonb_build_object('cast_id',$2::text,'spell','chill-touch','at',$3::int,'until',$3::int+6,'location_id',current_location_id,'place','here','held',jsonb_build_array(jsonb_build_object('id',$4::text,'name','Bram'))))) WHERE id=$1`, s.actor, uuid.NewString(), s.clock(), s.names["Bram"].String())
	s.mustHold("chill-touch Bram")
	has(t, s.held(srd521.CureWoundsSpell, 1, 8, "Bram"), "Bram: can't regain Hit Points until the end of the caster's next turn")
	if hp := s.hp(s.names["Bram"]); hp != 3 {
		t.Fatalf("healed to %d", hp)
	}
	s.later(6)
	has(t, s.held(srd521.CureWoundsSpell, 1, 8, "Bram"), "Bram: regains up to")
	if hp := s.hp(s.names["Bram"]); hp <= 3 {
		t.Fatalf("not healed: %d", hp)
	}
}

// Sunburst blinds outside a fight too, and each creature saves again every 6 seconds. The
// blindness goes into a fight and out of it.
func TestIntegrationSunburstBlindsOutsideAFight(t *testing.T) {
	s := travelTable(t, "wizard", srd521.SunburstSpell, srd521.MagicMissileSpell, srd521.DispelMagicLow)
	s.holdsFocus()
	s.meets("Tam")
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram", "Tam"}, "distance_feet": {"20"}, s.block("Bram"): {"Bandit"}, s.block("Tam"): {"Bandit"}}))
	s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	got := s.bursts(srd521.SunburstSpell, 8, []string{"Bram", "Tam", "me"}, slices.Concat(fails(12), fails(1), fails(2, 20), fails(1), fails(10), fails(1), fails(1, 20))...)
	has(t, got, "Bram: fails the Constitution save", "it has the Blinded condition for up to 1 minute and saves again about every 6 seconds of game time")
	s.mustHold("sunburst Bram, sunburst Tam, sunburst " + s.name())
	if !s.under("me", srd521.ConditionBlinded) {
		t.Fatal("the caster can see")
	}
	s.mustTell("Blinded: it can't see")
	// Sunburst is Instantaneous, so there is nothing for Dispel Magic to end.
	if got := s.dispels(3, "Tam", 20); strings.Contains(got, "Sunburst") {
		t.Fatalf("Dispel Magic finds it: %s", got)
	}
	s.mustHold("sunburst Bram, sunburst Tam, sunburst " + s.name())
	s.later(12)
	has(t, s.bolts("Tam"), s.name()+" succeeds on a repeated Constitution save: Sunburst ends on it.")
	if s.under("me", srd521.ConditionBlinded) {
		t.Fatal("the caster is still Blinded")
	}
	s.later(6)
	has(t, s.bolts("Tam"), "Bram succeeds on a repeated Constitution save: Sunburst ends on it.")
	s.mustHold("sunburst Tam")
	s.exec(`UPDATE npcs SET hp=11 WHERE campaign_id=$1`, s.campaign)
	s.joins("Tam", "bandit")
	s.fight(s.names["Tam"])
	grip := gripOf(s.encounter(), srd521.SunburstSpell)
	if grip == nil || grip.Ability != "constitution" || !s.encounter().FocusFoe().Has(srd521.ConditionBlinded) || s.holding() != "" {
		t.Fatalf("in the fight: %+v, %+v", grip, s.encounter().FocusFoe().Instances)
	}
	has(t, s.all(20), "Tam succeeds on the repeated Constitution save")
	s.does(combat.EncounterEndTurn)
}

// bursts answers who is in the area of a spell and casts it with exactly these dice.
func (s sceneTable) bursts(spell string, slot int, names []string, faces ...int) string {
	s.t.Helper()
	s.refill()
	cast := castIntent(spell, slot)
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"inside": names}))
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(s.previewIntent(cast), s.actor), faces...)))
}

// The tentacles hold whoever they catch outside a fight too. Each one tries to break
// free every 6 seconds, and the hold goes into a fight and out of it.
func TestIntegrationBlackTentaclesOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.BlackTentaclesSpell, srd521.MagicMissileSpell, srd521.TeleportSpell}, []string{"Bram", "Tam"})
	s.holdsFocus()
	tentacles := srd521.BlackTentaclesSpell
	s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
	// Bram gets free after 18 seconds. Tam fails every check of the minute.
	got := s.bursts(tentacles, 4, []string{"Bram", "Tam"}, slices.Concat(fails(3), fails(1, 1, 1, 20), fails(1), fails(10))...)
	has(t, got, "Bram: fails the Strength save: takes", "it has the Restrained condition until the spell ends or it frees itself with a Strength (Athletics) check. It tries about every 6 seconds of game time")
	s.mustHold("black-tentacles Bram, black-tentacles Tam")
	s.mustTell("Black Tentacles")
	s.mustTell("Who is held is Restrained")
	if c := s.concentrationOf(); c == nil || c.Spell != tentacles {
		t.Fatalf("concentration: %+v", c)
	}
	s.later(12)
	s.mustHold("black-tentacles Bram, black-tentacles Tam")
	s.later(6)
	has(t, s.bolts("Tam"), "Bram breaks free of the tentacles with a Strength (Athletics) check.")
	s.mustHold("black-tentacles Tam")

	// The hold goes into a fight, where the spell's area does what it does there.
	s.exec(`UPDATE npcs SET hp=11 WHERE campaign_id=$1`, s.campaign)
	s.joins("Tam", "bandit")
	s.fight(s.names["Tam"])
	if !s.encounter().FocusFoe().Has(srd521.ConditionRestrained) || s.holding() != "" {
		t.Fatalf("in the fight: %+v; %q", s.encounter().FocusFoe().Instances, s.holding())
	}

	// The caster leaves, and the bandit stays behind in the tentacles.
	cast := castIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, 7)
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"to": {"other"}, "what": {"The mill"}, "possible": {"yes"}, "familiar": {srd521.FamiliarCircle}, "place": {"The mill"}, "sees": {"Flour dust."}}))
	// One die for the way there, and one for each check of the 42 seconds left.
	s.roll(s.request(s.previewIntent(cast), s.actor), fails(1+7)...)
	if enc := s.encounter(); enc.Status != "completed" || !enc.Departed {
		t.Fatalf("the fight is %s", enc.Status)
	}
	s.mustHold("black-tentacles Tam")
}

// The caster can be caught in its own tentacles, and gets free like anybody else. When the
// Concentration ends, everybody is free.
func TestIntegrationTentaclesHoldTheirCaster(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.BlackTentaclesSpell, srd521.MagicMissileSpell}, []string{"Tam"})
	s.holdsFocus()
	s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	// The damage can break the caster's Concentration, and then nobody stays held.
	got := s.bursts(srd521.BlackTentaclesSpell, 4, []string{"Tam", "me"}, slices.Concat(fails(3), fails(11), fails(1, 1), fails(0, 20))...)
	has(t, got, "Concentration lost after damage", "Black Tentacles: ends at once: you lose your Concentration")
	s.mustHold("")
	if s.under("me", srd521.ConditionRestrained) {
		t.Fatal("the caster is held by nothing")
	}
	got = s.bursts(srd521.BlackTentaclesSpell, 4, []string{"Tam", "me"}, slices.Concat(fails(3), fails(11), fails(1, 20), fails(1, 20))...)
	has(t, got, s.name()+": fails the Strength save: takes 3 bludgeoning damage", "it has the Restrained condition")
	s.mustHold("black-tentacles Tam, black-tentacles " + s.name())
	if !s.under("me", srd521.ConditionRestrained) {
		t.Fatal("the caster walks free")
	}
	s.later(12)
	has(t, s.bolts("Tam"), s.name()+" breaks free of the tentacles with a Strength (Athletics) check.")
	if s.under("me", srd521.ConditionRestrained) {
		t.Fatal("the caster is still held")
	}
	s.mustHold("black-tentacles Tam")
	s.does(srd521.EndConcentration)
	s.mustHold("")
}

// The plants of an Entangle hold a creature outside a fight until it gets free or the
// Concentration ends.
func TestIntegrationEntangleOutsideAFight(t *testing.T) {
	s := heldTable(t, "druid", "Bandit", []string{srd521.EntangleSpell}, []string{"Bram", "Tam"})
	s.emptyHands()
	// The druid itself never saves.
	got := s.bursts(srd521.EntangleSpell, 1, []string{"Bram", "Tam", "me"}, fails(1, 20, 20)...)
	has(t, got, "Bram: fails the Strength save: it has the Restrained condition until the spell ends or it frees itself", "Tam: succeeds on the Strength save: it is not restrained")
	s.mustHold("entangle Bram")
	s.mustTell("Entangle")
	s.does(srd521.EndConcentration)
	s.mustHold("")
}

// The acid of a Vitriolic Sphere that burns on at the end of a turn does so at once
// outside a fight.
func TestIntegrationVitriolicSphereOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.VitriolicSphereSpell}, []string{"Bram", "Tam"})
	s.holdsFocus()
	s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
	got := s.bursts(srd521.VitriolicSphereSpell, 4, []string{"Bram", "Tam"}, slices.Concat(fails(10), fails(1), fails(5), fails(0, 20))...)
	has(t, got, "Bram: fails the Dexterity save: takes 13 acid damage; 6 seconds later it takes 5 more acid damage (5d4); Tam: succeeds")
	if a, b := 200-s.hp(s.names["Bram"]), 200-s.hp(s.names["Tam"]); a != 18 || b != 6 {
		t.Fatalf("Bram lost %d and Tam %d", a, b)
	}
}

// The hailstones of an Ice Storm lie on the ground for 6 seconds, and in a fight that
// starts by then until the end of the caster's first turn.
func TestIntegrationIceStormOutsideAFight(t *testing.T) {
	s := heldTable(t, "druid", "Zombie", []string{srd521.IceStormSpell, srd521.DispelMagicLow}, []string{"Bram", "Rex"})
	s.holdsFocus()
	storm := func() {
		t.Helper()
		s.exec(`UPDATE npcs SET hp=200 WHERE campaign_id=$1`, s.campaign)
		has(t, s.bursts(srd521.IceStormSpell, 4, []string{"Bram"}, fails(6+1)...), "the hailstones make the ruled Cylinder Difficult Terrain until the end of your next turn")
	}
	ground := "Hailstones make the ground of an area 20 feet in radius Difficult Terrain"
	storm()
	s.mustTell("has cast Ice Storm")
	s.mustTell(ground)
	if p := s.previewIntent(castIntent(srd521.DispelMagicLow, 3)); slices.ContainsFunc(p.Targets, func(c game.ActionTarget) bool { return strings.Contains(c.Label, "Ice Storm") }) {
		t.Fatalf("Dispel Magic can't melt hailstones: %+v", p.Targets)
	}
	s.refused(castIntent(srd521.IceStormSpell+":"+srd521.StoryEnd, 0), "")
	s.later(6)
	if got := s.tells(); strings.Contains(got, ground) {
		t.Fatalf("they melted: %s", got)
	}

	storm()
	s.exec(`UPDATE npcs SET hp=15 WHERE campaign_id=$1`, s.campaign)
	s.against(20, map[string]string{"Bram": "zombie", "Rex": "zombie"})
	if h := s.encounter().Hail; h == nil || !slices.Equal(h.Members, []uuid.UUID{s.names["Bram"]}) || strings.Contains(s.tells(), ground) {
		t.Fatalf("in the fight: %+v", h)
	}
	// They are gone before Bram walks up and attacks beside Rex.
	s.ends(2, 2)
	if h := s.encounter().Hail; h != nil {
		t.Fatalf("after the caster's turn: %+v", h)
	}
}
