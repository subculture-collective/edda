package srd521

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"slices"
)

const (
	DisguiseSelfSpell    = "disguise-self"
	DisguiseAudienceKey  = "srd521_disguise_audience"
	DisguiseRulingKey    = "srd521_disguise_ruling"
	DisguiseMarkKey      = "srd521_disguise_mark"
	DisguiseDiscernedKey = "srd521_disguise_discerned"
	DisguiseObserve      = "observe-disguise-self"
	DisguiseStudy        = "study-disguise-self"
	DisguiseTouch        = "touch-disguise-self"
	DisguiseSeconds      = 3600
)

// Body is a separately witnessed actual body, not derived from a description or illusion.
// This bounded source is for a known biped; unknown anatomy is unavailable.
type DisguiseBody struct {
	HeightInches int    `json:"height_inches"`
	Arrangement  string `json:"arrangement"`
}
type DisguiseGear struct {
	Item       uuid.UUID `json:"item_id"`
	Appearance string    `json:"appearance"`
}
type DisguiseRuling struct {
	Scene          uuid.UUID      `json:"scene"`
	Actual         DisguiseBody   `json:"actual_body"`
	Apparent       DisguiseBody   `json:"apparent_body"`
	Appearance     string         `json:"appearance"`
	Build          string         `json:"apparent_build"`
	Gear           []DisguiseGear `json:"gear"`
	Observers      []uuid.UUID    `json:"observers"`
	TouchObservers []uuid.UUID    `json:"touch_observers"`
}

func (d DisguiseRuling) Valid() bool {
	if d.Scene == uuid.Nil || d.Actual.Arrangement != "two-arms-two-legs" || d.Apparent.Arrangement != d.Actual.Arrangement || d.Actual.HeightInches < 24 || d.Actual.HeightInches > 96 || d.Apparent.HeightInches < 1 || d.Apparent.HeightInches-d.Actual.HeightInches > 12 || d.Actual.HeightInches-d.Apparent.HeightInches > 12 || !illusionText(d.Appearance) || !slices.Contains([]string{"same", "heavier", "lighter"}, d.Build) || len(d.Gear) > 16 || len(d.Observers) > 16 {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, g := range d.Gear {
		if g.Item == uuid.Nil || seen[g.Item] || !illusionText(g.Appearance) {
			return false
		}
		seen[g.Item] = true
	}
	seen = map[uuid.UUID]bool{}
	for _, id := range d.Observers {
		if id == uuid.Nil || seen[id] {
			return false
		}
		seen[id] = true
	}
	touched := map[uuid.UUID]bool{}
	for _, id := range d.TouchObservers {
		if !seen[id] || touched[id] {
			return false
		}
		touched[id] = true
	}
	return true
}

type DisguiseMark struct {
	Cast   uuid.UUID      `json:"cast_id"`
	Caster uuid.UUID      `json:"caster_id"`
	Start  int            `json:"start"`
	DC     int            `json:"dc"`
	Slot   int            `json:"slot"`
	Choice string         `json:"choice,omitempty"`
	Ruling DisguiseRuling `json:"ruling"`
}

func (m DisguiseMark) Live(now int) bool {
	return m.Cast != uuid.Nil && m.Caster != uuid.Nil && m.Start >= 0 && now >= m.Start && now-m.Start < DisguiseSeconds && m.DC >= 1 && m.DC <= 40 && m.Slot >= 1 && m.Slot <= 9 && (m.Choice == "" || m.Choice == CohortMaskOfManyFaces && m.Slot == 1) && m.Ruling.Valid()
}
func (m DisguiseMark) Digest() string {
	raw, _ := json.Marshal(m)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func IsDisguiseObservation(kind, entry string) bool {
	return kind == DisguiseObserve || kind == DisguiseTouch || kind == AbilityCheck && entry == DisguiseStudy
}

// DisguiseAudience updates only who can currently observe the body. It is
// tied to the original cast ID, not a new spell or a new bodily appearance.
type DisguiseAudience struct {
	Cast           uuid.UUID   `json:"cast_id"`
	Scene          uuid.UUID   `json:"scene"`
	Observers      []uuid.UUID `json:"observers"`
	TouchObservers []uuid.UUID `json:"touch_observers"`
}

func (a DisguiseAudience) Valid() bool {
	if a.Cast == uuid.Nil || a.Scene == uuid.Nil || len(a.Observers) > 16 {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range a.Observers {
		if id == uuid.Nil || seen[id] {
			return false
		}
		seen[id] = true
	}
	touched := map[uuid.UUID]bool{}
	for _, id := range a.TouchObservers {
		if !seen[id] || touched[id] {
			return false
		}
		touched[id] = true
	}
	return true
}
func (m DisguiseMark) InitialAudience() DisguiseAudience {
	return DisguiseAudience{Cast: m.Cast, Scene: m.Ruling.Scene, Observers: m.Ruling.Observers, TouchObservers: m.Ruling.TouchObservers}
}
