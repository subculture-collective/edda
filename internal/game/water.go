package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
)

const WaterKey = "srd521_water"

// The owner adjudicates completed fills from a known finite potable source at
// the actor's current location. The skin began and ended empty; every measured
// fill was drunk in full. This deliberately does not invent stored water.
type WaterDeclaration struct {
	Pints     *int       `json:"pints"`
	Source    string     `json:"source,omitempty"`
	Available int        `json:"available_pints,omitempty"`
	Waterskin *uuid.UUID `json:"waterskin_id,omitempty"`
	Fills     []int      `json:"fills,omitempty"`
	Empty     *bool      `json:"empty_before_after,omitempty"`
}

func (d WaterDeclaration) Validate() error {
	if d.Pints == nil || *d.Pints < 0 || *d.Pints > 8 {
		return fmt.Errorf("Choose 0–8 actual pints for this Small/Medium daily fixture.")
	}
	if *d.Pints == 0 {
		if d.Source != "" || d.Available != 0 || d.Waterskin != nil || len(d.Fills) > 0 || d.Empty != nil {
			return fmt.Errorf("No water drunk has no fill or source.")
		}
		return nil
	}
	if strings.TrimSpace(d.Source) == "" || len(d.Source) > 100 || d.Available < *d.Pints || d.Available > 100000 || d.Waterskin == nil || *d.Waterskin == uuid.Nil || d.Empty == nil || !*d.Empty || len(d.Fills) < 1 || len(d.Fills) > 8 {
		return fmt.Errorf("Declare an actual potable source and its measured available pints; choose a known empty-before-and-after waterskin.")
	}
	total := 0
	for _, n := range d.Fills {
		if n < 1 || n > 4 {
			return fmt.Errorf("Each actual waterskin fill must be 1–4 pints.")
		}
		total += n
	}
	if total != *d.Pints {
		return fmt.Errorf("Every measured fill must be fully drunk, matching total pints.")
	}
	return nil
}

type WaterReceipt struct {
	Declaration     WaterDeclaration          `json:"declaration"`
	Location        uuid.UUID                 `json:"location_id"`
	WaterskinSource *uuid.UUID                `json:"waterskin_source,omitempty"`
	Exhaustion      *srd521.ExhaustionReceipt `json:"exhaustion,omitempty"`
	Unlocked        []string                  `json:"unlocked,omitempty"`
	Reason          string                    `json:"reason"`
}
type WaterHistory struct{ NutritionHistory }

func ReadWaterHistory(stats []byte) (*WaterHistory, error) {
	var props map[string]json.RawMessage
	if json.Unmarshal(stats, &props) != nil {
		return nil, fmt.Errorf("Unreadable water history.")
	}
	raw := props[WaterKey]
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var h WaterHistory
	if dec.Decode(&h) != nil || h.Actor == uuid.Nil || h.LastClosure == uuid.Nil || h.LastDay <= 0 || len(h.Days) == 0 {
		return nil, fmt.Errorf("Unreadable water history.")
	}
	first := h.Days[0].Receipt.Day
	for i, event := range h.Days {
		r := event.Receipt
		w := r.Water
		if event.Hash == "" || w == nil || w.Declaration.Validate() != nil || w.Location == uuid.Nil || (*w.Declaration.Pints > 0) != (w.WaterskinSource != nil) || r.Kind != "nutrition-day" || r.Closure == uuid.Nil || r.Day != first+i || r.TimeBefore/86400+1 != r.Day || r.TimeAfter != r.Day*86400 || r.TimeBefore >= r.TimeAfter {
			return nil, fmt.Errorf("Unreadable water day.")
		}
	}
	last := h.Days[len(h.Days)-1].Receipt
	if last.Day != h.LastDay || last.Closure != h.LastClosure {
		return nil, fmt.Errorf("Unreadable water boundary.")
	}
	return &h, nil
}
