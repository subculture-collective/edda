package engine

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

type summonFaces []int

func (f *summonFaces) Intn(int) int {
	v := (*f)[0]
	*f = (*f)[1:]
	return v
}

// A Skeleton takes double Bludgeoning and no Poison damage; a Zombie that
// would drop to 0 Hit Points saves with Undead Fortitude, except against
// Radiant damage.
func TestSummonDamage(t *testing.T) {
	skeleton, _, err := srd521.NewAnimateDeadSummon(srd521.AnimateRemains{Profile: srd521.AnimateRemainsProfile, Remains: "bones", Type: "humanoid", Size: "medium"}, "w", "c", 0)
	if err != nil {
		t.Fatal(err)
	}
	hit := &srd521.AttackReceipt{Outcome: "hit", Damage: 4, DamageType: "bludgeoning"}
	if n, err := summonDamage(&skeleton, 13, hit, nil); err != nil || n != 8 || hit.Defense == "" {
		t.Fatalf("vulnerability: %d %+v", n, hit)
	}
	zombie, _, err := srd521.NewAnimateDeadSummon(srd521.AnimateRemains{Profile: srd521.AnimateRemainsProfile, Remains: "corpse", Type: "humanoid", Size: "medium"}, "w", "c", 0)
	if err != nil {
		t.Fatal(err)
	}
	// 3 damage on 3 Hit Points: DC 8, d20 10 + 3 saves at 1 Hit Point.
	slash := &srd521.AttackReceipt{Outcome: "hit", Damage: 3, DamageType: "slashing"}
	if n, err := summonDamage(&zombie, 3, slash, &summonFaces{9}); err != nil || n != 2 || slash.UndeadFortitude == nil || !slash.UndeadFortitude.Survived {
		t.Fatalf("undead fortitude: %d %+v", n, slash.UndeadFortitude)
	}
	radiant := &srd521.AttackReceipt{Outcome: "hit", Damage: 3, DamageType: "radiant"}
	if n, err := summonDamage(&zombie, 3, radiant, &summonFaces{}); err != nil || n != 3 || radiant.UndeadFortitude.Exception == "" {
		t.Fatalf("radiant: %d %+v", n, radiant.UndeadFortitude)
	}
	// Damage that leaves it standing rolls nothing.
	if n, err := summonDamage(&zombie, 15, &srd521.AttackReceipt{Outcome: "hit", Damage: 3, DamageType: "slashing"}, &summonFaces{}); err != nil || n != 3 {
		t.Fatalf("standing: %d %v", n, err)
	}
	if n, _ := summonDamage(nil, 5, &srd521.AttackReceipt{Damage: 7}, nil); n != 7 {
		t.Fatal("ordinary target")
	}
}
