package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

// The Sorcerer spell list (SRD 5.2.1 PDF pp. 67-69; adapted, see Attribution).
// It holds the 138 printed Sorcerer entries with their level, school and
// Ritual, Concentration and Material flags, and Phantasmal Force
// (phantasmalForceEntry). Membership is list metadata only: it grants no casting.

//go:embed testdata/sorcerer_spell_list.json
var sorcererSpellListJSON []byte

var sorcererSpells = sync.OnceValues(func() (map[string]WizardSpell, error) {
	var list []WizardSpell
	if err := json.Unmarshal(sorcererSpellListJSON, &list); err != nil {
		return nil, fmt.Errorf("decode Sorcerer spell list: %w", err)
	}
	byID := make(map[string]WizardSpell, len(list))
	for _, s := range list {
		if _, dup := byID[s.ID]; dup || s.ID == "" || s.Level < 0 || s.Level > 9 {
			return nil, fmt.Errorf("invalid Sorcerer spell list entry %q", s.ID)
		}
		byID[s.ID] = s
	}
	byID[phantasmalForceEntry.ID] = phantasmalForceEntry
	return byID, nil
})

// SorcererListSpell returns the Sorcerer entry for a spell ID. The
// entry has the Wizard list's columns except the casting time.
func SorcererListSpell(id string) (WizardSpell, bool) {
	byID, err := sorcererSpells()
	if err != nil {
		return WizardSpell{}, false
	}
	s, ok := byID[id]
	return s, ok
}

// SorcererSpellCount is the number of spells on the Sorcerer list.
func SorcererSpellCount() int {
	byID, _ := sorcererSpells()
	return len(byID)
}
