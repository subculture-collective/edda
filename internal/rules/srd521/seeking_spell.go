package srd521

import (
	"fmt"
	"slices"
)

// SeekingReroll is the source-specific account of replacing one already
// rolled attack d20. It never records the target's private Armor Class.
const SeekingRerollSource = "srd-5.2.1:mechanic/sorcerer/metamagic/seeking-spell/reroll-attack-d20"
const SeekingNewFaceSource = "srd-5.2.1:mechanic/sorcerer/metamagic/seeking-spell/must-use-new-roll"

type SeekingReroll struct {
	Before        []int `json:"before"`
	After         []int `json:"after"`
	ReplacedIndex int   `json:"replaced_index"`
	BeforeDie     int   `json:"before_die"`
	NewFace       int   `json:"new_face"`
	Counted       int   `json:"counted"`
	BeforeTotal   int   `json:"before_total"`
	AfterTotal    int   `json:"after_total"`
	Bless         int   `json:"bless,omitempty"`
	Bane          int   `json:"bane,omitempty"`
}

// ResolveSeekingSpellAttack consumes the actual missed spell attack, not a
// fresh casting or attack. The existing cast-choice mode authorizes replacing
// its originally counted die if it misses. If two dice were rolled, retain
// the other and choose the higher/lower of the new pair as normal. The new
// face replaces its original even if worse; Bless and Bane stay unchanged.
// The ordinary spell damage reducer rolls once only if the new attack hits.
func ResolveSeekingSpellAttack(sheet *CharacterSheet, spell CohortSpell, level, slot, armorClass int, facts IncomingAttack, attack *AttackReceipt, plan *MetamagicPlan, dice Dice) (*AttackReceipt, *SeekingReroll, error) {
	return ResolveSeekingSpellAttackAt(sheet, spell, level, slot, armorClass, facts, attack, plan, -1, dice)
}

// ResolveSeekingSpellAttackAt additionally accepts the explicitly selected original die.
func ResolveSeekingSpellAttackAt(sheet *CharacterSheet, spell CohortSpell, level, slot, armorClass int, facts IncomingAttack, attack *AttackReceipt, plan *MetamagicPlan, selected int, dice Dice) (*AttackReceipt, *SeekingReroll, error) {
	cantrip, known := AttackSpellByID(spell.ID)
	if !known || !slices.Contains(metamagicAttackSpells, spell.ID) || attack == nil || attack.Kind != SpellCast || attack.Weapon != spell.Label || attack.Outcome != "miss" || attack.Die < 1 || attack.Die > 20 || attack.Damage != 0 || len(attack.DamageDice) != 0 || plan == nil || plan.Spell != spell.ID || plan.SeekingRoll != nil || !slices.ContainsFunc(plan.Charges, func(c MetamagicCharge) bool { return c.Option == "seeking-spell" }) || dice == nil || armorClass < 1 {
		return nil, nil, fmt.Errorf("Seeking Spell requires the actual missed spell attack and its priced cast")
	}
	before := slices.Clone(attack.D20s)
	index := 0
	if len(before) == 0 {
		before = []int{attack.Die}
	} else if len(before) == 2 && (len(attack.Advantage) > 0) != (len(attack.Disadvantage) > 0) {
		index = slices.Index(before, attack.Die)
		if index < 0 {
			return nil, nil, fmt.Errorf("invalid original spell attack dice")
		}
	} else {
		return nil, nil, fmt.Errorf("invalid original spell attack dice")
	}
	if selected >= 0 {
		if selected >= len(before) {
			return nil, nil, fmt.Errorf("invalid selected attack d20")
		}
		index = selected
	}
	faces, luck, err := rollD20s(1, roller{lucky: HasLuck(sheet) && attack.Luck == nil}, dice)
	if err != nil {
		return nil, nil, err
	}
	face := faces[0]
	after := slices.Clone(before)
	after[index] = face
	reroll := &SeekingReroll{Before: before, After: after, ReplacedIndex: index, BeforeDie: attack.Die, NewFace: face, BeforeTotal: attack.Total, Bless: attack.Bless.Bonus(), Bane: attack.Bane.Bonus()}
	next := *attack
	if luck != nil {
		next.Luck = luck
	}
	if len(after) == 2 {
		next.D20s = slices.Clone(after)
		next.Die = max(after[0], after[1])
		if len(attack.Disadvantage) > 0 {
			next.Die = min(after[0], after[1])
		}
	} else {
		next.Die = face
	}
	next.Total = attack.Total - attack.Die + next.Die
	reroll.Counted, reroll.AfterTotal = next.Die, next.Total
	cantrip.Type = attack.DamageType
	if next.Die != 1 && (naturalCritical(next.Die, facts.championCriticalMinimum) || next.Total >= armorClass) {
		next.Outcome = "hit"
		if naturalCritical(next.Die, facts.championCriticalMinimum) || facts.CriticalOnHit != "" {
			next.Outcome = "critical-hit"
		}
		if !naturalCritical(next.Die, facts.championCriticalMinimum) && facts.CriticalOnHit != "" {
			next.AutoCritical = facts.CriticalOnHit
		}
	}
	next.SourceIDs = append(targetSources(&next, prefix+"spells/"+spell.ID), SeekingRerollSource, SeekingNewFaceSource)
	finished, err := finishSpellAttackDamage(sheet, spell, cantrip, level, slot, &next, dice)
	if err != nil {
		return nil, nil, err
	}
	return finished, reroll, nil
}

const (
	SeekingDecision = "seeking-spell"
	SeekingFirst    = "seeking-first"
	SeekingSecond   = "seeking-second"
)

// SeekingDecisionSpell restricts the durable choice to single-target immediate
// spell attacks with the existing direct damage owner and no later cast events.
func SeekingDecisionSpell(id string) bool {
	switch id {
	case FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, PoisonSpraySpell, RayOfSicknessSpell:
		return true
	}
	return false
}

func SeekingDecisionOptions(attack *AttackReceipt) []string {
	if attack == nil || attack.Outcome != "miss" || attack.Kind != SpellCast {
		return nil
	}
	if len(attack.D20s) == 2 {
		return []string{SeekingFirst, SeekingSecond, RollAccept}
	}
	if len(attack.D20s) == 0 {
		return []string{SeekingDecision, RollAccept}
	}
	return nil
}
