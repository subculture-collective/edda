package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"testing"
)

func TestSeekingRollWindowBindsExactCastTargetSlotAndRange(t *testing.T) {
	target := uuid.New()
	attack := &srd521.AttackReceipt{Kind: srd521.SpellCast, Weapon: "Ray of Sickness", TargetID: target.String(), Outcome: "miss", Die: 2, D20s: []int{2, 18}, Disadvantage: []string{"ranged"}}
	valid := RollWindow{Action: RollSpellAttack, TargetID: target, Attack: attack, Seeking: &SeekingSpellWindow{CastID: uuid.NewString(), SpellID: srd521.RayOfSicknessSpell, Slot: 1, Level: 10, RangeFeet: 60}, Options: srd521.SeekingDecisionOptions(attack)}
	if !valid.valid() {
		t.Fatal("valid source window rejected")
	}
	for _, edit := range []func(*RollWindow){
		func(w *RollWindow) { w.Seeking.CastID = "not-a-cast" },
		func(w *RollWindow) { w.Seeking.Slot = 0 },
		func(w *RollWindow) { w.Seeking.RangeFeet = 999 },
		func(w *RollWindow) { w.TargetID = uuid.New() },
		func(w *RollWindow) { w.Seeking.SpellID = srd521.ScorchingRaySpell },
		func(w *RollWindow) { w.Options = []string{srd521.SeekingDecision, srd521.RollAccept} },
	} {
		w := valid
		source := *w.Seeking
		w.Seeking = &source
		edit(&w)
		if w.valid() {
			t.Fatalf("forged window accepted %+v", w)
		}
	}
}
