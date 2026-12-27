package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Investment of the Chain Master (SRD 5.2.1 PDF p. 73; adapted, see
// Attribution): #1546, #1548, #1550. A Warlock who holds it infuses the
// familiar that Pact of the Chain summons: it gains a Fly or Swim Speed of 40
// feet, chosen with the casting, it attacks on a Bonus Action command with its
// Bludgeoning, Piercing or Slashing damage made Necrotic or Radiant if wanted,
// and the Warlock can give it Resistance with a Reaction.
const (
	FeatureInvestment = "investment-of-the-chain-master"
	InvestmentLevel   = 5
	InvestmentFeet    = 40

	InvestmentFly  = "fly"
	InvestmentSwim = "swim"

	investmentSource = prefix + "warlock/invocations/investment-of-the-chain-master"

	// Commands an invested familiar follows: its attack, with its own damage
	// type or with the changed one.
	SummonCommandAttackNecrotic = "attack-necrotic"
	SummonCommandAttackRadiant  = "attack-radiant"
)

var investmentMovements = []string{InvestmentFly, InvestmentSwim}

// cutInvestment splits "chain-bat@fly" into the casting and its movement.
func cutInvestment(choice string) (cast, movement string, ok bool) {
	cast, movement, found := strings.Cut(choice, "@")
	return cast, movement, !found || slices.Contains(investmentMovements, movement)
}

// InvestmentChoice reports the movement a cast choice names.
func InvestmentChoice(choice string) string {
	_, movement, _ := cutInvestment(choice)
	return movement
}

// investedSpeeds is a copy of the record's speeds with the chosen one raised to
// 40 feet. It never lowers a faster speed the form already has.
func investedSpeeds(speeds map[string]int, movement string) map[string]int {
	out := maps.Clone(speeds)
	out[movement] = max(out[movement], InvestmentFeet)
	return out
}

// FamiliarAttackEntry is the attack a familiar command names, as its stat
// block and the chosen damage type make it.
type FamiliarAttackEntry struct {
	ID, Name, DamageType string
	Bonus                int
	// Count is how many times the Attack action makes it: two Bites of a Pseudodragon.
	Count int
}

// Attacks reports a command that has the creature attack.
func (s Summon) Attacks() bool {
	switch s.Command {
	case SummonCommandAttack, SummonCommandAttackNecrotic, SummonCommandAttackRadiant:
		return true
	}
	return false
}

// changedDamage is the damage type a command puts in place of Bludgeoning,
// Piercing or Slashing, or "".
var changedDamage = map[string]string{SummonCommandAttackNecrotic: "necrotic", SummonCommandAttackRadiant: "radiant"}

func physicalDamage(kind string) bool {
	return kind == "bludgeoning" || kind == "piercing" || kind == "slashing"
}

// FamiliarAttack checks a command against the familiar's stat block: its first
// attack, which is a melee one, or the one that shot names. The changed damage type is
// only for Bludgeoning, Piercing or Slashing damage, and only with Investment of the Chain
// Master.
func FamiliarAttack(s Summon, command, shot string) (FamiliarAttackEntry, error) {
	s.Command = command
	if !s.Familiar() || s.Dismissed || !s.Attacks() || changedDamage[command] != "" && s.Investment == "" {
		return FamiliarAttackEntry{}, fmt.Errorf("choose the familiar's attack: its own damage, or Necrotic or Radiant with Investment of the Chain Master")
	}
	record, err := s.Record()
	if err != nil {
		return FamiliarAttackEntry{}, err
	}
	for _, a := range record.Actions {
		if a.Attack == nil || shot != "" && a.ID != shot {
			continue
		}
		entry := FamiliarAttackEntry{ID: a.ID, Name: a.Name, DamageType: a.Attack.DamageType, Bonus: a.Attack.Bonus, Count: 1}
		if block := s.familiarBlock(); block != nil {
			entry.Count = block.AttackCount(a.ID)
		}
		if changed := changedDamage[command]; changed != "" {
			if !physicalDamage(entry.DamageType) {
				return FamiliarAttackEntry{}, fmt.Errorf("only Bludgeoning, Piercing or Slashing damage can be changed; %s deals %s damage", a.Name, entry.DamageType)
			}
			entry.DamageType = changed
		}
		return entry, nil
	}
	return FamiliarAttackEntry{}, fmt.Errorf("the %s has no attack", record.Name)
}

// resolveFamiliarAttack makes the commanded attack. The extra damage part a
// stat block prints keeps its own type.
func resolveFamiliarAttack(s Summon, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	entry, err := FamiliarAttack(s, s.Command, "")
	if err != nil {
		return nil, err
	}
	r, extra, err := ResolveCreatureAttack(s.Kind, s.Version, entry.ID, CreatureAttackContext{ArmorClass: armorClass, Target: target}, dice)
	if err != nil {
		return nil, err
	}
	r.DamageType = entry.DamageType
	if extra != nil {
		r.FoeExtra = append(r.FoeExtra, FoeDamage{Dice: extra.Dice, Damage: extra.Damage, DamageType: extra.DamageType})
	}
	if s.Investment != "" {
		r.SourceIDs = append(r.SourceIDs, investmentSource)
	}
	return r, nil
}
