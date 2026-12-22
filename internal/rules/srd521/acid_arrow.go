package srd521

import "fmt"

// The bounded Acid Arrow fixture (SRD 5.2.1 PDF pp. 105 and 107; adapted, see
// Attribution): one level 2 slot, a ranged spell attack for 4d4 Acid damage
// and, after a hit, 2d4 more at the end of the target's next turn.
const (
	AcidArrowSpell     = "acid-arrow"
	AcidArrowSlotLevel = 2
	AcidArrowRangeFeet = 90
	acidArrowDice      = 4
	acidArrowTickDice  = 2

	// DelayedTargetTurnEnd is the only supported delayed-damage phase.
	DelayedTargetTurnEnd = "target-turn-end"
	DelayedPending       = "pending"
	// DelayedDue marks an event whose turn has ended, until the same
	// confirmation resolves it.
	DelayedDue      = "due"
	DelayedResolved = "resolved"
	// DelayedUnavailable closes an event whose timing no supported rule
	// provides. It applies no damage.
	DelayedUnavailable = "unavailable"

	acidArrowSource = prefix + "spells/acid-arrow"
)

// DelayedDamage is one durable damage event: its cast, its target and the
// exact turn whose end triggers it. Dice and Damage are set only once it
// resolves. It holds no target statistics.
type DelayedDamage struct {
	CastID   string `json:"cast_id"`
	Spell    string `json:"spell"`
	CasterID string `json:"caster_id"`
	TargetID string `json:"target_id"`
	Target   string `json:"target"`
	Phase    string `json:"phase"`
	DueRound int    `json:"due_round"`
	DueTurn  int    `json:"due_turn"`
	Status   string `json:"status"`
	Dice     []int  `json:"dice,omitempty"`
	// Slot is the slot level the cast used; the later damage grows by 1d4 for
	// each level above 2. Zero is the level 2 fixture.
	Slot       int    `json:"slot,omitempty"`
	Damage     int    `json:"damage,omitempty"`
	DamageType string `json:"damage_type"`
	Reason     string `json:"reason,omitempty"`
	// Resistance names the target's halving; Damage is what it takes after it.
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
}

// AcidArrowReceipt is the public account of one cast. Attack.Damage is the
// immediate damage; Delayed is the one scheduled event after a hit.
type AcidArrowReceipt struct {
	RulesVersion string         `json:"rules_version"`
	Kind         string         `json:"kind"`
	Spell        string         `json:"spell"`
	SlotLevel    int            `json:"slot_level"`
	SlotsBefore  int            `json:"slots_before"`
	SlotsAfter   int            `json:"slots_after"`
	Attack       AttackReceipt  `json:"attack"`
	Delayed      *DelayedDamage `json:"delayed,omitempty"`
}

// Hit reports a hit or Critical Hit, which schedules the delayed damage.
func (r *AcidArrowReceipt) Hit() bool { return r.Attack.Outcome != "miss" }

// AcidArrowModifier is the Wizard's ranged spell attack bonus.
func AcidArrowModifier(sheet *CharacterSheet) Value {
	return derived(term("Intelligence", sheet.Abilities["intelligence"].Modifier.Value, "character/ability-modifiers"), term("Wizard spell attack proficiency", sheet.Proficiency.Value, "wizard/spellcasting"))
}

// rollD4s rolls count four-sided dice.
func rollD4s(count int, dice Dice) (values []int, total int, err error) {
	for i := 0; i < count; i++ {
		v := dice.Intn(4)
		if v < 0 || v >= 4 {
			return nil, 0, fmt.Errorf("invalid d4")
		}
		values = append(values, v+1)
		total += v + 1
	}
	return values, total, nil
}

// ResolveAcidArrow rolls one ranged spell attack from the fixture against a
// target whose range and path the caller validated. A hit deals 4d4 Acid
// damage, and a Critical Hit rolls those dice twice. A miss deals half of one
// 4d4 roll, rounded down, and nothing later. The delayed 2d4 is rolled when it
// triggers and, as an Edda adaptation, is not doubled by a Critical Hit.
func ResolveAcidArrow(sheet *CharacterSheet, slotLevel, armorClass int, facts IncomingAttack, dice Dice) (*AcidArrowReceipt, error) {
	if !IsWizardFixture(sheet) || sheet.Spellcasting == nil || sheet.HP.Value <= 0 || armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("a conscious Wizard is required")
	}
	if slotLevel != AcidArrowSlotLevel {
		return nil, fmt.Errorf("only a level 2 slot is supported")
	}
	spell, slots := sheet.Spellcasting.Spells[0], sheet.Resources[0]
	if !spell.Prepared || !spell.ComponentsAvailable || slots.Current <= 0 {
		return nil, fmt.Errorf("Acid Arrow or its slot is unavailable")
	}
	// The shared attack roll applies Advantage, Bless, natural 1 and 20 and
	// the Critical Hit; the spell's damage dice follow.
	facts.lucky = HasLuck(sheet)
	attack, err := resolveAttackRoll(sheet.RulesVersion, "Acid Arrow", withExhaustion(sheet, AcidArrowModifier(sheet)), 0, 0, "acid", armorClass, facts, dice)
	if err != nil {
		return nil, err
	}
	attack.Kind = SpellCast
	attack.SourceIDs = targetSources(attack, acidArrowSource)
	count := acidArrowDice
	if attack.Outcome == "critical-hit" {
		count *= 2
	}
	values, total, err := rollD4s(count, dice)
	if err != nil {
		return nil, err
	}
	attack.DamageDice, attack.Damage = values, total
	if attack.Outcome == "miss" {
		attack.Damage = total / 2
	}
	return &AcidArrowReceipt{RulesVersion: sheet.RulesVersion, Kind: SpellCast, Spell: AcidArrowSpell, SlotLevel: slotLevel, SlotsBefore: slots.Current, SlotsAfter: slots.Current - 1, Attack: *attack}, nil
}

// ResolveDelayedAcid rolls a due event's 2d4 once and returns the resolved
// copy. Only an event whose turn ended can resolve.
func ResolveDelayedAcid(event DelayedDamage, dice Dice) (DelayedDamage, error) {
	if (event.Spell != AcidArrowSpell && event.Spell != VitriolicSphereSpell) || event.Phase != DelayedTargetTurnEnd || event.Status != DelayedDue || dice == nil {
		return event, fmt.Errorf("no delayed Acid Arrow damage is due")
	}
	count := acidArrowTickDice + max(0, event.Slot-AcidArrowSlotLevel)
	if event.Spell == VitriolicSphereSpell {
		// A higher slot adds to Vitriolic Sphere's first damage only.
		count = VitriolicDelayedDice
	}
	values, total, err := rollD4s(count, dice)
	if err != nil {
		return event, err
	}
	event.Status, event.Dice = DelayedResolved, values
	return event.Taking(total, nil), nil
}

// Taking returns the resolved event with the damage its target takes: the
// roll, or what is left after the Resistance the damage pipeline applied.
func (d DelayedDamage) Taking(damage int, resisted *ResistanceReceipt) DelayedDamage {
	d.Damage, d.Resistance = damage, resisted
	label := "Acid Arrow"
	if d.Spell == VitriolicSphereSpell {
		label = "Vitriolic Sphere"
	}
	d.Reason = fmt.Sprintf("At the end of %s's turn, %s deals %d more Acid damage.%s", d.Target, label, damage, ResistanceNote(resisted))
	return d
}
