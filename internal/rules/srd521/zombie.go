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

// The bounded Zombie (SRD 5.2.1 PDF pp. 343-344; adapted, see Attribution): its
// pinned stat block, its one Slam action and its Undead Fortitude trait (#1445,
// #1446). The profile runs only the Zombie record (not the Ogre Zombie or any
// other Undead), validated against the pinned numbers, so a drifted record
// fails closed before any roll. Nothing here creates a Zombie: Finger of Death
// owns that, and it is not implemented.

//go:embed testdata/monsters_178.json
var monsters178JSON []byte

// ZombieID is the only record the zombie profile runs.
const ZombieID = "srd-5.2.1:content/monsters/zombie"

// ZombieProfile pins the record revision and the one action. It carries no HP
// or private tactics.
type ZombieProfile struct {
	Version  string `json:"version"`
	ActionID string `json:"action_id"`
}

// zombieImplemented are the mechanic keys the zombie profile resolves; every
// key of the record must be listed or the record refuses to load.
var zombieImplemented = []string{"monster/stat-block", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision", "trait/undead-fortitude",
	"requirement/reduced-to-zero-hit-points", "save/con", "effect/damage-based-save-dc", "requirement/not-radiant-or-critical-hit", "effect/drop-to-one-hit-point",
	"action/melee-attack", "effect/bludgeoning-damage"}

// ZombieRecord returns the validated pinned Zombie and its content revision.
func ZombieRecord() (Monster, string, error) {
	c, err := DecodeMonsters(bytes.NewReader(monsters178JSON))
	if err != nil {
		return Monster{}, "", err
	}
	implemented := map[string]bool{}
	for _, key := range zombieImplemented {
		implemented[key] = true
	}
	for _, m := range c.Monsters {
		if m.ID != ZombieID {
			continue
		}
		if !m.availableWith(implemented) || !zombieShape(m) {
			return Monster{}, "", fmt.Errorf("unsupported Zombie mechanics")
		}
		data, err := json.Marshal(m)
		if err != nil {
			return Monster{}, "", err
		}
		return m, fmt.Sprintf("zombie-v1:%x", sha256.Sum256(data)), nil
	}
	return Monster{}, "", fmt.Errorf("missing Zombie record")
}

// zombieShape is the exact block of PDF pp. 343-344: Medium Undead, Neutral
// Evil, AC 8, HP 15 (2d8 + 6), Speed 20, Initiative -2, the six scores, a Wisdom
// save of 0, Poison damage and the Exhaustion and Poisoned conditions immune,
// Darkvision 60, Passive Perception 8, challenge 1/4 with a +2 bonus, one Slam
// and no other action.
func zombieShape(m Monster) bool {
	scores := map[string][3]int{"str": {13, 1, 1}, "dex": {6, -2, -2}, "con": {16, 3, 3}, "int": {3, -4, -4}, "wis": {6, -2, 0}, "cha": {5, -3, -3}}
	for name, want := range scores {
		a, ok := m.Abilities[name]
		if !ok || a.Score != want[0] || a.Modifier != want[1] || a.Save != want[2] {
			return false
		}
	}
	slam := MonsterAction{}
	if len(m.Actions) == 1 {
		slam = m.Actions[0]
	}
	damage := slam.Attack.Damage
	return m.Type == "undead" && slices.Equal(m.Sizes, []string{"medium"}) && m.Alignment == "Neutral Evil" && m.AC == 8 && m.HP.Dice == 2 && m.HP.Sides == 8 && m.HP.Modifier == 6 && m.HP.Average == 15 &&
		m.Speeds["walk"] == 20 && len(m.Speeds) == 1 && m.Initiative.Modifier == -2 && m.Senses.PassivePerception == 8 && m.Senses.Special["darkvision"] == 60 && len(m.Senses.Special) == 1 && m.CR == "1/4" && m.ProficiencyBonus == 2 &&
		slices.Equal(m.Immunities, []string{"poison"}) && slices.Equal(m.ConditionImmunities, []string{"exhaustion", "poisoned"}) &&
		len(m.BonusActions)+len(m.Reactions)+len(m.LegendaryActions) == 0 && m.Legendary == nil && len(m.Traits) == 1 && m.Traits[0].Key == "trait/undead-fortitude" &&
		slam.ID == "slam" && slam.Key == "action/melee-attack" && slam.Attack.Kind == "melee" && slam.Attack.Bonus == 3 && slam.Attack.Reach == 5 && slam.Attack.Range == 0 &&
		damage.Dice == 1 && damage.Sides == 8 && damage.Modifier == 1 && slam.Attack.DamageType == "bludgeoning"
}

// Record validates the revision and the Slam before any roll.
func (p ZombieProfile) Record() (Monster, MonsterAction, error) {
	m, version, err := ZombieRecord()
	if err != nil {
		return Monster{}, MonsterAction{}, err
	}
	if p.Version != version || p.ActionID != "slam" {
		return Monster{}, MonsterAction{}, fmt.Errorf("unsupported Zombie revision or action")
	}
	return m, m.Actions[0], nil
}

// ResolveZombieSlam rolls the Zombie's Slam: a melee attack of +3 (the record's
// own bonus, never a caster's spell attack modifier) for 1d8 + 1 Bludgeoning.
// target carries the durable facts, such as Prone, that change the roll.
func ResolveZombieSlam(p ZombieProfile, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	m, a, err := p.Record()
	if err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("unsupported attack")
	}
	w := a.Attack
	r, err := resolveAttackRoll("srd-5.2.1", a.Name, derived(term(m.Name+" attack", w.Bonus, "monsters/zombie")), w.Damage.Modifier, w.Damage.Sides, w.DamageType, armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, m.ID)
	return r, nil
}

// ZombieImmuneTo reports what the Zombie ignores: Poison damage, and the
// Exhaustion and Poisoned conditions. An effect that would apply one has no
// effect on it.
func ZombieImmuneTo(effect string) bool {
	return slices.Contains([]string{"poison", "exhaustion", ConditionPoisoned}, strings.ToLower(effect))
}

// ZombieCanSpeak and ZombieObeysVerbalCommand are false: the Zombie
// understands Common and one other language but can't speak, and it takes no
// verbal command from another Zombie.
func ZombieCanSpeak() bool { return false }

// UndeadFortitudeReceipt records one Undead Fortitude resolution on the damage
// event that would have reduced the Zombie to 0 Hit Points.
type UndeadFortitudeReceipt struct {
	RulesVersion string `json:"rules_version"`
	// Triggered says the damage reduced the Zombie to 0 Hit Points and no
	// exception applied, so a save was rolled.
	Triggered bool `json:"triggered"`
	// Exception names Radiant damage or a Critical Hit when it skipped the save.
	Exception    string `json:"exception,omitempty"`
	HPBefore     int    `json:"hp_before"`
	Damage       int    `json:"damage"`
	DC           int    `json:"dc,omitempty"`
	Die          int    `json:"die,omitempty"`
	SaveModifier int    `json:"save_modifier,omitempty"`
	Total        int    `json:"total,omitempty"`
	// Fate is what a character's Improve Fate added to the total.
	Fate      int      `json:"fate,omitempty"`
	Survived  bool     `json:"survived"`
	HPAfter   int      `json:"hp_after"`
	SourceIDs []string `json:"source_ids"`
}

// ResolveUndeadFortitude applies the trait to one damage event against the
// Zombie (SRD 5.2.1 PDF p. 343): if the damage reduces it to 0 Hit Points it
// makes a Constitution saving throw (DC 5 plus the damage taken), unless the
// damage is Radiant or from a Critical Hit; on a success it drops to 1 Hit
// Point instead. Damage that leaves it standing rolls nothing. The damage event
// is rolled once: the caller applies the receipt in the same transaction as the
// damage, so a retry reads the saved receipt instead of rolling again.
func ResolveUndeadFortitude(p ZombieProfile, hp, damage int, damageType string, critical bool, dice Dice) (*UndeadFortitudeReceipt, error) {
	m, _, err := p.Record()
	if err != nil {
		return nil, err
	}
	return RollUndeadFortitude(m, hp, damage, damageType, critical, dice)
}

// RollUndeadFortitude is ResolveUndeadFortitude for any stat block with the trait.
func RollUndeadFortitude(m Monster, hp, damage int, damageType string, critical bool, dice Dice) (*UndeadFortitudeReceipt, error) {
	if hp < 1 || hp > m.HP.Dice*m.HP.Sides+m.HP.Modifier || damage < 0 || dice == nil {
		return nil, fmt.Errorf("unsupported damage event")
	}
	r := &UndeadFortitudeReceipt{RulesVersion: "srd-5.2.1", HPBefore: hp, Damage: damage, HPAfter: max(0, hp-damage), SourceIDs: []string{m.ID}}
	if damage < hp {
		r.Survived = true
		return r, nil
	}
	switch {
	case strings.EqualFold(damageType, "radiant"):
		r.Exception = "Radiant damage"
	case critical:
		r.Exception = "Critical Hit"
	}
	if r.Exception != "" {
		return r, nil
	}
	roll := dice.Intn(20)
	if roll < 0 || roll >= 20 {
		return nil, fmt.Errorf("invalid d20")
	}
	r.Triggered, r.DC, r.Die, r.SaveModifier = true, 5+damage, roll+1, m.Abilities["con"].Save
	r.Total = r.Die + r.SaveModifier
	var err error
	if r.Fate, err = fateSaved("constitution", r.Total, r.DC, dice); err != nil {
		return nil, err
	}
	r.Total += r.Fate
	if r.Total >= r.DC {
		r.Survived, r.HPAfter = true, 1
	}
	return r, nil
}

// Note words the save for a narrative, or "" when it was not triggered.
func (r *UndeadFortitudeReceipt) Note() string {
	switch {
	case r == nil:
		return ""
	case r.Exception != "":
		return fmt.Sprintf(" Undead Fortitude does not apply: %s.", r.Exception)
	case !r.Triggered:
		return ""
	case r.Survived:
		return fmt.Sprintf(" Undead Fortitude: Constitution saving throw (d20 %d %+d%s = %d against DC %d) succeeds; the Zombie drops to 1 Hit Point instead.", r.Die, r.SaveModifier, fateTerm(r.Fate), r.Total, r.DC)
	}
	return fmt.Sprintf(" Undead Fortitude: Constitution saving throw (d20 %d %+d%s = %d against DC %d) fails.", r.Die, r.SaveModifier, fateTerm(r.Fate), r.Total, r.DC)
}
