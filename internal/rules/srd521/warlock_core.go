package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Fiendish Resilience (SRD 5.2.1 PDF p. 76; adapted, see Attribution): when a
// Fiend Patron Warlock of level 10 or more finishes a Short or Long Rest, it
// chooses one damage type other than Force and has Resistance to it until it
// chooses a different type with this feature. A rest without a new choice
// keeps the old type.
const (
	FeatureFiendishResilience = "fiendish-resilience"
	FiendishResilienceLevel   = 10

	fiendishResilienceSource = prefix + "warlock/fiend-patron/fiendish-resilience"
)

// resilienceTypes are the damage types Fiendish Resilience may choose: every
// damage type except Force.
var resilienceTypes = []string{"acid", "bludgeoning", "cold", "fire", "lightning", "necrotic", "piercing", "poison", "psychic", "radiant", "slashing", "thunder"}

// validateResilience checks a saved Fiendish Resilience type.
func validateResilience(f *FeatureFixture, level int) error {
	if f.Resilience == "" {
		return nil
	}
	if f.Subclass != FiendPatron || level < FiendishResilienceLevel {
		return fmt.Errorf("Fiendish Resilience needs a Fiend Patron Warlock of level %d", FiendishResilienceLevel)
	}
	if !slices.Contains(resilienceTypes, f.Resilience) {
		return fmt.Errorf("Fiendish Resilience chooses one damage type other than Force, not %q", f.Resilience)
	}
	return nil
}

// ChooseFiendishResilience sets the Fiendish Resilience damage type as a Short
// or Long Rest finishes. It replaces the earlier type. A rest that has not
// finished, Force, an unknown type and a Warlock without the feature are
// refused and change nothing.
func ChooseFiendishResilience(b *Build, level int, damage string, restFinished bool) error {
	if err := resilienceChoiceError(b, level, damage, restFinished); err != nil {
		return err
	}
	b.Features.Resilience = damage
	return nil
}

// resilienceChoiceError is why ChooseFiendishResilience would refuse, or nil.
func resilienceChoiceError(b *Build, level int, damage string, restFinished bool) error {
	if b == nil || b.Features == nil || b.Class != "warlock" || b.Features.Subclass != FiendPatron || level < FiendishResilienceLevel {
		return fmt.Errorf("only a Fiend Patron Warlock of level %d or more has Fiendish Resilience", FiendishResilienceLevel)
	}
	if !restFinished {
		return fmt.Errorf("Fiendish Resilience changes only when you finish a Short or Long Rest")
	}
	if !slices.Contains(resilienceTypes, damage) {
		return fmt.Errorf("Fiendish Resilience chooses one damage type other than Force, not %q", damage)
	}
	return nil
}

// restResilience is the part of a Short or Long Rest entry that chooses
// Fiendish Resilience's damage type as the rest finishes. It always comes
// last: "hit-dice-1+resilience=fire".
const restResilience = "+resilience="

// RestResilienceEntry adds a Fiendish Resilience choice to a rest entry; ""
// chooses nothing.
func RestResilienceEntry(entry, damage string) string {
	if damage == "" {
		return entry
	}
	return entry + restResilience + damage
}

// SplitRestResilience cuts the Fiendish Resilience choice off a Short or Long
// Rest entry, returning the rest of the entry and the type ("" for none). A
// choice that is empty or names more than one type is not read.
func SplitRestResilience(entry string) (rest, damage string, ok bool) {
	rest, damage, found := strings.Cut(entry, restResilience)
	if !found {
		return entry, "", true
	}
	if damage == "" || strings.ContainsAny(damage, "+=,> ") {
		return "", "", false
	}
	return rest, damage, true
}

// RestResilienceReason names why a rest entry's Fiendish Resilience choice
// would be refused, or "". It changes nothing.
func RestResilienceReason(b *Build, sheet *CharacterSheet, entry string) string {
	_, damage, ok := SplitRestResilience(entry)
	switch {
	case !ok:
		return "Fiendish Resilience chooses exactly one damage type other than Force."
	case damage == "":
		return ""
	}
	if err := resilienceChoiceError(b, WarlockLevel(sheet), damage, true); err != nil {
		return err.Error() + "."
	}
	return ""
}

// applyRestResilience sets the rest's Fiendish Resilience choice on a rest
// that finished and records it on the receipt.
func applyRestResilience(b *Build, sheet *CharacterSheet, damage string, r *EffectReceipt) error {
	if damage == "" {
		return nil
	}
	before := b.Features.Resilience
	if err := ChooseFiendishResilience(b, WarlockLevel(sheet), damage, true); err != nil {
		return err
	}
	r.Resilience, r.ResilienceBefore = damage, before
	r.SourceIDs = append(r.SourceIDs, fiendishResilienceSource)
	r.Reason += fmt.Sprintf(" Fiendish Resilience: Resistance to %s damage", damage)
	if before != "" && before != damage {
		r.Reason += fmt.Sprintf(", replacing %s", before)
	}
	r.Reason += "."
	return nil
}

// projectResilience adds the chosen type's Resistance to the sheet and
// returns the feature's capability label.
func projectResilience(sheet *CharacterSheet, f *FeatureFixture) string {
	if f.Resilience == "" {
		return "Fiendish Resilience (choose a damage type other than Force when you finish a Short or Long Rest)"
	}
	sheet.Resistances = append(sheet.Resistances, ResistanceSource{ID: "fiendish-resilience-" + f.Resilience, DamageType: f.Resilience, Name: "Fiendish Resilience", Origin: fiendishResilienceSource, Ends: "when you choose a different type after a Short or Long Rest"})
	return fmt.Sprintf("Fiendish Resilience (Resistance to %s damage until you choose a different type after a Short or Long Rest)", f.Resilience)
}

// Pact Magic and Spellcasting together (SRD 5.2.1 PDF pp. 25-26; adapted, see
// Attribution). A character with both features may cast a spell it prepared
// through Spellcasting with a Pact Magic slot, and a Warlock spell it prepared
// with a Spellcasting slot. The slot must be at least the spell's level, and
// the spell keeps its own class's spellcasting ability. The Warlock's levels
// never join the shared Spellcasting slot sum (MulticlassSpellSlots). This is
// a rule: the multiclass fixture casts nothing yet.

// The slot pools a multiclass caster spends to cast a prepared spell.
const (
	PoolPactMagic    = "pact-magic"
	PoolSpellcasting = "spellcasting"
)

// Where a multiclass caster's spell came from.
const (
	// SpellFromPreparation is a spell its class's Spellcasting or Pact Magic
	// prepared.
	SpellFromPreparation = "prepared"
	// SpellFromArcanum is a Mystic Arcanum spell, cast once without a slot.
	SpellFromArcanum = "mystic-arcanum"
	// SpellFromFeat is a spell a feat such as Magic Initiate gives.
	SpellFromFeat = "feat"
)

// spellcastingAbilities are each caster class's spellcasting ability.
var spellcastingAbilities = map[string]string{
	"bard": "charisma", "cleric": "wisdom", "druid": "wisdom", "paladin": "charisma", "ranger": "wisdom",
	"sorcerer": "charisma", "warlock": "charisma", "wizard": "intelligence",
}

// MulticlassSpell is one spell a multiclass caster wants to cast with a slot.
type MulticlassSpell struct {
	ID    string
	Level int
	// Class is the class whose feature gives the spell.
	Class string
	// Source is SpellFromPreparation, SpellFromArcanum or SpellFromFeat.
	Source   string
	Prepared bool
}

// SlotCast is an admitted casting: the pool and slot level it spends, the
// spellcasting ability and where the rule comes from.
type SlotCast struct {
	Pool      string
	SlotLevel int
	Ability   string
	SourceIDs []string
}

// MulticlassSlotCast checks casting a spell with a slot from a pool. For the
// Pact Magic pool the slot level is the Warlock's Pact slot level; for the
// Spellcasting pool slotLevel names the slot, which must exist in the
// multiclass slots. It checks capacity, not how many slots are left.
func MulticlassSlotCast(levels []ClassLevel, spell MulticlassSpell, pool string, slotLevel int) (SlotCast, error) {
	total, warlock := 0, 0
	var casters []string
	c, err := multiclassRules()
	if err != nil {
		return SlotCast{}, err
	}
	for i, l := range levels {
		if _, err := multiclassRecord(l.Class); err != nil || l.Level < 1 || l.Level > 20 || slices.ContainsFunc(levels[:i], func(o ClassLevel) bool { return o.Class == l.Class }) {
			return SlotCast{}, fmt.Errorf("unsupported class level %s %d", l.Class, l.Level)
		}
		total += l.Level
		if l.Class == "warlock" {
			warlock = l.Level
		}
		if casterTerm(c, l.Class) > 0 {
			casters = append(casters, l.Class)
		}
	}
	switch {
	case total > 20:
		return SlotCast{}, fmt.Errorf("character level above 20")
	case spell.Level < 1 || spell.Level > 9:
		return SlotCast{}, fmt.Errorf("only a spell of level 1 or higher uses a slot")
	case spell.Source == SpellFromArcanum:
		return SlotCast{}, fmt.Errorf("a Mystic Arcanum spell is cast without a slot, not as a prepared spell")
	case spell.Source != SpellFromPreparation:
		return SlotCast{}, fmt.Errorf("only a spell prepared through Spellcasting or Pact Magic uses these slots")
	case !spell.Prepared:
		return SlotCast{}, fmt.Errorf("%s is not prepared", spell.ID)
	case spell.Class == "warlock" && warlock == 0:
		return SlotCast{}, fmt.Errorf("%s needs Warlock levels", spell.ID)
	case spell.Class != "warlock" && !slices.Contains(casters, spell.Class):
		return SlotCast{}, fmt.Errorf("%s has no Spellcasting feature that prepared %s", multiclassLabel(spell.Class), spell.ID)
	}
	cast := SlotCast{Pool: pool, Ability: spellcastingAbilities[spell.Class]}
	switch pool {
	case PoolPactMagic:
		if warlock == 0 {
			return SlotCast{}, fmt.Errorf("Pact Magic slots need Warlock levels")
		}
		cast.SlotLevel = PactSlotLevel(warlock)
		cast.SourceIDs = []string{pactMagicSource}
	case PoolSpellcasting:
		if len(casters) == 0 {
			return SlotCast{}, fmt.Errorf("Spellcasting slots need a class with the Spellcasting feature")
		}
		slots, err := MulticlassSpellSlots(levels)
		if err != nil {
			return SlotCast{}, err
		}
		if slotLevel < 1 || slotLevel > 9 || slots[slotLevel-1] == 0 {
			return SlotCast{}, fmt.Errorf("no level %d Spellcasting slot", slotLevel)
		}
		cast.SlotLevel = slotLevel
		cast.SourceIDs = []string{prefix + "character/spellcasting"}
	default:
		return SlotCast{}, fmt.Errorf("only a Pact Magic or Spellcasting slot casts a prepared spell")
	}
	if cast.SlotLevel < spell.Level {
		return SlotCast{}, fmt.Errorf("a level %d slot can't cast a level %d spell", cast.SlotLevel, spell.Level)
	}
	if (pool == PoolPactMagic) != (spell.Class == "warlock") {
		cast.SourceIDs = append(cast.SourceIDs, multiclassSource)
	}
	return cast, nil
}
