package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The bounded Spirit Guardians fixture (SRD 5.2.1 PDF pp. 5, 16, 21-22, 36,
// 105-106, 164-165, 177, 179, 181, 187 and 188; adapted, see Attribution): one
// explicitly entitled level 5 or level 7 Cleric casts it with a level 3 or
// higher slot. The fixture's entitlement supplies the bound spell save DC and
// the caster's alignment; Edda derives neither, checks no components and
// grants no production Cleric eligibility.
const (
	SpiritGuardians                = "spirit-guardians"
	SpiritGuardiansIncludeCaster   = "spirit-guardians:include-caster"
	SpiritGuardiansMinSlot         = 3
	SpiritGuardiansDurationSeconds = 600
	SpiritGuardiansRadiusFeet      = 15

	// GuardianFixtureProfile names the only stored caster that can play it.
	GuardianFixtureProfile = "cleric-spirit-guardians-isolated-v1"

	guardianScopePrefix = "cleric-"
	guardianScopeSuffix = "-spirit-guardians-isolated-fixture"
	guardianSource      = prefix + "spells/spirit-guardians"
	emanationSource     = prefix + "rules-glossary/emanation"
)

// Triggers of the once-per-turn Wisdom save. Nothing else forces it.
const (
	TriggerEmanationMoved = "emanation-reaches-creature"
	TriggerCreatureEnters = "creature-enters"
	TriggerTurnEnd        = "creature-ends-turn-inside"
)

// Labelled Edda restrictions and adaptations. None of them is source text.
const (
	// SpiritGuardiansCasterReason explains why the caster is never in the area.
	SpiritGuardiansCasterReason = "Including yourself is unavailable: this Edda restriction does not offer the choice to put an Emanation's origin in its area, so you never make this save."
	// SwitchingSpeedAdaptation explains how a halved Speed is counted.
	SwitchingSpeedAdaptation = "Edda adaptation, not source text: each 5-foot step is checked against the Speed in force in the space the creature is leaving, minus the movement already spent this turn (adapted from the rule for switching between Speeds)."
	// SwitchingSpeedAdaptationSource marks that derivation term.
	SwitchingSpeedAdaptationSource = "edda:adaptation/spirit-guardians-switching-speed"
)

// SpiritGuardiansFixture stores the isolated caster's entitlement, committed
// cast operands and level 3 and level 4 slots.
type SpiritGuardiansFixture struct {
	Profile     string `json:"profile"`
	Entitled    bool   `json:"isolated_entitlement"`
	Alignment   string `json:"alignment"`
	SaveDC      int    `json:"spell_save_dc"`
	Level3Slots int    `json:"level_3_slots"`
	Level4Slots int    `json:"level_4_slots"`
}

// guardianSlots is the Cleric table's level 3 and level 4 slots (PDF p. 36)
// for the two supported fixture levels.
var guardianSlots = map[int]struct{ level3, level4, xp, nextXP int }{
	5: {2, 0, 6500, 14000},
	7: {3, 1, 23000, 34000},
}

// SlotLevels lists the slot levels the fixture's level has for this spell.
func guardianSlotLevels(level int) []int {
	if guardianSlots[level].level4 > 0 {
		return []int{3, 4}
	}
	return []int{3}
}

// slots returns the saved count of one slot level.
func (f *SpiritGuardiansFixture) slots(level int) *int {
	switch level {
	case 3:
		return &f.Level3Slots
	case 4:
		return &f.Level4Slots
	}
	return nil
}

// SlotsLeft is the slot count a lifecycle or concentration receipt reports:
// the level 1 slots, or the Spirit Guardians fixture's level 3 and 4 slots.
func (c *CastingBuild) SlotsLeft() int {
	if f := c.SpellCohort; f != nil {
		return f.slotsLeft()
	}
	if f := c.SpiritGuardians; f != nil {
		return f.Level3Slots + f.Level4Slots
	}
	return c.Slots
}

// IsSpiritGuardiansFixture reports a sheet projected from this fixture.
func IsSpiritGuardiansFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasPrefix(sheet.Scope, guardianScopePrefix) && strings.HasSuffix(sheet.Scope, guardianScopeSuffix)
}

// SpiritGuardiansDamageType is Radiant for a good or neutral caster and
// Necrotic for an evil one. The source states no type for an unaligned
// caster, so that and any unknown alignment keep the cast unavailable.
func SpiritGuardiansDamageType(alignment string) (string, error) {
	switch alignment {
	case "good", "neutral":
		return "radiant", nil
	case "evil":
		return "necrotic", nil
	case "unaligned":
		return "", fmt.Errorf("Spirit Guardians is unavailable: the source states no damage type for an unaligned caster.")
	}
	return "", fmt.Errorf("Spirit Guardians is unavailable: the caster's alignment (good, neutral or evil) is unknown.")
}

// projectSpiritGuardiansFixture derives the isolated level 5 or level 7
// Cleric's sheet. Every field another fixture owns must be empty.
func projectSpiritGuardiansFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	c := b.Casting
	f := c.SpiritGuardians
	table, supported := guardianSlots[level]
	other := *c
	other.SpiritGuardians, other.Concentration = nil, nil
	if !supported || f.Profile != GuardianFixtureProfile || !f.Entitled || other != (CastingBuild{}) || b.Wizard != nil || b.Bard != nil || b.Barbarian != nil || b.Features != nil || b.Advancement != nil || b.FightingStyle != "" || b.Armor != "none" || b.Shield || b.SecondWind != 0 || b.ActionSurgeSpent || b.LastFighterLongRest != nil {
		return nil, fmt.Errorf("supported Spirit Guardians projection: the entitled isolated level 5 or level 7 Cleric fixture only")
	}
	sheet.Scope = fmt.Sprintf("%s%d%s", guardianScopePrefix, level, guardianScopeSuffix)
	sheet.Proficiency = derived(term(fmt.Sprintf("Level %d proficiency", level), 3, "character/proficiency"))
	if err := projectAbilities(sheet, b, "Cleric", "cleric/core-traits", "wisdom", "charisma"); err != nil {
		return nil, err
	}
	constitution := sheet.Abilities["constitution"].Modifier.Value
	sheet.MaxHP = derived(term("Cleric first-level Hit Die", 8, "cleric/core-traits"), term("constitution", constitution, "character/hit-points"), term(fmt.Sprintf("Levels 2 to %d (fixed 5 + Constitution each)", level), (level-1)*max(1, 5+constitution), "character/level-advancement"))
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < table.xp || b.HitDice < 0 || b.HitDice > level || f.Level3Slots < 0 || f.Level3Slots > table.level3 || f.Level4Slots < 0 || f.Level4Slots > table.level4 {
		return nil, fmt.Errorf("invalid Spirit Guardians fixture vitals or resources")
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	sheet.Defenses["armor-class"] = derived(term("Unarmored", 10, "armor/unarmored"), term("dexterity", dexterity, "character/ability-modifiers"))
	sheet.Defenses["initiative"] = derived(term("dexterity", dexterity, "combat/initiative"))
	sheet.Resources = []Resource{{"spell-slot-3", "Level 3 spell slots", f.Level3Slots, table.level3, prefix + "cleric/spellcasting"}}
	if table.level4 > 0 {
		sheet.Resources = append(sheet.Resources, Resource{"spell-slot-4", "Level 4 spell slots", f.Level4Slots, table.level4, prefix + "cleric/spellcasting"})
	}
	sheet.Resources = append(sheet.Resources, Resource{"hit-dice", "Hit Dice (d8)", b.HitDice, level, prefix + "character/hit-dice"})
	sheet.Capabilities = []Capability{}
	// The fixture's entitlement stands for the casting requirements: this slice
	// validates no component, so none is listed as checked.
	sheet.Spellcasting = &Spellcasting{Ability: "wisdom", Modifier: sheet.Abilities["wisdom"].Modifier, Spells: []Spell{{ID: SpiritGuardians, Label: "Spirit Guardians", Known: true, Prepared: true, Playable: true, Components: []string{"supplied by the isolated fixture"}, ComponentsAvailable: true, SlotLevels: guardianSlotLevels(level), SourceID: guardianSource}}}
	if concentration := c.Concentration; concentration != nil {
		if concentration.Spell != SpiritGuardians || !validConcentration(concentration, c) {
			return nil, fmt.Errorf("invalid saved concentration")
		}
		sheet.Concentration = concentration
	}
	sheet.Progression = Progression{xp, table.xp, table.nextXP, prefix + "character/level-advancement"}
	return sheet, nil
}

// SpiritGuardiansEffect is the cast's committed operands, saved with the
// caster's Concentration. UnaffectedIDs are the creatures designated when the
// spell was cast; nothing adds to, removes from or re-chooses the set.
type SpiritGuardiansEffect struct {
	SlotLevel     int      `json:"slot_level"`
	SaveDC        int      `json:"save_dc"`
	Alignment     string   `json:"alignment"`
	DamageType    string   `json:"damage_type"`
	UnaffectedIDs []string `json:"unaffected_ids"`
}

// Valid reports operands the fixture can have committed.
func (e *SpiritGuardiansEffect) Valid() bool {
	if e == nil || e.SlotLevel < SpiritGuardiansMinSlot || e.SlotLevel > 9 || e.SaveDC < 1 || e.SaveDC > 30 || e.UnaffectedIDs == nil {
		return false
	}
	damageType, err := SpiritGuardiansDamageType(e.Alignment)
	if err != nil || damageType != e.DamageType {
		return false
	}
	for i, id := range e.UnaffectedIDs {
		if id == "" || slices.Contains(e.UnaffectedIDs[:i], id) {
			return false
		}
	}
	return true
}

// DamageDice is 3d8, plus 1d8 for each slot level above three.
func (e *SpiritGuardiansEffect) DamageDice() int { return 3 + e.SlotLevel - SpiritGuardiansMinSlot }

// SpiritGuardiansInput is the trusted input of one cast. Designated and their
// names come from the server's revalidated list of known creatures.
type SpiritGuardiansInput struct {
	ActionID      string
	CasterID      string
	SlotLevel     int
	DesignatedIDs []string
	Designated    []string
	Now           int
}

// SpiritGuardiansCastReason names why the sheet's caster cannot cast with a
// slot of the level, or is empty.
func SpiritGuardiansCastReason(b *Build, sheet *CharacterSheet, slotLevel int) string {
	if b == nil || b.Casting == nil || b.Casting.SpiritGuardians == nil || !b.Casting.SpiritGuardians.Entitled || !IsSpiritGuardiansFixture(sheet) {
		return "Spirit Guardians is not available to this caster."
	}
	if slotLevel < SpiritGuardiansMinSlot {
		return "Spirit Guardians needs a level 3 or higher spell slot."
	}
	if !slices.Contains(sheet.Spellcasting.Spells[0].SlotLevels, slotLevel) {
		return fmt.Sprintf("This caster has no level %d spell slot.", slotLevel)
	}
	f := b.Casting.SpiritGuardians
	if _, err := SpiritGuardiansDamageType(f.Alignment); err != nil {
		return err.Error()
	}
	if f.SaveDC < 1 || f.SaveDC > 30 {
		return "Spirit Guardians is unavailable: the caster's bound spell save DC is unknown."
	}
	if *f.slots(slotLevel) <= 0 {
		return fmt.Sprintf("No level %d spell slot remains.", slotLevel)
	}
	return ""
}

// CastSpiritGuardians spends one slot and starts the 10-minute Concentration
// that owns the designation. It mutates the detached build under the caller's
// transaction and replaces the caster's earlier Concentration. It rolls
// nothing: the cast itself forces no save.
func CastSpiritGuardians(b *Build, sheet *CharacterSheet, cast SpiritGuardiansInput) (*EffectReceipt, error) {
	if reason := SpiritGuardiansCastReason(b, sheet, cast.SlotLevel); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if sheet.HP.Value <= 0 || cast.Now < 0 || cast.ActionID == "" || cast.CasterID == "" || len(cast.Designated) != len(cast.DesignatedIDs) {
		return nil, fmt.Errorf("conscious caster, cast identity and campaign clock required")
	}
	if slices.Contains(cast.DesignatedIDs, cast.CasterID) {
		return nil, fmt.Errorf("%s", SpiritGuardiansCasterReason)
	}
	f := b.Casting.SpiritGuardians
	damageType, err := SpiritGuardiansDamageType(f.Alignment)
	if err != nil {
		return nil, err
	}
	effect := &SpiritGuardiansEffect{SlotLevel: cast.SlotLevel, SaveDC: f.SaveDC, Alignment: f.Alignment, DamageType: damageType, UnaffectedIDs: append([]string{}, cast.DesignatedIDs...)}
	if !effect.Valid() {
		return nil, fmt.Errorf("Spirit Guardians designates distinct known creatures")
	}
	c := b.Casting
	slot := f.slots(cast.SlotLevel)
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: SpellCast, Before: c.Concentration, TimeBefore: cast.Now, TimeAfter: cast.Now, SlotsBefore: *slot, SlotsAfter: *slot - 1, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice,
		SourceIDs: []string{guardianSource, emanationSource, prefix + "rules-glossary/concentration", prefix + "cleric/spellcasting"}}
	*slot--
	c.Concentration = &Concentration{ID: cast.ActionID, Spell: SpiritGuardians, StartedAt: cast.Now, ExpiresAt: cast.Now + SpiritGuardiansDurationSeconds, SpiritGuardians: effect}
	r.After = c.Concentration
	unaffected := "none"
	if len(cast.Designated) > 0 {
		unaffected = strings.Join(cast.Designated, ", ")
	}
	r.Reason = fmt.Sprintf("Spirit Guardians cast with one level %d slot and the Magic action: a 15-foot Emanation, DC %d Wisdom save, %dd8 %s, concentration up to 10 minutes. Designated as unaffected: %s. The cast itself forces no save.", cast.SlotLevel, effect.SaveDC, effect.DamageDice(), damageLabel(damageType), unaffected)
	return r, nil
}

func damageLabel(damageType string) string {
	if damageType == "" {
		return ""
	}
	return strings.ToUpper(damageType[:1]) + damageType[1:]
}

// EmanationContains reports whether a creature at the trusted exact distance
// from the caster is in the 15-foot Emanation: 15 feet or less, and no Total
// Cover blocks every straight line from the caster. Edda stores no grid, so
// this distance test is an adaptation; unknown facts are the caller's to refuse.
func EmanationContains(distanceFeet int, cover string) bool {
	return distanceFeet >= 0 && distanceFeet <= SpiritGuardiansRadiusFeet && cover != "total"
}

// TurnIdentity names the turn in progress: one encounter's round, turn owner
// and sequence number. A save is limited to once for each of these.
type TurnIdentity struct {
	EncounterID string `json:"encounter_id"`
	Round       int    `json:"round"`
	OwnerID     string `json:"turn_owner_id"`
	Sequence    int    `json:"turn_sequence"`
}

// Valid reports a complete identity.
func (t TurnIdentity) Valid() bool {
	return t.EncounterID != "" && t.Round >= 1 && t.OwnerID != "" && t.Sequence >= 1
}

// EmanationSaveKey is the once-per-turn record's identity.
type EmanationSaveKey struct {
	CastID     string
	CreatureID string
	Turn       TurnIdentity
}

// EmanationTargets keeps, in order, the creatures a trigger forces to save:
// never the caster, a creature designated at the cast, or one that already
// saved against this cast on this turn.
func EmanationTargets(cast *Concentration, casterID string, turn TurnIdentity, creatureIDs []string, saved map[EmanationSaveKey]bool) []string {
	if cast == nil || cast.Spell != SpiritGuardians || !cast.SpiritGuardians.Valid() {
		return nil
	}
	var due []string
	for _, id := range creatureIDs {
		if id == "" || id == casterID || slices.Contains(due, id) || slices.Contains(cast.SpiritGuardians.UnaffectedIDs, id) || saved[EmanationSaveKey{cast.ID, id, turn}] {
			continue
		}
		due = append(due, id)
	}
	return due
}

// EmanationCreature is the server-only facts of one saving creature: its
// Wisdom saving throw modifier and the live Bless cast on it, if any.
type EmanationCreature struct {
	ID         string
	Name       string
	WisdomSave int
	Bless      string
	// Lucky says the creature is a Halfling character: Luck rerolls a 1.
	Lucky bool
	// Advantage names what gives this save Advantage.
	Advantage []string
}

// EmanationSave is the private record of one committed save. Die, modifier and
// total stay on the server; PublicReceipt is what players see.
type EmanationSave struct {
	CastID     string       `json:"cast_id"`
	CreatureID string       `json:"creature_id"`
	Creature   string       `json:"creature"`
	Turn       TurnIdentity `json:"turn"`
	Trigger    string       `json:"trigger"`
	SaveDC     int          `json:"save_dc"`
	Die        int          `json:"die"`
	Luck       *LuckReroll  `json:"luck,omitempty"`
	Modifier   int          `json:"modifier"`
	Bless      *BlessRoll   `json:"bless,omitempty"`
	Total      int          `json:"total"`
	Success    bool         `json:"success"`
	DamageType string       `json:"damage_type"`
	DamageDice []int        `json:"damage_dice"`
	Rolled     int          `json:"rolled"`
	// Damage is what the creature takes: the save's share of Rolled, then any
	// Resistance the damage pipeline applies.
	Damage     int                `json:"damage"`
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
}

// ResolveEmanationSaves resolves one trigger that forces the creatures to save
// at the same time: the damage is rolled once for all of them, and each makes
// its own Wisdom save. A failure takes the whole roll and a success half,
// rounded down. Every input is checked before any die is rolled.
func ResolveEmanationSaves(cast *Concentration, casterID string, turn TurnIdentity, trigger string, creatures []EmanationCreature, dice Dice) ([]EmanationSave, error) {
	if trigger != TriggerEmanationMoved && trigger != TriggerCreatureEnters && trigger != TriggerTurnEnd {
		return nil, fmt.Errorf("unsupported Spirit Guardians trigger %q", trigger)
	}
	if cast == nil || cast.Spell != SpiritGuardians || !cast.SpiritGuardians.Valid() || casterID == "" || !turn.Valid() {
		return nil, fmt.Errorf("a live Spirit Guardians cast and the turn in progress are required")
	}
	if len(creatures) == 0 {
		return nil, nil
	}
	ids := make([]string, len(creatures))
	for i, creature := range creatures {
		ids[i] = creature.ID
	}
	if len(EmanationTargets(cast, casterID, turn, ids, nil)) != len(creatures) {
		return nil, fmt.Errorf("Spirit Guardians affects only distinct creatures that are not designated, never the caster")
	}
	if dice == nil {
		return nil, fmt.Errorf("dice source required")
	}
	effect := cast.SpiritGuardians
	var damageDice []int
	rolled := 0
	for range effect.DamageDice() {
		v := dice.Intn(8)
		if v < 0 || v >= 8 {
			return nil, fmt.Errorf("invalid d8")
		}
		damageDice = append(damageDice, v+1)
		rolled += v + 1
	}
	saves := make([]EmanationSave, 0, len(creatures))
	for _, creature := range creatures {
		count := 1
		if len(creature.Advantage) > 0 {
			count = 2
		}
		faces, luck, err := rollD20s(count, roller{lucky: creature.Lucky, creature: creature.Name}, dice)
		if err != nil {
			return nil, err
		}
		bless, err := rollBless(creature.Bless, dice)
		if err != nil {
			return nil, err
		}
		save := EmanationSave{CastID: cast.ID, CreatureID: creature.ID, Creature: creature.Name, Turn: turn, Trigger: trigger, SaveDC: effect.SaveDC, Die: slices.Max(faces), Luck: luck, Modifier: creature.WisdomSave, Bless: bless, DamageType: effect.DamageType, DamageDice: slices.Clone(damageDice), Rolled: rolled, Damage: rolled}
		save.Total = save.Die + save.Modifier + bless.Bonus()
		change, _, err := answerNearby(NearbyTest{Roller: Roller{ID: creature.ID, Name: creature.Name}, Test: savedAbility("wisdom"), Success: save.Total >= effect.SaveDC, Save: true}, save.Total, effect.SaveDC, false, dice)
		if err != nil {
			return nil, err
		}
		save.Total += change
		save.Success = save.Total >= effect.SaveDC
		save.Damage = SaveForHalfDamage("wisdom", rolled, save.Success, false)
		saves = append(saves, save)
	}
	return saves, nil
}

// EmanationReceipt is the player-safe account of one save. It carries the
// caster's own DC and damage roll, but no creature statistic: no save die,
// modifier or total, and no Hit Points.
type EmanationReceipt struct {
	RulesVersion string       `json:"rules_version"`
	Spell        string       `json:"spell"`
	CastID       string       `json:"cast_id"`
	Trigger      string       `json:"trigger"`
	Turn         TurnIdentity `json:"turn"`
	CreatureID   string       `json:"creature_id"`
	Creature     string       `json:"creature"`
	SaveDC       int          `json:"save_dc"`
	Outcome      string       `json:"outcome"`
	DamageType   string       `json:"damage_type"`
	DamageDice   []int        `json:"damage_dice"`
	RolledDamage int          `json:"rolled_damage"`
	Damage       int          `json:"damage"`
	// Resistance names the halving that applied to this damage, if any.
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
	Reason     string             `json:"reason"`
	SourceIDs  []string           `json:"source_ids"`
}

var triggerReasons = map[string]string{
	TriggerEmanationMoved: "the Emanation reaches it",
	TriggerCreatureEnters: "it enters the Emanation",
	TriggerTurnEnd:        "it ends its turn in the Emanation",
}

// PublicReceipt projects the private record for players.
func (s EmanationSave) PublicReceipt() *EmanationReceipt {
	outcome, verb := "failure", "fails"
	if s.Success {
		outcome, verb = "success", "succeeds on"
	}
	return &EmanationReceipt{RulesVersion: "srd-5.2.1", Spell: SpiritGuardians, CastID: s.CastID, Trigger: s.Trigger, Turn: s.Turn, CreatureID: s.CreatureID, Creature: s.Creature, SaveDC: s.SaveDC, Outcome: outcome, DamageType: s.DamageType, DamageDice: slices.Clone(s.DamageDice), RolledDamage: s.Rolled, Damage: s.Damage, Resistance: s.Resistance,
		Reason:    fmt.Sprintf("Spirit Guardians: %s %s the DC %d Wisdom save as %s and takes %d %s damage.%s", s.Creature, verb, s.SaveDC, triggerReasons[s.Trigger], s.Damage, damageLabel(s.DamageType), ResistanceNote(s.Resistance)),
		SourceIDs: []string{guardianSource, emanationSource, prefix + "d20-tests/saving-throws"}}
}

// HalvedSpeed is half a Speed, rounded down.
func HalvedSpeed(speed int) int { return speed / 2 }

// ProjectSpeeds halves every Speed a creature has, walking and special alike,
// while it is in the Emanation. It never changes base.
func ProjectSpeeds(base map[string]int, halved bool) map[string]int {
	projected := make(map[string]int, len(base))
	for kind, feet := range base {
		if halved {
			feet = HalvedSpeed(feet)
		}
		projected[kind] = feet
	}
	return projected
}

// SwitchingMovementLeft is the movement the Speed in force still allows. left
// is what remains at the base Speed (with any extra movement) after what was
// spent this turn; a halved Speed takes the difference away once. The result
// may be zero or negative.
func SwitchingMovementLeft(left, baseSpeed int, halved bool) int {
	if halved {
		left -= baseSpeed - HalvedSpeed(baseSpeed)
	}
	return left
}

// SpeedValue derives the Speed in force from the unchanged base Speed.
func SpeedValue(baseSpeed int, halved bool) Value {
	terms := []Term{term("Base Speed", baseSpeed, "rules-glossary/speed")}
	if halved {
		terms = append(terms, term("Spirit Guardians: halved while in the Emanation (rounded down)", HalvedSpeed(baseSpeed)-baseSpeed, "spells/spirit-guardians"))
	}
	value := derived(terms...)
	value.Derivation = append(value.Derivation, Term{Label: SwitchingSpeedAdaptation, SourceID: SwitchingSpeedAdaptationSource})
	return value
}

// SpeedReceipt is the player-visible movement account of a creature whose turn
// the Emanation's halving touched.
type SpeedReceipt struct {
	RulesVersion string         `json:"rules_version"`
	CastID       string         `json:"cast_id"`
	CreatureID   string         `json:"creature_id"`
	Creature     string         `json:"creature"`
	Halved       bool           `json:"halved"`
	BaseSpeed    int            `json:"base_speed"`
	Speed        Value          `json:"speed"`
	Speeds       map[string]int `json:"speeds"`
	Moved        int            `json:"moved_feet"`
	Left         int            `json:"feet_left"`
	Reason       string         `json:"reason"`
	SourceIDs    []string       `json:"source_ids"`
}
