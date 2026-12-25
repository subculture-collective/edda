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
	"github.com/jackc/pgx/v5"
)

const reverse = srd521.ReverseGravitySpell

// reversed casts Reverse Gravity over these creatures, under a ceiling this high.
func (s sceneTable) reversed(top string, inside, near []string, faces ...int) string {
	s.t.Helper()
	return outcomes(s.trip(reverse, 7, game.SceneAnswers{"inside": inside, "near": near, "top_feet": {top}}, faces...))
}

// falls are the dice of a fall that all show 1.
func falls(dice int) []int { return slices.Repeat([]int{1}, dice) }

// Without a ceiling whoever nothing holds down falls up 100 feet and hangs there (#1391).
// When the spell ends it falls back down and takes the damage of that fall (#1393).
func TestIntegrationReverseGravityThrowsUp(t *testing.T) {
	s := travelTable(t, "wizard", reverse, srd521.WebSpell)
	s.against(40, map[string]string{"Bram": "brown-bear"})
	hp := s.hp(s.names["Bram"])
	form := s.shown(castIntent(reverse, 7)).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"inside": {"Bram"}, "near": {}, "top_feet": {"101"}}, "100")
	has(t, s.reversed("100", []string{"Bram"}, nil), "gravity turns around in the ruled 50-foot-radius, 100-foot-high Cylinder", "Bram: falls 100 feet up and hangs there in the air")
	if s.height("Bram") != 100 || s.feet("Bram") != 100 || s.hp(s.names["Bram"]) != hp || s.actor2(s.names["Bram"]).IsProne() {
		t.Fatalf("%d up and %d away with %d of %d Hit Points", s.height("Bram"), s.feet("Bram"), s.hp(s.names["Bram"]), hp)
	}
	// It has nothing to push against, and it stays there.
	if told := s.passesTurn(); strings.Contains(told, "falls") || s.height("Bram") != 100 {
		t.Fatalf("%d up: %s", s.height("Bram"), told)
	}
	told := s.featureTable.act(srd521.EndConcentration, "", uuid.Nil, falls(10)...).Narrative
	has(t, told, "Reverse Gravity ends.", "Bram falls 100 feet and takes 10 Bludgeoning damage, landing Prone.")
	if strings.Count(told, "falls 100 feet") != 1 || s.height("Bram") != 0 || s.feet("Bram") != 40 || s.hp(s.names["Bram"]) != hp-10 || s.encounter().Zone != nil {
		t.Fatalf("%d up with %d of %d Hit Points: %s", s.height("Bram"), s.hp(s.names["Bram"]), hp, told)
	}
}

// Whoever can reach something fixed holds on with a Dexterity save (#1392). It isn't
// Restrained, and it doesn't fall in either direction. A ceiling hurts like the ground.
func TestIntegrationReverseGravityUnderACeiling(t *testing.T) {
	s := travelTable(t, "wizard", reverse)
	s.meets("Rex", "Ulf")
	s.against(40, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear", "Ulf": "brown-bear"})
	s.order("Bram", "Rex")
	hp := s.hp(s.names["Rex"])
	told := s.reversed("30", []string{"Bram", "Rex", "Ulf"}, []string{"Bram", "Rex"}, append([]int{20, 1}, falls(6)...)...)
	has(t, told, "Bram: succeeds on the Dexterity save and holds on to something fixed", "Rex: fails the Dexterity save and falls 30 feet up to the ceiling and takes 3 Bludgeoning damage, landing Prone", "Ulf: falls 30 feet up to the ceiling and takes 3 Bludgeoning damage, landing Prone")
	if s.height("Bram") != 0 || s.height("Rex") != 30 || s.height("Ulf") != 30 || s.hp(s.names["Rex"]) != hp-3 || s.actor2(s.names["Bram"]).Has(srd521.ConditionRestrained) {
		t.Fatalf("Bram %d, Rex %d, Ulf %d up", s.height("Bram"), s.height("Rex"), s.height("Ulf"))
	}
	s.passesTurn()
	if s.feet("Bram") != 40 || s.height("Rex") != 30 {
		t.Fatalf("Bram walks to %d feet, Rex is %d up", s.feet("Bram"), s.height("Rex"))
	}
	// Rex, who stood up on the ceiling, leaves the area and falls. Bram is carried out of it
	// and can walk again.
	s.stands(reverse, 7, game.SceneAnswers{"inside": {"Ulf"}, "near": {}, "top_feet": {"30"}})
	told = s.passesTurn()
	has(t, told, "Rex falls 30 feet and takes 18 Bludgeoning damage, landing Prone.")
	if s.height("Rex") != 0 || s.height("Ulf") != 30 || s.feet("Bram") >= 40 || len(s.encounter().Zone.Spared) != 0 {
		t.Fatalf("Rex %d up, Bram %d away, %+v", s.height("Rex"), s.feet("Bram"), s.encounter().Zone)
	}
}

// Whoever comes into the area later falls up as well, and everyone falls back down when a
// hit breaks the caster's Concentration.
func TestIntegrationReverseGravityCatchesNewcomers(t *testing.T) {
	s := travelTable(t, "wizard", reverse)
	s.meets("Rex")
	s.against(40, map[string]string{"Bram": "brown-bear", "Rex": "wight"})
	s.exec(`UPDATE player_characters SET hp=80 WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 80); return nil })
	s.reversed("60", nil, nil)
	if s.height("Bram") != 0 || s.encounter().Zone == nil {
		t.Fatalf("Bram is %d up: %+v", s.height("Bram"), s.encounter().Zone)
	}
	// Bram can grab something as it comes in. The caster can't, and strikes the ceiling.
	s.stands(reverse, 7, game.SceneAnswers{"inside": {"Bram", "me"}, "near": {"Bram"}, "top_feet": {"60"}})
	told := s.ends(append(append([]int{20}, falls(6)...), 20, 1, 1, 1, 1)...)
	has(t, told, "Bram comes into your Reverse Gravity, succeeds on the Dexterity save and holds on to something fixed. New Wizard falls 60 feet up to the ceiling and takes 6 Bludgeoning damage, landing Prone. Concentration maintained after damage.")
	if s.height("Bram") != 0 || s.feet("Bram") != 60 || s.height("me") != 60 || s.characterHP("me") != 74 {
		t.Fatalf("Bram is %d up and %d away, you are %d up with %d Hit Points", s.height("Bram"), s.feet("Bram"), s.height("me"), s.characterHP("me"))
	}
	// They can stand up on the ceiling. The wight hits, and the spell ends. Its turn goes on
	// with its own second arrow, although the caster was after Bram.
	s.featureTable.act(combat.EncounterStand, "", uuid.Nil)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { return e.Aim(s.names["Bram"]) })
	s.ends(19, 1, 1)
	told = s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterDecline}), uuid.Nil), 1).Narrative
	has(t, told, "Reverse Gravity ends. New Wizard falls 60 feet and takes 36 Bludgeoning damage, landing Prone.")
	if strings.Contains(told, "Bram falls") || s.height("me") != 0 || s.encounter().Zone != nil || s.concentrationOf() != nil {
		t.Fatalf("%d up: %s", s.height("me"), told)
	}
}

// Reverse Gravity takes the place of an earlier spell: whoever that one held up comes down
// first, and then falls up.
func TestIntegrationReverseGravityAfterAnotherHold(t *testing.T) {
	s := liftTable(t, "brown-bear", 30, 80, reverse)
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND name='Spellbook'`, s.actor)
	s.lifts(telekinesis+":"+srd521.GripLift, 5, "Foe", 1)
	s.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 100); return nil })
	s.misses()
	fresh := func() {
		t.Helper()
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Budget.Action, e.Budget.SpellSlotSpent = true, false
			return nil
		})
	}
	form := s.shown(castIntent(reverse, 7)).SceneForm
	if top := form.Fields[len(form.Fields)-1]; top.ID != "top_feet" || !slices.Equal(top.Value, []string{"80"}) {
		t.Fatalf("the ceiling: %+v", form.Fields)
	}
	up := "Foe: falls 50 feet up to the ceiling and takes 5 Bludgeoning damage"
	has(t, s.reversed("50", []string{"Foe"}, nil, falls(8)...), "Foe: is free: your spell lets go", "Foe: falls 30 feet and takes 3 Bludgeoning damage, landing Prone", up)
	if s.height("Foe") != 50 || s.encounter().Lift != nil {
		t.Fatalf("%d up", s.height("Foe"))
	}
	fresh()
	has(t, s.reversed("50", []string{"Foe"}, nil, falls(10)...), "Foe: falls 50 feet and takes 5 Bludgeoning damage", up)
	fresh()
	has(t, s.lifts(telekinesis+":"+srd521.GripLift, 5, "Foe", append(falls(5), 1)...), "Foe: falls 50 feet and takes 5 Bludgeoning damage", "you lift it, and it hangs 30 feet up in the air")
	if s.height("Foe") != 30 || s.encounter().Zone != nil {
		t.Fatalf("%d up: %+v", s.height("Foe"), s.encounter().Zone)
	}
}

// Outside a fight the ceiling hurts as well, and ending the spell brings everyone down
// again. A fight that starts under the spell has everyone where it holds them.
func TestIntegrationReverseGravityOutsideAFight(t *testing.T) {
	s := travelTable(t, "wizard", reverse, srd521.WebSpell)
	s.must(s.answer(s.shown(castIntent(reverse, 7)).SceneForm, game.SceneAnswers{"here": {"Ash", "Bram"}, "distance_feet": {"30"}, s.block("Bram"): {"Brown Bear"}}))
	ash, bram := s.characterHP("Ash"), s.hp(s.names["Bram"])
	told := s.reversed("50", []string{"Ash", "Bram"}, []string{"Bram"}, append(falls(5), 20)...)
	has(t, told, "Ash: falls 50 feet up to the ceiling and takes 5 Bludgeoning damage, landing Prone", "Bram: succeeds on the Dexterity save and holds on to something fixed")
	s.refused(castIntent(srd521.WebSpell, 2), "whoever it holds up falls when it ends")
	p := s.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration})
	has(t, strings.Join(p.Options, " "), "falls back down and takes the damage of that fall")
	told = s.featureTable.act(srd521.EndConcentration, "", uuid.Nil, falls(5)...).Narrative
	has(t, told, "Ash falls 50 feet and takes 5 Bludgeoning damage.")
	if strings.Contains(told, "Bram") || s.characterHP("Ash") != ash-10 || s.hp(s.names["Bram"]) != bram || s.concentrationOf() != nil {
		t.Fatalf("Ash has %d of %d, Bram %d of %d: %s", s.characterHP("Ash"), ash, s.hp(s.names["Bram"]), bram, told)
	}

	s.reversed("100", []string{"me"}, nil)
	s.besets("brown-bear", 5, 20, 1)
	if s.height("me") != 100 || s.feet("Foe") != 100 || s.encounter().Zone == nil {
		t.Fatalf("%d up, the foe %d away", s.height("me"), s.feet("Foe"))
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterRetreat}, "You hang in the air, with nothing in reach to push against")
}
