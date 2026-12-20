package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"testing"
)

func TestMedicineRejectsSummonedHelpers(t *testing.T) {
	for _, key := range []string{srd521.SummonDragonNPCKey, srd521.SummonKey} {
		if medicineHelperConscious([]byte(`{"` + key + `":{}}`)) {
			t.Fatalf("allowed %s", key)
		}
	}
}
