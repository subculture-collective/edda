package srd521

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Geas (SRD 5.2.1 p. 135). The isolated fixtures play the command, the Wisdom
// save, the Charmed condition, its duration and the 5d10 Psychic damage for
// acting directly against the command, at most once each campaign day. Edda
// never decides whether a creature obeys: the damage needs the GM's recorded
// declaration of one event.
const (
	GeasSpell = "geas"
	// GeasKey holds a live Geas in a creature's properties.
	GeasKey          = "srd521_geas"
	GeasRangeFeet    = 60
	GeasCommandLimit = 200
	geasDay          = 86400

	// GeasDisobeyed resolves one declared act against the command: no action,
	// slot or new cast.
	GeasDisobeyed = "disobeyed"
	// GeasViolationKey holds the declared act on the caster until it resolves.
	GeasViolationKey = "srd521_geas_violation"
	geasDamageDice   = 5
	geasDamageSides  = 10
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
	// PunishedAt is when the last act it took damage for happened.
	PunishedAt *int `json:"punished_at,omitempty"`
}

// PunishedOn reports a Geas that has dealt its damage on the campaign day of
// second.
func (g GeasEffect) PunishedOn(second int) bool {
	return g.PunishedAt != nil && *g.PunishedAt/geasDay == second/geasDay
}

// GeasViolation is one act the GM declared directly counter to the command of
// one cast. The server assigns its event ID and the second it happened.
type GeasViolation struct {
	EventID  uuid.UUID `json:"event_id"`
	CastID   uuid.UUID `json:"cast_id"`
	TargetID uuid.UUID `json:"target_id"`
	At       int       `json:"at"`
}

// GeasViolationReason says why v deals no damage under a live Geas g cast by
// caster, or "" when it does.
func GeasViolationReason(g GeasEffect, v GeasViolation, caster string) string {
	switch {
	case v.EventID == uuid.Nil || g.CastID != v.CastID.String() || g.CasterID != caster || v.At < g.StartedAt || (g.ExpiresAt != 0 && v.At >= g.ExpiresAt):
		return "That creature is not under this Geas."
	case g.PunishedOn(v.At):
		return "The Geas has already dealt its damage that day."
	}
	return ""
}

// RollGeasDamage rolls the 5d10 Psychic damage.
func RollGeasDamage(dice Dice) ([]int, int, error) {
	return RollCohortDice(geasDamageDice, geasDamageSides, dice)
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
