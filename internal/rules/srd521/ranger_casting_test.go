package srd521

import (
	"strings"
	"testing"
)

func rangerCasterBuild(spells ...string) *Build {
	rest := 100
	return &Build{Class: "ranger", Abilities: map[string]int{"wisdom": 14},
		Features: &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, LastLongRest: &rest},
		Casting:  &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: RangerCastProfile, Entitled: true, Spells: spells}}}
}

// #984: the exact prepared count per level, with Hunter's Mark never counted
// or stored.
func TestRangerPreparedSpells(t *testing.T) {
	for level, want := range map[int]int{0: 0, 1: 2, 2: 3, 3: 4, 5: 6, 9: 9, 13: 11, 17: 14, 20: 15, 21: 0} {
		if got := RangerPreparedCount(level); got != want {
			t.Errorf("level %d: %d prepared, want %d", level, got, want)
		}
	}
	if err := validateRangerCasting(rangerCasterBuild(CureWoundsSpell, "goodberry"), 1); err != nil {
		t.Fatal(err)
	}
	for name, spells := range map[string][]string{
		"one too many":     {CureWoundsSpell, "goodberry", "fog-cloud"},
		"Hunter's Mark":    {HuntersMarkSpell},
		"repeated":         {CureWoundsSpell, CureWoundsSpell},
		"off the list":     {"bless"},
		"no slot yet":      {"pass-without-trace"},
		"cantrip, no feat": {"guidance"},
	} {
		if err := validateRangerCasting(rangerCasterBuild(spells...), 1); err == nil {
			t.Errorf("%s: %v accepted", name, spells)
		}
	}
	forged := rangerCasterBuild()
	after := 101
	forged.Casting.SpellCohort.PreparedRest = &after
	if err := validateRangerCasting(forged, 1); err == nil {
		t.Error("a replacement after the last Long Rest accepted")
	}
	for name, entry := range map[string]string{"no verb": "swap-spell", "same spell": "swap-spell/goodberry/goodberry", "other verb": "add-spell/goodberry/fog-cloud"} {
		_, _, err := ResolveRangerChoice(rangerCasterBuild("goodberry"), &CharacterSheet{Scope: "ranger-1-features-isolated-fixture"}, entry)
		if err == nil || (ComposedRangerEntry(entry) && !strings.Contains(err.Error(), "Ranger")) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSplitSuperiorPrey(t *testing.T) {
	for entry, want := range map[string][2]string{
		"starry-wisp+superior-abc": {"starry-wisp", "abc"},
		"starry-wisp":              {"starry-wisp", ""},
		"starry-wisp+superior-":    {"starry-wisp+superior-", ""},
		"a+superior-abc+grab":      {"a+superior-abc+grab", ""},
	} {
		if base, prey := SplitSuperiorPrey(entry); base != want[0] || prey != want[1] {
			t.Errorf("%q: %q %q", entry, base, prey)
		}
	}
	if c, ok := ParseUnarmedEntry(UnarmedDamage + "+superior-abc"); !ok || c.SuperiorPrey != "abc" {
		t.Errorf("damage: %v %+v", ok, c)
	}
	if _, ok := ParseUnarmedEntry(UnarmedGrapple + "+superior-abc"); ok {
		t.Error("a Grapple deals no damage")
	}
}

// A Spell Scroll makes these for a Ranger who has none of the spells prepared.
func TestRangerKeepsWhatAScrollMade(t *testing.T) {
	b := rangerCasterBuild(CureWoundsSpell)
	f := b.Casting.SpellCohort
	f.Alarms = []AlarmWard{{CastID: "a", Mode: AlarmAudible, SizeFeet: 20, Excluded: []string{}, StartedAt: 0, ExpiresAt: AlarmSeconds}}
	f.Flame = &FlameEffect{CastID: "b", ExpiresAt: ProduceFlameSeconds}
	f.Daylight = &DaylightEffect{CastID: "c", LocationID: "d", ExpiresAt: DaylightSeconds}
	if err := validateRangerCasting(b, 9); err != nil {
		t.Fatal(err)
	}
	f.Flame.ExpiresAt++
	if err := validateRangerCasting(b, 9); err == nil {
		t.Error("an impossible flame accepted")
	}
}
