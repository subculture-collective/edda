package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

// Druid casting (SRD 5.2.1 PDF pp. 41-45, 97 and 104-106; adapted, see
// Attribution): the isolated class feature Druid casts cohort spells through
// the same preview and confirmation path as the Cleric, Sorcerer, Wizard and
// Paladin. The Druid's spellcasting ability is Wisdom, so the spell attack
// bonus is the Proficiency Bonus plus the Wisdom modifier and the save DC is 8
// plus both. Its slots are the full caster table in the class feature ledger.
// The Druidic Focus replaces only a Material component with no price that the
// spell doesn't consume, as every Spellcasting Focus does. The entitlement is
// `casting.spell_cohort` with DruidCastProfile beside the class feature
// fixture, naming the prepared spells; a Circle of the Land Druid's land
// spells are always prepared on top of them (druid_circle.go), outside the
// prepared count, and still Druid spells.
const (
	DruidCastProfile = "druid-cast-isolated-v1"

	// FeatureDruidSpellcasting is the Spellcasting capability row.
	FeatureDruidSpellcasting = "druid-spellcasting"
)

//go:embed testdata/druid_spell_list.json
var druidSpellListJSON []byte

// DruidSpellCounts is the number of printed entries of spell levels 0 to 9.
var DruidSpellCounts = [10]int{11, 18, 21, 13, 18, 15, 10, 6, 8, 4}

// druidPrepared is the Prepared Spells column of the Druid table (PDF p. 41).
var druidPrepared = [20]int{4, 5, 6, 7, 9, 10, 11, 12, 14, 15, 16, 16, 17, 17, 18, 18, 19, 20, 21, 22}

// DruidSpell is one printed Druid list entry. Membership is list metadata:
// it grants no casting by itself.
type DruidSpell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         int    `json:"level"`
	School        string `json:"school"`
	CastingTime   string `json:"casting_time"`
	Ritual        bool   `json:"ritual"`
	Concentration bool   `json:"concentration"`
	Material      bool   `json:"material"`
}

var druidSpells = sync.OnceValues(func() (map[string]DruidSpell, error) {
	var list []DruidSpell
	if err := json.Unmarshal(druidSpellListJSON, &list); err != nil {
		return nil, fmt.Errorf("decode Druid spell list: %w", err)
	}
	byID := make(map[string]DruidSpell, len(list))
	var counts [10]int
	for _, s := range list {
		if _, dup := byID[s.ID]; dup || s.ID == "" || s.Name == "" || s.School == "" || s.Level < 0 || s.Level > 9 {
			return nil, fmt.Errorf("invalid Druid spell list entry %q", s.ID)
		}
		counts[s.Level]++
		byID[s.ID] = s
	}
	if counts != DruidSpellCounts {
		return nil, fmt.Errorf("Druid spell list has %v entries per level, want %v", counts, DruidSpellCounts)
	}
	return byID, nil
})

// DruidListSpell returns the printed Druid entry for a spell ID. A spell the
// list does not name, such as a Circle of the Land spell that is not also a
// Druid spell, is not a member.
func DruidListSpell(id string) (DruidSpell, bool) {
	byID, err := druidSpells()
	if err != nil {
		return DruidSpell{}, false
	}
	s, ok := byID[id]
	return s, ok
}

// DruidSpellList returns the printed Druid list, ordered by level then ID. It
// is empty if the embedded list is invalid.
func DruidSpellList() []DruidSpell {
	byID, err := druidSpells()
	if err != nil {
		return nil
	}
	out := make([]DruidSpell, 0, len(byID))
	for _, s := range byID {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b DruidSpell) int {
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

// The Druid's Primal Order (PDF p. 42). A Magician prepares one more cantrip
// than the table gives, whatever the Druid level, and adds its Wisdom modifier,
// at least +1, to Intelligence (Arcana) and Intelligence (Nature) checks. A
// Warden's weapon and armor training is recorded and not played: the fixture
// wears no armor.
const (
	PrimalOrderMagician = "magician"
	PrimalOrderWarden   = "warden"

	magicianSource = prefix + "druid/primal-order/magician"
	wardenSource   = prefix + "druid/primal-order/warden"
)

// druidExtraCantrips is the extra Druid cantrip the build's Primal Order
// gives: one for a Magician, outside the table's Cantrips column.
func druidExtraCantrips(b *Build) int {
	if b != nil && b.Features != nil && b.Features.PrimalOrder == PrimalOrderMagician {
		return 1
	}
	return 0
}

// projectPrimalOrder lists the chosen Primal Order, and for a Magician adds
// the Wisdom modifier, at least +1, to its Intelligence (Arcana) and
// Intelligence (Nature) checks and to no others.
func projectPrimalOrder(sheet *CharacterSheet, f *FeatureFixture) {
	switch f.PrimalOrder {
	case PrimalOrderWarden:
		sheet.Capabilities = append(sheet.Capabilities, Capability{PrimalOrderWarden, "Warden (Primal Order: you can wear Medium armor; its martial weapon training is recorded, not played)", wardenSource, false})
	case PrimalOrderMagician:
		bonus := max(1, sheet.Abilities["wisdom"].Modifier.Value)
		for _, skill := range []string{"arcana", "nature"} {
			if value, ok := sheet.Skills[skill]; ok {
				sheet.Skills[skill] = derived(append(value.Derivation, Term{Label: "Magician (Wisdom modifier, at least +1)", Value: bonus, SourceID: magicianSource})...)
			}
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{PrimalOrderMagician, "Magician (Primal Order: one extra Druid cantrip; add your Wisdom modifier, at least +1, to Arcana and Nature checks)", magicianSource, true})
	}
}

// DruidCantrips is the Cantrips column of the Druid table (PDF p. 41).
func DruidCantrips(level int) int {
	switch {
	case level >= 10:
		return 4
	case level >= 4:
		return 3
	}
	return 2
}

// DruidPreparedCount is the Prepared Spells column of the Druid table for a
// class level.
func DruidPreparedCount(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return druidPrepared[level-1]
}

// isDruidCaster reports a class feature Druid with the cast entitlement.
func isDruidCaster(b *Build) bool {
	return b != nil && b.Features != nil && b.Class == "druid" && b.Casting != nil && b.Casting.SpellCohort != nil
}

// druidAlwaysPrepared is the Circle of the Land spells the Druid's chosen land
// gives at this level: always prepared, outside the prepared count.
func druidAlwaysPrepared(b *Build, level int) []string {
	if b == nil || b.Features == nil || b.Features.Subclass != CircleOfTheLand || b.Features.Land == "" {
		return nil
	}
	return CircleLandSpells(b.Features.Land, level)
}

// DruidicSource identifies the class's always-prepared grant, independently
// of any Circle spell or ordinary prepared choice.
const DruidicSource = prefix + "character/feature/druid/druidic"

func druidPreparedGrants(b *Build, level int) []string {
	circle := druidAlwaysPrepared(b, level)
	if !isDruidCaster(b) || level < 1 || level > 20 {
		return circle
	}
	return append(slices.Clone(circle), SpeakWithAnimalsSpell)
}

// validateDruidCasting checks the cast entitlement of a class feature Druid of
// this level. The slots live in the feature ledger, so the entitlement holds
// none. The prepared spells are distinct cohort spells on the printed Druid
// list within the table's Cantrips and Prepared Spells counts, a leveled one
// of a level the Druid has slots for. A Circle spell neither counts against
// the table nor needs a place on the list.
func validateDruidCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := *c
	other.SpellCohort, other.Concentration, other.Verbal, other.Somatic, other.Focus = nil, nil, false, false, false
	if !isDruidCaster(b) || f.Profile != DruidCastProfile || !f.Entitled || f.Slots != [9]int{} || f.Bond != nil || other != (CastingBuild{}) {
		return fmt.Errorf("invalid Druid cast entitlement")
	}
	slots := FullCasterSlots(level)
	always := druidPreparedGrants(b, level)
	cantrips, leveled := 0, 0
	for i, id := range f.Spells {
		_, cohort := CohortSpellByID(id)
		listed, onList := DruidListSpell(id)
		if !cohort || slices.Contains(f.Spells[:i], id) {
			return fmt.Errorf("invalid prepared Druid spell %q", id)
		}
		if slices.Contains(always, id) {
			continue
		}
		if !onList || (listed.Level > 0 && slots[listed.Level-1] == 0) {
			return fmt.Errorf("invalid prepared Druid spell %q", id)
		}
		if listed.Level == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	if cantrips > DruidCantrips(level)+druidExtraCantrips(b) || leveled > DruidPreparedCount(level) {
		return fmt.Errorf("too many prepared Druid spells")
	}
	if c.Concentration != nil && !validCohortConcentration(c.Concentration) {
		return fmt.Errorf("invalid saved concentration")
	}
	if !f.validWave3() {
		return fmt.Errorf("invalid saved spell effects")
	}
	return nil
}

// projectDruidCasting adds the entitled Druid's prepared spells to its class
// feature sheet: Wisdom as the casting ability, each prepared cohort spell and
// each Circle spell with the slot levels the Druid has, their choices, and its
// saved concentration.
func projectDruidCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validateDruidCasting(b, level); err != nil {
		return err
	}
	sheet.Spellcasting = &Spellcasting{Ability: "wisdom", Modifier: sheet.Abilities["wisdom"].Modifier, Spells: []Spell{}}
	slots := FullCasterSlots(level)
	ids := slices.Concat(b.Casting.SpellCohort.Spells, druidPreparedGrants(b, level))
	for i, id := range ids {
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
		components := verbalComponents(spell)
		if spell.Somatic {
			components = append(components, "somatic")
		}
		if spell.MaterialText != "" {
			components = append(components, "material ("+spell.MaterialText+")")
		}
		choices := spell.Choices()
		if naturalRecoverySpell(b, level, spell) {
			choices = append(choices, SpellChoice{ID: CohortNatural, Label: fmt.Sprintf("Natural Recovery: cast at level %d without a slot, once until a Long Rest", spell.Level)})
		}
		source := prefix + "spells/" + id
		if id == SpeakWithAnimalsSpell {
			source = DruidicSource
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: true, Playable: true, Components: components, ComponentsAvailable: b.Casting.CohortComponents(spell) == "", SlotLevels: levels, SourceID: source, Choices: choices, ChoiceRequired: spell.ChoiceRequired()})
	}
	if hasWildCompanion(b, level) && b.Features != nil {
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, wildCompanionSpell(b, level))
	}
	for i := range sheet.Capabilities {
		if c := &sheet.Capabilities[i]; c.ID == FeatureDruidSpellcasting {
			c.Label, c.Playable = "Spellcasting (Wisdom; the entitled cohort spells are playable)", true
		} else if c.ID == FeatureWildCompanion {
			c.Playable = true
		}
	}
	sheet.Concentration = b.Casting.Concentration
	return nil
}

// DruidLevel is the Druid's class level, or 0 for any other sheet.
func DruidLevel(sheet *CharacterSheet) int { return fixtureClassLevel(sheet, "druid") }
