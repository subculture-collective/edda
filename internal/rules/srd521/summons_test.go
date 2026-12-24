package srd521

import (
	"encoding/json"
	"testing"
)

// Animate Dead (#1820, #1822, #1823): bones become a Skeleton and a corpse a
// Zombie, only of a Medium or Small Humanoid; control lasts 24 hours and can
// be reasserted only before it ends; each slot level above 3 adds two.
func TestAnimateDeadSummons(t *testing.T) {
	humanoid := func(remains, size string) AnimateRemains {
		return AnimateRemains{Profile: AnimateRemainsProfile, Remains: remains, Type: "humanoid", Size: size}
	}
	skeleton, m, err := NewAnimateDeadSummon(humanoid("bones", "medium"), "wizard", "cast", 100)
	if err != nil || skeleton.Kind != SummonSkeleton || m.Name != "Skeleton" || skeleton.ControlledUntil != 100+AnimateDeadControlSeconds || skeleton.Validate() != nil {
		t.Fatalf("skeleton: %+v %v", skeleton, err)
	}
	zombie, m, err := NewAnimateDeadSummon(humanoid("corpse", "small"), "wizard", "cast", 100)
	if err != nil || zombie.Kind != SummonZombie || m.HP.Average != 15 {
		t.Fatalf("zombie: %+v %v", zombie, err)
	}
	for _, r := range []AnimateRemains{humanoid("bones", "large"), humanoid("corpse", "tiny"), {Profile: AnimateRemainsProfile, Remains: "bones", Type: "beast", Size: "medium"}} {
		if _, _, err := NewAnimateDeadSummon(r, "wizard", "cast", 100); err == nil {
			t.Fatalf("animated %+v", r)
		}
	}
	if _, err := DecodeAnimateRemains([]byte(`{"profile":"animate-remains-v1","remains":"ash","creature_type":"humanoid","size":"medium"}`)); err == nil {
		t.Fatal("ash accepted")
	}
	if _, err := DecodeAnimateRemains([]byte(`{"profile":"animate-remains-v1","remains":"bones","creature_type":"humanoid","size":"medium","fresh":true}`)); err == nil {
		t.Fatal("unknown field accepted")
	}

	// Control: the caster's alone, until it ends.
	if !skeleton.Controls("wizard", 100+AnimateDeadControlSeconds-1) || skeleton.Controls("wizard", 100+AnimateDeadControlSeconds) || skeleton.Controls("other", 200) {
		t.Fatal("control window")
	}
	renewed, err := skeleton.Reassert("wizard", 50000-60, 50000)
	if err != nil || renewed.ControlledUntil != 50000+AnimateDeadControlSeconds {
		t.Fatalf("reassert: %+v %v", renewed, err)
	}
	if _, err := skeleton.Reassert("wizard", 100+AnimateDeadControlSeconds, 160+AnimateDeadControlSeconds); err == nil {
		t.Fatal("reasserted after control ended")
	}
	if last, err := skeleton.Reassert("wizard", 40+AnimateDeadControlSeconds, 100+AnimateDeadControlSeconds); err != nil || last.ControlledUntil != 100+2*AnimateDeadControlSeconds {
		t.Fatalf("a casting that began in the last minute: %+v %v", last, err)
	}
	if _, err := skeleton.Reassert("other", 200, 260); err == nil {
		t.Fatal("another caster reasserted")
	}
	for slot, want := range map[int][2]int{2: {0, 0}, 3: {1, 4}, 4: {3, 6}, 9: {13, 16}} {
		if AnimateDeadCount(slot, false) != want[0] || AnimateDeadCount(slot, true) != want[1] {
			t.Errorf("slot %d: %d %d", slot, AnimateDeadCount(slot, false), AnimateDeadCount(slot, true))
		}
	}

	// A stored bond round-trips strictly; a stale revision or another source
	// fails closed.
	raw, _ := json.Marshal(skeleton)
	if got, err := DecodeSummon(raw); err != nil || *got != skeleton {
		t.Fatalf("decode: %+v %v", got, err)
	}
	stale := skeleton
	stale.Version = "skeleton-v1:stale"
	other := skeleton
	other.Source = "find-familiar"
	for _, s := range []Summon{stale, other} {
		raw, _ := json.Marshal(s)
		if _, err := DecodeSummon(raw); err == nil {
			t.Fatalf("accepted %+v", s)
		}
	}

	// Each creature attacks with its own stat block and takes its own
	// defenses.
	if r, err := ResolveSummonAttack(zombie, 10, IncomingAttack{}, &zombieDice{values: []int{14, 3}}); err != nil || r.Weapon != "Slam" || r.Damage != 5 {
		t.Fatalf("zombie slam: %+v %v", r, err)
	}
	if SummonDamage(skeleton, "bludgeoning", 4) != 8 || SummonDamage(zombie, "poison", 4) != 0 || SummonDamage(zombie, "bludgeoning", 4) != 4 {
		t.Fatal("summon defenses")
	}

	// Gentle Repose keeps remains from becoming Undead while it lasts.
	reposed := []byte(`{"srd521_gentle_repose":[{"cast_id":"c","started_at":10,"expires_at":20}]}`)
	if !UnderGentleRepose(reposed, 15) || UnderGentleRepose(reposed, 20) || UnderGentleRepose([]byte(`{}`), 15) {
		t.Fatal("gentle repose")
	}
}
