package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

// Bard casting (SRD 5.2.1 PDF pp. 31-33, 35, 97 and 104-106; adapted, see
// Attribution): the isolated class feature Bard casts cohort spells through
// the same preview and confirmation path as the Cleric, Druid, Paladin,
// Sorcerer and Wizard fixtures. The Bard's spellcasting ability is Charisma, so
// the spell attack bonus is the Proficiency Bonus plus the Charisma modifier
// and the save DC is 8 plus both. Its slots are the full caster table in the
// class feature ledger. A Musical Instrument is its Spellcasting Focus: it
// replaces only a Material component with no price that the spell doesn't
// consume. The entitlement is `casting.spell_cohort` with BardCastProfile
// beside the class feature fixture, naming the prepared spells. Any prepared
// spell with the Ritual tag can be cast as a Ritual; the Bard has no free casts
// of its own.
//
// Three features add spells beyond the printed Bard list, all of them still
// Bard spells for the Bard: Magical Secrets (level 10, new prepared spells and
// replacements from the Bard, Cleric, Druid and Wizard lists), the College of
// Lore's Magical Discoveries (level 6, two always-prepared Cleric, Druid or
// Wizard spells) and Words of Creation (level 20, Power Word Heal and Power
// Word Kill always prepared).
const (
	BardCastProfile = "bard-cast-isolated-v1"

	// FeatureBardSpellcasting is the Spellcasting capability row.
	FeatureBardSpellcasting = "bard-spellcasting"
	// FeatureMagicalSecrets is the level 10 row; FeatureMagicalDiscoveries is
	// the College of Lore's level 6 row.
	FeatureMagicalSecrets     = "magical-secrets"
	FeatureMagicalDiscoveries = "magical-discoveries"

	// MagicalSecretsLevel and MagicalDiscoveriesLevel are the levels that
	// open spells from other classes' lists.
	MagicalSecretsLevel     = 10
	MagicalDiscoveriesLevel = 6
	// MagicalDiscoveriesCount is how many spells Magical Discoveries gives.
	MagicalDiscoveriesCount = 2

	magicalSecretsSource     = prefix + "bard/magical-secrets"
	magicalDiscoveriesSource = prefix + "bard/college-of-lore/magical-discoveries"
)

//go:embed testdata/bard_spell_list.json
var bardSpellListJSON []byte

// BardSpellCounts is the number of printed entries of spell levels 0 to 9.
var BardSpellCounts = [10]int{10, 23, 22, 17, 10, 17, 8, 11, 6, 5}

// bardPrepared is the Prepared Spells column of the Bard table (PDF p. 31).
var bardPrepared = [20]int{4, 5, 6, 7, 9, 10, 11, 12, 14, 15, 16, 16, 17, 17, 18, 18, 19, 20, 21, 22}

// BardSpell is one printed Bard list entry. Membership is list metadata: it
// grants no casting by itself. The pinned spell records of Phantasmal Force
// name the Bard in their header, but the printed list does not, so it is not a
// member; the printed list governs.
type BardSpell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         int    `json:"level"`
	School        string `json:"school"`
	CastingTime   string `json:"casting_time"`
	Ritual        bool   `json:"ritual"`
	Concentration bool   `json:"concentration"`
	// Material is the printed Special column's M: a specific Material
	// component.
	Material bool `json:"material"`
}

var bardSpells = sync.OnceValues(func() (map[string]BardSpell, error) {
	var list []BardSpell
	if err := json.Unmarshal(bardSpellListJSON, &list); err != nil {
		return nil, fmt.Errorf("decode Bard spell list: %w", err)
	}
	byID := make(map[string]BardSpell, len(list))
	var counts [10]int
	for _, s := range list {
		if _, dup := byID[s.ID]; dup || s.ID == "" || s.Name == "" || s.School == "" || s.Level < 0 || s.Level > 9 {
			return nil, fmt.Errorf("invalid Bard spell list entry %q", s.ID)
		}
		counts[s.Level]++
		byID[s.ID] = s
	}
	if counts != BardSpellCounts {
		return nil, fmt.Errorf("Bard spell list has %v entries per level, want %v", counts, BardSpellCounts)
	}
	return byID, nil
})

// BardListSpell returns the printed Bard entry for a spell ID. A spell the
// list does not name is not a member; an alias or a different source version
// is never matched.
func BardListSpell(id string) (BardSpell, bool) {
	byID, err := bardSpells()
	if err != nil {
		return BardSpell{}, false
	}
	s, ok := byID[id]
	return s, ok
}

// BardSpellList returns the printed Bard list, ordered by level then ID. It is
// empty if the embedded list is invalid.
func BardSpellList() []BardSpell {
	byID, err := bardSpells()
	if err != nil {
		return nil
	}
	out := make([]BardSpell, 0, len(byID))
	for _, s := range byID {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b BardSpell) int {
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

// BardCantrips is the Cantrips column of the Bard table (PDF p. 31): 2, 3 from
// level 4 and 4 from level 10.
func BardCantrips(level int) int {
	switch {
	case level >= 10:
		return 4
	case level >= 4:
		return 3
	}
	return 2
}

// BardPreparedCount is the Prepared Spells column of the Bard table for a
// class level.
func BardPreparedCount(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return bardPrepared[level-1]
}

// BardLevel is the Bard's class level, or 0 for any other sheet.
func BardLevel(sheet *CharacterSheet) int { return fixtureClassLevel(sheet, "bard") }

// otherListLevel is the level of a spell on the printed Cleric, Druid or
// Wizard list, the lists Magical Secrets and Magical Discoveries add.
func otherListLevel(id string) (int, bool) {
	if s, ok := ClericListSpell(id); ok {
		return s.Level, true
	}
	if s, ok := DruidListSpell(id); ok {
		return s.Level, true
	}
	if s, ok := WizardListSpell(id); ok {
		return s.Level, true
	}
	return 0, false
}

// isBardCaster reports a class feature Bard with the cast entitlement.
func isBardCaster(b *Build) bool {
	return b != nil && b.Features != nil && b.Class == "bard" && b.Casting != nil && b.Casting.SpellCohort != nil
}

// bardDiscoveries is the College of Lore's chosen Magical Discoveries spells
// while the Bard has the feature.
func bardDiscoveries(b *Build, level int) []string {
	if b == nil || b.Features == nil || b.Features.Subclass != CollegeOfLore || level < MagicalDiscoveriesLevel {
		return nil
	}
	return b.Features.Discoveries
}

// bardAlwaysPrepared is the spells the Bard has prepared outside the table's
// count: its Magical Discoveries and, from level 20, Power Word Heal and Power
// Word Kill.
func bardAlwaysPrepared(b *Build, level int) []string {
	out := slices.Clone(bardDiscoveries(b, level))
	if b != nil && b.Features != nil && level >= WordsOfCreationLevel {
		out = append(out, PowerWordHealSpell, PowerWordKillSpell)
	}
	return out
}

// bardSecretsCap is the most prepared leveled spells a level 10 or higher Bard
// can hold from the Cleric, Druid and Wizard lists: each Prepared Spells
// increase since level 10 and one replacement for each Bard level from 10.
func bardSecretsCap(level int) int {
	if level < MagicalSecretsLevel {
		return 0
	}
	return BardPreparedCount(level) - BardPreparedCount(MagicalSecretsLevel-1) + level - MagicalSecretsLevel + 1
}

// validateBardFields rejects a saved Bard field on any other class, and a
// replacement level or Magical Discoveries spell the Bard can't have reached.
func validateBardFields(b *Build, level int) error {
	f := b.Features
	if len(f.BardInstruments) > 0 && (!isBardCaster(b) || !correctMasteryKinds(f.BardInstruments, bardInstruments, 3)) {
		return fmt.Errorf("invalid Bard instrument proficiencies")
	}
	if b.Class != "bard" {
		if f.BardCantripReplacedAt != 0 || f.BardSpellReplacedAt != 0 || f.BardDiscoveryReplacedAt != 0 || len(f.Discoveries) != 0 {
			return fmt.Errorf("invalid class feature fixture resources")
		}
		return nil
	}
	if f.BardCantripReplacedAt < 0 || f.BardCantripReplacedAt > level || f.BardSpellReplacedAt < 0 || f.BardSpellReplacedAt > level || f.BardDiscoveryReplacedAt < 0 || f.BardDiscoveryReplacedAt > level {
		return fmt.Errorf("invalid Bard preparation record")
	}
	if len(f.Discoveries) == 0 {
		if f.BardDiscoveryReplacedAt != 0 {
			return fmt.Errorf("invalid Bard preparation record")
		}
		return nil
	}
	if f.Subclass != CollegeOfLore || level < MagicalDiscoveriesLevel || len(f.Discoveries) > MagicalDiscoveriesCount {
		return fmt.Errorf("Magical Discoveries is a College of Lore Bard's level %d feature of %d spells", MagicalDiscoveriesLevel, MagicalDiscoveriesCount)
	}
	slots := FullCasterSlots(level)
	for i, id := range f.Discoveries {
		spellLevel, ok := otherListLevel(id)
		if !ok || slices.Contains(f.Discoveries[:i], id) || (spellLevel > 0 && slots[spellLevel-1] == 0) {
			return fmt.Errorf("invalid Magical Discoveries spell %q", id)
		}
	}
	return nil
}

// validateBardCasting checks the cast entitlement of a class feature Bard of
// this level. The slots live in the feature ledger, so the entitlement holds
// none. The prepared spells are distinct cohort spells within the table's
// Cantrips and Prepared Spells counts, of a level the Bard has slots for:
// cantrips from the printed Bard list, leveled spells from it or, from level
// 10, from the Cleric, Druid and Wizard lists within what Magical Secrets can
// have given. An always-prepared spell is neither counted nor listed.
func validateBardCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := *c
	other.SpellCohort, other.Concentration, other.Verbal, other.Somatic, other.Focus = nil, nil, false, false, false
	if !isBardCaster(b) || f.Profile != BardCastProfile || !f.Entitled || f.Slots != [9]int{} || f.Bond != nil || other != (CastingBuild{}) {
		return fmt.Errorf("invalid Bard cast entitlement")
	}
	if err := validateBardFields(b, level); err != nil {
		return err
	}
	slots := FullCasterSlots(level)
	always := bardAlwaysPrepared(b, level)
	cantrips, leveled, secrets := 0, 0, 0
	for i, id := range f.Spells {
		_, cohort := CohortSpellByID(id)
		if !cohort || slices.Contains(f.Spells[:i], id) {
			return fmt.Errorf("invalid prepared Bard spell %q", id)
		}
		if slices.Contains(always, id) {
			continue
		}
		spellLevel, onList := bardSpellLevel(id, level)
		if !onList || (spellLevel > 0 && slots[spellLevel-1] == 0) {
			return fmt.Errorf("invalid prepared Bard spell %q", id)
		}
		if _, bard := BardListSpell(id); !bard {
			secrets++
		}
		if spellLevel == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	if cantrips > BardCantrips(level) || leveled > BardPreparedCount(level) || secrets > bardSecretsCap(level) {
		return fmt.Errorf("too many prepared Bard spells")
	}
	if c.Concentration != nil && !validCohortConcentration(c.Concentration) {
		return fmt.Errorf("invalid saved concentration")
	}
	if !f.validWave3() {
		return fmt.Errorf("invalid saved spell effects")
	}
	return nil
}

// bardSpellLevel is the level of a spell a Bard of this level can hold as one
// of its own prepared spells: any printed Bard spell, or from Magical Secrets
// a leveled spell on the Cleric, Druid or Wizard list.
func bardSpellLevel(id string, level int) (int, bool) {
	if s, ok := BardListSpell(id); ok {
		return s.Level, true
	}
	if spellLevel, ok := otherListLevel(id); ok && spellLevel > 0 && level >= MagicalSecretsLevel {
		return spellLevel, true
	}
	return 0, false
}

// projectBardCasting adds the entitled Bard's prepared spells to its class
// feature sheet: Charisma as the casting ability, each prepared cohort spell
// and each always-prepared one with the slot levels the Bard has, their
// choices, and its saved concentration.
func projectBardCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validateBardCasting(b, level); err != nil {
		return err
	}
	sheet.Spellcasting = &Spellcasting{Ability: "charisma", Modifier: sheet.Abilities["charisma"].Modifier, Spells: []Spell{}}
	slots := FullCasterSlots(level)
	ids := slices.Concat(b.Casting.SpellCohort.Spells, bardAlwaysPrepared(b, level))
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
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: true, Playable: true, Components: components, ComponentsAvailable: b.Casting.CohortComponents(spell) == "", SlotLevels: levels, SourceID: prefix + "spells/" + id, Choices: spell.Choices(), ChoiceRequired: spell.ChoiceRequired()})
	}
	for i := range sheet.Capabilities {
		switch c := &sheet.Capabilities[i]; c.ID {
		case FeatureBardSpellcasting:
			c.Label, c.Playable = "Spellcasting (Charisma; a Musical Instrument is the focus; the entitled cohort spells are playable)", true
		case FeatureMagicalSecrets:
			c.Label, c.Playable = "Magical Secrets (new prepared spells and replacements from the Bard, Cleric, Druid and Wizard lists)", true
		case FeatureMagicalDiscoveries:
			c.Label, c.Playable = "Magical Discoveries (two always-prepared Cleric, Druid or Wizard spells)", true
		case FeatureWordsOfCreation:
			c.Label, c.Playable = "Words of Creation (Power Word Heal and Power Word Kill always prepared; either can target a second creature within 10 feet)", true
		}
	}
	sheet.Concentration = b.Casting.Concentration
	return nil
}

// bardCastingCapabilities adds the Bard fixture's casting rows.
func bardCastingCapabilities(level int, add func(int, string, string, string)) {
	add(1, FeatureBardSpellcasting, "Spellcasting (Charisma; slots, and casts when entitled)", bardSpellcastingSource)
	add(countercharmLevel, FeatureCountercharm, "Countercharm (Reaction; reroll a failed Charmed or Frightened save within 30 feet with Advantage)", countercharmSource)
	add(MagicalSecretsLevel, FeatureMagicalSecrets, "Magical Secrets (new prepared spells and replacements from the Bard, Cleric, Druid and Wizard lists)", magicalSecretsSource)
	add(WordsOfCreationLevel, FeatureWordsOfCreation, "Words of Creation (Power Word Heal and Power Word Kill always prepared)", wordsOfCreationSource)
}
