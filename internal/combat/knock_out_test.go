package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func knockOutActor(e *Encounter, id uuid.UUID, source string) {
	a := e.actor(id)
	a.HP, a.Prone = 1, true
	a.Instances = append(a.Instances, srd521.ConditionInstance{ID: "out", Condition: srd521.ConditionUnconscious, Source: source})
}

// A foe knocked out by a melee hit is out of the fight at 1 Hit Point: the
// focus leaves it, allies leave it alone, and the last one ends the encounter.
func TestKnockedOutFoeIsDefeated(t *testing.T) {
	e, p, ids := newPack(t)
	knockOutActor(e, ids[0], srd521.KnockOutSource)
	e.SetHP(ids[0], 1)
	if e.Status != "active" || e.Defeated() || e.actor(ids[0]).Standing() || !e.Living(ids[0]) {
		t.Fatalf("one of three: %s", e.Status)
	}
	e.Refocus()
	if e.Focus == ids[0] {
		t.Fatal("the focus stayed on a knocked-out foe")
	}
	// The player may still aim at it.
	if err := e.Aim(ids[0]); err != nil {
		t.Fatal(err)
	}
	ally := uuid.New()
	e.Actors = append(e.Actors, EncounterActor{ID: ally, Name: "Hound", HP: 5, Ally: true, Foe: &FoeFacts{Space: foeSpace(5, ids[0])}})
	if e.EngagedFoe(ally) != nil {
		t.Fatal("an ally engages a knocked-out foe")
	}

	// Cunning Strike's Knock Out only takes turns away.
	knockOutActor(e, ids[1], srd521.CunningKnockOutSource)
	if !e.actor(ids[1]).Standing() {
		t.Fatal("Cunning Strike's Knock Out counted as a defeat")
	}
	e.SetHP(ids[1], 0)
	knockOutActor(e, ids[2], srd521.KnockOutSource)
	e.SetHP(ids[2], 1)
	if e.Status != "completed" || !e.Defeated() {
		t.Fatalf("no foe stands: %s", e.Status)
	}
	if foes, err := e.DefeatedExperience(); err != nil || len(foes) != 0 {
		t.Fatalf("unpinned foes earned XP: %v %v", foes, err)
	}
	if e.actor(p).HP != 12 {
		t.Fatal("the player changed")
	}
}

func TestFirstAidSpendsTheAction(t *testing.T) {
	e, p, _ := newPack(t)
	if e.Spend(p, srd521.FirstAid) == nil {
		t.Fatal("first aid out of turn")
	}
	if e.Advance(); e.Active().ID != p {
		t.Fatalf("active %s", e.Active().Name)
	}
	// Haste's extra action can't pay for it.
	e.Budget.HasteAction = true
	if err := e.Spend(p, srd521.FirstAid); err != nil || e.Budget.Action || !e.Budget.HasteAction {
		t.Fatalf("budget %+v: %v", e.Budget, err)
	}
	if e.Spend(p, srd521.FirstAid) == nil {
		t.Fatal("first aid without an action")
	}
}
