package srd521

import "testing"

func TestTrueStrikeSharedWeaponChoice(t *testing.T) {
	w, ok := LookupWeapon("sling")
	if !ok {
		t.Fatal("missing source sling")
	}
	for _, branch := range []struct{ option, damage string }{{"true-strike-normal", "bludgeoning"}, {"true-strike-radiant", "radiant"}} {
		item, opts, ok := ParseWeaponEntry("weapon+" + branch.option)
		if !ok || item != "weapon" || AttackWeapon(w, opts).Damage.Type != branch.damage {
			t.Fatalf("choice %+v", branch)
		}
	}
	for _, option := range []string{"+light", "+nick", "+finesse-dexterity", "+true-strike-radiant", "+peerless"} {
		if _, _, ok := ParseWeaponEntry("weapon+true-strike-normal" + option); ok {
			t.Fatalf("allowed unrelated mode %s", option)
		}
	}
}

type trueStrikeTestDice int

func (d *trueStrikeTestDice) Intn(sides int) int {
	*d++
	if sides != 6 {
		return sides
	}
	return 3
}

func TestTrueStrikeRadiantTotalLevel(t *testing.T) {
	for total, want := range map[int]int{1: 0, 4: 0, 5: 1, 10: 1, 11: 2, 16: 2, 17: 3, 20: 3, 21: 0} {
		if n := TrueStrikeRadiantDice(total); n != want {
			t.Fatalf("total %d got %d want %d", total, n, want)
		}
	}
	var dice trueStrikeTestDice
	extra, err := TrueStrikeRadiant(17, "critical-hit", &dice)
	if err != nil || extra == nil || len(extra.Dice) != 6 || extra.Damage != 24 || dice != 6 {
		t.Fatalf("critical extra %+v, rolls %d, %v", extra, dice, err)
	}
	if extra, err := TrueStrikeRadiant(17, "miss", &dice); err != nil || extra != nil || dice != 6 {
		t.Fatalf("miss rolled rider: %+v %v", extra, err)
	}
}
