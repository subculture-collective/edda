package srd521

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"slices"
	"strings"
	"unicode"
)

const MinorIllusionSpell = "minor-illusion"
const MinorIllusionSource = prefix + "spells/minor-illusion"
const MinorIllusionSound = "sound"
const MinorIllusionStudy = "study-audible-sound"
const MinorIllusionRulingKey = "srd521_minor_illusion_ruling"
const MinorIllusionMarkKey = "srd521_minor_illusion_mark"
const MinorIllusionFaintKey = "srd521_minor_illusion_faint"
const MinorIllusionSeconds = 60

// A closed-world scene ruling identifies a point and explicitly authorized
// audible observers. No voice identification or sound damage is implied.
type MinorIllusionRuling struct {
	Scene     uuid.UUID   `json:"scene"`
	Point     string      `json:"point"`
	Sound     string      `json:"sound"`
	Volume    string      `json:"volume"`
	Distance  *int        `json:"distance_feet"`
	ClearPath *bool       `json:"clear_path"`
	Pattern   string      `json:"pattern"`
	Offsets   []int       `json:"offsets"`
	Observers []uuid.UUID `json:"observers"`
}

func illusionText(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && len([]rune(s)) <= 160 && !strings.ContainsFunc(s, unicode.IsControl)
}
func (d MinorIllusionRuling) Valid() bool {
	if d.Scene == uuid.Nil || !illusionText(d.Point) || !illusionText(d.Sound) || d.Distance == nil || *d.Distance < 0 || *d.Distance > 30 || d.ClearPath == nil || !*d.ClearPath || !slices.Contains([]string{"whisper", "quiet", "normal", "loud", "scream"}, d.Volume) || len(d.Observers) < 1 || len(d.Observers) > 16 {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, o := range d.Observers {
		if o == uuid.Nil || seen[o] {
			return false
		}
		seen[o] = true
	}
	switch d.Pattern {
	case "continuous":
		return len(d.Offsets) == 0
	case "discrete":
		if len(d.Offsets) < 1 || len(d.Offsets) > 60 {
			return false
		}
		prev := -1
		for _, v := range d.Offsets {
			if v <= prev || v >= MinorIllusionSeconds {
				return false
			}
			prev = v
		}
		return true
	}
	return false
}

type MinorIllusionMark struct {
	Cast   uuid.UUID           `json:"cast_id"`
	Caster uuid.UUID           `json:"caster_id"`
	Start  int                 `json:"started_at"`
	DC     int                 `json:"caster_dc"`
	Ruling MinorIllusionRuling `json:"ruling"`
}

func (m MinorIllusionMark) Live(now int) bool {
	return m.Cast != uuid.Nil && m.Caster != uuid.Nil && m.Start >= 0 && m.DC >= 1 && m.DC <= 30 && m.Ruling.Valid() && now >= m.Start && now-m.Start < MinorIllusionSeconds
}
func (m MinorIllusionMark) Audible(actor uuid.UUID, now int) bool {
	return m.Live(now) && actor != m.Caster && slices.Contains(m.Ruling.Observers, actor) && (m.Ruling.Pattern == "continuous" || slices.Contains(m.Ruling.Offsets, now-m.Start))
}

type MinorIllusionFaint struct {
	Action uuid.UUID `json:"action_id"`
	Cast   uuid.UUID `json:"cast_id"`
	End    int       `json:"expires_at"`
}

func (m MinorIllusionMark) Digest() string {
	raw, _ := json.Marshal(m)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

type MinorIllusionCastReceipt struct {
	Cast   uuid.UUID `json:"cast_id"`
	End    int       `json:"expires_at"`
	Digest string    `json:"digest"`
}
type MinorIllusionStudyReceipt struct {
	CheckReceipt
	Cast        uuid.UUID `json:"cast_id"`
	Discerned   bool      `json:"discerned"`
	OutcomeText string    `json:"outcome_text"`
}
