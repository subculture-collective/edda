package srd521

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// The bounded Skeleton (SRD 5.2.1 PDF pp. 325-326; adapted, see Attribution):
// its pinned stat block and its Shortsword and Shortbow (#1684, #1685). The
// profile runs only the Skeleton record, validated against the printed
// numbers, so a drifted record fails closed before any roll. It owns no
// Animate Dead lifecycle or command; summons.go does.

//go:embed testdata/monsters_172.json
var monsters172JSON []byte

// SkeletonID is the only record the skeleton profile runs.
const SkeletonID = "srd-5.2.1:content/monsters/skeleton"

// The Skeleton's two attacks.
const (
	SkeletonShortsword = "shortsword"
	SkeletonShortbow   = "shortbow"
)

// SkeletonProfile pins the record revision and one of its two actions. It
// carries no HP or private tactics.
type SkeletonProfile struct {
	Version  string `json:"version"`
	ActionID string `json:"action_id"`
}

// skeletonImplemented are the mechanic keys the profile resolves; every key
// of the record must be listed or the record refuses to load.
var skeletonImplemented = []string{"monster/stat-block", "defense/damage-vulnerability", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision",
	"action/melee-attack", "action/ranged-attack", "effect/piercing-damage"}

// SkeletonRecord returns the validated pinned Skeleton and its content
// revision.
func SkeletonRecord() (Monster, string, error) {
	c, err := DecodeMonsters(bytes.NewReader(monsters172JSON))
	if err != nil {
		return Monster{}, "", err
	}
	implemented := map[string]bool{}
	for _, key := range skeletonImplemented {
		implemented[key] = true
	}
	for _, m := range c.Monsters {
		if m.ID != SkeletonID {
			continue
		}
		if !m.availableWith(implemented) || !skeletonShape(m) {
			return Monster{}, "", fmt.Errorf("unsupported Skeleton mechanics")
		}
		data, err := json.Marshal(m)
		if err != nil {
			return Monster{}, "", err
		}
		return m, fmt.Sprintf("skeleton-v1:%x", sha256.Sum256(data)), nil
	}
	return Monster{}, "", fmt.Errorf("missing Skeleton record")
}

// skeletonShape is the exact block of PDF pp. 325-326: Medium Undead, Lawful
// Evil, AC 14, HP 13 (2d8 + 4), Speed 30, Initiative +3, the six scores and
// saves, Bludgeoning Vulnerability, Poison damage and the Exhaustion and
// Poisoned conditions immune, Darkvision 60, Passive Perception 9, languages it
// understands but can't speak, Shortbow and Shortsword gear, challenge 1/4
// with a +2 bonus, and exactly the Shortsword and Shortbow.
func skeletonShape(m Monster) bool {
	scores := map[string][3]int{"str": {10, 0, 0}, "dex": {16, 3, 3}, "con": {15, 2, 2}, "int": {6, -2, -2}, "wis": {8, -1, -1}, "cha": {5, -3, -3}}
	for name, want := range scores {
		a, ok := m.Abilities[name]
		if !ok || a.Score != want[0] || a.Modifier != want[1] || a.Save != want[2] {
			return false
		}
	}
	if len(m.Actions) != 2 || m.Actions[0].ID != SkeletonShortsword || m.Actions[1].ID != SkeletonShortbow || m.Actions[0].Attack == nil || m.Actions[1].Attack == nil {
		return false
	}
	sword, bow := *m.Actions[0].Attack, *m.Actions[1].Attack
	damage := MonsterHP{Average: 6, Dice: 1, Sides: 6, Modifier: 3}
	return m.Type == "undead" && slices.Equal(m.Sizes, []string{"medium"}) && m.Alignment == "Lawful Evil" && m.AC == 14 && m.HP == MonsterHP{Average: 13, Dice: 2, Sides: 8, Modifier: 4} &&
		len(m.Speeds) == 1 && m.Speeds["walk"] == 30 && m.Initiative == (MonsterInitiative{3, 13}) && m.Senses.PassivePerception == 9 && len(m.Senses.Special) == 1 && m.Senses.Special["darkvision"] == 60 &&
		m.CR == "1/4" && m.ProficiencyBonus == 2 && slices.Equal(m.Gear, []string{"Shortbow", "Shortsword"}) && len(m.Languages) == 1 && strings.Contains(m.Languages[0], "can’t speak") &&
		slices.Equal(m.Vulnerabilities, []string{"bludgeoning"}) && slices.Equal(m.Immunities, []string{"poison"}) && slices.Equal(m.ConditionImmunities, []string{"exhaustion", "poisoned"}) && len(m.Resistances) == 0 &&
		len(m.Traits) == 0 && len(m.BonusActions)+len(m.Reactions)+len(m.LegendaryActions) == 0 && m.Legendary == nil &&
		m.Actions[0].Key == "action/melee-attack" && sword.Kind == "melee" && sword.Bonus == 5 && sword.Reach == 5 && sword.Range == 0 && sword.LongRange == 0 && sword.Damage == damage && sword.DamageType == "piercing" &&
		m.Actions[1].Key == "action/ranged-attack" && bow.Kind == "ranged" && bow.Bonus == 5 && bow.Reach == 0 && bow.Range == 80 && bow.LongRange == 320 && bow.Damage == damage && bow.DamageType == "piercing"
}

// Record validates the revision and the action before any roll.
func (p SkeletonProfile) Record() (Monster, MonsterAction, error) {
	m, version, err := SkeletonRecord()
	if err != nil {
		return Monster{}, MonsterAction{}, err
	}
	if p.Version != version {
		return Monster{}, MonsterAction{}, fmt.Errorf("unsupported Skeleton revision")
	}
	for _, a := range m.Actions {
		if a.ID == p.ActionID {
			return m, a, nil
		}
	}
	return Monster{}, MonsterAction{}, fmt.Errorf("unsupported Skeleton action")
}

// SkeletonLongRange is the Disadvantage label of a Shortbow shot beyond its
// normal range.
const SkeletonLongRange = "Shortbow: target beyond normal range (80 feet)"

// ResolveSkeletonAttack rolls one Skeleton attack: the Shortsword at a target
// within 5 feet, or the Shortbow at one within 320 feet, with Disadvantage
// beyond 80. Both are +5 (the record's own bonus) for 1d6 + 3 Piercing. The
// Skeleton has no Multiattack: each call is one attack.
func ResolveSkeletonAttack(p SkeletonProfile, armorClass, distanceFeet int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	m, a, err := p.Record()
	if err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil || distanceFeet < 0 {
		return nil, fmt.Errorf("a Skeleton attack needs an actual target")
	}
	w := a.Attack
	switch {
	case w.Kind == "melee" && distanceFeet > w.Reach:
		return nil, fmt.Errorf("the Shortsword reaches only %d feet", w.Reach)
	case w.Kind == "ranged" && distanceFeet > w.LongRange:
		return nil, fmt.Errorf("the Shortbow reaches only %d feet", w.LongRange)
	case w.Kind == "ranged" && distanceFeet > w.Range:
		target.Disadvantage = append(slices.Clone(target.Disadvantage), SkeletonLongRange)
	}
	r, err := resolveAttackRoll("srd-5.2.1", a.Name, derived(term(m.Name+" "+a.Name+" attack", w.Bonus, "monsters/skeleton")), w.Damage.Modifier, w.Damage.Sides, w.DamageType, armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, m.ID)
	return r, nil
}

// SkeletonDamage is the damage a Skeleton takes from one instance: doubled
// for Bludgeoning (Vulnerability) and none for Poison (Immunity). Every other
// type is unchanged.
func SkeletonDamage(damageType string, amount int) int {
	switch strings.ToLower(damageType) {
	case "bludgeoning":
		return amount * 2
	case "poison":
		return 0
	}
	return amount
}

// SkeletonImmuneTo reports the conditions the Skeleton ignores: Exhaustion and
// Poisoned.
func SkeletonImmuneTo(condition string) bool {
	return slices.Contains([]string{"exhaustion", ConditionPoisoned}, strings.ToLower(condition))
}

// SkeletonCanSpeak is false: it understands Common and one other language but
// can't speak, so it casts no spell with a Verbal component.
func SkeletonCanSpeak() bool { return false }
