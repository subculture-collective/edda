package srd521

import (
	"strings"
	"testing"
)

// #878: Sacred Weapon adds the Charisma modifier, at least +1, to the attack
// rolls of one held Melee weapon, and nothing to its damage.
func TestSacredWeaponBonusIsTheCharismaModifierWithAMinimumOfOne(t *testing.T) {
	for charisma, want := range map[int]int{8: 1, 10: 1, 12: 1, 14: 2, 16: 3, 20: 5} {
		f := resourceBuild(t, "paladin", 3, charisma)
		if got := SacredWeaponAttackBonus(f.sheet()); got != want {
			t.Errorf("Charisma %d: +%d, want +%d", charisma, got, want)
		}
	}
}

func TestSacredWeaponAddsAnAttackTermAndNoDamage(t *testing.T) {
	f := resourceBuild(t, "paladin", 5, 16)
	sheet := f.sheet()
	longsword, ok := LookupWeapon("longsword")
	if !ok {
		t.Fatal("no longsword")
	}
	plain, err := ResolveWeaponAttack(sheet, longsword, 10, IncomingAttack{}, &attackDice{values: []int{14, 5}})
	if err != nil {
		t.Fatal(err)
	}
	imbued, err := ResolveWeaponAttack(sheet, longsword, 10, IncomingAttack{SacredWeapon: 3}, &attackDice{values: []int{14, 5}})
	if err != nil {
		t.Fatal(err)
	}
	if imbued.Modifier.Value != plain.Modifier.Value+3 || imbued.Total != plain.Total+3 || imbued.DamageModifier != plain.DamageModifier || imbued.Damage != plain.Damage {
		t.Fatalf("plain %+v imbued %+v", plain, imbued)
	}
	found := false
	for _, term := range imbued.Modifier.Derivation {
		found = found || (term.Label == "Sacred Weapon" && term.Value == 3)
	}
	if !found {
		t.Fatalf("no Sacred Weapon term: %+v", imbued.Modifier.Derivation)
	}
}

func TestSacredWeaponImbuesOnlyMeleeWeaponsAndEndsOnTime(t *testing.T) {
	for id, want := range map[string]bool{"longsword": true, "warhammer": true, "dagger": true, "shortbow": false, "longbow": false, "light-crossbow": false, "not-a-weapon": false} {
		if SacredWeaponImbuable(id) != want {
			t.Errorf("%s imbuable = %v, want %v", id, !want, want)
		}
	}
	effect := &SacredWeaponEffect{CastID: "c", CasterID: "p", StartedAt: 100, ExpiresAt: 100 + SacredWeaponSeconds}
	for _, c := range []struct {
		caster string
		now    int
		live   bool
	}{{"p", 100, true}, {"p", 699, true}, {"p", 700, false}, {"p", 99, false}, {"other", 200, false}} {
		if effect.Live(c.caster, c.now) != c.live {
			t.Errorf("caster %s at %d: live = %v", c.caster, c.now, !c.live)
		}
	}
	// Eleven minutes, or a different duration, is never a live imbuement.
	if (&SacredWeaponEffect{CastID: "c", CasterID: "p", StartedAt: 0, ExpiresAt: 660}).Live("p", 10) || (*SacredWeaponEffect)(nil).Live("p", 0) {
		t.Error("a malformed imbuement was live")
	}
	if DecodeSacredWeapon([]byte(`{"srd521_sacred_weapon":`)) != nil || DecodeSacredWeapon([]byte(`{}`)) != nil {
		t.Error("an unreadable record decoded")
	}
	if !strings.Contains(SacredWeaponLightText(), "20-foot") || !strings.Contains(SacredWeaponLightText(), "Dim Light for 20 feet") {
		t.Errorf("light: %s", SacredWeaponLightText())
	}
}

func TestSacredWeaponEntriesAndOptions(t *testing.T) {
	if item, ok := SacredWeaponItem(SacredWeaponEntry("abc")); !ok || item != "abc" {
		t.Errorf("entry: %q %v", item, ok)
	}
	for _, bad := range []string{"sacred-weapon", "sacred-weapon:", "sacred-weapon:a:b", "divine-sense:abc"} {
		if _, ok := SacredWeaponItem(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
	if ChannelEntryClass(SacredWeaponEntry("abc")) != "paladin" {
		t.Error("class")
	}
	if ChannelBonusAction(SacredWeaponEntry("abc")) {
		t.Error("Sacred Weapon is not a Bonus Action")
	}
	if _, o, ok := ParseWeaponEntry("item+" + SacredRadiantOption); !ok || !o.Sacred {
		t.Errorf("option: %+v %v", o, ok)
	}
	if _, _, ok := ParseWeaponEntry("item+" + SacredRadiantOption + "+" + SacredRadiantOption); ok {
		t.Error("a repeated option parsed")
	}
	// Only the Oath of Devotion plays it, and only with a Melee weapon named.
	f := resourceBuild(t, "paladin", 3, 16)
	if reason := ChannelUnavailableReason(f.sheet(), SacredWeaponEntry("abc")); !strings.Contains(reason, "Oath of Devotion") {
		t.Errorf("no oath: %q", reason)
	}
	f.build.Features.Subclass = OathOfDevotion
	if reason := ChannelUnavailableReason(f.sheet(), SacredWeaponEntry("abc")); reason != "" {
		t.Errorf("with oath: %q", reason)
	}
	if reason := ChannelUnavailableReason(f.sheet(), "sacred-weapon"); !strings.Contains(reason, "Choose") {
		t.Errorf("no item: %q", reason)
	}
}
