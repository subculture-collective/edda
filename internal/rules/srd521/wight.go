package srd521

import (
	"fmt"
	"slices"
)

// The Wight (SRD 5.2.1 PDF p. 341; docs/wight.md): Necrotic Sword and
// Necrotic Bow, Multiattack with Life Drain in place of one attack,
// Sunlight Sensitivity, and the Zombies that rise from the Humanoids its Life
// Drain slays.

// The Wight's actions.
const (
	WightSword     = "necrotic-sword"
	WightBow       = "necrotic-bow"
	WightLifeDrain = "life-drain"
)

// WightLifeDrainDC is Life Drain's Constitution save DC.
const WightLifeDrainDC = 13

// A Humanoid slain by Life Drain rises after WightZombieSeconds as a Zombie under
// the Wight's control. A Wight controls at most WightZombies of them at a time.
const (
	WightZombieSeconds = 24 * 3600
	WightZombies       = 12

	// WightZombieKey, on a Zombie that rose this way, names the Wight that
	// controls it. It is empty once that Wight is destroyed.
	WightZombieKey = "srd521_wight_zombie"
)

// WightSource is the source of a Wight's Hit Point maximum reduction.
const WightSource = prefix + "monsters/wight"

// SunlightSensitivityDisadvantage labels the Disadvantage sunlight gives a
// creature with Sunlight Sensitivity.
const SunlightSensitivityDisadvantage = "Sunlight Sensitivity: Disadvantage in sunlight"

var wightSpec = creatureSpec{slug: FoeWight, file: "177", typ: "undead", size: "medium", align: "Neutral Evil", cr: "3", ac: 14, initiative: 4, passive: 13, hp: "11d8+33", speeds: "walk 30", scores: "15 14 16 10 13 15",
	skills: "perception 3 stealth 4", senses: "darkvision 60", languages: []string{"Common plus one other language"}, gear: []string{"Studded Leather Armor"},
	resist: []string{"necrotic"}, immune: []string{"poison"}, condImmune: []string{"exhaustion", "poisoned"}, traits: []string{"trait/sunlight-sensitivity"}, multiattack: true,
	attacks: []creatureAttack{{WightSword, "Necrotic Sword", 4, "1d8+2", "slashing", "effect/necrotic-damage 1d8"}}, other: []string{WightBow, WightLifeDrain}}

// wightShape is the exact block of PDF p. 341.
func wightShape(m Monster) bool {
	spec := wightSpec
	spec.deferred = foeImplemented[FoeWight]
	if spec.matches(m) != nil || m.XP != 700 || len(m.Actions) != 4 {
		return false
	}
	has := func(a MonsterAction, key string, dice *MonsterHP) bool {
		return slices.ContainsFunc(a.Effects, func(e MonsterMechanic) bool {
			return e.Key == key && (dice == nil || e.Dice != nil && *e.Dice == *dice)
		})
	}
	multi, bow, drain := m.Actions[0], m.Actions[2], m.Actions[3]
	return has(multi, "multiattack/any-combination", nil) && has(multi, "multiattack/replace-attack", nil) &&
		bow.Key == "action/ranged-attack" && bow.Attack != nil &&
		*bow.Attack == (MonsterAttack{Kind: "ranged", Bonus: 4, Range: 150, LongRange: 600, Damage: parseCreatureDice("1d8+2"), DamageType: "piercing"}) &&
		has(bow, "effect/necrotic-damage", &MonsterHP{Average: 4, Dice: 1, Sides: 8}) &&
		drain.Attack == nil && drain.Save != nil && *drain.Save == (MonsterSave{Ability: "con", DC: WightLifeDrainDC}) &&
		drain.Target != nil && drain.Target.Shape == "creature" && drain.Target.Range == 5 &&
		has(drain, "effect/necrotic-damage", &MonsterHP{Average: 6, Dice: 1, Sides: 8, Modifier: 2}) &&
		has(drain, "effect/hit-point-maximum-reduction", nil)
}

// SunlightSensitive reports a stat block with Sunlight Sensitivity.
func (p FoeStatBlock) SunlightSensitive() bool {
	m, err := p.Record()
	return err == nil && slices.ContainsFunc(m.Traits, func(t MonsterMechanic) bool { return t.Key == "trait/sunlight-sensitivity" })
}

// ActionSequence is what the foe does with its Attack action when it picks
// attack id: that attack as often as its Multiattack allows. With drain, a
// Wight replaces one of its two attacks with Life Drain.
func (p FoeStatBlock) ActionSequence(id string, drain bool) []string {
	if f := p.Body(); f != nil {
		return f.sequence(id)
	}
	out := slices.Repeat([]string{id}, p.AttackCount(id))
	if drain && p.Slug == FoeWight && len(out) > 1 {
		out[len(out)-1] = WightLifeDrain
	}
	return out
}

// DrainsLife reports a creature on which a Wight uses Life Drain in place of one of
// its Sword attacks: one that Necrotic damage can hurt.
func (p FoeStatBlock) DrainsLife(target Monster) bool {
	return p.Slug == FoeWight && !slices.Contains(target.Immunities, "necrotic")
}

// NewWightZombie is the bond of a Zombie whose Wight is a creature that Create
// Undead made: it obeys the Wight, and so whoever the Wight obeys, for as long.
func NewWightZombie(wight Summon, id string) (Summon, Monster, error) {
	if wight.Source != CreateUndeadSpell || wight.Kind != FoeWight || id == "" {
		return Summon{}, Monster{}, fmt.Errorf("unsupported Wight")
	}
	m, version, err := ZombieRecord()
	if err != nil {
		return Summon{}, Monster{}, err
	}
	s := Summon{Profile: SummonProfile, Kind: SummonZombie, Version: version, Source: CreateUndeadSpell, CasterID: wight.CasterID, CastID: wight.CastID, ControlledUntil: wight.ControlledUntil, Wight: id}
	return s, m, s.Validate()
}

// LifeDrainFits reports that Life Drain can be played. A maximum of 0 kills,
// but one that only a live Aid or Heroes' Feast would hold above 0 is not supported, so while
// Life Drain's largest result, 10, could reach that the Wight attacks with its
// Sword instead.
func LifeDrainFits(stats []byte, maxHP int) (bool, error) {
	bonus, err := MaximumBonus(stats)
	if err != nil {
		return false, err
	}
	return bonus == 0 || maxHP-bonus > 10, nil
}

// LifeDrainReceipt is the public account of one Life Drain. Damage and
// Reduction are what the target took and lost from its Hit Point maximum.
type LifeDrainReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Save         SaveRoll `json:"save"`
	// Target names a creature other than the player's character.
	Target string `json:"target,omitempty"`
	// Outcome is "success" or "failure".
	Outcome string `json:"outcome"`
	// Dice and Rolled are the damage roll before the target's defenses.
	Dice   []int `json:"dice,omitempty"`
	Rolled int   `json:"rolled,omitempty"`
	Damage int   `json:"damage"`
	// Reduction is the loss from the Hit Point maximum; Prevented says an Aura
	// of Life kept the maximum.
	Reduction   int                `json:"hit_point_maximum_reduction"`
	Prevented   bool               `json:"prevented,omitempty"`
	MaxHPBefore int                `json:"max_hp_before,omitempty"`
	MaxHPAfter  int                `json:"max_hp_after,omitempty"`
	Resistance  *ResistanceReceipt `json:"resistance,omitempty"`
	ZeroHP      *ZeroHPReceipt     `json:"zero_hp,omitempty"`
	// Rises says that the target is a Humanoid that this slew, whose body rises
	// as the Wight's Zombie 24 hours later.
	Rises     bool     `json:"rises,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// ResolveLifeDrain settles Life Drain's Constitution save: a failure rolls its
// 1d8 + 2 Necrotic damage, and a success rolls and takes nothing. It is not an
// attack roll, so nothing that changes one applies.
func ResolveLifeDrain(p FoeStatBlock, save SaveRoll, dice Dice) (*LifeDrainReceipt, error) {
	m, err := p.Record()
	if err != nil {
		return nil, err
	}
	if p.Slug != FoeWight || dice == nil || save.DC != WightLifeDrainDC {
		return nil, fmt.Errorf("unsupported Life Drain")
	}
	r := &LifeDrainReceipt{RulesVersion: "srd-5.2.1", Save: save, Outcome: "success", SourceIDs: []string{m.ID}}
	if save.Success {
		return r, nil
	}
	r.Outcome = "failure"
	for _, e := range m.Actions[3].Effects {
		if e.Key != "effect/necrotic-damage" {
			continue
		}
		rolls, total, err := RollCohortDice(e.Dice.Dice, e.Dice.Sides, dice)
		if err != nil {
			return nil, err
		}
		r.Dice, r.Rolled = rolls, total+e.Dice.Modifier
	}
	return r, nil
}
