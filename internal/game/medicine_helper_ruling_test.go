package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"testing"
)

func TestMedicineRejectsSummonedHelpers(t *testing.T) {
	if medicineHelperConscious([]byte(`{"` + srd521.SummonKey + `":{}}`)) {
		t.Fatal("allowed a summoned creature")
	}
}
