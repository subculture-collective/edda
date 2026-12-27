package srd521

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestDivineSenseLastsTenMinutes(t *testing.T) {
	f := paladinBuild(t, 3, 16)
	if _, live := DivineSenseUntil(&f.build, 100); live || SensesDivinely(f.sheet()) {
		t.Fatal("open before it is used")
	}
	OpenDivineSense(&f.build, 100)
	if until, live := DivineSenseUntil(&f.build, 699); !live || until != 700 {
		t.Fatalf("until %d, live %v", until, live)
	}
	if _, live := DivineSenseUntil(&f.build, 700); live {
		t.Fatal("lasts longer than 10 minutes")
	}
	for now, want := range map[int]bool{100: true, 700: false} {
		sheet := f.sheet()
		if ProjectDivineSense(sheet, &f.build, now); SensesDivinely(sheet) != want {
			t.Errorf("second %d: shown %v", now, !want)
		}
	}
	// Only a Paladin of level 3 can have it saved.
	until := 700
	for class, level := range map[string]int{"fighter": 5, "paladin": 2} {
		if validateDivineSense(class, level, &FeatureFixture{DivineSenseUntil: &until}) == nil {
			t.Errorf("a level %d %s has a live Divine Sense", level, class)
		}
	}
	if err := validateDivineSense("paladin", 3, &FeatureFixture{DivineSenseUntil: &until}); err != nil {
		t.Error(err)
	}
}

// Looking again and ending a Sacred Weapon spend no use and need none left; what presents a
// Holy Symbol or a weapon says so.
func TestChannelEntriesWithoutAUse(t *testing.T) {
	f := paladinBuild(t, 9, 16)
	f.build.Features.Subclass = OathOfDevotion
	f.build.Features.ChannelDivinitySpent = 2
	sheet := f.sheet()
	if ChannelDivinityLeft(sheet) != 0 {
		t.Fatalf("%d uses left", ChannelDivinityLeft(sheet))
	}
	imbue := ChannelSacredWeapon + ":" + uuid.NewString()
	for entry, free := range map[string]bool{DivineSenseLook: true, SacredWeaponEnd: true, ChannelDivineSense: false, imbue: false, ChannelAbjureFoes: false} {
		if reason := ChannelUnavailableReason(sheet, entry); (reason == "") != free || ChannelFree(entry) != free {
			t.Errorf("%s: free %v, %q", entry, ChannelFree(entry), reason)
		}
	}
	f.build.Features.ChannelDivinitySpent = 0
	if reason := ChannelUnavailableReason(f.sheet(), "divine-sense:listen"); !strings.Contains(reason, "divine-sense:look") {
		t.Errorf("an unknown entry: %q", reason)
	}
	for entry, want := range map[string][2]bool{
		ChannelTurnUndead: {true, false}, ChannelDivineSpark + ":" + SparkHeal: {true, false}, ChannelPreserve: {true, false},
		ChannelAbjureFoes: {true, true}, ChannelDivineSense: {}, DivineSenseLook: {}, imbue: {}, SacredWeaponEnd: {},
	} {
		if symbol, weapon := PresentsSymbol(entry); symbol != want[0] || weapon != want[1] {
			t.Errorf("%s presents a symbol %v, or a weapon %v", entry, symbol, weapon)
		}
	}
}

// A creature at 0 Hit Points is Bloodied: Preserve Life reaches the dying.
func TestTheDyingAreBloodied(t *testing.T) {
	for hp, want := range map[int]bool{0: true, 10: true, 11: false} {
		if BloodiedAtOrBelowHalf(hp, 20) != want {
			t.Errorf("%d of 20 Hit Points: Bloodied %v", hp, !want)
		}
	}
}
