package srd521

import (
	"slices"
	"strings"
	"testing"
)

// Armor below the Strength its table row asks for takes 10 feet of Speed, and
// the Speeds set equal to it follow (SRD 5.2.1 p. 92).
func TestArmorStrengthTakesSpeed(t *testing.T) {
	for _, tc := range []struct {
		armor    string
		strength int
		speed    int
	}{
		{"chain-mail", 13, 30}, {"chain-mail", 12, 20}, {"splint-armor", 15, 30}, {"splint-armor", 14, 20},
		{"plate-armor", 8, 20}, {"ring-mail", 8, 30}, {"half-plate-armor", 8, 30}, {"none", 8, 30},
	} {
		b := wornRecord(t, "fighter", 1)
		b.Armor, b.Abilities["strength"] = tc.armor, tc.strength
		sheet, err := projectWorn(t, b, 1)
		if err != nil {
			t.Fatal(err)
		}
		speed := 30
		if sheet.Speed != nil {
			speed = sheet.Speed.Value
		}
		slowed := slices.ContainsFunc(sheet.ArmorPenalties, func(line string) bool { return strings.Contains(line, "takes 10 feet from your Speed") })
		if speed != tc.speed || slowed != (tc.speed == 20) {
			t.Errorf("%s at Strength %d: Speed %d, %q", tc.armor, tc.strength, speed, sheet.ArmorPenalties)
		}
	}
	// A Thief's Climb Speed equals its Speed, reduced or not.
	thief := thiefBuild(t, 3)
	if sheet := thief.sheet(); sheet.ClimbSpeed != 30 {
		t.Fatalf("plain Climb Speed %d", sheet.ClimbSpeed)
	}
	thief.build.Features.ArmorClass, thief.build.Armor = 0, "plate-armor"
	if sheet := thief.sheet(); sheet.Speed.Value != 20 || sheet.ClimbSpeed != 20 {
		t.Errorf("Thief in Plate: Speed %+v, Climb Speed %d", sheet.Speed, sheet.ClimbSpeed)
	}
	// The Strength a worn item gives counts.
	thief.build.Armor = "chain-mail"
	if sheet := thief.wearing(attunedItem(GauntletsOfOgrePowerID)); sheet.Speed != nil && sheet.Speed.Value != 30 || sheet.ClimbSpeed != 30 {
		t.Errorf("with the gauntlets: Speed %+v, Climb Speed %d", sheet.Speed, sheet.ClimbSpeed)
	}
	// Speed doesn't go below 0.
	b := wornRecord(t, "fighter", 1)
	zero := derived(Term{Value: 5})
	sheet := &CharacterSheet{Speed: &zero}
	reduceSpeed(sheet, &b, Term{Value: -armorStrengthFeet})
	if sheet.Speed.Value != 0 {
		t.Errorf("Speed 5 became %d", sheet.Speed.Value)
	}
}

func TestArmorGivesDisadvantage(t *testing.T) {
	wear := func(class, armor string, shield bool) *CharacterSheet {
		b := wornRecord(t, class, 1)
		b.Armor, b.Shield = armor, shield
		sheet, err := projectWorn(t, b, 1)
		if err != nil {
			t.Fatal(err)
		}
		return sheet
	}
	fighter, wizard := wear("fighter", "chain-mail", true), wear("wizard", "chain-mail", true)
	quiet := wear("wizard", "leather-armor", false)
	loud, untrained := "Chain Mail", "no training with Chain Mail"
	for _, tc := range []struct {
		name  string
		sheet *CharacterSheet
		check Check
		want  []string
	}{
		{"trained Stealth", fighter, Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "stealth"}, []string{loud}},
		{"trained Acrobatics", fighter, Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "acrobatics"}, nil},
		{"trained Dexterity save", fighter, Check{Kind: SavingThrow, Ability: "dexterity"}, nil},
		{"untrained Stealth", wizard, Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "stealth"}, []string{loud, untrained}},
		{"untrained Athletics", wizard, Check{Kind: AbilityCheck, Ability: "strength", Skill: "athletics"}, []string{untrained}},
		{"untrained Dexterity save", wizard, Check{Kind: SavingThrow, Ability: "dexterity"}, []string{untrained}},
		{"untrained Wisdom save", wizard, Check{Kind: SavingThrow, Ability: "wisdom"}, nil},
		{"untrained quiet armor", quiet, Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "stealth"}, []string{"no training with Leather Armor"}},
	} {
		dice := &zeroFaces{18, 3}
		result, err := ResolveCheck(tc.sheet, tc.check, Difficulty{}, dice)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		r := result.PlayerReceipt()
		if !slices.Equal(r.DisadvantageFrom, tc.want) || (len(*dice) == 0) != (tc.want != nil) || slices.ContainsFunc(r.SourceIDs, func(id string) bool { return strings.HasPrefix(id, prefix+"armor/") }) != (tc.want != nil) {
			t.Errorf("%s: %+v", tc.name, r)
		}
	}
	// Advantage from elsewhere cancels it, with one die.
	one := &zeroFaces{18}
	if result, err := ResolveCheck(fighter, Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "stealth", Enhanced: "live"}, Difficulty{}, one); err != nil || result.PlayerReceipt().Mode != "ordinary" {
		t.Errorf("cancelled: %v", err)
	}
	if fighter.ArmorCastReason() != "" || !strings.Contains(wizard.ArmorCastReason(), "Chain Mail") || !strings.Contains(quiet.ArmorCastReason(), "Leather Armor") {
		t.Errorf("casting: %q %q %q", fighter.ArmorCastReason(), wizard.ArmorCastReason(), quiet.ArmorCastReason())
	}
	if _, against := InitiativeCircumstances(wizard, Conditions{}); !slices.Equal(against, []string{untrained}) {
		t.Errorf("Initiative: %v", against)
	}
	if _, against := InitiativeCircumstances(fighter, Conditions{}); len(against) != 0 {
		t.Errorf("trained Initiative: %v", against)
	}
	// An untrained Shield gives no Armor Class and no other penalty.
	shield := wear("wizard", "none", true)
	if shield.Defenses["armor-class"].Value != wear("wizard", "none", false).Defenses["armor-class"].Value || len(shield.ArmorPenalties) != 1 || shield.ArmorCastReason() != "" || len(shield.ArmorDisadvantage("dexterity", "stealth")) != 0 {
		t.Errorf("Shield: %+v %q", shield.Defenses["armor-class"], shield.ArmorPenalties)
	}
}

func TestArmorGivesAttacksDisadvantage(t *testing.T) {
	f := rogueBuild(t, 3)
	f.build.Features.ArmorClass, f.build.Armor = 0, "scale-mail"
	sheet := f.sheet()
	reason, source := "no training with Scale Mail", prefix+"armor/scale-mail"
	for _, weapon := range []string{"rapier", "shortbow", "mace"} {
		dice := &zeroFaces{18, 3}
		r, err := ResolveWeaponAttack(sheet, mustWeapon(t, weapon), 25, IncomingAttack{}, dice)
		if err != nil || len(*dice) != 0 || !slices.Contains(r.Disadvantage, reason) || !slices.Contains(r.SourceIDs, source) {
			t.Errorf("%s: %+v %v", weapon, r, err)
		}
	}
	// An attack that uses the spellcasting ability is not one with Strength or
	// Dexterity.
	facts := IncomingAttack{SpellAbility: "intelligence"}
	if sources := sheet.ArmorWeaponAttack(&facts, mustWeapon(t, "quarterstaff")); sources != nil || len(facts.Disadvantage) != 0 {
		t.Errorf("Shillelagh: %v %+v", sources, facts)
	}
	// The reason is added once.
	facts = IncomingAttack{}
	if first, second := sheet.ArmorAttack(&facts, "strength"), sheet.ArmorAttack(&facts, "strength"); len(first) != 1 || second != nil || len(facts.Disadvantage) != 1 {
		t.Errorf("twice: %v %v %+v", first, second, facts)
	}
}

// Armor that merges into a Wild Shape form costs nothing there.
func TestArmorInWildShape(t *testing.T) {
	f := druidBuild(t, 2, "wolf")
	f.build.Features.ArmorClass, f.build.Armor = 0, "plate-armor"
	f.build.Abilities["strength"] = 10
	plain := f.sheet()
	if plain.ArmorCastReason() == "" || len(plain.ArmorPenalties) != 3 {
		t.Fatalf("on foot: %q", plain.ArmorPenalties)
	}
	if _, _, _, err := AssumeWildShape(&f.build, plain, nil, "wolf", 100); err != nil {
		t.Fatal(err)
	}
	sheet := f.sheet()
	ApplyWildShape(&f.build, sheet, 200)
	if sheet.Speed.Value != 40 || len(sheet.ArmorPenalties) != 0 || len(sheet.ArmorDisadvantage("dexterity", "stealth")) != 0 {
		t.Errorf("wolf: Speed %+v, %q", sheet.Speed, sheet.ArmorPenalties)
	}
	for now, inForm := range map[int]bool{200: true, 100 + 2*3600: false} {
		sheet := f.sheet()
		SetAsideArmorInForm(f.stats(nil), sheet, now)
		if (len(sheet.ArmorDisadvantage("strength", "")) == 0) != inForm {
			t.Errorf("at %d: %q", now, sheet.ArmorPenalties)
		}
	}
}
