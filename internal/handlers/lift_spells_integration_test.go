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
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	telekinesis = srd521.TelekinesisSpell
	levitate    = srd521.LevitateSpell
	again       = ":again-"
)

// liftTable is a level 20 Wizard with save DC 17 in a fight with a creature at these
// feet, under this many feet of open space.
func liftTable(t *testing.T, slug string, feet, room int, spells ...string) sceneTable {
	t.Helper()
	s := handTable(t, slug, feet, append(spells, telekinesis, levitate)...)
	s.roomAbove(room)
	return s
}

// roomAbove answers how high the scene of the fight is.
func (s sceneTable) roomAbove(feet int) {
	s.t.Helper()
	cast := castIntent(telekinesis+":"+srd521.GripLift, 5)
	s.refused(cast, "Ask the storyteller first how much open space is above the creatures here")
	form := s.shown(cast).SceneForm
	if form == nil || len(form.Fields) != 1 || form.Fields[0].Player {
		s.t.Fatalf("form %+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"feet": {"501"}}, "500")
	s.must(s.answer(form, game.SceneAnswers{"feet": {strconv.Itoa(feet)}}))
}

// lifts casts a lift spell on a creature with a slot, or uses the live one with none.
func (s sceneTable) lifts(entry string, slot int, name string, faces ...int) string {
	s.t.Helper()
	return s.takesHold(castIntent(entry, slot), name, faces...)
}

func (s sceneTable) takesHold(intent game.ActionIntent, name string, faces ...int) string {
	s.t.Helper()
	p := s.previewIntent(intent)
	if i := slices.IndexFunc(p.Targets, func(t game.ActionTarget) bool { return strings.TrimSuffix(t.Label, " (known creature)") == name }); p.Available && i >= 0 {
		return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, p.Targets[i].ID), faces...)))
	}
	s.t.Fatalf("%s: %q, %+v", intent.EntryID, p.Reason, p.Targets)
	return ""
}

// height is how high up in the air a creature is.
func (s sceneTable) height(name string) int {
	s.t.Helper()
	return s.encounter().HeightOf(s.names[name])
}

// Telekinesis lifts a creature that fails a Strength save up to 30 feet, and holds it
// there, Restrained, until the end of the caster's next turn (#1414). Then it falls.
func TestIntegrationTelekinesisLiftsACreature(t *testing.T) {
	s := liftTable(t, "brown-bear", 30, 500)
	s.emptyHands()
	lift := telekinesis + ":" + srd521.GripLift
	p := s.previewIntent(castIntent(lift, 5))
	has(t, strings.Join(p.Options, " "), "Strength saving throw", "Restrained until the end of your next turn")
	has(t, s.lifts(lift, 5, "Foe", 20), "Foe: succeeds on the Strength save, and your spell doesn't move it")
	if s.height("Foe") != 0 || s.holds(srd521.ConditionRestrained) || s.encounter().Lift != nil {
		t.Fatalf("%d feet up", s.height("Foe"))
	}
	if c := s.concentrationOf(); c == nil || c.Spell != telekinesis {
		t.Fatalf("concentration %+v", c)
	}
	s.refused(castIntent(telekinesis+again+srd521.GripLift, 0), "action")
	s.misses()
	// On a later turn a Magic action takes hold, without a slot.
	slots := s.resources()
	has(t, s.lifts(telekinesis+again+srd521.GripLift, 0, "Foe", 1), "fails the Strength save: you lift it, and it hangs 30 feet up in the air. It is Restrained until the end of your next turn")
	if s.resources() != slots || s.encounter().Budget.Action {
		t.Fatalf("resources %s, then %s with %+v", slots, s.resources(), s.encounter().Budget)
	}
	if s.height("Foe") != 30 || s.feet("Foe") != 30 || !s.holds(srd521.ConditionRestrained) {
		t.Fatalf("%d up and %d away", s.height("Foe"), s.feet("Foe"))
	}
	// It can't come nearer, and it is still held when the caster's turn comes back.
	if told := s.misses(); strings.Contains(told, "falls") || s.height("Foe") != 30 || s.feet("Foe") != 30 {
		t.Fatalf("%s\n%d up and %d away", told, s.height("Foe"), s.feet("Foe"))
	}
	hp := s.hp(s.names["Foe"])
	has(t, s.lifts(telekinesis+again+srd521.GripLift, 0, "Foe", 20), "succeeds on the Strength save")
	if s.height("Foe") != 30 {
		t.Fatal("it falls before the end of the turn")
	}
	has(t, s.misses(), "Telekinesis lets go of Foe.", "Foe falls 30 feet and takes 18 Bludgeoning damage, landing Prone.")
	if s.height("Foe") != 0 || s.holds(srd521.ConditionRestrained) || s.hp(s.names["Foe"]) != hp-18 || s.encounter().Lift != nil {
		t.Fatalf("%d up with %d Hit Points", s.height("Foe"), s.hp(s.names["Foe"]))
	}
	// The spell is still there, and a failed save a turn later holds it longer.
	s.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 100); return nil })
	s.lifts(telekinesis+again+srd521.GripLift, 0, "Foe", 1)
	s.misses()
	has(t, s.lifts(telekinesis+again+srd521.GripLift, 0, "Foe", 1), "it hangs 60 feet up")
	if told := s.misses(); strings.Contains(told, "falls") || s.height("Foe") != 60 {
		t.Fatalf("%s: %d up", told, s.height("Foe"))
	}
	// When Concentration ends, it falls at once.
	hp = s.hp(s.names["Foe"])
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil, 1, 1, 1, 1, 1, 1)
	if s.height("Foe") != 0 || s.hp(s.names["Foe"]) != hp-6 || !s.actor2(s.names["Foe"]).IsProne() {
		t.Fatalf("%d up with %d of %d Hit Points", s.height("Foe"), s.hp(s.names["Foe"]), hp)
	}
}

// Telekinesis moves a creature up to 30 feet away or nearer, within 60 feet of the
// caster, and lets go of the one it held when it takes another (#1414, #1417).
func TestIntegrationTelekinesisMovesCreatures(t *testing.T) {
	s := newSceneTable(t, "wizard", 4, false, nil)
	s.hold(telekinesis)
	s.emptyHands()
	s.meets("Bear", "Wolf")
	s.against(45, map[string]string{"Bear": "brown-bear", "Wolf": "wolf"})
	s.roomAbove(20)
	push, pull := telekinesis+":"+srd521.GripPush, telekinesis+again+srd521.GripPull
	has(t, s.lifts(push, 5, "Bear", 1), "Bear: fails the Strength save: you move it 15 feet away from you. It is Restrained")
	s.passesTurn()
	has(t, s.lifts(telekinesis+again+srd521.GripLift, 0, "Wolf", 1), "Bear: is free: your spell lets go", "Wolf: fails the Strength save: you lift it, and it hangs 20 feet up")
	if s.actor2(s.names["Bear"]).Has(srd521.ConditionRestrained) || !s.actor2(s.names["Wolf"]).Has(srd521.ConditionRestrained) || s.feet("Bear") != 60 {
		t.Fatalf("the Bear is at %d feet", s.feet("Bear"))
	}
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Action = true; return nil })
	has(t, s.lifts(pull, 0, "Bear", 1, 1, 1), "Wolf: is free: your spell lets go", "Wolf: falls 20 feet and takes 2 Bludgeoning damage, landing Prone", "Bear: fails the Strength save: you move it 30 feet toward you")
	if s.feet("Bear") != 30 || s.height("Wolf") != 0 {
		t.Fatalf("the Bear at %d feet, the Wolf %d up", s.feet("Bear"), s.height("Wolf"))
	}
}

// A creature that fails a Strength save loses the weapon it holds (#1416). It goes after
// it, and the player may strike as it leaves their reach.
func TestIntegrationTelekinesisTakesAWeapon(t *testing.T) {
	s := liftTable(t, "skeleton", 5, 500)
	s.emptyHands()
	wrest := telekinesis + ":" + srd521.GripWrest
	has(t, strings.Join(s.previewIntent(castIntent(wrest, 5)).Options, " "), "Foe holds a Shortsword.")
	has(t, s.lifts(wrest, 5, "Foe", 20), "Foe: succeeds on the Strength save and holds on to its Shortsword")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Action = true; return nil })
	has(t, s.lifts(telekinesis+again+srd521.GripWrest, 0, "Foe", 1), "fails the Strength save: its Shortsword flies out of its hands and lands 30 feet beyond it")
	if s.holds(srd521.ConditionRestrained) || !s.encounter().Disarmed(s.names["Foe"]) {
		t.Fatal("the skeleton still has its sword")
	}
	s.refused(castIntent(telekinesis+again+srd521.GripWrest, 0), "Foe holds no weapon that you could pull away")
	has(t, s.misses(), "Foe picks up its Shortsword.")
	if s.feet("Foe") != 35 || s.encounter().Disarmed(s.names["Foe"]) {
		t.Fatalf("%d feet away", s.feet("Foe"))
	}
	// With a weapon in hand the caster can strike as it goes, and it still has its action.
	s = liftTable(t, "skeleton", 5, 500)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		weapon := *e.Wields(s.names["Foe"])
		weapon.Feet = 20
		e.Wrest(s.names["Foe"], weapon)
		return nil
	})
	if told := s.misses(); strings.Contains(told, "picks up") || s.encounter().Reaction.Pending == nil || s.feet("Foe") != 5 {
		t.Fatalf("no Opportunity Attack: %s", told)
	}
	told := s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterDecline}), uuid.Nil), 1).Narrative
	has(t, told, "Foe picks up its Shortsword.", "Shortbow")
	if s.feet("Foe") != 25 || s.encounter().Disarmed(s.names["Foe"]) || !s.encounter().Active().Player {
		t.Fatalf("%d feet away", s.feet("Foe"))
	}
	// A bear has nothing to take.
	s = liftTable(t, "brown-bear", 5, 500)
	s.emptyHands()
	s.refused(castIntent(wrest, 5), "Foe holds no weapon that you could pull away")
}

// The player says what Telekinesis does to an object, and the storyteller rules on it.
// Whoever carries the object keeps it with a Strength save (#1415, #1416).
func TestIntegrationTelekinesisMovesAnObject(t *testing.T) {
	s := travelTable(t, "wizard", telekinesis)
	s.emptyHands()
	s.meets("Guard")
	s.near(10, "Guard", "Bram")
	story := telekinesis + ":" + srd521.GripStory
	s.refused(castIntent(telekinesis+":"+srd521.GripPush, 5), "Edda moves creatures itself only in a fight")
	s.refused(castIntent(story, 5), "Say what you do with Telekinesis")
	form := s.shown(castIntent(story, 5)).SceneForm
	key := s.names["Guard"].String()
	s.mustRefuse(form, game.SceneAnswers{"what": {"I take the key from the guard's belt"}, "on": {s.names["Bram"].String()}, "resists": {key}, "possible": {"yes"}}, "Only the creature that the spell moves can resist it")
	values := game.SceneAnswers{"what": {"I take the key from the guard's belt"}, "on": {"object"}, "resists": {key}, "possible": {"yes"}}
	s.must(s.answer(form, values))
	p := s.previewIntent(castIntent(story, 5))
	has(t, strings.Join(p.Options, " "), "Guard makes a Strength saving throw. On a success nothing moves.")
	has(t, s.trip(story, 5, nil, 20).Results[0].Outcome, "“I take the key from the guard's belt”. Guard succeeds on the Strength save, and nothing moves")
	if c := s.concentrationOf(); c == nil || c.Spell != telekinesis {
		t.Fatalf("concentration %+v", c)
	}
	s.mustTell("Telekinesis")
	// A later use needs a new ruling, and nobody holds on to a loose object.
	use := telekinesis + again + srd521.GripStory
	form = s.shown(castIntent(use, 0)).SceneForm
	if form == nil {
		t.Fatal("a later use asks nothing")
	}
	s.must(s.answer(form, game.SceneAnswers{"what": {"I turn the lever across the chasm"}, "on": {"object"}, "resists": {"nobody"}, "possible": {"yes"}}))
	has(t, s.trip(use, 0, nil).Results[0].Outcome, "“I turn the lever across the chasm”")
	s.mustTell("I turn the lever across the chasm")
	s.refused(castIntent(use, 0), "Say what you do with Telekinesis")
}

// Levitate lifts a creature that fails a Constitution save up to 20 feet. It hangs there,
// and a Magic action takes it up or down (#1364). It floats down without harm.
func TestIntegrationLevitateLiftsACreature(t *testing.T) {
	s := liftTable(t, "brown-bear", 30, 500)
	up, shift := levitate+":"+srd521.FloatCreature, levitate+":"+srd521.FloatShift
	has(t, s.lifts(up, 2, "Foe", 20), "Foe: succeeds on the Constitution save and is unaffected")
	if s.concentrationOf() != nil || len(s.storyMagic()) != 0 {
		t.Fatalf("the spell lasts with %+v", s.storyMagic())
	}
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Budget.Action, e.Budget.SpellSlotSpent = true, false
		return nil
	})
	has(t, s.lifts(up, 2, "Foe", 1), "fails the Constitution save: it rises and hangs 20 feet up in the air")
	if s.height("Foe") != 20 || s.feet("Foe") != 30 || s.holds(srd521.ConditionRestrained) {
		t.Fatalf("%d up and %d away", s.height("Foe"), s.feet("Foe"))
	}
	s.mustTell("Foe is 20 feet up")
	s.refused(castIntent(levitate+":"+srd521.FloatRise, 0), "No Levitate of yours is there for that")
	s.misses()
	if s.feet("Foe") != 30 {
		t.Fatalf("it came to %d feet", s.feet("Foe"))
	}
	p := s.previewIntent(castIntent(shift, 0))
	var heights []string
	for _, o := range p.Targets {
		heights = append(heights, o.Label)
	}
	if got := strings.Join(heights, ","); got != "On the ground,5 feet up,10 feet up,15 feet up,25 feet up,30 feet up,35 feet up,40 feet up" {
		t.Fatalf("heights %s", got)
	}
	has(t, s.lifts(shift, 0, "40 feet up"), "Foe is now 40 feet up in the air")
	if s.height("Foe") != 40 || s.feet("Foe") != 40 || s.encounter().Budget.Action {
		t.Fatalf("%d up and %d away with %+v", s.height("Foe"), s.feet("Foe"), s.encounter().Budget)
	}
	hp := s.hp(s.names["Foe"])
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if s.height("Foe") != 0 || s.feet("Foe") != 30 || s.hp(s.names["Foe"]) != hp || s.encounter().Lift != nil {
		t.Fatalf("%d up and %d away with %d of %d Hit Points", s.height("Foe"), s.feet("Foe"), s.hp(s.names["Foe"]), hp)
	}
}

// The caster can rise themselves, out of reach of what stands below. They go up or down
// as part of their move, and can't walk (#1364).
func TestIntegrationLevitateLiftsTheCaster(t *testing.T) {
	s := liftTable(t, "brown-bear", 5, 30)
	self, rise := levitate+":"+srd521.FloatSelf, levitate+":"+srd521.FloatRise
	has(t, s.lifts(self, 2, "20 feet up"), "Levitate: you rise and hang 20 feet up in the air")
	if s.height("me") != 20 || s.feet("Foe") != 20 {
		t.Fatalf("%d up, the foe %d away", s.height("me"), s.feet("Foe"))
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterRetreat}, "You hang in the air, with nothing in reach to push against")
	if told := s.misses(); strings.Contains(told, "Bite") || s.feet("Foe") != 20 {
		t.Fatalf("%s: %d away", told, s.feet("Foe"))
	}
	// There are 30 feet of space, so 10 more is all.
	has(t, s.lifts(rise, 0, "30 feet up"), "you are now 30 feet up in the air")
	if b := s.encounter().Budget; !b.Action || b.Movement != 25 || b.Floated != 10 {
		t.Fatalf("budget %+v", b)
	}
	has(t, s.lifts(rise, 0, "20 feet up"), "you are now 20 feet up in the air")
	s.refused(castIntent(rise, 0), "You can't go up or down any more on this turn")
	s.misses()
	has(t, s.lifts(rise, 0, "On the ground"), "you are now on the ground")
	if s.height("me") != 0 || s.feet("Foe") != 5 {
		t.Fatalf("%d up, the foe %d away", s.height("me"), s.feet("Foe"))
	}
}

// Outside a fight the player says what Levitate lifts and how high, and the caster keeps
// their height when a fight starts (#1364).
func TestIntegrationLevitateInTheStory(t *testing.T) {
	s := travelTable(t, "wizard", levitate)
	s.near(10, "Bram")
	story := levitate + ":" + srd521.FloatStory
	s.refused(castIntent(levitate+":"+srd521.FloatCreature, 2), "Edda moves creatures itself only in a fight")
	form := s.shown(castIntent(story, 2)).SceneForm
	bram := s.names["Bram"].String()
	s.mustRefuse(form, game.SceneAnswers{"what": {"The crate"}, "on": {"object"}, "height": {"15"}, "resists": {bram}, "possible": {"yes"}}, "Levitate lifts only a loose object")
	s.mustRefuse(form, game.SceneAnswers{"what": {"The crate"}, "on": {"object"}, "height": {"25"}, "resists": {"nobody"}, "possible": {"yes"}}, "20")
	s.must(s.answer(form, game.SceneAnswers{"what": {"The crate of ore"}, "on": {"object"}, "height": {"15"}, "resists": {"nobody"}, "possible": {"yes"}}))
	has(t, s.trip(story, 2, nil).Results[0].Outcome, "“The crate of ore”. It hangs 15 feet up in the air")
	s.mustTell("It is 15 feet up")
	use := levitate + again + srd521.FloatStory
	form = s.shown(castIntent(use, 0)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"what": {"The crate of ore"}, "height": {"35"}, "possible": {"yes"}}))
	has(t, s.trip(use, 0, nil).Results[0].Outcome, "It hangs 35 feet up in the air")
	// A willing creature makes no saving throw.
	form = s.shown(castIntent(story, 2)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"what": {"Bram, up to the window"}, "on": {bram}, "height": {"20"}, "resists": {"nobody"}, "possible": {"yes"}}))
	s.trip(story, 2, nil)
	s.mustTell("Bram is 20 feet up")
	// The caster rises without a question.
	has(t, s.lifts(levitate+":"+srd521.FloatSelf, 2, "15 feet up"), "you rise and hang 15 feet up")
	s.mustTell("The character is 15 feet up")
	s.besets("brown-bear", 5, 20, 1)
	if s.height("me") != 15 || s.feet("Foe") != 15 {
		t.Fatalf("%d up, the foe %d away", s.height("me"), s.feet("Foe"))
	}
}

// Boots of Levitation and a Ring of Telekinesis cast at will for someone with no spells
// (#2357 I29, I34). The boots lift only their wearer.
func TestIntegrationLiftItems(t *testing.T) {
	s := newSceneTable(t, "rogue", 4, false, nil)
	ring, boots := s.spellItem(srd521.RingOfTelekinesisID), s.spellItem(srd521.BootsOfLevitationID)
	s.besets("brown-bear", 30, 20, 1)
	lift := chargeIntent(telekinesis+":"+srd521.GripPush, ring, 0)
	has(t, s.takesHold(lift, "Foe", 1), "Foe: fails the Strength save: you move it 30 feet away from you")
	if c := s.concentrationOf(); c == nil || c.Spell != telekinesis || s.feet("Foe") != 60 {
		t.Fatalf("concentration %+v, the foe at %d feet", c, s.feet("Foe"))
	}
	s.misses()
	// The ring's spell goes on without the ring's casting.
	has(t, s.lifts(telekinesis+again+srd521.GripPull, 0, "Foe", 1), "you move it 30 feet toward you")
	s.misses()

	up := srd521.LevitateSpell + ":"
	s.refused(chargeIntent(up+srd521.FloatCreature, boots, 0), "Boots of Levitation does not give Levitate that option")
	s.refused(chargeIntent(up+srd521.FloatSelf, boots, 0), "Ask the storyteller first how much open space is above the creatures here")
	s.must(s.answer(s.shown(chargeIntent(up+srd521.FloatSelf, boots, 0)).SceneForm, game.SceneAnswers{"feet": {"500"}}))
	has(t, s.takesHold(chargeIntent(up+srd521.FloatSelf, boots, 0), "20 feet up"), "you rise and hang 20 feet up in the air")
	if s.height("me") != 20 {
		t.Fatalf("%d feet up", s.height("me"))
	}
	s.misses()
	has(t, s.lifts(up+srd521.FloatRise, 0, "On the ground"), "you are now on the ground")
}
