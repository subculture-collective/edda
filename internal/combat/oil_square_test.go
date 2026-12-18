package combat

import (
	"github.com/google/uuid"
	"testing"
)

func TestOilSquareMembership(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	o := &OilSquare{Members: []uuid.UUID{a}}
	entered := o.Entered([]uuid.UUID{a, b})
	if len(entered) != 1 || entered[0] != b {
		t.Fatal(entered)
	}
	if entered = o.Entered([]uuid.UUID{a, b}); len(entered) != 0 {
		t.Fatal(entered)
	}
}
