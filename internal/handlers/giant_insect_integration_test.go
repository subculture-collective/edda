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

// summonsInsect rules a space feet away, casts Giant Insect there and returns the insect's
// name with the results.
func (s sceneTable) summonsInsect(form string, slot, feet int) (string, string) {
	s.t.Helper()
	cast := castIntent(srd521.GiantInsectSpell+":"+form, slot)
	s.must(s.answer(s.form(game.SceneFormSubject(cast)), game.SceneAnswers{"distance_feet": {fmt.Sprint(feet)}}))
	p := s.previewIntent(cast)
	if !p.Available {
		s.t.Fatal(p.Reason)
	}
	r := receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, p.Targets[0].ID), 3))
	name := r.Results[0].Target
	s.names[name] = uuid.MustParse(r.Results[0].TargetID)
	return name, outcomes(r)
}

// insectOrder is the spoken order to a giant insect.
func insectOrder(what string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: srd521.GiantInsectSpell + ":" + what}
}

// Giant Insect summons a creature that obeys its caster (F08 of #2349). It keeps to its
// caster's scene, and is gone when the spell ends.
func TestIntegrationGiantInsectInTheStory(t *testing.T) {
	s := newSceneTable(t, "druid", 8, false, nil)
	s.hold(srd521.GiantInsectSpell)
	s.emptyHands()
	s.refused(castIntent(srd521.GiantInsectSpell, 4), "")
	s.refused(castIntent(srd521.GiantInsectSpell+":spider", 4), "Giant Insect needs a Large unoccupied space within 60 feet")
	spider, told := s.summonsInsect("spider", 5, 60)
	has(t, told, "New Druid's giant spider: appears 60 feet from you with AC 16 and 40 Hit Points")
	if got := s.undead(); got != "Your giant insect: New Druid's giant spider (10 minutes left)" {
		t.Fatal(got)
	}
	s.mustTell("a giant insect it summoned, which obeys it and fights on its side while it concentrates, for another 10 minutes at most: New Druid's giant spider")
	// Another casting ends the first one.
	wasp, told := s.summonsInsect("wasp", 4, 10)
	has(t, told, "New Druid's giant wasp: appears 10 feet from you with AC 15 and 30 Hit Points")
	if got := s.object(spider); got != "f 0 gone" {
		t.Fatal(got)
	}
	s.passes(540)
	if got := s.object(wasp); got != "t 30 here animated" {
		t.Fatal(got)
	}
	s.passes(60)
	if got := s.object(wasp); got != "f 0 gone" || s.concentrationOf() != nil || s.undead() != "" || strings.Contains(s.tells(), "giant") {
		t.Fatalf("after ten minutes: %s; %s; %s", got, s.undead(), s.tells())
	}
}

// The spider acts right after its caster. It dodges until it is told to attack, which costs
// no action. Its Web Bolts reach 60 feet and hold a foe where it is; a foe within 10 feet
// gets its Poison Jab.
func TestIntegrationGiantSpiderFights(t *testing.T) {
	s := newSceneTable(t, "druid", 8, false, nil)
	s.hold(srd521.GiantInsectSpell)
	s.emptyHands()
	s.besets("brown-bear", 60, 20, 1)
	spider, _ := s.summonsInsect("spider", 4, 20)
	if a := s.encounter().Actors; a[1].Name != spider || a[1].Initiative != a[0].Initiative || a[1].Size != "large" {
		t.Fatalf("%+v", a)
	}
	if p := s.previewIntent(insectOrder("attack")); !p.Available || len(p.Costs) != 0 {
		t.Fatalf("%+v", p)
	}
	s.featureTable.act(combat.EncounterCommandUndead, srd521.GiantInsectSpell+":dodge", uuid.Nil)
	s.featureTable.act(combat.EncounterCommandUndead, srd521.GiantInsectSpell+":attack", uuid.Nil)
	// Two attacks from a level 4 slot, with 1d10 + 7 each. The bear stays where it is.
	has(t, s.ends(10, 1, 1), "New Druid's giant spider attacks Foe: Web Bolt: hit (d20 10 + 9 = 19), 8 bludgeoning damage. Foe has a Speed of 0 until the start of the spider's next turn. Web Bolt: miss")
	if got := s.feet("Foe"); got != 60 {
		t.Fatalf("the bear is at %d feet", got)
	}
	// The web is gone on the spider's next turn.
	has(t, s.ends(1, 1), "Web Bolt: miss")
	if got := s.feet("Foe"); got != 20 {
		t.Fatalf("the bear is at %d feet", got)
	}
	has(t, s.ends(10, 1, 1, 1, 1, 1), "New Druid's giant spider attacks Foe: Poison Jab: hit (d20 10 + 9 = 19), 9 damage total (8 piercing + 1 poison rolled). Poison Jab: miss")
}

// The centipede goes within 10 feet of a foe, strikes and poisons it with a Bonus Action
// until its own next turn.
func TestIntegrationGiantCentipedeFights(t *testing.T) {
	s := newSceneTable(t, "druid", 8, false, nil)
	s.hold(srd521.GiantInsectSpell)
	s.emptyHands()
	s.besets("brown-bear", 60, 20, 1)
	centipede, _ := s.summonsInsect("centipede", 4, 20)
	s.featureTable.act(combat.EncounterCommandUndead, srd521.GiantInsectSpell+":attack", uuid.Nil)
	has(t, s.ends(1, 1, 2), centipede+" moves 30 feet to Foe.", "Poison Jab: miss", "Venomous Spew on Foe: Constitution saving throw 4 against DC 17. Failure: Poisoned until the start of the centipede's next turn.")
	if !s.actor2(s.names["Foe"]).Has(srd521.ConditionPoisoned) {
		t.Fatal("the bear isn't Poisoned")
	}
	// The insect falls, and the poison ends when its turn would have come, before the bear's:
	// the bear attacks without Disadvantage.
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names[centipede])
	s.trusted(func(ctx pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names[centipede], 0); return nil })
	s.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, s.names[centipede])
	s.ends(1, 1)
	if s.actor2(s.names["Foe"]).Has(srd521.ConditionPoisoned) {
		t.Fatal("the bear is still Poisoned")
	}
	if got := s.object(centipede); got != "f 0 gone" {
		t.Fatal(got)
	}
}

// The wasp flies to a foe up in the air, and a spider's web brings such a foe down. A fight
// that starts later takes the insect along, and it disappears when the spell ends.
func TestIntegrationGiantInsectsAgainstAFlyingFoe(t *testing.T) {
	s := newSceneTable(t, "druid", 8, false, nil)
	s.hold(srd521.GiantInsectSpell)
	s.emptyHands()
	wasp, _ := s.summonsInsect("wasp", 4, 20)
	has(t, s.besets("imp", 30, 20, 1), "Turn order: New Druid (21), "+wasp+" (21), Foe")
	aloft := func() {
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Raise(s.names["Foe"], 40); return nil })
	}
	aloft()
	s.featureTable.act(combat.EncounterCommandUndead, srd521.GiantInsectSpell+":attack", uuid.Nil)
	has(t, s.ends(1, 1), wasp+" moves 30 feet to Foe.", "Poison Jab: miss")
	if h := s.actor2(s.names[wasp]).Height; h != 30 {
		t.Fatalf("the wasp is %d feet up", h)
	}
	s.refill()
	spider, told := s.summonsInsect("spider", 4, 20)
	has(t, told, "New Druid's giant spider: appears 20 feet")
	if got := s.object(wasp); got != "f 0 gone" {
		t.Fatal(got)
	}
	aloft()
	s.featureTable.act(combat.EncounterCommandUndead, srd521.GiantInsectSpell+":attack", uuid.Nil)
	// The fall from 40 feet does 4d6 damage.
	has(t, s.ends(10, 1, 1, 1, 1, 1, 1), spider+" attacks Foe: Web Bolt: hit")
	if a := s.actor2(s.names["Foe"]); a.Height != 0 {
		t.Fatalf("the imp is %d feet up", a.Height)
	}
}

// The Staff of Swarming Insects casts Giant Insect for 4 charges, with the holder's own spell
// attack modifier and save DC (#2357 I25).
func TestIntegrationStaffCastsGiantInsect(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	staff := s.staff(srd521.StaffOfInsectsID, 10)
	cast := chargeIntent(srd521.GiantInsectSpell+":wasp", staff, 0)
	s.must(s.answer(s.form(game.SceneFormSubject(cast)), game.SceneAnswers{"distance_feet": {"20"}}))
	p := s.previewIntent(cast)
	if !p.Available {
		t.Fatal(p.Reason)
	}
	r := receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, p.Targets[0].ID), 3))
	has(t, outcomes(r), "New Wizard's giant wasp: appears 20 feet from you with AC 15 and 30 Hit Points")
	if got := s.charges(staff); got != 6 {
		t.Fatalf("%d charges left", got)
	}
}
