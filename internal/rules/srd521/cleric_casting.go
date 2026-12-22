package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

// Cleric casting (SRD 5.2.1 PDF pp. 36-40, 97 and 104-106; adapted, see
// Attribution): the isolated class feature Cleric casts cohort spells through
// the same preview and confirmation path as the spell cohort Cleric and the
// Druid, Paladin, Sorcerer and Wizard fixtures. The Cleric's spellcasting
// ability is Wisdom, so the spell attack bonus is the Proficiency Bonus plus
// the Wisdom modifier and the save DC is 8 plus both. Its slots are the full
// caster table in the class feature ledger. A Holy Symbol is its Spellcasting
// Focus: it replaces only a Material component with no price that the spell
// doesn't consume. The entitlement is `casting.spell_cohort` with
// ClericCastProfile beside the class feature fixture, naming the prepared
// spells; a Life Domain Cleric's domain spells are always prepared on top of
// them (cleric_life.go), outside the prepared count, and still Cleric spells.
const (
	ClericCastProfile = "cleric-cast-isolated-v1"

	// FeatureClericSpellcasting is the Spellcasting capability row.
	FeatureClericSpellcasting = "cleric-spellcasting"
)

//go:embed testdata/cleric_spell_list.json
var clericSpellListJSON []byte

// ClericSpellCounts is the number of printed entries of spell levels 0 to 9.
var ClericSpellCounts = [10]int{7, 15, 17, 19, 9, 13, 11, 8, 5, 5}

// clericPrepared is the Prepared Spells column of the Cleric table (PDF p. 36).
var clericPrepared = [20]int{4, 5, 6, 7, 9, 10, 11, 12, 14, 15, 16, 16, 17, 17, 18, 18, 19, 20, 21, 22}

// ClericSpell is one printed Cleric list entry. Membership is list metadata:
// it grants no casting by itself.
type ClericSpell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         int    `json:"level"`
	School        string `json:"school"`
	CastingTime   string `json:"casting_time"`
	Ritual        bool   `json:"ritual"`
	Concentration bool   `json:"concentration"`
	Material      bool   `json:"material"`
}

var clericSpells = sync.OnceValues(func() (map[string]ClericSpell, error) {
	var list []ClericSpell
	if err := json.Unmarshal(clericSpellListJSON, &list); err != nil {
		return nil, fmt.Errorf("decode Cleric spell list: %w", err)
	}
	byID := make(map[string]ClericSpell, len(list))
	var counts [10]int
	for _, s := range list {
		if _, dup := byID[s.ID]; dup || s.ID == "" || s.Name == "" || s.School == "" || s.Level < 0 || s.Level > 9 {
			return nil, fmt.Errorf("invalid Cleric spell list entry %q", s.ID)
		}
		counts[s.Level]++
		byID[s.ID] = s
	}
	if counts != ClericSpellCounts {
		return nil, fmt.Errorf("Cleric spell list has %v entries per level, want %v", counts, ClericSpellCounts)
	}
	return byID, nil
})

// ClericListSpell returns the printed Cleric entry for a spell ID. A spell the
// list does not name is not a member; an alias or a different source version
// is never matched.
func ClericListSpell(id string) (ClericSpell, bool) {
	byID, err := clericSpells()
	if err != nil {
		return ClericSpell{}, false
	}
	s, ok := byID[id]
	return s, ok
}

// ClericSpellList returns the printed Cleric list, ordered by level then ID.
// It is empty if the embedded list is invalid.
func ClericSpellList() []ClericSpell {
	byID, err := clericSpells()
	if err != nil {
		return nil
	}
	out := make([]ClericSpell, 0, len(byID))
	for _, s := range byID {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b ClericSpell) int {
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

// ClericCantrips is the Cantrips column of the Cleric table (PDF p. 36): 3,
// 4 from level 4 and 5 from level 10.
func ClericCantrips(level int) int {
	switch {
	case level >= 10:
		return 5
	case level >= 4:
		return 4
	}
	return 3
}

// ClericPreparedCount is the Prepared Spells column of the Cleric table for a
// class level.
func ClericPreparedCount(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return clericPrepared[level-1]
}

// validateClericFields rejects a saved Cleric field on any other class, and a
// replacement level or rest the Cleric can't have reached.
func validateClericFields(b *Build, level int) error {
	f := b.Features
	if b.Class != "cleric" {
		if f.SpellsPreparedRest != nil || f.ClericCantripReplacedAt != 0 || f.DivineInterventionSpent != 0 || f.DivineOrder != "" {
			return fmt.Errorf("invalid class feature fixture resources")
		}
		return nil
	}
	if f.DivineOrder != "" && f.DivineOrder != DivineOrderProtector && f.DivineOrder != DivineOrderThaumaturge {
		return fmt.Errorf("the Divine Order is Protector or Thaumaturge")
	}
	if f.ClericCantripReplacedAt < 0 || f.ClericCantripReplacedAt > level || (f.SpellsPreparedRest != nil && (f.LastLongRest == nil || *f.SpellsPreparedRest < 0 || *f.SpellsPreparedRest > *f.LastLongRest)) {
		return fmt.Errorf("invalid Cleric preparation record")
	}
	return nil
}

// isClericCaster reports a class feature Cleric with the cast entitlement.
func isClericCaster(b *Build) bool {
	return b != nil && b.Features != nil && b.Class == "cleric" && b.Casting != nil && b.Casting.SpellCohort != nil
}

// validateClericCasting checks the cast entitlement of a class feature Cleric
// of this level. The slots live in the feature ledger, so the entitlement
// holds none. The prepared spells are distinct cohort spells on the printed
// Cleric list within the table's Cantrips and Prepared Spells counts, a
// leveled one of a level the Cleric has slots for. A Life Domain spell
// neither counts against the table nor needs a place on the list. Sanctuary is
// prepared without being a cohort spell: it can be scribed, not cast.
func validateClericCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := *c
	other.SpellCohort, other.Concentration, other.Verbal, other.Somatic, other.Focus = nil, nil, false, false, false
	if !isClericCaster(b) || f.Profile != ClericCastProfile || !f.Entitled || f.Slots != [9]int{} || f.Bond != nil || other != (CastingBuild{}) {
		return fmt.Errorf("invalid Cleric cast entitlement")
	}
	slots := FullCasterSlots(level)
	domain := clericAlwaysPrepared(b, level)
	cantrips, leveled := 0, 0
	for i, id := range f.Spells {
		_, cohort := CohortSpellByID(id)
		listed, onList := ClericListSpell(id)
		if (!cohort && id != SanctuarySpell) || slices.Contains(f.Spells[:i], id) {
			return fmt.Errorf("invalid prepared Cleric spell %q", id)
		}
		if slices.Contains(domain, id) {
			continue
		}
		if !onList || (listed.Level > 0 && slots[listed.Level-1] == 0) {
			return fmt.Errorf("invalid prepared Cleric spell %q", id)
		}
		if listed.Level == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	if cantrips > ClericCantrips(level)+clericExtraCantrips(b) || leveled > ClericPreparedCount(level) {
		return fmt.Errorf("too many prepared Cleric spells")
	}
	if c.Concentration != nil && !validCohortConcentration(c.Concentration) {
		return fmt.Errorf("invalid saved concentration")
	}
	if !f.validWave3() {
		return fmt.Errorf("invalid saved spell effects")
	}
	return nil
}

// projectClericCasting adds the entitled Cleric's prepared spells to its class
// feature sheet: Wisdom as the casting ability, each prepared cohort spell and
// each Life Domain spell with the slot levels the Cleric has, their choices,
// and its saved concentration.
func projectClericCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validateClericCasting(b, level); err != nil {
		return err
	}
	sheet.Spellcasting = &Spellcasting{Ability: "wisdom", Modifier: sheet.Abilities["wisdom"].Modifier, Spells: []Spell{}}
	slots := FullCasterSlots(level)
	ids := slices.Concat(b.Casting.SpellCohort.Spells, clericAlwaysPrepared(b, level))
	for i, id := range ids {
		// The Life Domain prepares Bless even though its separately entitled
		// legacy effect owner is not available to class-feature Clerics.
		// Keep this visible preparation distinct from cast admission.
		if id == BlessSpell && slices.Contains(clericAlwaysPrepared(b, level), id) {
			spell := blessSpell(b.Casting)
			spell.Playable, spell.ComponentsAvailable, spell.SlotLevels = false, false, []int{}
			sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, spell)
			continue
		}
		if id == SanctuarySpell {
			sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: "Sanctuary (prepared for scribing; Edda does not play its effect yet)", Known: true, Prepared: true, Components: []string{"verbal", "somatic", "material (a shard of glass from a mirror)"}, SlotLevels: []int{}, SourceID: SourceID(id)})
			continue
		}
		spell, cohort := CohortSpellByID(id)
		if !cohort || slices.Contains(ids[:i], id) {
			continue
		}
		levels := []int{}
		for l := max(1, spell.Level); spell.Level > 0 && l <= 9; l++ {
			if slots[l-1] > 0 {
				levels = append(levels, l)
			}
		}
		if id == DispelMagicLow {
			if level != 5 {
				continue // The narrow isolated fixture does not grant later eligibility.
			}
			levels = slices.DeleteFunc(levels, func(slot int) bool { return slot != 3 })
		}
		components := []string{"verbal"}
		if spell.Somatic {
			components = append(components, "somatic")
		}
		if spell.MaterialText != "" {
			components = append(components, "material ("+spell.MaterialText+")")
		}
		choices := spell.Choices()
		if HasFeature(sheet, FeatureClericImprovedPotent) {
			choices = append(choices, ImprovedPotentChoices(id)...)
		}
		if divineInterventionSpell(b, level, spell) {
			choices = append(choices, SpellChoice{ID: CohortIntervention, Label: "Divine Intervention: cast with no slot or Material component, once until a Long Rest", Slotless: false})
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: true, Playable: true, Components: components, ComponentsAvailable: b.Casting.CohortComponents(spell) == "", SlotLevels: levels, SourceID: prefix + "spells/" + id, Choices: choices, ChoiceRequired: spell.ChoiceRequired()})
	}
	for i := range sheet.Capabilities {
		if c := &sheet.Capabilities[i]; c.ID == FeatureClericSpellcasting {
			c.Label, c.Playable = "Spellcasting (Wisdom; the entitled cohort spells are playable)", true
		}
	}
	sheet.Concentration = b.Casting.Concentration
	return nil
}
