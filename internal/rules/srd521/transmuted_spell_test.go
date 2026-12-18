package srd521

import "testing"

func TestTransmutedSpellPricesExactDifferentTypes(t *testing.T) {
	g, sheet := metamagicSorcerer(t, false, "transmuted-spell", "distant-spell", "subtle-spell", "quickened-spell")
	fire, _ := CohortSpellByID(FireballSpell)
	ice, _ := CohortSpellByID(IceStormSpell)
	force, _ := CohortSpellByID(MagicMissileSpell)
	_, picks, ok := SplitMetamagicEntry("fireball+transmuted-spell=fire>cold")
	if !ok {
		t.Fatal("valid choice rejected")
	}
	chosen := MetamagicTransmutation(picks)
	b := g.fresh()
	plan, err := SpendMetamagicCast(&b, sheet, []string{"transmuted-spell"}, MetamagicCast{Spell: fire, Transmutation: chosen})
	if err != nil || plan.Cost("transmuted-spell") != 1 || b.Features.SorceryPointsSpent != 1 || TransmutedDamageType(plan, "fire") != "cold" || TransmutedDamageType(plan, "bludgeoning") != "bludgeoning" {
		t.Fatalf("plan %+v, %v", plan, err)
	}
	for _, bad := range []string{"fireball+transmuted-spell", "fireball+transmuted-spell=fire>fire", "fireball+transmuted-spell=fire>force", "fireball+transmuted-spell=force>cold", "fireball+transmuted-spell=fire>cold>acid"} {
		if _, _, ok := SplitMetamagicEntry(bad); ok {
			t.Fatalf("invalid %s parsed", bad)
		}
	}
	for _, cast := range []MetamagicCast{{Spell: fire, Transmutation: &DamageTransmutation{"acid", "cold"}}, {Spell: ice, Transmutation: &DamageTransmutation{"bludgeoning", "cold"}}, {Spell: force, Transmutation: &DamageTransmutation{"fire", "cold"}}, {Spell: fire}} {
		b = g.fresh()
		if _, err := SpendMetamagicCast(&b, sheet, []string{"transmuted-spell"}, cast); err == nil || b.Features.SorceryPointsSpent != 0 {
			t.Fatalf("invalid plan %+v", cast)
		}
	}
}
