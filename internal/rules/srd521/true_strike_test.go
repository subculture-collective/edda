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
