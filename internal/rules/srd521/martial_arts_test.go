package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// strongMonk is a Monk with Strength 16 (+3), so PB +2 gives +5 to attack.
func strongMonk(t *testing.T, level, xp int, armor string, shield bool) *CharacterSheet {
	t.Helper()
	build := Build{Class: "monk", Armor: armor, Shield: shield, HitDice: 1, Skills: []string{"stealth"},
		Abilities: map[string]int{"strength": 16, "dexterity": 16, "constitution": 14, "intelligence": 10, "wisdom": 14, "charisma": 8},
		Monk:      &MonkFixture{Profile: MonkFixtureProfile, Entitled: true}}
	data, err := json.Marshal(map[string]any{"srd521": build})
	if err != nil {
		t.Fatal(err)
	}
	hp := 10 + (level-1)*7
	sheet, err := Project(data, level, hp, hp, xp)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func TestMartialArtsDieIsOwnedByTheMonkLevel(t *testing.T) {
	want := map[int]int{0: 0, 1: 6, 4: 6, 5: 8, 10: 8, 11: 10, 16: 10, 17: 12, 20: 12, 21: 0}
	for level, sides := range want {
		if got := MartialArtsDie(level); got != sides {
			t.Errorf("Monk level %d: d%d, want d%d", level, got, sides)
		}
	}
	// The die is read from MonkLevel, which the sheet derives from the class.
	if sheet := strongMonk(t, 5, 6500, "none", false); MartialArtsDie(sheet.MonkLevel) != 8 {
		t.Errorf("die read d%d at Monk level 5", MartialArtsDie(sheet.MonkLevel))
	}
}

func TestMonkWeaponsAreSimpleMeleeOrLightMartialMelee(t *testing.T) {
	for name, tc := range map[string]struct {
		w    ItemWeapon
		want bool
	}{
		"simple melee":         {ItemWeapon{ProficiencyCategory: "simple", AttackKind: "melee"}, true},
		"martial light melee":  {ItemWeapon{ProficiencyCategory: "martial", AttackKind: "melee", Properties: []string{"finesse", "light"}}, true},
		"martial melee":        {ItemWeapon{ProficiencyCategory: "martial", AttackKind: "melee", Properties: []string{"heavy"}}, false},
		"simple ranged":        {ItemWeapon{ProficiencyCategory: "simple", AttackKind: "ranged", Properties: []string{"light"}}, false},
		"martial light ranged": {ItemWeapon{ProficiencyCategory: "martial", AttackKind: "ranged", Properties: []string{"light"}}, false},
	} {
		if MonkWeapon(tc.w) != tc.want {
			t.Errorf("%s: want %v", name, tc.want)
		}
	}
}

func TestMartialArtsWeaponDieIsAChoiceAndNeedsNoArmor(t *testing.T) {
	spear := ItemWeapon{ProficiencyCategory: "simple", AttackKind: "melee", Properties: []string{"thrown", "versatile"}, Damage: ItemWeaponDamage{Dice: 1, Sides: 6, Type: "piercing"}, VersatileDamage: ItemWeaponVersatility{Dice: 1, Sides: 8}}
	if sides, err := MartialArtsWeaponDie(1, spear, true, true, false); err != nil || sides != 8 {
		t.Errorf("two-handed normal die: d%d %v", sides, err)
	}
	if sides, err := MartialArtsWeaponDie(1, spear, true, true, true); err != nil || sides != 6 {
		t.Errorf("Martial Arts die: d%d %v", sides, err)
	}
	if sides, err := MartialArtsWeaponDie(5, spear, false, true, true); err != nil || sides != 8 {
		t.Errorf("level 5 die: d%d %v", sides, err)
	}
	longbow := ItemWeapon{ProficiencyCategory: "martial", AttackKind: "ranged", Properties: []string{"ammunition", "heavy", "two-handed"}, Damage: ItemWeaponDamage{Dice: 1, Sides: 8}}
	for name, call := range map[string]func() (int, error){
		"a ranged weapon": func() (int, error) { return MartialArtsWeaponDie(1, longbow, false, true, true) },
		"armor or Shield": func() (int, error) { return MartialArtsWeaponDie(1, spear, false, false, true) },
		"no Monk level":   func() (int, error) { return MartialArtsWeaponDie(0, spear, false, true, true) },
	} {
		if sides, err := call(); err == nil || sides != 0 {
			t.Errorf("%s: d%d %v", name, sides, err)
		}
	}
	// Without Martial Arts the weapon keeps its own die, whatever it is.
	if sides, err := MartialArtsWeaponDie(1, longbow, false, false, false); err != nil || sides != 8 {
		t.Errorf("ordinary weapon: d%d %v", sides, err)
	}
}

func TestUnarmedStrikeUsesTheMartialArtsDieOnceWithTheAbilityModifier(t *testing.T) {
	monk := strongMonk(t, 1, 0, "none", false)
	// d20 15 + 5 = 20 hits AC 12. Normal 1 + 3 = 4; Martial Arts d6 face 4 + 3 = 7.
	normal, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, UnarmedDamage, &zeroFaces{15})
	if err != nil || normal.Damage != 4 || normal.DamageType != "bludgeoning" || len(normal.DamageDice) != 0 {
		t.Fatalf("normal strike: %+v %v", normal, err)
	}
	art, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, UnarmedMartialArts, &zeroFaces{15, 4})
	if err != nil || art.Damage != 7 || art.DamageModifier != 3 || len(art.DamageDice) != 1 || art.DamageDice[0] != 4 || art.DamageType != "bludgeoning" {
		t.Fatalf("Martial Arts: %+v %v", art, err)
	}
	for _, id := range art.SourceIDs {
		if id == prefix+"weapons/longsword" {
			t.Errorf("sources name a Longsword: %v", art.SourceIDs)
		}
	}
	// A Critical Hit doubles the die, not the modifier; a miss rolls no die.
	crit, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, UnarmedMartialArts, &zeroFaces{20, 4, 5})
	if err != nil || crit.Damage != 12 || len(crit.DamageDice) != 2 {
		t.Fatalf("critical: %+v %v", crit, err)
	}
	miss, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, UnarmedMartialArts, &zeroFaces{2})
	if err != nil || miss.Outcome != "miss" || miss.Damage != 0 || len(miss.DamageDice) != 0 {
		t.Fatalf("miss: %+v %v", miss, err)
	}
	// The die follows the Monk level.
	high := strongMonk(t, 17, 225000, "none", false)
	if r, err := ResolveUnarmedStrike(high, 12, IncomingAttack{}, UnarmedMartialArts, &zeroFaces{15, 12}); err != nil || r.Damage != 15 {
		t.Fatalf("level 17: %+v %v", r, err)
	}
}

func TestMartialArtsIsWithheldInArmorAndForceNeedsEmpoweredStrikes(t *testing.T) {
	for name, sheet := range map[string]*CharacterSheet{
		"chain mail": strongMonk(t, 6, 14000, "chain-mail", false),
		"a Shield":   strongMonk(t, 6, 14000, "none", true),
	} {
		if _, err := ResolveUnarmedStrike(sheet, 12, IncomingAttack{}, UnarmedMartialArts, &zeroFaces{15, 4}); err == nil {
			t.Errorf("%s: Martial Arts resolved", name)
		}
		// Empowered Strikes is a Monk feature, not an armor-gated one. A Monk
		// has no training with Chain Mail, so its strike rolls two d20s.
		faces := zeroFaces{15}
		if name == "chain mail" {
			faces = zeroFaces{18, 15}
		}
		r, err := ResolveUnarmedStrike(sheet, 12, IncomingAttack{}, UnarmedForce, &faces)
		if err != nil || r.DamageType != "force" || len(faces) != 0 || slices.Contains(r.SourceIDs, prefix+"armor/chain-mail") != (name == "chain mail") {
			t.Errorf("%s: Force %+v %v", name, r, err)
		}
	}
	if _, err := ResolveUnarmedStrike(strongMonk(t, 5, 6500, "none", false), 12, IncomingAttack{}, UnarmedForce, &zeroFaces{15}); err == nil {
		t.Error("level 5 chose Force")
	}
	if _, err := ResolveUnarmedStrike(strongMonk(t, 6, 14000, "none", false), 12, IncomingAttack{}, "damage-fire", &zeroFaces{15}); err == nil {
		t.Error("an unknown entry resolved")
	}
}

func TestEmpoweredStrikesReplacesTheTypeAndAddsNoDamage(t *testing.T) {
	monk := strongMonk(t, 6, 14000, "none", false)
	normal, _ := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, UnarmedDamage, &zeroFaces{15})
	force, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, UnarmedForce, &zeroFaces{15})
	if err != nil || force.DamageType != "force" || force.Damage != normal.Damage {
		t.Fatalf("force %+v normal %+v %v", force, normal, err)
	}
	both, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, UnarmedMartialArtsForce, &zeroFaces{15, 3})
	if err != nil || both.DamageType != "force" || both.Damage != 6 {
		t.Fatalf("both: %+v %v", both, err)
	}
}
