package srd521

import (
	"strings"
	"testing"
)

// A spell that an item casts in its own way lasts as long and is of the level that the
// spell's record says, unless its text differs. What an item does without a spell says so.
func TestToldItems(t *testing.T) {
	records := spellRecords(t, func(id string) bool { return true })
	cast := map[string]bool{}
	for id, item := range spellItems {
		if item.wild != nil {
			cast[id] = true // What came out of the hat instead of a spell.
		}
		for _, s := range item.spells {
			cast[s.id] = true
		}
	}
	for id := range toldItems {
		s, ok := told(id)
		if !ok || !cast[id] || !IsToldSpell(id) || s.Effect == "" || s.Concentration != 0 && id != LightningSpheresID || !s.NoVerbal {
			t.Errorf("%s: %+v", id, s)
		}
		if IsStorySpell(id) {
			t.Errorf("%s is a story spell already", id)
		}
		spell := itemCasts(id)
		if spell == id {
			if !IsItemPower(id) || toldItems[id].gives == "" && spellItems[powerItem(id)].power == "" || !strings.HasPrefix(powerItem(id), strings.TrimPrefix(SourceID(id), prefix+"magic-items/")) {
				t.Errorf("%s: power %v, gives %q, source %q", id, IsItemPower(id), toldItems[id].gives, SourceID(id))
			}
			continue
		}
		r := records[spell]
		if IsItemPower(id) || SourceID(id) != SourceID(spell) || s.Level != r.Level || s.Span("", s.Level, false) != r.DurationSeconds {
			t.Errorf("%s: power %v, source %q, level %d and %d seconds; %s has %d and %d", id, IsItemPower(id), SourceID(id), s.Level, s.Span("", s.Level, false), spell, r.Level, r.DurationSeconds)
		}
	}
}

// Detect Thoughts and Suggestion through the sensor need the live Scrying.
func TestToldItemNeeds(t *testing.T) {
	for id, needs := range map[string]string{SensorThoughts: ScryingSpell, SensorSuggestion: ScryingSpell, StoneSending: "", WandOfSecretsID: ""} {
		s, _ := told(id)
		if why := s.Unmet(func(string) bool { return false }); (why != "") != (needs != "") || needs != "" && !strings.Contains(why, "Scrying") {
			t.Errorf("%s without it: %q", id, why)
		}
		if why := s.Unmet(func(spell string) bool { return spell == needs }); why != "" {
			t.Errorf("%s with it: %q", id, why)
		}
	}
}

// The later uses of an item's power are entries of its own; nobody else's spell has them.
func TestToldItemEntries(t *testing.T) {
	for entry, want := range map[string]bool{
		SensorThoughts + ":" + CohortProbeThoughts: true, SensorThoughts + ":" + CohortReadThoughtsAgain: true,
		WandOfEnemyDetectionID + ":" + CohortSense: true, WandOfSecretsID + ":" + CohortSense: false, SensorSuggestion + ":" + CohortProbeThoughts: false,
	} {
		if _, _, ok := ParseCohortEntry(entry); ok != want {
			t.Errorf("%s: %v", entry, ok)
		}
	}
}
