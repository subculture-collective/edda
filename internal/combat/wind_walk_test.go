package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestACloudOnlyMovesDashesOrChanges(t *testing.T) {
	for kind, allowed := range map[string]bool{
		EncounterDash: true, srd521.WindWalkTurn: true, EncounterMove: true, EncounterEndTurn: true,
		EncounterDodge: false, EncounterDisengage: false, srd521.SpellCast: false, srd521.ConsumableUse: false,
	} {
		e, p, _ := meleeEncounter(t, srd521.WindWalkFlyFeet)
		player(e).Wards.Cloud = "c"
		before := e.Budget
		err := e.Spend(p, kind)
		if (err == nil) != allowed {
			t.Errorf("%s: %v", kind, err)
		}
		if !allowed && (err == nil || err.Error() != srd521.WindWalkReason || e.Budget != before) {
			t.Errorf("%s is refused with %v and leaves %+v", kind, err, e.Budget)
		}
	}
	// The change takes the action, and an own shape can do everything again.
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, srd521.WindWalkTurn); err != nil || e.Budget.Action {
		t.Fatalf("%+v %v", e.Budget, err)
	}
	if err := e.Spend(p, srd521.WindWalkTurn); err == nil || err.Error() == srd521.WindWalkReason {
		t.Fatalf("a second change this turn: %v", err)
	}
	e.Advance()
	e.to(p)
	if err := e.Spend(p, EncounterDodge); err != nil {
		t.Fatal(err)
	}
}

func TestACloudMakesNoOpportunityAttack(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	if !e.CanOpportunityAttack(p) {
		t.Fatal("the player makes no Opportunity Attack to begin with")
	}
	player(e).Wards.Cloud = "c"
	if e.CanOpportunityAttack(p) {
		t.Fatal("a cloud makes an Opportunity Attack")
	}
}
