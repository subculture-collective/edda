package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

// The Wizard spell list (SRD 5.2.1 PDF pp. 79-82; adapted, see Attribution).
// It holds the 217 printed Wizard entries with their source level, school and
// Ritual, Concentration and Material flags. Membership is list metadata only:
// it grants no casting, and a spell's header listing a class does not add it
// here (Phantasmal Force's header names the Wizard, the printed list does not).

//go:embed testdata/wizard_spell_list.json
var wizardSpellListJSON []byte

// WizardSpell is one printed Wizard list entry.
type WizardSpell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         int    `json:"level"`
	School        string `json:"school"`
	CastingTime   string `json:"casting_time"`
	Ritual        bool   `json:"ritual"`
	Concentration bool   `json:"concentration"`
	Material      bool   `json:"material"`
	Page          int    `json:"page"`
}

var wizardSpells = sync.OnceValues(func() (map[string]WizardSpell, error) {
	var list []WizardSpell
	if err := json.Unmarshal(wizardSpellListJSON, &list); err != nil {
		return nil, fmt.Errorf("decode Wizard spell list: %w", err)
	}
	byID := make(map[string]WizardSpell, len(list))
	for _, s := range list {
		if _, dup := byID[s.ID]; dup || s.ID == "" || s.Level < 0 || s.Level > 9 {
			return nil, fmt.Errorf("invalid Wizard spell list entry %q", s.ID)
		}
		byID[s.ID] = s
	}
	return byID, nil
})

// WizardSpellList returns the printed Wizard list, ordered by level then ID.
func WizardSpellList() []WizardSpell {
	byID, err := wizardSpells()
	if err != nil {
		return nil
	}
	out := make([]WizardSpell, 0, len(byID))
	for _, s := range byID {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b WizardSpell) int {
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

// WizardListSpell returns the printed Wizard entry for a spell ID.
func WizardListSpell(id string) (WizardSpell, bool) {
	byID, err := wizardSpells()
	if err != nil {
		return WizardSpell{}, false
	}
	s, ok := byID[id]
	return s, ok
}
