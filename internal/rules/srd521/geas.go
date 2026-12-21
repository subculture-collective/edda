package srd521

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Geas (SRD 5.2.1 p. 135). The isolated fixtures play the command, the Wisdom
// save, the Charmed condition and its duration. The 5d10 Psychic damage for
// acting against the command is not played: Edda never decides whether a
// creature obeys.
const (
	GeasSpell = "geas"
	// GeasKey holds a live Geas in a creature's properties.
	GeasKey          = "srd521_geas"
	GeasRangeFeet    = 60
	GeasCommandLimit = 200
	geasDay          = 86400
)

// GeasDuration is how long a Geas cast with a slot lasts, in seconds; 0 lasts
// until Remove Curse, Greater Restoration or Wish ends it.
func GeasDuration(slot int) (int, bool) {
	switch slot {
	case 5, 6:
		return 30 * geasDay, true
	case 7, 8:
		return 365 * geasDay, true
	case 9:
		return 0, true
	}
	return 0, false
}

// GeasCommandValid reports one short line of plain text.
func GeasCommandValid(command string) bool {
	return command != "" && utf8.ValidString(command) && utf8.RuneCountInString(command) <= GeasCommandLimit &&
		strings.TrimSpace(command) == command && !strings.ContainsFunc(command, unicode.IsControl)
}

// GeasEffect is one creature's Geas. ExpiresAt 0 has no end of its own.
type GeasEffect struct {
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	Command   string `json:"command"`
	SlotLevel int    `json:"slot_level"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// Live reports a well-formed Geas that still holds at now.
func (g GeasEffect) Live(now int) bool {
	seconds, ok := GeasDuration(g.SlotLevel)
	if !ok || g.CastID == "" || g.CasterID == "" || !GeasCommandValid(g.Command) || g.StartedAt < 0 || now < g.StartedAt {
		return false
	}
	if seconds == 0 {
		return g.ExpiresAt == 0
	}
	return g.ExpiresAt == g.StartedAt+seconds && now < g.ExpiresAt
}

// LiveGeas reads the Geas holding a creature at now from its properties.
func LiveGeas(properties []byte, now int) (GeasEffect, bool) {
	var stored struct {
		Geas *GeasEffect `json:"srd521_geas"`
	}
	if json.Unmarshal(properties, &stored) != nil || stored.Geas == nil || !stored.Geas.Live(now) {
		return GeasEffect{}, false
	}
	return *stored.Geas, true
}

// Charm is the Charmed condition a live Geas puts on its creature.
func (g GeasEffect) Charm() ConditionInstance {
	return ConditionInstance{ID: "geas:" + g.CastID, Condition: ConditionCharmed, Source: SourceID(GeasSpell), Creator: g.CasterID}
}

func init() {
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: GeasSpell, Label: "Geas", Level: 5, Casting: CastingMinute, RangeFeet: GeasRangeFeet})
}
