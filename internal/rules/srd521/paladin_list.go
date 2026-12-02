package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

// The Paladin spell list (SRD 5.2.1 PDF pp. 55-56; adapted, see Attribution).
// It holds the 38 printed Paladin entries, 13, 11, 6, 4 and 4 of levels 1 to
// 5, with their source level, school and Ritual, Concentration and Material
// flags. Membership is list metadata only: it grants no casting, and no
// production access. The Cleric's cantrips Blessed Warrior grants and the
// Devotion subclass's always-prepared spells are separate feature exceptions,
// not list members, and the four-class #503 list is unchanged.

//go:embed testdata/paladin_spell_list.json
var paladinSpellListJSON []byte

// PaladinSpellCounts is the number of printed entries of spell levels 1 to 5.
var PaladinSpellCounts = [5]int{13, 11, 6, 4, 4}

// PaladinSpell is one printed Paladin list entry.
type PaladinSpell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         int    `json:"level"`
	School        string `json:"school"`
	CastingTime   string `json:"casting_time"`
	Ritual        bool   `json:"ritual"`
	Concentration bool   `json:"concentration"`
	Material      bool   `json:"material"`
}

var paladinSpells = sync.OnceValues(func() (map[string]PaladinSpell, error) {
	var list []PaladinSpell
	if err := json.Unmarshal(paladinSpellListJSON, &list); err != nil {
		return nil, fmt.Errorf("decode Paladin spell list: %w", err)
	}
	byID := make(map[string]PaladinSpell, len(list))
	var counts [5]int
	for _, s := range list {
		if _, dup := byID[s.ID]; dup || s.ID == "" || s.Name == "" || s.School == "" || s.Level < 1 || s.Level > 5 {
			return nil, fmt.Errorf("invalid Paladin spell list entry %q", s.ID)
		}
		counts[s.Level-1]++
		byID[s.ID] = s
	}
	if counts != PaladinSpellCounts {
		return nil, fmt.Errorf("Paladin spell list has %v entries per level, want %v", counts, PaladinSpellCounts)
	}
	return byID, nil
})

// PaladinSpellList returns the printed Paladin list, ordered by level then ID.
// It is empty if the embedded list is invalid.
func PaladinSpellList() []PaladinSpell {
	byID, err := paladinSpells()
	if err != nil {
		return nil
	}
	out := make([]PaladinSpell, 0, len(byID))
	for _, s := range byID {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b PaladinSpell) int {
		if a.Level != b.Level {
			return a.Level - b.Level
		}
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		}
		return 0
	})
	return out
}

// PaladinListSpell returns the printed Paladin entry for a spell ID. A spell
// the list does not name, such as the Cleric's Sacred Flame, is not a member.
func PaladinListSpell(id string) (PaladinSpell, bool) {
	byID, err := paladinSpells()
	if err != nil {
		return PaladinSpell{}, false
	}
	s, ok := byID[id]
	return s, ok
}
