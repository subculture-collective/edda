//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	arcaneHand = srd521.ArcaneHandSpell
	handAgain  = arcaneHand + ":" + srd521.HandAgain
	handCrush  = arcaneHand + ":" + srd521.HandCrush
)

// handTable is a level 20 Wizard, with an Intelligence modifier of 3, save DC 17 and
// spell attack +9, in a fight with a creature at these feet.
func handTable(t *testing.T, slug string, feet int, spells ...string) sceneTable {
	t.Helper()
	s := newSceneTable(t, "wizard", 4, false, nil)
	for _, id := range append(spells, arcaneHand) {
		s.hold(id)
	}
	s.besets(slug, feet, 20, 1)
	return s
}

// hands casts Arcane Hand on the foe with a slot, or uses the hand again with none.
func (s sceneTable) hands(entry string, slot int, faces ...int) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available || len(p.Targets) != 1 {
		s.t.Fatalf("%s: %q, %+v", entry, p.Reason, p.Targets)
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, p.Targets[0].ID), faces...)))
}

// misses ends the caster's turn, and whatever a creature then does misses.
func (s sceneTable) misses() string {
	s.t.Helper()
	return s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1).Narrative
}

// hand is the record of the live hand, or nil.
func (s sceneTable) hand() *game.HandRecord {
	s.t.Helper()
	for _, m := range s.storyMagic() {
		if m.Spell == arcaneHand {
			return m.Hand
		}
	}
	return nil
}

// holds says whether the foe has a condition.
func (s sceneTable) holds(condition string) bool {
	s.t.Helper()
	return s.actor2(s.names["Foe"]).Has(condition)
}

// The hand appears with the caster's Hit Point maximum and one action of its own
// (#1249). The Clenched Fist strikes with the caster's spell attack from beside its
// target, and rolls 2d8 more for each slot level above 5 (#1250). A Bonus Action on a
// later turn moves the hand and has it act again.
func TestIntegrationArcaneHandStrikes(t *testing.T) {
	s := newSceneTable(t, "wizard", 4, false, nil)
	s.hold(arcaneHand)
	fist := arcaneHand + ":" + srd521.HandFist
	s.refused(castIntent(fist, 5), "Edda plays Arcane Hand only in a fight")
	s.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, s.actor)
	s.besets("brown-bear", 80, 20, 1)
	s.refused(castIntent(handAgain+srd521.HandFist, 0), "You have no hand here")
	p := s.previewIntent(castIntent(fist, 6))
	has(t, strings.Join(p.Options, " "), "The hand has AC 20 and 102 Hit Points", "it takes 7d8 Force damage")
	hp := s.hp(s.names["Foe"])
	has(t, s.hands(fist, 6, 10, 1, 2, 1, 2, 1, 2, 1), "Clenched Fist: hit", "13 force damage")
	// Empowered Evocation adds the Intelligence modifier of 3.
	if got := s.hp(s.names["Foe"]); got != hp-13 {
		t.Fatalf("%d Hit Points, then %d", hp, got)
	}
	if h := s.hand(); h == nil || h.HP != 102 || h.MaxHP != 102 {
		t.Fatalf("hand %+v", h)
	}
	if c := s.concentrationOf(); c == nil || c.Spell != arcaneHand {
		t.Fatalf("concentration %+v", c)
	}
	s.mustTell("The hand has 102 of 102 Hit Points. When something damages it outside a fight, call harm_wall")
	// The hand has acted this turn, and the Bonus Action moves it on a later one.
	s.refused(castIntent(handAgain+srd521.HandFist, 0), "You can move the hand again on your next turn")
	s.misses()
	// Commanding the hand is not casting: it takes no components.
	s.emptyHands()
	has(t, s.hands(handAgain+srd521.HandFist, 0, 1), "Clenched Fist: miss")
	if b := s.encounter().Budget; b.BonusAction || !b.Action {
		t.Fatalf("budget %+v", b)
	}
	s.refused(castIntent(handAgain+srd521.HandForce, 0), "You can move the hand again on your next turn")
	// The spell ends with Concentration, and the hand with it.
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if s.hand() != nil || s.encounter().Hand != nil {
		t.Fatalf("hand %+v, %+v", s.hand(), s.encounter().Hand)
	}
}

// The Forceful Hand pushes a creature that fails a Strength save 5 feet, and 5 more
// for each point of the spellcasting ability modifier, and goes with it (#1251).
func TestIntegrationArcaneHandPushes(t *testing.T) {
	s := handTable(t, "brown-bear", 5)
	push := arcaneHand + ":" + srd521.HandForce
	has(t, s.hands(push, 5, 20), "Forceful Hand: succeeds on the Strength save", "stays where it is")
	if got := s.feet("Foe"); got != 5 {
		t.Fatalf("%d feet away", got)
	}
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Hand.Round = 0; return nil })
	has(t, s.hands(handAgain+srd521.HandForce, 0, 1), "Forceful Hand: fails the Strength save", "pushes it 20 feet away from you and stays beside it")
	if got := s.feet("Foe"); got != 25 || s.encounter().Hand.At != 15 {
		t.Fatalf("%d feet away, hand %+v", got, s.encounter().Hand)
	}
}

// The Grasping Hand grapples a creature that fails a Dexterity save. A Bonus Action
// then crushes it without another save, and only the creature it holds (#1252). The
// creature uses its action to try to escape, and strikes the hand when it is nearly
// gone. At 0 Hit Points the spell ends, and the creature is free (#1254).
func TestIntegrationArcaneHandGrapples(t *testing.T) {
	s := handTable(t, "brown-bear", 30)
	grasp := arcaneHand + ":" + srd521.HandGrasp
	s.refused(castIntent(handCrush, 0), "You have no hand here")
	has(t, s.hands(grasp, 5, 20), "Grasping Hand: succeeds on the Dexterity save and stays free")
	s.refused(castIntent(handCrush, 0), "The hand holds nobody")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Hand.Round = 0; return nil })
	has(t, s.hands(handAgain+srd521.HandGrasp, 0, 1), "Grasping Hand: fails the Dexterity save: the hand grapples it (escape DC 17)")
	if !s.holds(srd521.ConditionGrappled) {
		t.Fatal("not grappled")
	}
	// The bear's Strength modifier is 3, and it doesn't come nearer.
	has(t, s.ends(13), "Foe takes its action to escape the hand with a Strength (Athletics) check and fails.")
	hp := s.hp(s.names["Foe"])
	has(t, s.hands(handCrush, 0, 1, 2, 3, 4), "the hand crushes it for 13 Bludgeoning damage")
	if got := s.hp(s.names["Foe"]); got != hp-13 {
		t.Fatalf("%d Hit Points, then %d", hp, got)
	}
	if got := s.feet("Foe"); got != 30 {
		t.Fatalf("%d feet away", got)
	}
	has(t, s.ends(14), "Foe takes its action and escapes the hand with a Strength (Athletics) check.")
	if got := s.feet("Foe"); got != 5 || s.holds(srd521.ConditionGrappled) || s.hand() == nil {
		t.Fatalf("%d feet away, hand %+v", got, s.hand())
	}

	// The hand takes hold of it again when it is too far to bite the Wizard.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		feet, space := 30, *e.SpaceOf(s.names["Foe"])
		space.DistanceFeet = &feet
		e.SetFoeSpace(s.names["Foe"], space)
		return nil
	})
	has(t, s.hands(handAgain+srd521.HandGrasp, 0, 1), "the hand grapples it")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic,0,hand,hp}','8') WHERE id=$1`, s.actor)
	has(t, s.ends(19, 8), "Foe strikes the hand that holds it for 8 damage, and it has no Hit Points left. Arcane Hand ends, and the hand is gone.")
	if got := s.feet("Foe"); got != 5 {
		t.Fatalf("%d feet away", got)
	}
	if s.hand() != nil || s.encounter().Hand != nil || s.holds(srd521.ConditionGrappled) || s.concentrationOf() != nil {
		t.Fatalf("hand %+v, %+v", s.hand(), s.encounter().Hand)
	}
}

// The Interposing Hand gives its caster Half Cover against the one creature on the
// other side of it, and its space is Difficult Terrain for that creature (#1253).
func TestIntegrationArcaneHandInterposes(t *testing.T) {
	s := handTable(t, "brown-bear", 5)
	has(t, s.hands(arcaneHand+":"+srd521.HandInterpose, 5), "Interposing Hand: you have Half Cover")
	e := s.encounter()
	if got := e.CoverFrom(s.names["Foe"], s.actor, "none"); got != "half" {
		t.Fatalf("cover %q", got)
	}
	if got := e.CoverFrom(s.actor, s.names["Foe"], "none"); got != "none" {
		t.Fatalf("the foe has %q cover", got)
	}
	if h := s.hand(); h == nil || h.HP != h.MaxHP {
		t.Fatalf("hand %+v", h)
	}
	// The bear adds 5 to its attack rolls, and Half Cover 2 to the Wizard's Armor Class.
	die := s.featureTable.sheet().Defenses["armor-class"].Value - 5
	has(t, s.ends(die, die+1), "Bite: miss", "Claw: miss")
	// Behind another gesture there is no cover.
	s.hands(handAgain+srd521.HandFist, 0, 1)
	has(t, s.ends(die, 1, 19, 1), "Bite: hit", "Claw: miss")
}

// Disintegrate destroys the hand. Outside a fight, whatever damages it in the story
// takes its Hit Points, and at 0 the spell ends (#1249, #1254).
func TestIntegrationArcaneHandIsHarmed(t *testing.T) {
	s := handTable(t, "brown-bear", 80, srd521.DisintegrateSpell)
	fist := arcaneHand + ":" + srd521.HandFist
	s.hands(fist, 5, 1)
	s.misses()
	p := s.previewIntent(castIntent(srd521.DisintegrateSpell, 6))
	i := slices.IndexFunc(p.Targets, func(target game.ActionTarget) bool { return strings.HasPrefix(target.Label, "Arcane Hand") })
	if i < 0 {
		t.Fatalf("targets %+v", p.Targets)
	}
	s.roll(s.request(p, p.Targets[i].ID))
	if s.hand() != nil || s.encounter().Hand != nil || s.concentrationOf() != nil {
		t.Fatalf("hand %+v", s.hand())
	}
	s.misses()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 1); return nil })
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Foe"])
	has(t, s.hands(fist, 5, 10, 1, 1, 1, 1, 1), "Clenched Fist: hit")
	s.refused(castIntent(handAgain+srd521.HandFist, 0), "Edda plays Arcane Hand only in a fight")

	blow := tools.WallHarm{Spell: "Arcane Hand", Damage: 5, DamageType: "poison"}
	has(t, s.harmed(blow), "The hand takes 0 damage and has 102 Hit Points left.")
	blow.DamageType = "fire"
	has(t, s.harmed(blow), "The hand takes 5 damage and has 97 Hit Points left.")
	s.wontHarm(tools.WallHarm{Spell: "Arcane Hand", Creatures: s.warded("Foe")}, "the hand can only take damage")
	blow.Damage = 100
	has(t, s.harmed(blow), "The hand takes 97 damage and has no Hit Points left. The spell ends.")
	if s.hand() != nil || s.concentrationOf() != nil {
		t.Fatalf("hand %+v", s.hand())
	}
}
