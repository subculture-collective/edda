package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Ranger casting on the class feature fixture (SRD 5.2.1 PDF pp. 57-61;
// adapted, see Attribution). `casting.spell_cohort` with RangerCastProfile
// beside the class features names the prepared spells, Druidic Warrior
// cantrips, Fighting Style and spent Favored Enemy uses, as on the spell
// cohort Ranger. The casting ability is Wisdom, slots are the Ranger table in
// the feature ledger, and a Druidic Focus replaces only an unpriced Material
// component. Hunter's Mark is always prepared, so it is never stored or
// counted.
const (
	RangerCastProfile = "ranger-cast-isolated-v1"
	// ChooseRanger is the Ranger's spell replacement after a Long Rest.
	ChooseRanger = "ranger-choice"

	rangerSwapVerb = "swap-spell"
)

// isRangerCaster reports a class feature Ranger with the cast entitlement.
func isRangerCaster(b *Build) bool {
	return b != nil && b.Features != nil && b.Class == "ranger" && b.Casting != nil && b.Casting.SpellCohort != nil
}

// RangerPreparedCount is the Prepared Spells column of the Ranger table
// (PDF p. 58) for a class level.
func RangerPreparedCount(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return rangerPrepared[level-1]
}

// rangerHeld are the leveled spells that count against the Prepared Spells
// column: every stored spell but the Druidic Warrior cantrips.
func rangerHeld(spells []string) []string {
	return slices.DeleteFunc(slices.Clone(spells), func(id string) bool {
		spell, ok := CohortSpellByID(id)
		return ok && spell.Level == 0
	})
}

// rangerChoosable reports a spell a Ranger of level may prepare: a cohort
// spell on the printed list, of a level it has slots for, that isn't always
// prepared.
func rangerChoosable(id string, level int) error {
	listed, onList := RangerListSpell(id)
	if _, cohort := CohortSpellByID(id); !cohort || !onList {
		return playerError(fmt.Sprintf("%s is not a Ranger spell the fixture can cast.", id))
	}
	if id == HuntersMarkSpell {
		return playerError("Hunter's Mark is always prepared and is not one of your choices.")
	}
	if listed.Level == 0 || RangerSlots(level)[listed.Level-1] == 0 {
		return playerError(fmt.Sprintf("You have no spell slot of level %d for %s.", listed.Level, listed.Name))
	}
	return nil
}

func validateRangerCasting(b *Build, level int) error {
	invalid := fmt.Errorf("invalid Ranger cast entitlement")
	if !isRangerCaster(b) {
		return invalid
	}
	c := b.Casting
	f := c.SpellCohort
	other := *c
	other.SpellCohort, other.Concentration, other.Verbal, other.Somatic, other.Focus = nil, nil, false, false, false
	if f.Profile != RangerCastProfile || !f.Entitled || f.Slots != [9]int{} || f.Bond != nil || other != (CastingBuild{}) ||
		f.Subclass != "" || f.HuntersPrey != "" || f.DefensiveTactics != "" || (f.DruidicWarrior && level < 2) ||
		len(f.Alarms) > 16 || slices.ContainsFunc(f.Alarms, func(w AlarmWard) bool { return !w.valid() }) || (len(f.Alarms) > 0 && !slices.Contains(f.Spells, AlarmSpell)) ||
		(f.Flame != nil && (!f.Flame.valid() || !slices.Contains(f.Spells, ProduceFlameSpell) && !initiateHolds(b, ProduceFlameSpell))) || (f.Daylight != nil && (!f.Daylight.valid() || !slices.Contains(f.Spells, DaylightSpell))) || !f.validWave3() {
		return invalid
	}
	for i, id := range f.Spells {
		spell, cohort := CohortSpellByID(id)
		if !cohort || slices.Contains(f.Spells[:i], id) || id == HuntersMarkSpell || RangerSpellAccess(id, f.DruidicWarrior) != nil || (spell.Level > 0 && rangerChoosable(id, level) != nil) {
			return fmt.Errorf("invalid prepared Ranger spell %q", id)
		}
	}
	if len(rangerHeld(f.Spells)) > RangerPreparedCount(level) {
		return fmt.Errorf("too many prepared Ranger spells")
	}
	if f.PreparedRest != nil && (b.Features.LastLongRest == nil || *f.PreparedRest < 0 || *f.PreparedRest > *b.Features.LastLongRest) {
		return invalid
	}
	if err := validateRangerStyle(b.Class, level, f); err != nil {
		return err
	}
	if err := validateFavoredEnemy(b.Class, level, f); err != nil {
		return err
	}
	if c.Concentration != nil && !validConcentration(c.Concentration, c) {
		return fmt.Errorf("invalid saved concentration")
	}
	return nil
}

// projectRangerCasting adds the entitled Ranger's prepared spells, Favored
// Enemy and Fighting Style to its class feature sheet.
func projectRangerCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validateRangerCasting(b, level); err != nil {
		return err
	}
	f := b.Casting.SpellCohort
	sheet.Spellcasting = &Spellcasting{Ability: "wisdom", Modifier: sheet.Abilities["wisdom"].Modifier, Spells: []Spell{}}
	slots := RangerSlots(level)
	for _, id := range slices.Concat([]string{HuntersMarkSpell}, f.Spells) {
		spell, _ := CohortSpellByID(id)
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
		if c := &sheet.Capabilities[i]; c.ID == FeatureRangerSpellcasting {
			c.Label, c.Playable = "Spellcasting (Wisdom; the entitled cohort spells are playable)", true
		}
	}
	projectFavoredEnemy(sheet, level, f)
	projectRangerStyle(sheet, level, f)
	sheet.Concentration = b.Casting.Concentration
	if rest := b.Features.LastLongRest; rest != nil && (f.PreparedRest == nil || *f.PreparedRest < *rest) && len(rangerHeld(f.Spells)) > 0 {
		sheet.RangerSwap = &CasterLevelChoice{Verb: rangerSwapVerb, Label: "Replace a prepared spell", Count: 1, Replace: rangerHeld(f.Spells), Options: rangerSpellOptions(b, level)}
	}
	return nil
}

// ComposedRangerEntry reports an entry shaped like a Ranger choice.
func ComposedRangerEntry(entry string) bool {
	verb, _, ok := strings.Cut(entry, "/")
	return ok && verb == rangerSwapVerb
}

// ResolveRangerChoice describes replacing one prepared spell, once for each
// completed Long Rest: swap-spell/<old>/<new>. It writes nothing; the returned
// build is what the confirmation saves.
func ResolveRangerChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := RangerCohortLevel(sheet)
	if !IsClassFeatureFixture(sheet) || !isRangerCaster(b) || level < 1 {
		return nil, nil, playerError("Ranger choices need the isolated Ranger with the cast entitlement.")
	}
	parts := strings.Split(entry, "/")
	if len(parts) != 3 || parts[0] != rangerSwapVerb || parts[1] == parts[2] {
		return nil, nil, playerError("A Ranger choice is swap-spell/old/new.")
	}
	old, add := parts[1], parts[2]
	f, rest := b.Casting.SpellCohort, b.Features.LastLongRest
	if rest == nil || (f.PreparedRest != nil && *f.PreparedRest >= *rest) {
		return nil, nil, playerError("You replace a prepared spell only after a Long Rest you have finished and not yet prepared for.")
	}
	i := slices.Index(f.Spells, old)
	if i < 0 || !slices.Contains(rangerHeld(f.Spells), old) {
		return nil, nil, playerError(fmt.Sprintf("You can't replace %q: replace one prepared Ranger spell of level 1 or higher.", old))
	}
	if slices.Contains(f.Spells, add) {
		return nil, nil, playerError(fmt.Sprintf("You already prepare %s.", add))
	}
	if err := rangerChoosable(add, level); err != nil {
		return nil, nil, err
	}
	next := cloneWarlockBuild(b)
	cohort := next.Casting.SpellCohort
	at := *rest
	cohort.Spells[i], cohort.PreparedRest = add, &at
	if err := validateRangerCasting(next, level); err != nil {
		return nil, nil, fmt.Errorf("that choice leaves the Ranger's spells unreadable: %w", err)
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseRanger, Class: "ranger", ClassLevel: level, Choice: entry, Name: "Ranger choice", SourceIDs: []string{rangerSpellcastingSource},
		Reason: fmt.Sprintf("Ranger choice adds %s and removes %s. Always-prepared and other sources' spells are unchanged.", add, old),
		Ranger: &ClericChoice{Entry: entry, Added: []string{add}, Removed: []string{old}}}, next, nil
}
