package srd521

import (
	"slices"
	"testing"
)

func TestSeekingOriginalDiceAndModsArePreserved(t *testing.T) {
	g, sheet := metamagicSorcerer(t, false, "seeking-spell", "distant-spell", "subtle-spell", "quickened-spell")
	spell, _ := CohortSpellByID(FireBoltSpell)
	plan, err := PlanMetamagic(&g.build, sheet, []string{"seeking-spell"}, MetamagicCast{Spell: spell})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                     string
		facts                    IncomingAttack
		original, reroll, after  []int
		newFace, counted, damage int
	}{
		{"advantage-worse", IncomingAttack{Advantage: []string{"Innate"}, AttackerBless: "bless", AttackerBane: "bane"}, []int{1, 2, 1, 2}, []int{0}, []int{2, 1}, 1, 2, 0},
		{"disadvantage-hit", IncomingAttack{Disadvantage: []string{"near foe"}, AttackerBless: "bless", AttackerBane: "bane"}, []int{1, 17, 1, 2}, []int{11, 3, 4}, []int{12, 18}, 12, 12, 9},
		{"single-worse", IncomingAttack{AttackerBless: "bless", AttackerBane: "bane"}, []int{4, 1, 2}, []int{0}, []int{1}, 1, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initialDice := &attackDice{values: tc.original}
			original, err := ResolveChoiceSpellAttack(sheet, spell, 10, 0, "", 14, tc.facts, initialDice)
			if err != nil || original.Outcome != "miss" || initialDice.calls != len(tc.original) {
				t.Fatalf("initial %+v %v", original, err)
			}
			replacementDice := &attackDice{values: tc.reroll}
			next, receipt, err := ResolveSeekingSpellAttack(sheet, spell, 10, 0, 14, tc.facts, original, plan, replacementDice)
			if err != nil || replacementDice.calls != len(tc.reroll) || !slices.Equal(receipt.After, tc.after) || receipt.NewFace != tc.newFace || receipt.Counted != tc.counted || receipt.Bless != 2 || receipt.Bane != 3 || next.Damage != tc.damage || next.Bless != original.Bless || next.Bane != original.Bane || next.Total != original.Total-original.Die+tc.counted {
				t.Fatalf("replacement %+v receipt %+v err %v", next, receipt, err)
			}
			if original.Outcome != "miss" || original.Damage != 0 {
				t.Fatal("original mutated")
			}
			plan.SeekingRoll = receipt
			if _, _, err := ResolveSeekingSpellAttack(sheet, spell, 10, 0, 14, tc.facts, original, plan, &attackDice{}); err == nil {
				t.Fatal("repeat reroll")
			}
			plan.SeekingRoll = nil
		})
	}
}
