//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const animateObjects = srd521.AnimateObjectsSpell

// thing is an object of a ruling for Animate Objects.
type thing struct {
	name, kind string
	feet       int
}

// things are the answers that name these objects.
func things(objects ...thing) game.SceneAnswers {
	a := game.SceneAnswers{}
	for i, o := range objects {
		a[fmt.Sprintf("object_%d", i+1)] = []string{o.name}
		a[fmt.Sprintf("kind_%d", i+1)] = []string{o.kind}
		a[fmt.Sprintf("feet_%d", i+1)] = []string{fmt.Sprint(o.feet)}
	}
	return a
}

// animates names objects, casts Animate Objects on them and learns their names.
func (s sceneTable) animates(slot int, objects ...thing) string {
	s.t.Helper()
	s.must(s.answer(s.form(game.SceneFormSubject(castIntent(animateObjects, slot))), things(objects...)))
	p := s.previewIntent(castIntent(animateObjects, slot))
	if !p.Available {
		s.t.Fatal(p.Reason)
	}
	r := receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, p.Targets[0].ID), 3))
	for _, result := range r.Results {
		s.names[result.Target] = uuid.MustParse(result.TargetID)
	}
	return outcomes(r)
}

// object is an object's row: alive, Hit Points, whether it is still in the scene
// and an animated object, and the damage that carried over.
func (s sceneTable) object(name string) string {
	s.t.Helper()
	return s.word(`SELECT concat_ws(' ',alive,hp,CASE WHEN location_id IS NULL THEN 'gone' ELSE 'here' END,CASE WHEN properties ? 'srd521_summon' THEN 'animated' END,properties#>>'{srd521_reverted_object,damage}') FROM npcs WHERE id=$1`, s.names[name])
}

// Animate Objects (#1243) gives life to the objects the player names and the
// storyteller rules on: as many as the spellcasting ability modifier, with a Large
// object counting as two and a Huge one as three. It ends after a minute (#1246).
func TestIntegrationAnimateObjectsInTheStory(t *testing.T) {
	s := newSceneTable(t, "wizard", 4, false, nil)
	s.hold(animateObjects)
	s.emptyHands()
	cast := castIntent(animateObjects, 5)
	ask := func(objects ...thing) { s.must(s.answer(s.form(game.SceneFormSubject(cast)), things(objects...))) }
	s.refused(cast, "Name the objects you want to animate first")
	s.mustRefuse(s.form(game.SceneFormSubject(cast)), things(thing{"", "medium", 5}), "Object 1: write 1 to 60 characters")
	for kind, want := range map[string]string{"gargantuan": "it is Gargantuan", "magic": "it is magical", "held": "somebody is wearing or carrying it", "fixed": "it is fixed to a surface", "out-of-reach": "nothing like it is within 120 feet"} {
		ask(thing{"the gate", kind, 0})
		s.refused(cast, "Animate Objects can't take hold of the gate: "+want)
	}
	// The Wizard's Intelligence modifier is 3.
	ask(thing{"bench", "large", 20}, thing{"oak table", "large", 30})
	s.refused(cast, "Those count as 4 objects, and you can animate 3")
	ask(thing{"statue", "huge", 20}, thing{"broom", "medium", 30})
	s.refused(cast, "Those count as 4 objects")

	has(t, s.animates(5, thing{"the broom", "medium", 20}, thing{"broom", "medium", 120}, thing{"a stool", "medium", 5}),
		"Animated broom: comes to life 20 feet from you with AC 15 and 10 Hit Points", "Animated broom (2): comes to life 120 feet", "Animated stool: ")
	if c := s.concentrationOf(); c == nil || c.Spell != animateObjects {
		t.Fatalf("concentration %+v", c)
	}
	s.mustTell("objects it has given life to, for a minute at most, which fight on its side: Animated broom, Animated broom (2), Animated stool")
	if got := s.undead(); got != "Your animated objects: Animated broom, Animated broom (2), Animated stool" {
		t.Fatal(got)
	}
	// The next casting takes other objects, and the spell ends on these.
	s.refused(cast, "Name the objects you want to animate first")
	has(t, s.animates(9, thing{"broom", "medium", 20}, thing{"oak table", "large", 30}), "Animated oak table: comes to life 30 feet from you with AC 15 and 20 Hit Points")
	if n := s.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND alive AND properties ? 'srd521_summon'`, s.campaign); n != 2 {
		t.Fatalf("%d animated objects", n)
	}
	if n := s.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND NOT alive AND location_id IS NULL AND properties ? 'srd521_reverted_object'`, s.campaign); n != 3 {
		t.Fatalf("%d ordinary objects", n)
	}
	if got := s.object("Animated oak table"); got != "t 20 here animated" {
		t.Fatal(got)
	}
	s.passes(60)
	if got := s.object("Animated oak table"); got != "f 0 gone" || s.concentrationOf() != nil || s.undead() != "" || strings.Contains(s.tells(), "nimated") {
		t.Fatalf("after a minute: %s; %s; %s", got, s.undead(), s.tells())
	}
}

// Animated objects share their caster's Initiative count and act right after it
// (#1244). Without a command they dodge; a Bonus Action sets all of them within 500
// feet on the nearest foe. The Slam uses the caster's spell attack (#1245), and an
// object at 0 Hit Points is an ordinary one that takes the damage left (#1246).
func TestIntegrationAnimatedObjectsFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 4, false, nil)
	s.hold(animateObjects)
	s.emptyHands()
	s.besets("brown-bear", 40, 20, 1)
	has(t, s.animates(6, thing{"chair", "medium", 5}, thing{"table", "large", 30}), "Animated chair: comes to life 5 feet from you", "Animated table: comes to life 30 feet from you")
	turns := ""
	for _, a := range s.encounter().Actors {
		turns += fmt.Sprintf("%s %d, ", a.Name, a.Initiative)
	}
	if turns != "New Wizard 21, Animated chair 21, Animated table 21, Foe 2, " {
		t.Fatal(turns)
	}
	has(t, s.ends(2, 2), "Animated chair takes the Dodge action. Animated table takes the Dodge action. Foe")

	command := func(what string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: animateObjects + ":" + what}
	}
	apart := func(feet int) {
		t.Helper()
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for _, name := range []string{"Animated chair", "Animated table"} {
				space := *e.SpaceOf(s.names[name])
				space.DistanceFeet = &feet
				e.SetFoeSpace(s.names[name], space)
			}
			return nil
		})
	}
	apart(501)
	s.refused(command("attack"), "No creature you made with Animate Objects is in this encounter within 500 feet of you")
	apart(500)
	if p := s.previewIntent(command("attack")); !p.Available || !strings.Contains(p.Options[0], "the command goes to Animated chair, Animated table. Until it is done, each of them goes to the nearest foe and attacks it") {
		t.Fatalf("%+v", p)
	}
	apart(30)
	s.featureTable.act(combat.EncounterCommandUndead, animateObjects+":attack", uuid.Nil)
	s.refused(command("dodge"), "bonus action already spent")
	// A level 6 slot adds one die: 2d4 + 3 for the chair, and 3d6 + 3 + 3 for the table.
	has(t, s.ends(10, 1, 1, 10, 1, 1, 1, 2, 2), "Animated chair moves 20 feet to Foe", "Animated chair attacks Foe: Slam: hit (d20 10 + 9 = 19), 5 force damage", "Animated table attacks Foe: Slam: hit (d20 10 + 9 = 19), 9 force damage")

	// The Wizard steps back, and the bear turns on what stands beside it.
	s.featureTable.act(combat.EncounterRetreat, "", uuid.Nil, 2)
	for _, name := range []string{"Animated chair", "Animated table"} {
		s.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, s.names[name])
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names[name], 3); return nil })
	}
	has(t, s.ends(1, 1, 15, 5), "Foe attacks Animated chair: Bite: hit (d20 15 + 5 = 20), 8 piercing damage", "Animated chair is an ordinary object again, and takes the 5 damage that was left.")
	if chair, table := s.object("Animated chair"), s.object("Animated table"); chair != "f 0 gone 5" || table != "t 3 here animated" {
		t.Fatalf("chair: %s; table: %s", chair, table)
	}
	// The spell ends with its Concentration, and the fight goes on.
	has(t, s.featureTable.act(srd521.EndConcentration, "", uuid.Nil).Narrative, "Animated table is an ordinary object again.")
	if got := s.object("Animated table"); got != "f 0 gone" {
		t.Fatal(got)
	}
	s.refused(command("attack"), "No creature you made with Animate Objects")
	if told := s.ends(2, 2); strings.Contains(told, "Animated") {
		t.Fatal(told)
	}
}

// Objects that already live when a fight starts roll no Initiative (#1244): each
// acts right after its caster. They are immune to Poison damage, whoever deals it
// (#1245), and the spell ends after ten rounds in a fight too (#1246).
func TestIntegrationAnimatedObjectsJoinAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 4, false, nil)
	s.hold(animateObjects)
	s.emptyHands()
	s.animates(5, thing{"chair", "medium", 10}, thing{"stool", "medium", 10}, thing{"broom", "medium", 10})
	has(t, s.besets("imp", 15, 20, 1), "Turn order: New Wizard (21), Animated", "Foe (4)")
	for i, a := range s.encounter().Actors {
		if objects := i > 0 && i < 4; a.Foe != nil && a.Foe.Summon.Animated() != objects {
			t.Fatalf("turn %d is %s", i, a.Name)
		}
	}
	s.featureTable.act(combat.EncounterCommandUndead, animateObjects+":attack", uuid.Nil)
	has(t, s.ends(1, 1, 1, 15, 1, 6, 6), "Foe attacks Animated", "Sting: hit (d20 15 + 5 = 20), 4 damage total (4 piercing + 12 poison rolled)")

	told := ""
	for range 9 {
		if strings.Contains(told, "again") {
			t.Fatal(told)
		}
		told = s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1).Narrative
	}
	has(t, told, "Animate Objects expired. Animated broom, Animated chair and Animated stool are ordinary objects again. Round 11")
	if a := s.actor2(s.names["Animated broom"]); a.HP != 0 || s.concentrationOf() != nil {
		t.Fatalf("after ten rounds: %+v", a)
	}
}
