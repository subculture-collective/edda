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
const MinorIllusionImage = "image"
const MinorIllusionImageStudy = "study-visible-object"
const MinorIllusionTouch = "interact-visible-object"
const MinorIllusionStudy = "study-audible-sound"
const MinorIllusionRulingKey = "srd521_minor_illusion_ruling"
const MinorIllusionMarkKey = "srd521_minor_illusion_mark"
const MinorIllusionFaintKey = "srd521_minor_illusion_faint"
const MinorIllusionSeconds = 60

// A closed-world scene ruling identifies a point and explicitly authorized
// audible observers. No voice identification or sound damage is implied.
type MinorIllusionRuling struct {
	Scene     uuid.UUID                 `json:"scene"`
	Point     string                    `json:"point"`
	Sound     string                    `json:"sound"`
	Volume    string                    `json:"volume"`
	Distance  *int                      `json:"distance_feet"`
	ClearPath *bool                     `json:"clear_path"`
	Pattern   string                    `json:"pattern"`
	Offsets   []int                     `json:"offsets"`
	Observers []uuid.UUID               `json:"observers"`
	Image     *MinorIllusionImageRuling `json:"image,omitempty"`
}

// Image is a static inert object, bounded by an explicit rectangular extent.
type MinorIllusionImageRuling struct {
	Object         string      `json:"object"`
	Dimensions     []int       `json:"dimensions_feet"`
	TouchObservers []uuid.UUID `json:"touch_observers"`
}

func (d MinorIllusionRuling) Mode() string {
	if d.Image != nil {
		return MinorIllusionImage
	}
	return MinorIllusionSound
}
func (d MinorIllusionRuling) ValidImage() bool {
	i := d.Image
	if i == nil || d.Sound != "" || d.Volume != "" || d.Pattern != "" || len(d.Offsets) != 0 || !slices.Contains([]string{"chest", "chair", "crate", "barrel", "table", "statue", "book", "boulder", "door", "box"}, i.Object) || len(i.Dimensions) != 3 {
		return false
	}
	for _, v := range i.Dimensions {
		if v < 1 || v > 5 {
			return false
		}
	}
	seen := map[uuid.UUID]bool{}
	for _, v := range i.TouchObservers {
		if !slices.Contains(d.Observers, v) || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
func illusionText(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && len([]rune(s)) <= 160 && !strings.ContainsFunc(s, unicode.IsControl)
}
func (d MinorIllusionRuling) Valid() bool {
	if d.Scene == uuid.Nil || !illusionText(d.Point) || d.Distance == nil || *d.Distance < 0 || *d.Distance > 30 || d.ClearPath == nil || !*d.ClearPath || len(d.Observers) < 1 || len(d.Observers) > 16 {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, o := range d.Observers {
		if o == uuid.Nil || seen[o] {
			return false
		}
		seen[o] = true
	}
	if d.Image != nil {
		return d.ValidImage()
	}
	if !illusionText(d.Sound) || !slices.Contains([]string{"whisper", "quiet", "normal", "loud", "scream"}, d.Volume) {
		return false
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
	return m.Ruling.Mode() == MinorIllusionSound && m.Live(now) && actor != m.Caster && slices.Contains(m.Ruling.Observers, actor) && (m.Ruling.Pattern == "continuous" || slices.Contains(m.Ruling.Offsets, now-m.Start))
}

func (m MinorIllusionMark) Visible(actor uuid.UUID, now int) bool {
	return m.Ruling.Mode() == MinorIllusionImage && m.Live(now) && actor != m.Caster && slices.Contains(m.Ruling.Observers, actor)
}
func (m MinorIllusionMark) Touchable(actor uuid.UUID, now int) bool {
	return m.Visible(actor, now) && slices.Contains(m.Ruling.Image.TouchObservers, actor)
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

type MinorIllusionInteractionReceipt struct {
	Cast        uuid.UUID `json:"cast_id"`
	Discerned   bool      `json:"discerned"`
	OutcomeText string    `json:"outcome_text"`
}
