package srd521

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseWeaponStrikeOptions(t *testing.T) {
	for entry, want := range map[string]WeaponOptions{
		"id+reckless": {Reckless: true},
		"id+stun":     {Stun: true},
		"id+reckless+brutal-forceful-blow+follow-15":        {Reckless: true, Brutal: []string{BrutalForcefulBlow}, Follow: 15},
		"id+brutal-hamstring-blow+brutal-staggering-blow":   {Brutal: []string{BrutalHamstringBlow, BrutalStaggeringBlow}},
		"id+two-hands+reckless+brutal-sundering-blow":       {TwoHands: true, Reckless: true, Brutal: []string{BrutalSunderingBlow}},
		"id+finesse-strength+reckless+no-mastery+knock-out": {Finesse: "strength", Reckless: true, NoMastery: true, KnockOut: true},
	} {
		id, got, ok := ParseWeaponEntry(entry)
		if !ok || id != "id" || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q %+v %t", entry, id, got, ok)
		}
	}
	for _, entry := range []string{
		"id+reckless+reckless", "id+stun+stun", "id+brutal-", "id+brutal-stun", "id+follow-10", "id+follow-7",
		"id+brutal-forceful-blow+brutal-forceful-blow",
		"id+brutal-hamstring-blow+follow-10",
		"id+brutal-forceful-blow+follow-7",
		"id+brutal-hamstring-blow+brutal-staggering-blow+brutal-sundering-blow",
		"id+true-strike-normal+reckless", "id+true-strike-radiant+stun",
	} {
		if _, _, ok := ParseWeaponEntry(entry); ok {
			t.Errorf("%q accepted", entry)
		}
	}
}

func TestEveryFinesseWeaponLetsYouChooseItsAbility(t *testing.T) {
	sheet := strongMonk(t, 5, 6500, "none", false)
	for _, id := range []string{"dagger", "rapier", "scimitar", "shortsword", "whip"} {
		w := mustWeapon(t, id)
		for _, ability := range []string{"strength", "dexterity"} {
			o := WeaponOptions{Finesse: ability}
			if reason := WeaponChoiceReason(w, o); reason != "" {
				t.Errorf("%s by %s: %s", id, ability, reason)
			}
			if got := AttackAbility(sheet, AttackWeapon(w, o), IncomingAttack{}); got != ability {
				t.Errorf("%s by %s rolls %s", id, ability, got)
			}
		}
	}
	if reason := WeaponChoiceReason(mustWeapon(t, "mace"), WeaponOptions{Finesse: "dexterity"}); !strings.Contains(reason, "Finesse") {
		t.Errorf("mace: %q", reason)
	}
}

// Martial Arts gives a Monk weapon the larger of its own and the Martial Arts
// die, and the higher of Strength and Dexterity.
func TestMonkAttackTakesTheLargerDieAndTheHigherAbility(t *testing.T) {
	_, quick := mustMonk(t, 5, 14, MonkFixture{})
	strong := strongMonk(t, 5, 6500, "none", false)
	for name, tc := range map[string]struct {
		sheet       *CharacterSheet
		weapon      string
		options     WeaponOptions
		dice, sides int
		ability     string
	}{
		"a club's d4 becomes a d8":           {quick, "club", WeaponOptions{}, 1, 8, "dexterity"},
		"a spear in one hand":                {quick, "spear", WeaponOptions{}, 1, 8, "dexterity"},
		"a spear in two hands keeps its d8":  {quick, "spear", WeaponOptions{TwoHands: true}, 1, 8, "dexterity"},
		"a greatclub keeps its d8":           {quick, "greatclub", WeaponOptions{}, 1, 8, "dexterity"},
		"a chosen ability stays":             {quick, "dagger", WeaponOptions{Finesse: "strength"}, 1, 8, "strength"},
		"equal abilities use Dexterity":      {strong, "quarterstaff", WeaponOptions{}, 1, 8, "dexterity"},
		"a thrown spear is still one of his": {quick, "spear", WeaponOptions{Throw: true}, 1, 8, "dexterity"},
	} {
		w := MonkAttack(tc.sheet, AttackWeapon(mustWeapon(t, tc.weapon), tc.options))
		if w.Damage.Dice != tc.dice || w.Damage.Sides != tc.sides || AttackAbility(tc.sheet, w, IncomingAttack{}) != tc.ability {
			t.Errorf("%s: %dd%d by %s", name, w.Damage.Dice, w.Damage.Sides, AttackAbility(tc.sheet, w, IncomingAttack{}))
		}
	}
	// At level 1 the Martial Arts die is a d6: a greatclub's d8 stays.
	_, novice := mustMonk(t, 1, 14, MonkFixture{})
	if w := MonkAttack(novice, mustWeapon(t, "greatclub")); w.Damage.Sides != 8 {
		t.Errorf("greatclub at level 1: d%d", w.Damage.Sides)
	}
	if w := MonkAttack(novice, mustWeapon(t, "dagger")); w.Damage.Sides != 6 {
		t.Errorf("dagger at level 1: d%d", w.Damage.Sides)
	}
}

func TestMartialArtsReason(t *testing.T) {
	_, monk := mustMonk(t, 5, 14, MonkFixture{})
	barbarian := newFeatureBuild(t, "barbarian18").sheet()
	for name, tc := range map[string]struct {
		sheet  *CharacterSheet
		weapon string
		only   bool
		want   string
	}{
		"a quarterstaff":        {monk, "quarterstaff", true, ""},
		"a light martial blade": {monk, "shortsword", true, ""},
		"a longsword":           {monk, "longsword", true, "not a Monk weapon"},
		"a shortbow":            {monk, "shortbow", true, "not a Monk weapon"},
		"beside a longsword":    {monk, "dagger", false, "anything but Monk weapons"},
		"in armor":              {strongMonk(t, 5, 6500, "leather-armor", false), "dagger", true, "armor"},
		"with a Shield":         {strongMonk(t, 5, 6500, "none", true), "dagger", true, "Shield"},
		"a Barbarian":           {barbarian, "dagger", true, "needs a Monk"},
	} {
		reason := MartialArtsReason(tc.sheet, mustWeapon(t, tc.weapon), tc.only)
		if (reason == "") != (tc.want == "") || !strings.Contains(reason, tc.want) {
			t.Errorf("%s: %q", name, reason)
		}
	}
}

func TestWeaponStrikeReason(t *testing.T) {
	eighteen := newFeatureBuild(t, "barbarian18").sheet()
	seven := newFeatureBuild(t, "barbarian7").sheet()
	_, monk := mustMonk(t, 5, 14, MonkFixture{})
	_, tired := mustMonk(t, 5, 14, MonkFixture{FocusSpent: 5})
	_, novice := mustMonk(t, 4, 14, MonkFixture{})
	axe, staff := mustWeapon(t, "greataxe"), mustWeapon(t, "quarterstaff")
	for name, tc := range map[string]struct {
		sheet   *CharacterSheet
		weapon  Weapon
		options WeaponOptions
		ability string
		want    string
	}{
		"nothing chosen":         {monk, axe, WeaponOptions{}, "strength", ""},
		"reckless":               {seven, axe, WeaponOptions{Reckless: true}, "strength", ""},
		"a reckless Monk":        {monk, staff, WeaponOptions{Reckless: true}, "strength", "Reckless Attack"},
		"brutal":                 {eighteen, axe, WeaponOptions{Brutal: []string{BrutalForcefulBlow}}, "strength", ""},
		"brutal at level 7":      {seven, axe, WeaponOptions{Brutal: []string{BrutalForcefulBlow}}, "strength", "Brutal Strike"},
		"brutal with Dexterity":  {eighteen, axe, WeaponOptions{Brutal: []string{BrutalForcefulBlow}}, "dexterity", "uses Strength"},
		"two effects":            {eighteen, axe, WeaponOptions{Brutal: []string{BrutalForcefulBlow, BrutalStaggeringBlow}}, "strength", ""},
		"stun":                   {monk, staff, WeaponOptions{Stun: true}, "dexterity", ""},
		"stun with a greataxe":   {monk, axe, WeaponOptions{Stun: true}, "strength", "Monk weapon"},
		"stun without Focus":     {tired, staff, WeaponOptions{Stun: true}, "dexterity", "Focus"},
		"stun at level 4":        {novice, staff, WeaponOptions{Stun: true}, "dexterity", "Stunning Strike"},
		"a Barbarian can't stun": {eighteen, staff, WeaponOptions{Stun: true}, "strength", "Stunning Strike"},
	} {
		reason := WeaponStrikeReason(tc.sheet, tc.weapon, tc.options, tc.ability)
		if (reason == "") != (tc.want == "") || !strings.Contains(reason, tc.want) {
			t.Errorf("%s: %q", name, reason)
		}
	}
}

func TestUnarmedEntryCompletesTypedOptions(t *testing.T) {
	for options, want := range map[string]string{
		"": "damage", "damage": "damage", "knock-out": "damage+knock-out", "stun": "damage+stun",
		"grapple": "grapple", "martial-arts+dex+bonus": "martial-arts+dex+bonus",
		"headbutt": "", "damage+headbutt": "", "bonus+dex": "",
	} {
		if got, ok := UnarmedEntry(options); got != want || ok != (want != "") {
			t.Errorf("%q: %q %t, want %q", options, got, ok, want)
		}
	}
}
