package srd521

import (
	"fmt"
	"slices"
)

// Paladin casting (SRD 5.2.1 PDF pp. 53-56, 97 and 104-106; adapted, see
// Attribution): the isolated class feature Paladin casts cohort spells through
// the same preview and confirmation path as the cohort Cleric and the
// Sorcerer and Wizard fixtures. The Paladin's spellcasting ability is
// Charisma, so the spell attack bonus is the Proficiency Bonus plus the
// Charisma modifier and the save DC is 8 plus both. Its slots are the half
// caster table (RangerSlots) in the class feature ledger. A Holy Symbol is its
// Spellcasting Focus: it replaces only a Material component with no price that
// the spell doesn't consume. The entitlement is `casting.spell_cohort` with
// PaladinCastProfile beside the class feature fixture, naming the prepared
// spells.
const (
	PaladinBlessEntry  = "paladin-bless"
	PaladinCastProfile = "paladin-cast-isolated-v1"
)

// isPaladinCaster reports a class feature Paladin with the cast entitlement.
func isPaladinCaster(b *Build) bool {
	return b != nil && b.Features != nil && b.Class == "paladin" && b.Casting != nil && b.Casting.SpellCohort != nil
}

// isClassCaster reports a class feature caster that spends its slots from the
// class feature ledger: a Sorcerer, Wizard, Paladin or Druid with the cast
// entitlement, or a Warlock that spends Pact Magic slots.
func isClassCaster(b *Build) bool {
	return isArcaneCaster(b) || isPaladinCaster(b) || isDruidCaster(b) || isWarlockCaster(b) || isClericCaster(b) || isBardCaster(b) || isRangerCaster(b)
}

// PaladinPreparedCount is the Prepared Spells column of the Paladin table
// (PDF p. 54) for a class level.
func PaladinPreparedCount(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return paladinPrepared[level-1]
}

// validatePaladinCasting checks the cast entitlement of a class feature Paladin
// of this level. The slots live in the feature ledger, so the entitlement holds
// none. The prepared spells are distinct cohort spells on the printed Paladin
// list, of a level the Paladin has slots for, within the table's count.
func validatePaladinCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := *c
	other.SpellCohort, other.Concentration, other.Verbal, other.Somatic, other.Focus = nil, nil, false, false, false
	// Blessed Warrior may know Light, whose live effect sits on the caster.
	if b.Features != nil && slices.Contains(b.Features.BlessedCantrips, LightSpell) && other.Light.Validate() == nil {
		other.Light = nil
	}
	if !isPaladinCaster(b) || f.Profile != PaladinCastProfile || !f.Entitled || f.Slots != [9]int{} || f.Bond != nil || other != (CastingBuild{}) {
		return fmt.Errorf("invalid Paladin cast entitlement")
	}
	slots := RangerSlots(level)
	always, counted := paladinAlwaysPrepared(b, level), 0
	for i, id := range f.Spells {
		_, cohort := CohortSpellByID(id)
		listed, onList := PaladinListSpell(id)
		if slices.Contains(f.Spells[:i], id) {
			return fmt.Errorf("invalid prepared Paladin spell %q", id)
		}
		// An always-prepared spell may also be recorded; it counts for nothing.
		if slices.Contains(always, id) {
			continue
		}
		if (!cohort && id != BlessSpell) || !onList || slots[listed.Level-1] == 0 {
			return fmt.Errorf("invalid prepared Paladin spell %q", id)
		}
		counted++
	}
	if counted > PaladinPreparedCount(level) {
		return fmt.Errorf("too many prepared Paladin spells")
	}
	if c.Concentration != nil && !validCohortConcentration(c.Concentration) && !validPaladinBless(c.Concentration, level, f.Spells) {
		return fmt.Errorf("invalid saved concentration")
	}
	return nil
}

// projectPaladinCasting adds the entitled Paladin's prepared spells to its
// class feature sheet: Charisma as the casting ability, each prepared cohort
// spell with the slot levels the Paladin has, their choices, and its saved
// concentration.
func projectPaladinCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validatePaladinCasting(b, level); err != nil {
		return err
	}
	sheet.Spellcasting = &Spellcasting{Ability: "charisma", Modifier: sheet.Abilities["charisma"].Modifier, Spells: []Spell{}}
	slots := RangerSlots(level)
	ids := slices.Clone(b.Casting.SpellCohort.Spells)
	for _, id := range paladinAlwaysPrepared(b, level) {
		if _, cohort := CohortSpellByID(id); cohort && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		if id == BlessSpell {
			prepared := blessSpell(b.Casting)
			prepared.ID = PaladinBlessEntry
			prepared.SlotLevels = nil
			for l, n := range slots {
				if n > 0 {
					prepared.SlotLevels = append(prepared.SlotLevels, l+1)
				}
			}
			sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, prepared)
			continue
		}

		spell, _ := CohortSpellByID(id)
		levels := []int{}
		for l := max(1, spell.Level); spell.Level > 0 && l <= 9; l++ {
			if slots[l-1] > 0 {
				levels = append(levels, l)
			}
		}
		if id == DispelMagicLow && !paladinDispel(b, level) {
			continue
		}
		components := verbalComponents(spell)
		if spell.Somatic {
			components = append(components, "somatic")
		}
		if spell.MaterialText != "" {
			components = append(components, "material ("+spell.MaterialText+")")
		}
		choices := spell.Choices()
		if id == DivineSmiteSpell && level >= PaladinsSmiteLevel {
			choices = append(slices.Clone(choices), SpellChoice{ID: CohortPaladinSmite, Label: fmt.Sprintf("Paladin's Smite: cast at level 1 without a slot (%d of 1 uses remain)", 1-b.Features.PaladinSmiteSpent)})
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: true, Playable: true, Components: components, ComponentsAvailable: b.Casting.CohortComponents(spell) == "", SlotLevels: levels, SourceID: prefix + "spells/" + id, Choices: choices, ChoiceRequired: spell.ChoiceRequired()})
	}
	// Blessed Warrior cantrips count as Paladin spells; they don't use the
	// prepared spell count.
	for _, id := range b.Features.BlessedCantrips {
		if id == LightSpell {
			sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, lightSpell(b.Casting))
			continue
		}
		spell, _ := CohortSpellByID(id)
		components := verbalComponents(spell)
		if spell.Somatic {
			components = append(components, "somatic")
		}
		if spell.MaterialText != "" {
			components = append(components, "material ("+spell.MaterialText+")")
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: true, Playable: true, Components: components, ComponentsAvailable: b.Casting.CohortComponents(spell) == "", SlotLevels: []int{}, SourceID: prefix + "spells/" + id, Choices: spell.Choices(), ChoiceRequired: spell.ChoiceRequired()})
	}
	for i := range sheet.Capabilities {
		if c := &sheet.Capabilities[i]; c.ID == FeaturePaladinSpellcasting {
			c.Label, c.Playable = "Spellcasting (Charisma; the entitled cohort spells are playable)", true
		}
	}
	sheet.Concentration = b.Casting.Concentration
	projectPaladinPreparation(sheet, b, level)
	return nil
}

// PaladinBlessEligible is an exact class-feature spell entitlement; no
// fighter/Cleric capability or mere catalogue entry authorizes it.
func PaladinBlessEligible(b *Build, sheet *CharacterSheet) bool {
	return isPaladinCaster(b) && PaladinLevel(sheet) > 0 && b.Casting.SpellCohort.Profile == PaladinCastProfile &&
		b.Casting.SpellCohort.Entitled && slices.Contains(b.Casting.SpellCohort.Spells, BlessSpell)
}

func validPaladinBless(c *Concentration, level int, prepared []string) bool {
	return c.Spell == BlessSpell && c.ID != "" && c.BlessSlot >= 1 && c.BlessSlot <= 5 && RangerSlots(level)[c.BlessSlot-1] > 0 &&
		slices.Contains(prepared, BlessSpell) && c.StartedAt >= 0 && c.ExpiresAt-c.StartedAt == BlessDurationSeconds &&
		c.RecipientID == "" && c.Choice == "" && !c.Extended && validBlessCount(c.RecipientIDs, c.BlessSlot+2)
}
