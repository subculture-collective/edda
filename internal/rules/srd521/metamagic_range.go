package srd521

import (
	"embed"
	"encoding/json"
	"io/fs"
	"strings"
	"sync"
)

// Read the versioned source records, rather than treating a runtime reach of
// five feet as Touch. Several Self spells give a later attack a reach of five.
//
//go:embed testdata/spells_*.json
var metamagicRangeSources embed.FS

var metamagicSourceRanges = sync.OnceValue(func() map[string]SpellRange {
	ranges := map[string]SpellRange{}
	paths, err := fs.Glob(metamagicRangeSources, "testdata/spells_*.json")
	if err != nil {
		return nil
	}
	for _, path := range paths {
		body, err := metamagicRangeSources.ReadFile(path)
		if err != nil {
			return nil
		}
		var source struct {
			Records []struct {
				ID    string     `json:"id"`
				Range SpellRange `json:"range"`
			} `json:"records"`
		}
		if json.Unmarshal(body, &source) != nil {
			return nil
		}
		for _, record := range source.Records {
			id, ok := strings.CutPrefix(record.ID, prefix+"spells/")
			if !ok {
				continue
			}
			if previous, exists := ranges[id]; exists && previous != record.Range {
				return nil
			}
			ranges[id] = record.Range
		}
	}
	return ranges
})

// DistantSpellRange modifies the range of the cast itself. It does not
// enlarge an area, movement allowance, follow-up, or a Self spell's reach.
func DistantSpellRange(spell CohortSpell, feet int) (int, bool) {
	source := metamagicSourceRanges()[spell.ID]
	switch source.Kind {
	case "touch":
		return DistantRange(feet, true), true
	case "feet":
		return DistantRange(feet, false), source.Feet >= 5 && feet >= 5
	default:
		return feet, false
	}
}

func DistantRange(rangeFeet int, touch bool) int {
	if touch {
		return 30
	}
	if rangeFeet < 5 {
		return rangeFeet
	}
	return 2 * rangeFeet
}
