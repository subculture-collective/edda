package srd521

import (
	"testing"
)

// A fight reads what the worn and attuned items do, and nothing of an idle one.
func TestReadWornMagic(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	record := func(id string, attuned bool) []byte { return magicRecord(t, id, "standard", "", attuned) }
	for name, tc := range map[string]struct {
		items [][]byte
		want  WornMagic
	}{
		"nothing":            {nil, WornMagic{}},
		"winterlands":        {[][]byte{record(BootsOfWinterlandsID, true)}, WornMagic{IceWalk: true}},
		"displacement":       {[][]byte{record(CloakOfDisplacementID, true)}, WornMagic{Displaced: true}},
		"idle displacement":  {[][]byte{record(CloakOfDisplacementID, false)}, WornMagic{}},
		"boots not started":  {[][]byte{record(BootsOfSpeedID, true)}, WornMagic{}},
		"cloak of elvenkind": {[][]byte{record(CloakOfElvenkindID, true)}, WornMagic{Unnoticed: "Cloak of Elvenkind"}},
	} {
		if got := ReadWornMagic(f.wearingStats(tc.items...), 0); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
	if quick, slow := (WornMagic{Quick: true}), (WornMagic{}); quick.QuickSpeed(0) != 60 || quick.QuickSpeed(25) != 50 || slow.QuickSpeed(0) != 30 || slow.QuickSpeed(25) != 25 {
		t.Error("Boots of Speed don't double the Speed")
	}
	if WornAttackSource(DisplacementDisadvantage) != itemIdentityPrefix+CloakOfDisplacementID || WornAttackSource("Prone") != "" {
		t.Error("the Disadvantage has the wrong source")
	}
}

func TestMissiles(t *testing.T) {
	for name, want := range map[string]string{"Longbow": MissileWeapon, "Light Crossbow": MissileWeapon, "Javelin": MissileWeapon, "Fire Bolt": MissileOther, "Spit": MissileOther} {
		if got := MissileOf(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	f := resourceBuild(t, "fighter", 5, 10)
	gloves := f.wearingStats(magicRecord(t, GlovesOfSnaringID, "standard", "", true))
	hit := func(change func(*AttackReceipt)) *AttackReceipt {
		a := &AttackReceipt{Outcome: "hit", Missile: MissileWeapon, Damage: 9, DamageType: "piercing", Total: 15, Die: 11}
		change(a)
		return a
	}
	for name, tc := range map[string]struct {
		stats  []byte
		attack *AttackReceipt
		want   bool
	}{
		"an arrow":      {gloves, hit(func(*AttackReceipt) {}), true},
		"no gloves":     {f.stats(nil), hit(func(*AttackReceipt) {}), false},
		"a sword":       {gloves, hit(func(a *AttackReceipt) { a.Missile = "" }), false},
		"a fire bolt":   {gloves, hit(func(a *AttackReceipt) { a.Missile = MissileOther }), false},
		"a miss":        {gloves, hit(func(a *AttackReceipt) { a.Outcome = "miss" }), false},
		"no damage":     {gloves, hit(func(a *AttackReceipt) { a.Damage = 0 }), false},
		"nothing waits": {gloves, nil, false},
	} {
		if got := CanSnare(tc.stats, tc.attack, 0); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	// 1d10 and the Dexterity modifier; never below 0.
	sheet := f.sheet()
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	for die, before := range map[int]int{1: 9, 10: 4} {
		a := hit(func(a *AttackReceipt) { a.Damage = before })
		r, err := Snare(sheet, a, &seqDice{faces: []int{die}})
		if want := max(0, before-die-dexterity); err != nil || r.Die != die || r.Dexterity != dexterity || r.DamageBefore != before || r.DamageAfter != want || a.Damage != want {
			t.Errorf("a %d: %+v, %v; %d left", die, r, err, a.Damage)
		}
	}
	// The bearer of the shield has an Armor Class of its own; a 20 hits anybody.
	for name, tc := range map[string]struct {
		die, armor int
		want       string
	}{"through": {11, 15, "hit"}, "turned": {11, 16, "miss"}, "a 20": {20, 30, "hit"}} {
		a := hit(func(a *AttackReceipt) { a.Die = tc.die })
		if CatchArrow(a, "bearer", "Mira", tc.armor); a.Outcome != tc.want || a.TargetID != "bearer" || (a.Damage == 0) != (tc.want == "miss") {
			t.Errorf("%s: %+v", name, a)
		}
	}
}

// A Periapt of Proof against Poison sets an existing poisoning aside while it is worn.
func TestPeriaptAntidote(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	poisoned, _ := Conditions{}.WithInstance(ConditionInstance{ID: "p", Condition: ConditionPoisoned, Source: prefix + "magic-items/potion-of-poison", Until: 3600})
	for name, tc := range map[string]struct {
		attuned, immune bool
	}{"attuned": {true, true}, "idle": {false, false}} {
		wards, err := StoredWards(f.wearingStats(magicRecord(t, PeriaptAgainstPoison, "standard", "", tc.attuned)), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		if (wards.Antidote != "") != tc.immune || wards.Suppress(poisoned).Has(ConditionPoisoned) == tc.immune {
			t.Errorf("%s: %+v", name, wards)
		}
	}
}

func TestRobeOfEyesSaves(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	if WornRobeOfEyes(f.wearingStats(magicRecord(t, RobeOfEyesID, "standard", "", true)), 0) == "" || WornRobeOfEyes(f.wearingStats(magicRecord(t, RobeOfEyesID, "standard", "", false)), 0) != "" {
		t.Error("the robe counts only while attuned")
	}
	if RobeOfEyesDC(LightSpell) != 11 || RobeOfEyesDC(DaylightSpell) != 15 {
		t.Error("the DCs are 11 for Light and 15 for Daylight")
	}
}

// #2357 I37: a Mantle of Spell Resistance and a Scarab of Protection give Advantage on
// saves against spells only, and an Amulet of Proof is found on whoever is attuned to it.
func TestWornAgainstMagic(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	for family, name := range map[string]string{MantleOfResistanceID: "Mantle of Spell Resistance", ScarabOfProtectionID: "Scarab of Protection", AmuletAgainstMagicID: ""} {
		for _, attuned := range []bool{true, false} {
			sheet, want := f.wornSheet(magicRecord(t, family, "standard", "", attuned)), name
			if !attuned {
				want = ""
			}
			if got := sheet.SpellSaveItem().Label; got != want {
				t.Errorf("%s, attuned %v: %q", family, attuned, got)
			}
			for _, spell := range []bool{true, false} {
				check := Check{Kind: SavingThrow, Ability: "wisdom", Conditions: &Conditions{}, Ruling: CheckRuling{Spell: spell}}
				r, err := ResolveCheck(sheet, check, Difficulty{Value: 10}, &zeroFaces{10, 10})
				if err != nil {
					t.Fatal(err)
				}
				if got := r.PlayerReceipt().Mode == "advantage"; got != (spell && want != "") {
					t.Errorf("%s, attuned %v, spell %v: %s", family, attuned, spell, r.PlayerReceipt().Mode)
				}
			}
		}
	}
	for _, attuned := range []bool{true, false} {
		if _, name := WornRing(f.wearingStats(magicRecord(t, AmuletAgainstMagicID, "standard", "", attuned)), AmuletAgainstMagicID, 0); (name != "") != attuned {
			t.Errorf("the amulet, attuned %v: %q", attuned, name)
		}
	}
}
