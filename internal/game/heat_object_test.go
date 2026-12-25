package game

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The preview says who can let go of the red-hot object, and whoever drops it no longer
// touches it.
func TestHeatPlan(t *testing.T) {
	ann, bo, cy := uuid.New(), uuid.New(), uuid.New()
	plan := HeatPlan{
		Object: srd521.HeatedObject{What: "the chain", Touching: idStrings([]uuid.UUID{ann, bo, cy}), Held: idStrings([]uuid.UUID{ann}), Worn: idStrings([]uuid.UUID{bo})},
		Near:   []CohortTarget{{ID: ann, Name: "Ann"}, {ID: bo, Name: "Bo"}, {ID: cy, Name: "Cy"}},
	}
	want := "“the chain” glows red-hot: 3d8 Fire damage to whoever is in contact with it. Who drops it on a failed Constitution saving throw (DC 15): Ann. Who can't get rid of it: Bo. Whoever keeps it has Disadvantage on attack rolls and ability checks until the start of your next turn."
	if got := plan.option(3, 15); got != want {
		t.Fatalf("%s", got)
	}
	plan.Drops(ann)
	if plan.Holds(ann) || !plan.Wears(bo) || strings.Join(plan.Object.Touching, " ") != bo.String()+" "+cy.String() {
		t.Fatalf("%+v", plan.Object)
	}
	plan.Near = nil
	if got := plan.option(2, 15); got != "“the chain” glows red-hot. Nobody is in contact with it." {
		t.Fatal(got)
	}
}
