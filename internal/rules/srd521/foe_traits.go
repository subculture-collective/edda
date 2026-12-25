package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Roster foe traits (docs/foe-roster.md): a hit's second damage part and save
// rider, the Cultist Fanatic's Hold Person, Magic Resistance and Holy Ward.

// FoeDamage is one more damage part of a roster foe's hit, such as the
// Ghoul's Necrotic damage after its Piercing. It is a part of the same
// damage instance: the target's Resistances apply to each type, and
// Concentration and Death Saving Throws see the instance once.
type FoeDamage struct {
	Dice       []int  `json:"dice"`
	Damage     int    `json:"damage"`
	DamageType string `json:"damage_type"`
}

// FoeSaveRider is the saving throw a hit forces and the condition a failure
// gives, from the record's Claw: Constitution DC 10 for Paralyzed until the
// end of the target's next turn. The engine rolls the save and fills the rest.
type FoeSaveRider struct {
	Ability   string `json:"ability"`
	DC        int    `json:"dc"`
	Condition string `json:"condition"`
	// Outcome is "success", "failure", "immune" (the condition can't apply),
	// "exempt" (the attack's requirement spares this target), "unresolved"
	// (the target has no supported save) or "none" (the hit dropped its
	// target). Only "success", "failure" and "immune" roll.
	Outcome string `json:"outcome,omitempty"`
	// Roll is the target's save.
	Roll *SaveRoll `json:"roll,omitempty"`
	// AdvantageFrom names what gave the save Advantage.
	AdvantageFrom []string `json:"advantage_from,omitempty"`
}

// FoeExtraDamage lists the damage parts a played attack deals after its
// first: the record's later damage effects of another type.
func (p FoeStatBlock) FoeExtraDamage(id string) ([]FoeDamageSpec, error) {
	_, a, err := p.FoeAttack(id)
	if err != nil {
		return nil, err
	}
	if f := p.Body(); f != nil {
		return f.Rider(id).Plus, nil
	}
	var out []FoeDamageSpec
	for i, e := range a.Effects {
		kind, ok := strings.CutPrefix(e.Key, "effect/")
		kind, ok2 := strings.CutSuffix(kind, "-damage")
		if i == 0 || !ok || !ok2 || e.Dice == nil || kind == a.Attack.DamageType || !ValidDamageType(kind) {
			continue
		}
		out = append(out, FoeDamageSpec{Type: kind, Dice: *e.Dice})
	}
	return out, nil
}

// FoeDamageSpec is a damage part's type and dice, from the record.
type FoeDamageSpec struct {
	Type string
	Dice MonsterHP
}

// Rider is the save rider of a roster foe's attack, or nil.
func (p FoeStatBlock) Rider(id string) (*FoeSaveRider, error) {
	_, a, err := p.FoeAttack(id)
	if err != nil {
		return nil, err
	}
	if a.Save == nil || p.Body() != nil {
		return nil, nil
	}
	for _, e := range a.Effects {
		if condition, ok := strings.CutPrefix(e.Key, "condition/"); ok {
			return &FoeSaveRider{Ability: abilityNameOf(a.Save.Ability), DC: a.Save.DC, Condition: condition}, nil
		}
	}
	return nil, nil
}

// RiderSpares reports a target the attack's save rider does not reach, by the
// record's requirement: the Ghoul's Claw spares an Undead and an elf, the
// Ghast's only an Undead. An unknown species is "".
func (p FoeStatBlock) RiderSpares(id, creatureType, species string) (bool, error) {
	_, a, err := p.FoeAttack(id)
	if err != nil {
		return false, err
	}
	undead := CreatureTypeOf(creatureType) == "undead"
	for _, e := range a.Effects {
		switch e.Key {
		case "requirement/target-not-undead-or-elf":
			return undead || strings.EqualFold(species, "elf"), nil
		case "requirement/target-non-undead":
			return undead, nil
		}
	}
	return false, nil
}

// abilityNameOf spells out a record's three-letter ability.
func abilityNameOf(short string) string {
	for _, name := range abilityNames {
		if strings.HasPrefix(name, short) {
			return name
		}
	}
	return short
}

// rollFoeExtras rolls the attack's further damage parts after a hit; a
// Critical Hit doubles their dice.
func rollFoeExtras(p FoeStatBlock, id string, r *AttackReceipt, dice Dice) error {
	if r.Outcome == "miss" {
		return nil
	}
	specs, err := p.FoeExtraDamage(id)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		part := FoeDamage{Dice: []int{}, Damage: spec.Dice.Modifier, DamageType: spec.Type}
		count := spec.Dice.Dice
		if r.Outcome == "critical-hit" {
			count *= 2
		}
		for range count {
			v := dice.Intn(spec.Dice.Sides)
			if v < 0 || v >= spec.Dice.Sides {
				return fmt.Errorf("invalid damage die")
			}
			part.Dice = append(part.Dice, v+1)
			part.Damage += v + 1
		}
		part.Damage = max(0, part.Damage)
		r.FoeExtra = append(r.FoeExtra, part)
	}
	rider, err := p.Rider(id)
	if err != nil {
		return err
	}
	r.SaveRider = rider
	return nil
}

// ghoulClaw is the Claw of PDF p. 288: Constitution save DC 10 against
// Paralyzed until the end of the target's next turn, for a target that isn't
// an Undead or an elf.
func ghoulClaw(m Monster) bool {
	for _, a := range m.Actions {
		if a.ID != "claw" {
			continue
		}
		return a.Save != nil && *a.Save == (MonsterSave{Ability: "con", DC: 10}) && strings.Contains(a.Text, "Paralyzed condition until the end of its next turn") &&
			strings.Contains(a.Text, "isn’t an Undead or elf") &&
			slices.ContainsFunc(a.Effects, func(e MonsterMechanic) bool { return e.Key == "condition/paralyzed" })
	}
	return false
}

// ghastShape checks the Stench and non-Undead Claw source requirements, so a
// drifted record cannot play either.
func ghastShape(m Monster) bool {
	spec := ghastSpec
	spec.deferred = foeImplemented[FoeGhast]
	if spec.matches(m) != nil || m.XP != 450 || len(m.Actions) != 2 || len(m.Traits) != 1 {
		return false
	}
	stench, bite, claw := m.Traits[0], m.Actions[0], m.Actions[1]
	return stench.Save != nil && *stench.Save == (MonsterSave{Ability: "con", DC: 10}) &&
		stench.Target != nil && stench.Target.Shape == "emanation" && stench.Target.Size == 5 &&
		strings.Contains(stench.Text, "immune to this ghast’s Stench for 24 hours") &&
		strings.Contains(stench.Text, "Poisoned condition until the start of its next turn") &&
		bite.Save == nil && len(bite.Effects) == 2 &&
		bite.Effects[0].Key == "effect/piercing-damage" && bite.Effects[0].Dice != nil && *bite.Effects[0].Dice == bite.Attack.Damage &&
		claw.Save != nil && *claw.Save == (MonsterSave{Ability: "con", DC: 10}) &&
		strings.Contains(claw.Text, "non-Undead creature") && strings.Contains(claw.Text, "Paralyzed condition until the end of its next turn") &&
		slices.ContainsFunc(claw.Effects, func(e MonsterMechanic) bool { return e.Key == "requirement/target-non-undead" }) &&
		slices.ContainsFunc(claw.Effects, func(e MonsterMechanic) bool { return e.Key == "condition/paralyzed" })
}

// cultistFanaticShape is the exact block of PDF p. 278: Medium or Small
// Humanoid, Neutral, AC 13, HP 44 (8d8 + 8), Speed 30, Initiative +2, the
// six scores and a Wisdom save of +4, Deception +3, Persuasion +3 and
// Religion +2, Passive Perception 12, Common, Holy Symbol and Leather Armor,
// challenge 2 with a +2 bonus, the Pact Blade and Spellcasting actions and
// the Spiritual Weapon Bonus Action.
func cultistFanaticShape(m Monster) bool {
	scores := map[string][2]int{"str": {11, 0}, "dex": {14, 2}, "con": {12, 1}, "int": {10, 0}, "wis": {14, 4}, "cha": {13, 1}}
	for name, want := range scores {
		a, ok := m.Abilities[name]
		if !ok || a.Score != want[0] || a.Modifier != (want[0]-10)>>1 || a.Save != want[1] {
			return false
		}
	}
	if len(m.Actions) != 2 || m.Actions[0].ID != "pact-blade" || m.Actions[1].ID != "spellcasting" || len(m.BonusActions) != 1 || m.BonusActions[0].ID != "spiritual-weapon" {
		return false
	}
	blade, spells := m.Actions[0], m.Actions[1].Spellcasting
	if blade.Attack == nil || spells == nil {
		return false
	}
	necrotic := slices.ContainsFunc(blade.Effects, func(e MonsterMechanic) bool {
		return e.Key == "effect/necrotic-damage" && e.Dice != nil && *e.Dice == MonsterHP{Average: 7, Dice: 2, Sides: 6}
	})
	return m.Type == "humanoid" && slices.Equal(m.Sizes, []string{"medium", "small"}) && m.Alignment == "Neutral" && m.AC == 13 && m.HP == MonsterHP{Average: 44, Dice: 8, Sides: 8, Modifier: 8} &&
		maps.Equal(m.Speeds, map[string]int{"walk": 30}) && m.Initiative == (MonsterInitiative{2, 12}) && m.Senses.PassivePerception == 12 && len(m.Senses.Special) == 0 &&
		maps.Equal(m.Skills, map[string]int{"deception": 3, "persuasion": 3, "religion": 2}) && slices.Equal(m.Languages, []string{"Common"}) && slices.Equal(m.Gear, []string{"Holy Symbol", "Leather Armor"}) &&
		m.CR == "2" && m.ProficiencyBonus == 2 && len(m.Tags) == 0 && len(m.Traits) == 0 && len(m.Reactions)+len(m.LegendaryActions) == 0 && m.Legendary == nil &&
		len(m.Vulnerabilities)+len(m.Resistances)+len(m.Immunities)+len(m.ConditionImmunities) == 0 &&
		blade.Key == "action/melee-attack" && blade.Attack.Kind == "melee" && blade.Attack.Bonus == 4 && blade.Attack.Reach == 5 && blade.Attack.Range == 0 &&
		blade.Attack.Damage == (MonsterHP{Average: 6, Dice: 1, Sides: 8, Modifier: 2}) && blade.Attack.DamageType == "slashing" && necrotic &&
		spells.Ability == "wis" && spells.SaveDC == 12 && spells.AttackBonus == 4 && slices.Equal(spells.AtWill, []string{"Light", "Thaumaturgy"}) &&
		len(spells.PerDay) == 2 && spells.PerDay[0].Uses == 2 && slices.Equal(spells.PerDay[0].Spells, []string{"Command"}) && spells.PerDay[1].Uses == 1 && slices.Equal(spells.PerDay[1].Spells, []string{"Hold Person"})
}

// MagicResistant reports a stat block with Magic Resistance: Advantage on
// saving throws against spells and other magical effects.
func MagicResistant(m Monster) bool {
	return slices.ContainsFunc(m.Traits, func(t MonsterMechanic) bool { return t.Key == "trait/magic-resistance" })
}

// MagicResistanceAdvantage labels the Advantage Magic Resistance gives.
const MagicResistanceAdvantage = "Magic Resistance: Advantage on saving throws against spells"

// FoeHoldPerson is the Cultist Fanatic's Hold Person: one of its Spellcasting
// spells, 1/Day. It takes the Action, so the casting foe makes no attack.
const (
	FoeHoldPerson     = "cultist-hold-person"
	FoeHoldPersonKind = "foe-hold-person"
)

// FoeCastsHoldPerson reports a roster foe that casts Hold Person on the player
// this turn: a Cultist Fanatic with its daily use unspent, at a target that is
// a Humanoid and is not already held.
func FoeCastsHoldPerson(p FoeStatBlock, spent, targetHumanoid, targetHeld bool) bool {
	return p.Slug == FoeCultistFanatic && !spent && targetHumanoid && !targetHeld
}

// FoeSpellSaveDC is the spell save DC of the foe's Spellcasting.
func (p FoeStatBlock) FoeSpellSaveDC() (int, error) {
	m, err := p.Record()
	if err != nil {
		return 0, err
	}
	for _, a := range m.Actions {
		if a.Spellcasting != nil {
			return a.Spellcasting.SaveDC, nil
		}
	}
	return 0, fmt.Errorf("%s casts no spell", m.Name)
}

// HolyWardAdvantage labels the Advantage Holy Ward gives.
const HolyWardAdvantage = "Holy Ward: Advantage on saves forced by a Fiend or Undead"

// HolyWardForcer reports a creature type whose forced saves Holy Ward helps.
func HolyWardForcer(creatureType string) bool {
	switch CreatureTypeOf(creatureType) {
	case "fiend", "undead":
		return true
	}
	return false
}

// HolyWardActive reports a Holy Nimbus that shines at campaign second now on
// its entitled Paladin.
func HolyWardActive(b *Build, sheet *CharacterSheet, now int) bool {
	_, shining := HolyNimbusActiveUntil(b, now)
	return shining && hasHolyNimbus(b, sheet)
}

// HolyWardApplies is Holy Ward (#882): while the nimbus shines and the aura is
// active (its Paladin is not Incapacitated), the Paladin has Advantage on a
// saving throw forced by a Fiend or an Undead. Unknown conditions give none.
func HolyWardApplies(nimbus bool, conditions *Conditions, forcedByType string) bool {
	return nimbus && conditions != nil && !conditions.IsIncapacitated() && HolyWardForcer(forcedByType)
}
