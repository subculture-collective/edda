package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

// The Ranger spell list (SRD 5.2.1 PDF p. 60; adapted, see Attribution). It
// holds the 48 printed Ranger entries with their source level, school and
// Ritual, Concentration and Material flags, and the 11 Druid cantrips a Ranger
// who chose Druidic Warrior may prepare (PDF p. 59). Membership is list
// metadata only: it grants no casting, and a spell's header naming a class
// does not add it here. The four-class membership of the Cleric, Druid, Wizard
// and Sorcerer lists is a separate record.

//go:embed testdata/ranger_spell_list.json
var rangerSpellListJSON []byte

// RangerSpell is one printed Ranger list entry, or one Druid cantrip.
type RangerSpell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         int    `json:"level"`
	School        string `json:"school"`
	CastingTime   string `json:"casting_time"`
	Ritual        bool   `json:"ritual"`
	Concentration bool   `json:"concentration"`
	Material      bool   `json:"material"`
	// Page is the spell's description page.
	Page int `json:"page"`
}

type rangerLists struct {
	Ranger        []RangerSpell `json:"ranger"`
	DruidCantrips []RangerSpell `json:"druid_cantrips"`
}

var rangerSpells = sync.OnceValues(func() (rangerLists, error) {
	var lists rangerLists
	if err := json.Unmarshal(rangerSpellListJSON, &lists); err != nil {
		return rangerLists{}, fmt.Errorf("decode Ranger spell list: %w", err)
	}
	for _, group := range []struct {
		spells         []RangerSpell
		minLevel, last int
	}{{lists.Ranger, 1, 5}, {lists.DruidCantrips, 0, 0}} {
		seen := map[string]bool{}
		for _, s := range group.spells {
			if s.ID == "" || seen[s.ID] || s.Level < group.minLevel || s.Level > group.last {
				return rangerLists{}, fmt.Errorf("invalid Ranger spell list entry %q", s.ID)
			}
			seen[s.ID] = true
		}
	}
	return lists, nil
})

// RangerSpellList returns the printed Ranger list, ordered by level then ID.
func RangerSpellList() []RangerSpell {
	lists, err := rangerSpells()
	if err != nil {
		return nil
	}
	return slices.Clone(lists.Ranger)
}

// RangerListSpell returns the printed Ranger entry for a spell ID.
func RangerListSpell(id string) (RangerSpell, bool) {
	lists, err := rangerSpells()
	if err != nil {
		return RangerSpell{}, false
	}
	i := slices.IndexFunc(lists.Ranger, func(s RangerSpell) bool { return s.ID == id })
	if i < 0 {
		return RangerSpell{}, false
	}
	return lists.Ranger[i], true
}

// DruidicWarriorCantrips returns the Druid cantrips a Ranger of the Druidic
// Warrior Fighting Style may choose from.
func DruidicWarriorCantrips() []RangerSpell {
	lists, err := rangerSpells()
	if err != nil {
		return nil
	}
	return slices.Clone(lists.DruidCantrips)
}

// RangerSpellAccess says whether a Ranger may have the spell on a list: a
// printed Ranger entry, or a Druid cantrip when druidicWarrior names the
// Fighting Style. Any other spell, including one whose header names the Ranger
// but the printed list omits, is refused.
func RangerSpellAccess(id string, druidicWarrior bool) error {
	if _, ok := RangerListSpell(id); ok {
		return nil
	}
	if druidicWarrior && slices.ContainsFunc(DruidicWarriorCantrips(), func(s RangerSpell) bool { return s.ID == id }) {
		return nil
	}
	return fmt.Errorf("%q is not on the Ranger spell list", id)
}
