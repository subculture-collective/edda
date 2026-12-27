package srd521

import (
	"slices"
	"testing"
)

func TestWaterHindersWeapons(t *testing.T) {
	for name, tc := range map[string]struct {
		melee, swims bool
		damage, want string
	}{
		"a slashing blow":          {true, false, "slashing", WaterMeleeDisadvantage},
		"a bludgeoning blow":       {true, false, "bludgeoning", WaterMeleeDisadvantage},
		"a thrust":                 {true, false, "piercing", ""},
		"a slash with fins":        {true, true, "slashing", ""},
		"a shot":                   {false, false, "piercing", WaterRangedDisadvantage},
		"a shot of one that swims": {false, true, "piercing", WaterRangedDisadvantage},
	} {
		if got := WaterDisadvantage(tc.melee, tc.swims, tc.damage); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestNobodyShootsFarUnderwater(t *testing.T) {
	crossbow, _ := LookupWeapon("light-crossbow")
	dagger, _ := LookupWeapon("dagger")
	thrown := dagger
	thrown.Thrown = true
	for name, tc := range map[string]struct {
		weapon Weapon
		feet   int
		want   string
	}{
		"in range":             {crossbow, 80, ""},
		"beyond it":            {crossbow, 85, "Underwater the Light Crossbow always misses beyond its normal range of 80 feet."},
		"a thrown dagger":      {thrown, 25, "Underwater the Dagger always misses beyond its normal range of 20 feet."},
		"a dagger in the hand": {dagger, 25, ""},
	} {
		if got := WaterOutOfRange(tc.weapon, tc.feet); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The stat blocks don't say which attacks are made with weapons, so their names decide.
func TestStatBlockAttacksWithWeapons(t *testing.T) {
	blocks, err := StatBlocks()
	if err != nil {
		t.Fatal(err)
	}
	armed, unarmed := map[string]bool{}, map[string]bool{}
	for _, b := range blocks {
		for _, a := range b.Monster.Actions {
			switch {
			case a.Attack == nil:
			case a.ByWeapon():
				armed[a.Name] = true
			default:
				unarmed[a.Name] = true
			}
		}
	}
	for _, name := range []string{"Scimitar", "Greatclub", "Heavy Crossbow", "Rock", "Boulder", "Flame Whip", "Vine Staff", "Needle Sword"} {
		if !armed[name] {
			t.Errorf("%s isn't a weapon", name)
		}
	}
	for _, name := range []string{"Bite", "Claw", "Slam", "Tentacles", "Bladed Arm", "Vine Lash", "Hurl Flame", "Tail Spike", "Rotting Fist", "Storm Bolt"} {
		if !unarmed[name] {
			t.Errorf("%s is a weapon", name)
		}
	}
	if len(armed) != 53 || len(unarmed) != 74 {
		t.Errorf("%d attacks with weapons and %d without: check the new names", len(armed), len(unarmed))
	}
	spear := MonsterAction{Name: "Ocean Spear", Attack: &MonsterAttack{Kind: "melee", DamageType: "piercing"}}
	club := MonsterAction{Name: "Club", Attack: &MonsterAttack{Kind: "melee", DamageType: "bludgeoning"}}
	claw := MonsterAction{Name: "Claw", Attack: &MonsterAttack{Kind: "melee", DamageType: "slashing"}}
	if spear.WaterHinders(false) != "" || club.WaterHinders(false) != WaterMeleeDisadvantage || club.WaterHinders(true) != "" || claw.WaterHinders(false) != "" || (MonsterAction{Name: "Club"}).ByWeapon() {
		t.Error("the water hinders the wrong attacks")
	}
}

func TestAttackReceiptsCiteTheWater(t *testing.T) {
	for reason, want := range map[string]bool{WaterMeleeDisadvantage: true, WaterRangedDisadvantage: true, SapDisadvantage: false} {
		r := &AttackReceipt{Disadvantage: []string{reason}}
		r.CiteWater()
		if slices.Contains(r.SourceIDs, UnderwaterSource) != want {
			t.Errorf("%s: %v", reason, r.SourceIDs)
		}
	}
	(*AttackReceipt)(nil).CiteWater()
}
