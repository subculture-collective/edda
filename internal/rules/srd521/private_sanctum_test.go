package srd521

import (
	"testing"

	"github.com/google/uuid"
)

func TestPrivateSanctumDimensionsAndLegacyDay(t *testing.T) {
	base := SanctumCube{Location: uuid.New(), Point: uuid.New(), Corner: []int{10, 40, -20}, Side: 5}
	for slot := 4; slot <= 9; slot++ {
		normal, ok := SanctumCubeForSlot(base, slot, false)
		if !ok || normal.Side != 5 {
			t.Fatalf("optional expansion at %d: %+v", slot, normal)
		}
		expanded, ok := SanctumCubeForSlot(base, slot, true)
		if ok != (slot > 4) || ok && expanded.Side != 5+100*(slot-4) {
			t.Fatalf("expansion at %d: %+v", slot, expanded)
		}
	}
	actor := uuid.New()
	old := SanctumWard{Cast: uuid.New(), Caster: actor, Cube: base, StartedAt: 60, ExpiresAt: 86460}
	next, err := RenewSanctumWard(&old, uuid.New(), actor, base, 4, false, 86460)
	if err != nil || next.Days != 2 || next.Permanent {
		t.Fatalf("existing valid day %+v: %v", next, err)
	}
	moved := base
	moved.Corner = []int{10, 40, -21}
	if _, err := RenewSanctumWard(&old, uuid.New(), actor, moved, 4, false, 86460); err == nil {
		t.Fatal("moved cube gained ward history")
	}
	if _, err := RenewSanctumWard(&old, uuid.New(), actor, base, 5, true, 86460); err == nil {
		t.Fatal("upcast cube gained a smaller ward's history")
	}
}
