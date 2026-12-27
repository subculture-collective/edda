package srd521

import (
	"strings"
	"testing"
)

func TestRestEntryOrdersTheOptions(t *testing.T) {
	for _, tc := range []struct{ kind, options, want string }{
		{ShortRest, "", ""},
		{ShortRest, "dice=2", "hit-dice-2"},
		{ShortRest, "restore=4 dice=2", "hit-dice-2+restore-4"},
		{ShortRest, "natural-recovery=1,1 dice=3", "hit-dice-3+natural-recovery=1,1"},
		{ShortRest, "arcane-recovery=2 memorize=shield>sleep", "+memorize=shield>sleep+arcane-recovery=2"},
		{ShortRest, "hunter=horde-breaker resilience=fire", "+resilience=fire+hunter=horde-breaker"},
		{LongRest, "land=arid form=wolf>rat", "+form=wolf>rat+land=arid"},
		{LongRest, "weapon-mastery=Dagger>Light_Hammer resumed=1", "resumed-1+weapon-mastery=Dagger>Light Hammer"},
		{LongRest, "stopped-after=3", "stopped-after-3"},
	} {
		got, ok := RestEntry(tc.kind, strings.Fields(tc.options))
		if !ok || got != tc.want {
			t.Errorf("%s %q: %q %v, want %q", tc.kind, tc.options, got, ok, tc.want)
		}
	}
	for _, tc := range []struct{ kind, options string }{
		{LongRest, "dice=2"}, {ShortRest, "prepare=shield"}, {ShortRest, "dice=1 dice=2"}, {ShortRest, "dice="},
		{ShortRest, "dice"}, {ShortRest, "dice=1+restore=2"}, {"rest-dawn", ""}, {"rest-dawn", "dice=1"},
	} {
		if got, ok := RestEntry(tc.kind, strings.Fields(tc.options)); ok {
			t.Errorf("%s %q accepted as %q", tc.kind, tc.options, got)
		}
	}
	// What it writes is what the rests read.
	if entry, _ := RestEntry(ShortRest, []string{"dice=2", "arcane-recovery=1,1"}); entry != ShortRestArcaneRecoveryEntry("hit-dice-2", []int{1, 1}) {
		t.Errorf("Arcane Recovery entry %q", entry)
	}
}
