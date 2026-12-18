package srd521

import "testing"

func TestQuickenedCastingTimeAndPriorCast(t *testing.T) {
	for _, tc := range []struct {
		casting        string
		prior, allowed bool
	}{
		{CastingReaction, false, false}, {CastingBonusAction, false, false}, {CastingAction, true, false}, {CastingAction, false, true},
	} {
		c := MetamagicCast{Spell: CohortSpell{ID: FireBoltSpell, Label: "Fire Bolt", Casting: tc.casting}, LeveledSpellThisTurn: tc.prior}
		if (metamagicEligible("quickened-spell", c) == "") != tc.allowed {
			t.Fatalf("timing %+v", tc)
		}
	}
}
