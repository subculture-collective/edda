package srd521

import "slices"

// Warlock tracker spells of the isolated spell cohort (SRD 5.2.1 PDF p. 140;
// adapted, see Attribution). Hex is a level 1 Bonus Action curse like Hunter's
// Mark: one creature you can see within 90 feet, Concentration up to 1 hour
// (4 hours with a level 2 slot, 8 hours with level 3 or 4, 24 hours with level
// 5 or higher). Whenever you hit it with an attack roll you deal 1d6 more
// Necrotic damage, and it has Disadvantage on ability checks made with the
// ability chosen when you cast. If it drops to 0 Hit Points before the spell
// ends, a Bonus Action on a later turn curses a new creature.
const (
	HexSpell = "hex"
	// HexDie is the extra damage die of a hit on the cursed creature.
	HexDie = 6
	// HexSource is the source of Hex's extra damage and curse.
	HexSource = prefix + "spells/hex"

	// MindSpikeSpell is a level 2 Action, Somatic only, Concentration up to 1
	// hour: one creature you can see within 120 feet makes a Wisdom saving
	// throw, taking 3d8 Psychic damage, or half on a success, +1d8 for each slot
	// level above 2. On a failure you also always know its location while you
	// concentrate and it is on your plane (PDF p. 149): the Concentration names
	// the creature (MindSpiked).
	MindSpikeSpell    = "mind-spike"
	BefuddlementSpell = "befuddlement"
	EnthrallSpell     = "enthrall"
)

func init() {
	areaSpells[BefuddlementSpell] = AreaSpell{Shape: "creature", Ability: "intelligence", Damage: []DamageDice{{"psychic", 10, 12}}, HalfOnSave: true, Fixed: true}
	areaSpells[MindSpikeSpell] = AreaSpell{Shape: "creature", Ability: "wisdom", Damage: []DamageDice{{"psychic", 3, 8}}, HalfOnSave: true}
}

// warlockCohortSpells are the Warlock tracker's cohort spells.
var warlockCohortSpells = []CohortSpell{
	{ID: EnthrallSpell, Label: "Enthrall", Level: 2, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true, MaxTargets: 16},
	{ID: HexSpell, Label: "Hex", Level: 1, Casting: CastingBonusAction, Concentration: 3600, RangeFeet: 90, Somatic: true, MaterialText: "the petrified eye of a newt"},
}

// warlockAreaSpells are the Warlock tracker's saving throw spells, cast through
// the shared area path.
var warlockAreaSpells = []CohortSpell{
	{ID: BefuddlementSpell, Label: "Befuddlement", Level: 8, Casting: CastingAction, RangeFeet: 150, Somatic: true, MaterialText: "a key ring with no keys"},
	{ID: MindSpikeSpell, Label: "Mind Spike", Level: 2, Casting: CastingAction, Concentration: 3600, RangeFeet: 120, Somatic: true, NoVerbal: true},
	{ID: BaneSpell, Label: "Bane", Level: 1, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true, MaterialText: "a drop of blood"},
	{ID: RayOfEnfeeblementSpell, Label: "Ray of Enfeeblement", Level: 2, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true},
	{ID: HideousLaughterSpell, Label: "Hideous Laughter", Level: 1, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true, MaterialText: "a tart and a feather"},
	{ID: DarknessSpell, Label: "Darkness", Level: 2, Casting: CastingAction, Concentration: 600, RangeFeet: 60, MaterialText: "bat fur and a piece of coal"},
}

// warlockReactionSpells are cast only as a Reaction, from the encounter's
// reaction window.
var warlockReactionSpells = []CohortSpell{
	{ID: HellishRebukeSpell, Label: "Hellish Rebuke", Level: 1, Casting: CastingReaction, RangeFeet: HellishRebukeRangeFeet, Somatic: true},
}

// MindSpiked is the creature whose location the caster of a live Mind Spike always
// knows, or "". It can't become hidden from the caster, and the Invisible condition
// gives it no benefit against the caster.
func MindSpiked(c *Concentration, now int) string {
	if c == nil || c.Spell != MindSpikeSpell || c.StartedAt > now || now >= c.ExpiresAt || len(c.RecipientIDs) != 1 {
		return ""
	}
	return c.RecipientIDs[0]
}

// HexSeconds is how long Hex lasts with slot: 1 hour, 4 hours with a level 2
// slot, 8 hours with level 3 or 4 and 24 hours with level 5 or higher. A higher
// slot never adds dice.
func HexSeconds(slot int) int {
	switch {
	case slot >= 5:
		return 24 * 3600
	case slot >= 3:
		return 8 * 3600
	case slot == 2:
		return 4 * 3600
	}
	return 3600
}

// HexAbilities are the abilities a Hex can curse: any of the six.
var HexAbilities = []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"}

// IsMarkSpell reports a concentration spell that marks one creature and lets a
// Bonus Action move the mark after the creature drops to 0 Hit Points.
func IsMarkSpell(id string) bool { return id == HuntersMarkSpell || id == HexSpell }

// warlockSpellChoices are Hex's explicit options: the ability it curses, or
// moving the curse.
func warlockSpellChoices(id string) []SpellChoice {
	if id != HexSpell {
		return nil
	}
	out := []SpellChoice{{ID: CohortMove, Label: "Curse a new creature after the cursed one dropped to 0 Hit Points (Bonus Action on a later turn; no slot)", Slotless: true}}
	for _, ability := range HexAbilities {
		out = append(out, SpellChoice{ID: ability, Label: "Disadvantage on " + damageLabel(ability) + " ability checks"})
	}
	return out
}

// validHexConcentration accepts Hex's saved Concentration: one cursed
// creature, one of the four durations and the chosen ability.
func validHexConcentration(c *Concentration) bool {
	return slices.Contains([]int{HexSeconds(1), HexSeconds(2), HexSeconds(3), HexSeconds(5)}, c.ExpiresAt-c.StartedAt) && len(c.RecipientIDs) == 1 && slices.Contains(HexAbilities, c.Choice)
}

// MarkRider is the extra damage a live mark adds to a hit.
type MarkRider struct {
	Label, DamageType string
}

// MarkRiderOn reports the extra damage of the caster's live Hunter's Mark or
// Hex on the creature at campaign second now: 1d6 Force or 1d6 Necrotic.
func MarkRiderOn(c *Concentration, target string, now int) (MarkRider, bool) {
	switch {
	case HuntersMarkMarks(c, target, now):
		return MarkRider{"Hunter's Mark", "force"}, true
	case HexMarks(c, target, now):
		return MarkRider{"Hex", "necrotic"}, true
	}
	return MarkRider{}, false
}

// HexMarks reports a live Hex (the caster's saved Concentration) on the
// creature at campaign second now.
func HexMarks(c *Concentration, target string, now int) bool {
	return c != nil && c.Spell == HexSpell && c.StartedAt <= now && now < c.ExpiresAt && len(c.RecipientIDs) == 1 && c.RecipientIDs[0] == target
}

// RollHexOn rolls Hex's extra damage when the caster's live Hex curses target;
// it returns nil when it does not, or on a miss. It is the same 1d6 as Hunter's
// Mark, Necrotic, two dice on a Critical Hit.
func RollHexOn(c *Concentration, target string, now int, outcome string, dice Dice) (*ExtraDamage, error) {
	if !HexMarks(c, target, now) {
		return nil, nil
	}
	return RollHuntersMark(outcome, dice)
}

// HexCheckDisadvantage is the ability the live Hex makes the cursed creature
// roll ability checks with at Disadvantage, or "".
func HexCheckDisadvantage(c *Concentration, target string, now int) string {
	if !HexMarks(c, target, now) {
		return ""
	}
	return c.Choice
}

// verbalComponents lists the Verbal component of a spell that has one: every
// cohort spell but Mind Spike.
func verbalComponents(spell CohortSpell) []string {
	if spell.NoVerbal {
		return []string{}
	}
	return []string{"verbal"}
}
