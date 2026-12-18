package srd521

import (
	"fmt"
	"slices"
	"strconv"
)

// The sixth spell-coverage wave (SRD 5.2.1 PDF pp. 118 and 143; adapted, see
// Attribution): the Wizard spell items of tracker #2153 whose bounded parts
// the existing models carry.
const (
	// IrresistibleDanceSpell is a level 6 Action, Concentration up to 1 minute,
	// Verbal only, range 30 feet: one creature the caster sees makes a Wisdom
	// saving throw. On a success the target dances comically until the end of
	// its next turn and must spend all its movement dancing in place (#1896).
	// On a failure, its source-bound Charmed state carries the dancing,
	// attack and Dexterity save riders; the affected foe may use its action
	// to repeat the Wisdom save (#1897).
	IrresistibleDanceSpell  = "irresistible-dance"
	IrresistibleDanceSource = prefix + "spells/irresistible-dance"
	// IrresistibleDanceRangeFeet is the spell's range.
	IrresistibleDanceRangeFeet = 30

	// ConjureMinorElementalsSpell is a level 4 Action, Self, Concentration up
	// to 10 minutes: spirits flit around the caster in a 15-foot Emanation, and
	// any attack the caster makes deals an extra 2d8 damage (1d8 more for each
	// slot level above 4) when it hits a creature in the Emanation. The damage
	// is Acid, Cold, Fire or Lightning, the caster's choice when it makes the
	// attack (#1853). Edda plays it on weapon attacks; the difficult terrain
	// and the summoned spirits are separate items (#1854, #1855), and neither
	// spell attack rolls nor Unarmed Strikes add the damage yet.
	ConjureMinorElementalsSpell  = "conjure-minor-elementals"
	MinorElementalsSource        = prefix + "spells/conjure-minor-elementals"
	MinorElementalsSeconds       = 600
	MinorElementalsEmanationFeet = 15
	MinorElementalsSides         = 8
)

// MinorElementalsTypes are the damage types the extra damage may take.
var MinorElementalsTypes = []string{"acid", "cold", "fire", "lightning"}

// coverage6Spells are this wave's self spells, cast like Haste: in an encounter.
var coverage6Spells = []CohortSpell{
	{ID: ConjureMinorElementalsSpell, Label: "Conjure Minor Elementals", Level: 4, Casting: CastingAction, Concentration: MinorElementalsSeconds, Somatic: true},
}

// coverage6AreaSpells are this wave's spells that save one creature the caster
// sees, cast like Bane and Bestow Curse.
var coverage6AreaSpells = []CohortSpell{
	{ID: IrresistibleDanceSpell, Label: "Irresistible Dance", Level: 6, Casting: CastingAction, Concentration: 60, RangeFeet: IrresistibleDanceRangeFeet},
}

// IsCoverage6Spell reports a sixth-wave spell.
func IsCoverage6Spell(id string) bool {
	return IsCoverage6SelfSpell(id) || slices.ContainsFunc(coverage6AreaSpells, func(s CohortSpell) bool { return s.ID == id })
}

// IsCoverage6SelfSpell reports a sixth-wave spell the caster casts on itself.
func IsCoverage6SelfSpell(id string) bool {
	return slices.ContainsFunc(coverage6Spells, func(s CohortSpell) bool { return s.ID == id })
}

// MinorElementalsDice is the d8 count of Conjure Minor Elementals' extra
// damage when cast with slot: 2, and 1 more for each slot level above 4.
func MinorElementalsDice(slot int) int { return 2 + max(0, slot-4) }

// MinorElementalsSlot is the slot level of the caster's live Conjure Minor
// Elementals at campaign second now, or 0. The slot is saved in the
// Concentration's Choice, so a changed or forged record reads as no spell.
func MinorElementalsSlot(c *Concentration, now int) int {
	if c == nil || c.Spell != ConjureMinorElementalsSpell || c.StartedAt > now || now >= c.ExpiresAt {
		return 0
	}
	slot, err := strconv.Atoi(c.Choice)
	if err != nil || slot < 4 || slot > 9 || strconv.Itoa(slot) != c.Choice {
		return 0
	}
	return slot
}

// ApplyMinorElementals rolls the extra damage of a weapon attack that hit a
// creature in the Emanation: MinorElementalsDice d8, doubled on a Critical Hit,
// of the chosen type. Like Enlarge's it is its own damage part, so the
// target's Resistance applies to it alone, and it is not added to r.Damage.
func ApplyMinorElementals(r *AttackReceipt, slot int, damageType string, dice Dice) error {
	if r == nil || (r.Outcome != "hit" && r.Outcome != "critical-hit") || slot < 4 || slot > 9 || !slices.Contains(MinorElementalsTypes, damageType) {
		return fmt.Errorf("Conjure Minor Elementals adds Acid, Cold, Fire or Lightning damage to a hit only")
	}
	before := r.Damage
	extra, err := rollExtra(r, MinorElementalsSides, MinorElementalsDice(slot), dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = damageType
	r.MinorElementals = extra
	r.SourceIDs = append(r.SourceIDs, MinorElementalsSource)
	return nil
}
