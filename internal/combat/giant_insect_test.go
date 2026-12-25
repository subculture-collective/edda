package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// insectFight is a closingFight whose ally is a giant insect of this form.
func insectFight(t *testing.T, form string, feet ...int) (*Encounter, uuid.UUID, []uuid.UUID) {
	t.Helper()
	e, ally, foes := closingFight(t, feet...)
	summon, _, err := srd521.NewGiantInsect(form, uuid.NewString(), uuid.NewString(), 4, 7, 15, 0)
	if err != nil {
		t.Fatal(err)
	}
	facts := *e.actor(ally).Foe
	facts.Summon = &summon
	e.actor(ally).Foe = &facts
	return e, ally, foes
}

// A giant insect reaches 10 feet, and goes no nearer than that.
func TestGiantInsectReachesTenFeet(t *testing.T) {
	e, ally, foes := insectFight(t, srd521.InsectSpider, 40)
	if e.InReach(ally, foes[0], 10) || !e.InReach(ally, foes[0], 35) {
		t.Fatal("the foe is 35 feet away")
	}
	went := e.CloseIn(false)
	if went.Feet != 25 || !went.Beside || !e.InReach(ally, foes[0], srd521.InsectJabFeet) || e.EngagedFoe(ally) != nil {
		t.Fatalf("%+v, %d feet from the caster", went, e.DistanceTo(ally))
	}
}

// Its webs fly at the nearest foe in sight.
func TestInSightIsTheNearestFoe(t *testing.T) {
	e, ally, foes := insectFight(t, srd521.InsectSpider, 45, 30, 100)
	if foe := e.InSight(ally, 60); foe == nil || foe.ID != foes[1] {
		t.Fatalf("%+v", foe)
	}
	if foe := e.InSight(ally, 20); foe != nil {
		t.Fatalf("%+v", foe)
	}
	e.SetHP(foes[1], 0)
	if foe := e.InSight(ally, 60); foe == nil || foe.ID != foes[0] {
		t.Fatalf("%+v", foe)
	}
}

// Only a wasp follows a foe into the air.
func TestOnlyAWaspFlies(t *testing.T) {
	for form, flies := range map[string]bool{srd521.InsectWasp: true, srd521.InsectSpider: false, srd521.InsectCentipede: false} {
		e, ally, _ := insectFight(t, form, 40)
		if e.flies(e.actor(ally)) != flies {
			t.Errorf("a %s flies: %v", form, !flies)
		}
	}
}

// A web holds its target until the spider's next turn, and ends then even when the spider
// is dead.
func TestAWebLastsToTheSpidersNextTurn(t *testing.T) {
	for _, dead := range []bool{false, true} {
		e, ally, foes := insectFight(t, srd521.InsectSpider, 30, 30)
		e.Web(foes[0], ally)
		e.Web(foes[0], ally)
		if actorSpeed(*e.actor(foes[0])) != 0 || actorSpeed(*e.actor(foes[1])) != 30 {
			t.Fatal("the web holds the wrong foe")
		}
		if dead {
			e.SetHP(ally, 0)
		}
		e.to(foes[0])
		if e.Budget.Movement != 0 {
			t.Fatalf("it moves %d feet", e.Budget.Movement)
		}
		e.to(foes[1])
		e.to(foes[0])
		if e.Budget.Movement != 30 || e.actor(foes[0]).WebbedBy != uuid.Nil {
			t.Fatalf("spider dead %v: it moves %d feet a round later", dead, e.Budget.Movement)
		}
	}
	// Freedom of Movement lets nobody be held.
	e, ally, foes := insectFight(t, srd521.InsectSpider, 30)
	e.actor(foes[0]).FreeMovement = true
	if e.Web(foes[0], ally); actorSpeed(*e.actor(foes[0])) != 30 {
		t.Fatal("held in spite of Freedom of Movement")
	}
}
