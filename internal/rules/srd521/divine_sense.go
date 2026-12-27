package srd521

import (
	"fmt"
	"slices"
)

// Divine Sense, a Paladin's level 3 Channel Divinity option (SRD 5.2.1 PDF p. 55; adapted,
// see Attribution). As a Bonus Action the Paladin opens its awareness for 10 minutes, or
// until it is Incapacitated: it knows where every Celestial, Fiend and Undead within 60 feet
// is and which of them it is, and it detects any place or object there that has been
// consecrated or desecrated, as with Hallow. Looking again while it lasts costs nothing.
const (
	DivineSenseSeconds = 600
	// DivineSenseLook is the entry that looks again while the sense lasts.
	DivineSenseLook = ChannelDivineSense + ":look"

	divineSenseActive = "divine-sense-active"
)

// DivineSenseUntil is the campaign second at which a live Divine Sense ends.
func DivineSenseUntil(b *Build, now int) (int, bool) {
	if b == nil || b.Features == nil || b.Features.DivineSenseUntil == nil || *b.Features.DivineSenseUntil <= now {
		return 0, false
	}
	return *b.Features.DivineSenseUntil, true
}

// OpenDivineSense starts the 10 minutes, for the use that the caller spends.
func OpenDivineSense(b *Build, now int) {
	until := now + DivineSenseSeconds
	b.Features.DivineSenseUntil = &until
}

// validateDivineSense rejects saved state that only a Paladin of level 3 can have.
func validateDivineSense(class string, level int, f *FeatureFixture) error {
	if f.DivineSenseUntil != nil && (class != "paladin" || level < DivineSenseLevel) {
		return fmt.Errorf("Divine Sense needs a Paladin of level %d", DivineSenseLevel)
	}
	return nil
}

// ProjectDivineSense lists a live Divine Sense on the sheet.
func ProjectDivineSense(sheet *CharacterSheet, b *Build, now int) {
	if until, live := DivineSenseUntil(b, now); live && IsPaladinFixture(sheet) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{divineSenseActive, "Divine Sense, " + TimeLeft(until-now) + " left: look again at no cost", divineSenseSource, false})
	}
}

// SensesDivinely says that the sheet lists a live Divine Sense.
func SensesDivinely(sheet *CharacterSheet) bool {
	return slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == divineSenseActive })
}
