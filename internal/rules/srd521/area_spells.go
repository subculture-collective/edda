package srd521

import (
	"fmt"
	"slices"
)

// The spell cohort's Circle of the Land spells (SRD 5.2.1 PDF pp. 107-175;
// adapted, see Attribution). An area's members always come from a trusted
// ruling; nothing here derives geometry.
const (
	AcidSplashSpell    = "acid-splash"
	BlightSpell        = "blight"
	BlurSpell          = "blur"
	BurningHandsSpell  = "burning-hands"
	ConeOfColdSpell    = "cone-of-cold"
	FireBoltSpell      = "fire-bolt"
	FireballSpell      = "fireball"
	FogCloudSpell      = "fog-cloud"
	IceStormSpell      = "ice-storm"
	InsectPlagueSpell  = "insect-plague"
	LightningBoltSpell = "lightning-bolt"
	MistyStepSpell     = "misty-step"
	RayOfFrostSpell    = "ray-of-frost"
	ShockingGraspSpell = "shocking-grasp"
	SleepSpell         = "sleep"
	SleetStormSpell    = "sleet-storm"
	LesserRestoration  = "lesser-restoration"

	// CohortPlant targets Blight at a nonmagical plant that isn't a creature.
	CohortPlant = "plant"
	// CohortShake spends an action to shake the sleeper out of Sleep.
	CohortShake = "shake"
	// CohortDisperse ends a Fog Cloud a ruled strong wind reaches.
	CohortDisperse = "disperse"

	// RayOfFrostSlowFeet is the Speed a Ray of Frost hit takes away.
	RayOfFrostSlowFeet = 10
	// BlurDisadvantage labels the Disadvantage Blur gives an attack.
	BlurDisadvantage = "target is Blurred"
	// BlurSource is Blur's source ID.
	BlurSource = prefix + "spells/blur"
	// SleepSource is the trusted source of Sleep's condition instances.
	SleepSource = prefix + "spells/sleep"
)

var circleSpells = []CohortSpell{
	{ID: AcidSplashSpell, Label: "Acid Splash", Casting: CastingAction, RangeFeet: 60, Somatic: true},
	{ID: FireBoltSpell, Label: "Fire Bolt", Casting: CastingAction, RangeFeet: 120, Somatic: true},
	{ID: RayOfFrostSpell, Label: "Ray of Frost", Casting: CastingAction, RangeFeet: 60, Somatic: true},
	{ID: ShockingGraspSpell, Label: "Shocking Grasp", Casting: CastingAction, RangeFeet: 5, Somatic: true},
	{ID: BurningHandsSpell, Label: "Burning Hands", Level: 1, Casting: CastingAction, Somatic: true},
	{ID: FogCloudSpell, Label: "Fog Cloud", Level: 1, Casting: CastingAction, Concentration: 3600, RangeFeet: 120, Somatic: true},
	{ID: SleepSpell, Label: "Sleep", Level: 1, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true, MaterialText: "a pinch of sand or rose petals"},
	{ID: BlurSpell, Label: "Blur", Level: 2, Casting: CastingAction, Concentration: 60},
	{ID: LesserRestoration, Label: "Lesser Restoration", Level: 2, Casting: CastingBonusAction, RangeFeet: 5, Somatic: true},
	{ID: MistyStepSpell, Label: "Misty Step", Level: 2, Casting: CastingBonusAction},
	{ID: FireballSpell, Label: "Fireball", Level: 3, Casting: CastingAction, RangeFeet: 150, Somatic: true, MaterialText: "a ball of bat guano and sulfur"},
	{ID: LightningBoltSpell, Label: "Lightning Bolt", Level: 3, Casting: CastingAction, Somatic: true, MaterialText: "a bit of fur and a crystal rod"},
	{ID: SleetStormSpell, Label: "Sleet Storm", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 150, Somatic: true, MaterialText: "a miniature umbrella"},
	{ID: BlightSpell, Label: "Blight", Level: 4, Casting: CastingAction, RangeFeet: 30, Somatic: true},
	{ID: IceStormSpell, Label: "Ice Storm", Level: 4, Casting: CastingAction, RangeFeet: 300, Somatic: true, MaterialText: "a mitten"},
	{ID: ConeOfColdSpell, Label: "Cone of Cold", Level: 5, Casting: CastingAction, Somatic: true, MaterialText: "a small crystal or glass cone"},
	{ID: InsectPlagueSpell, Label: "Insect Plague", Level: 5, Casting: CastingAction, Concentration: 600, RangeFeet: 300, Somatic: true, MaterialText: "a locust"},
}

// lesserRestorationConditions are the conditions Lesser Restoration ends.
var lesserRestorationConditions = []string{ConditionBlinded, ConditionDeafened, ConditionParalyzed, ConditionPoisoned}

// DamageDice is one damage type's dice.
type DamageDice struct {
	Type         string
	Count, Sides int
}

// AreaSpell is one area spell's source contract. SizeFeet is a Cone's or
// Line's length and a Sphere's or Cylinder's radius.
type AreaSpell struct {
	Shape    string
	SizeFeet int
	// SizePerSlot is added to SizeFeet for each slot level above the spell's.
	SizePerSlot int
	// FromCaster marks a Cone or Line that starts at the caster.
	FromCaster bool
	// Ability is the saving throw, or empty without one.
	Ability string
	// Damage rolls once for every creature. A cantrip multiplies its dice by
	// its tier; a leveled spell adds one die to the first for each slot level
	// above its own.
	Damage     []DamageDice
	HalfOnSave bool
	// Ignites marks flammable objects in the area catching fire.
	Ignites bool
}

var areaSpells = map[string]AreaSpell{
	// Blight has no area: it saves one visible creature.
	BlightSpell:        {Shape: "creature", Ability: "constitution", Damage: []DamageDice{{"necrotic", 8, 8}}, HalfOnSave: true},
	AcidSplashSpell:    {Shape: "sphere", SizeFeet: 5, Ability: "dexterity", Damage: []DamageDice{{"acid", 1, 6}}},
	BurningHandsSpell:  {Shape: "cone", SizeFeet: 15, FromCaster: true, Ability: "dexterity", Damage: []DamageDice{{"fire", 3, 6}}, HalfOnSave: true, Ignites: true},
	FireballSpell:      {Shape: "sphere", SizeFeet: 20, Ability: "dexterity", Damage: []DamageDice{{"fire", 8, 6}}, HalfOnSave: true, Ignites: true},
	ConeOfColdSpell:    {Shape: "cone", SizeFeet: 60, FromCaster: true, Ability: "constitution", Damage: []DamageDice{{"cold", 8, 8}}, HalfOnSave: true},
	LightningBoltSpell: {Shape: "line", SizeFeet: 100, FromCaster: true, Ability: "dexterity", Damage: []DamageDice{{"lightning", 8, 6}}, HalfOnSave: true},
	IceStormSpell:      {Shape: "cylinder", SizeFeet: 20, Ability: "dexterity", Damage: []DamageDice{{"bludgeoning", 2, 10}, {"cold", 4, 6}}, HalfOnSave: true},
	InsectPlagueSpell:  {Shape: "sphere", SizeFeet: 20, Ability: "constitution", Damage: []DamageDice{{"piercing", 4, 10}}, HalfOnSave: true},
	FogCloudSpell:      {Shape: "sphere", SizeFeet: 20, SizePerSlot: 20},
	SleetStormSpell:    {Shape: "cylinder", SizeFeet: 20, Ability: "dexterity"},
	SleepSpell:         {Shape: "sphere", SizeFeet: 5, Ability: "wisdom"},
}

// AreaSpellByID returns an area spell's contract.
func AreaSpellByID(id string) (AreaSpell, bool) {
	a, ok := areaSpells[id]
	return a, ok
}

// SizeAt is the area's size for a spell of spellLevel cast with slot.
func (a AreaSpell) SizeAt(spellLevel, slot int) int {
	return a.SizeFeet + a.SizePerSlot*max(0, slot-spellLevel)
}

// IsCircleSpell reports a spell this file owns.
func IsCircleSpell(id string) bool {
	return slices.ContainsFunc(circleSpells, func(s CohortSpell) bool { return s.ID == id })
}

// SourceID is a spell's source ID.
func SourceID(spell string) string { return prefix + "spells/" + spell }

// ZoneSpell reports a concentration area whose later turns force saves.
func ZoneSpell(id string) bool { return id == InsectPlagueSpell || id == SleetStormSpell }

// DamageRoll is one damage type's roll.
type DamageRoll struct {
	Type  string
	Dice  []int
	Total int
}

// RollAreaDamage rolls an area spell's damage once, for a caster of total
// level casting with slot (0 for a cantrip).
func RollAreaDamage(spell CohortSpell, level, slot int, dice Dice) ([]DamageRoll, error) {
	area, ok := AreaSpellByID(spell.ID)
	if !ok || len(area.Damage) == 0 || (spell.Level == 0) != (slot == 0) || (slot != 0 && (slot < spell.Level || slot > 9)) {
		return nil, fmt.Errorf("unsupported area damage")
	}
	out := make([]DamageRoll, 0, len(area.Damage))
	for i, d := range area.Damage {
		count := d.Count
		if spell.Level == 0 {
			count *= CantripTier(level)
		} else if i == 0 {
			count += slot - spell.Level
		}
		rolls, total, err := RollCohortDice(count, d.Sides, dice)
		if err != nil {
			return nil, err
		}
		out = append(out, DamageRoll{d.Type, rolls, total})
	}
	return out, nil
}

// SaveDamage is what one creature takes of a roll after its saving throw.
func (a AreaSpell) SaveDamage(total int, success bool) int {
	switch {
	case !success:
		return total
	case a.HalfOnSave:
		return total / 2
	}
	return 0
}

// CoverSaveBonus is the bonus cover from an area's origin adds to a Dexterity
// saving throw.
func CoverSaveBonus(ability, cover string) int {
	if ability != "dexterity" {
		return 0
	}
	switch cover {
	case "half":
		return 2
	case "three-quarters":
		return 5
	}
	return 0
}

// AreaSave is one creature's saving throw facts. AutoFail and AutoSucceed come
// from its conditions or its trusted traits and roll nothing.
type AreaSave struct {
	DC, Modifier          int
	Bless                 string
	AutoFail, AutoSucceed bool
}

// Resolve rolls the save.
func (s AreaSave) Resolve(dice Dice) (bool, error) {
	if s.AutoSucceed || s.AutoFail {
		return s.AutoSucceed, nil
	}
	rolls, _, err := RollCohortDice(1, 20, dice)
	if err != nil {
		return false, err
	}
	bless, err := rollBless(s.Bless, dice)
	if err != nil {
		return false, err
	}
	return rolls[0]+s.Modifier+bless.Bonus() >= s.DC, nil
}

// AttackSpell is one attack cantrip's damage.
type AttackSpell struct {
	Sides  int
	Type   string
	Ranged bool
}

var attackSpells = map[string]AttackSpell{
	FireBoltSpell:      {10, "fire", true},
	RayOfFrostSpell:    {8, "cold", true},
	ShockingGraspSpell: {8, "lightning", false},
}

// AttackSpellByID returns an attack cantrip's contract.
func AttackSpellByID(id string) (AttackSpell, bool) {
	a, ok := attackSpells[id]
	return a, ok
}

// ResolveSpellAttack rolls one spell attack against armorClass and, on a hit,
// one die per cantrip tier. A Critical Hit rolls them twice.
func ResolveSpellAttack(sheet *CharacterSheet, spell CohortSpell, level, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	cantrip, ok := AttackSpellByID(spell.ID)
	if !ok || !IsSpellCohortFixture(sheet) || sheet.Spellcasting == nil || armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("unsupported spell attack")
	}
	modifier := derived(term("Wisdom", sheet.Spellcasting.Modifier.Value, "character/ability-modifiers"), term("Spell attack proficiency", sheet.Proficiency.Value, "cleric/spellcasting"))
	attack, err := resolveAttackRoll(sheet.RulesVersion, spell.Label, modifier, 0, 0, cantrip.Type, armorClass, facts, dice)
	if err != nil {
		return nil, err
	}
	attack.Kind = SpellCast
	attack.SourceIDs = targetSources(attack, prefix+"spells/"+spell.ID)
	if attack.Outcome == "miss" {
		return attack, nil
	}
	count := CantripTier(level)
	if attack.Outcome == "critical-hit" {
		count *= 2
	}
	attack.DamageDice, attack.Damage, err = RollCohortDice(count, cantrip.Sides, dice)
	return attack, err
}

// SeesThroughBlur reports whether an attacker's trusted senses perceive the
// caster with Blindsight, which Total Cover blocks, or with Truesight, which
// also needs line of sight.
func SeesThroughBlur(blindsight, truesight, distance int, lineOfSight bool, cover string) bool {
	if cover == "total" {
		return false
	}
	return blindsight >= distance && blindsight > 0 || truesight >= distance && truesight > 0 && lineOfSight
}

// AreaCast is the slot of the caster's live concentration area.
type AreaCast struct {
	CastID    string `json:"cast_id"`
	SlotLevel int    `json:"slot_level"`
}

// AreaSaveReceipt is the public account of one later save a zone or Sleep
// forced. It holds no creature statistic.
type AreaSaveReceipt struct {
	RulesVersion string `json:"rules_version"`
	CastID       string `json:"cast_id"`
	Spell        string `json:"spell"`
	CreatureID   string `json:"creature_id"`
	Creature     string `json:"creature"`
	// Trigger is "enters", "turn-start", "turn-end" or "repeat".
	Trigger   string   `json:"trigger"`
	Success   bool     `json:"success"`
	Dice      []int    `json:"dice,omitempty"`
	Damage    int      `json:"damage,omitempty"`
	Reason    string   `json:"reason"`
	SourceIDs []string `json:"source_ids"`
}

// circleChoices are the Circle spells' explicit options.
func circleChoices(id string) []SpellChoice {
	switch id {
	case BlightSpell:
		return []SpellChoice{{ID: CohortPlant, Label: "A nonmagical plant that isn't a creature"}}
	case FogCloudSpell:
		return []SpellChoice{{CohortDisperse, "A strong wind disperses your fog (no cost)", true}}
	case SleepSpell:
		return []SpellChoice{{CohortShake, "Shake the sleeper awake (action)", true}}
	case LesserRestoration:
		var out []SpellChoice
		for _, condition := range lesserRestorationConditions {
			out = append(out, SpellChoice{ID: condition, Label: damageLabel(condition)})
		}
		return out
	}
	return nil
}
