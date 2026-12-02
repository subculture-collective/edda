package srd521

import "fmt"

// Spells that change a foe's own rolls, Hellish Rebuke and Darkness (SRD 5.2.1
// PDF pp. 112, 122, 140 and 157; adapted, see Attribution). They are Warlock
// tracker cohort spells; the Sorcerer, Wizard and Bard lists that print them
// cast them the same way.
const (
	// BaneSpell is a level 1 Action, Concentration up to 1 minute: up to three
	// creatures the caster sees within 30 feet (one more for each slot level
	// above 1) make a Charisma saving throw. A creature that fails subtracts
	// 1d4 from each attack roll and saving throw it makes while the spell lasts.
	BaneSpell  = "bane"
	BaneSource = prefix + "spells/bane"
	BaneDie    = 4

	// RayOfEnfeeblementSpell is a level 2 Action, Concentration up to 1 minute:
	// one creature within 60 feet makes a Constitution saving throw. On a
	// failure it has Disadvantage on Strength-based D20 Tests and subtracts 1d8
	// from all its damage rolls, and it saves again at the end of each of its
	// turns, a success ending the spell. On a success it has Disadvantage on
	// the next attack roll it makes before the start of the caster's next turn.
	RayOfEnfeeblementSpell  = "ray-of-enfeeblement"
	RayOfEnfeeblementSource = prefix + "spells/ray-of-enfeeblement"
	EnfeeblementDie         = 8

	// HideousLaughterSpell is a level 1 Action, Concentration up to 1 minute:
	// one creature the caster sees within 30 feet (one more for each slot
	// level above 1) makes a Wisdom saving throw or has the Prone and
	// Incapacitated conditions for the duration, and can't end Prone on
	// itself. It saves again at the end of each of its turns and each time it
	// takes damage, with Advantage when damage triggers the save; a success
	// ends the spell.
	HideousLaughterSpell  = "hideous-laughter"
	HideousLaughterSource = prefix + "spells/hideous-laughter"

	// HellishRebukeSpell is a level 1 Reaction, taken when a creature the
	// caster sees within 60 feet damages it: that creature makes a Dexterity
	// saving throw, taking 2d10 Fire damage on a failure or half on a success,
	// 1d10 more for each slot level above 1.
	HellishRebukeSpell     = "hellish-rebuke"
	HellishRebukeRangeFeet = 60
	HellishRebukeSides     = 10

	// DarknessSpell is a level 2 Action, Concentration up to 10 minutes: magical
	// Darkness fills a 15-foot-radius Sphere at a point within 60 feet.
	// Darkvision can't see through it and nonmagical light can't illuminate
	// it. If it overlaps light from a spell of level 2 or lower, that spell is
	// dispelled.
	DarknessSpell = "darkness"

	// CastingReaction is a spell cast as a Reaction to a trigger, never as an
	// action of the caster's turn.
	CastingReaction = "reaction"

	// Labels of the effects on a foe's rolls, for receipts.
	EnfeebledDisadvantage     = "Ray of Enfeeblement: Strength-based D20 Tests have Disadvantage"
	EnfeebledNextDisadvantage = "Ray of Enfeeblement: the next attack roll before the caster's next turn has Disadvantage"
)

func init() {
	areaSpells[DarknessSpell] = AreaSpell{Shape: "sphere", SizeFeet: 15}
	zoneRules[DarknessSpell] = ZoneRule{Obscurement: ObscurementHeavy, MagicalDarkness: true}
}

// BaneTargets is how many creatures Bane takes with slot: three, and one more
// for each slot level above 1.
func BaneTargets(slot int) int { return max(1, slot+2) }

// LaughterTargets is how many creatures Hideous Laughter takes with slot.
func LaughterTargets(slot int) int { return max(1, slot) }

// IsFoeRollSpell reports a spell whose failed save leaves an effect on the
// creature's own rolls: Bane, Ray of Enfeeblement and Hideous Laughter.
func IsFoeRollSpell(id string) bool {
	return id == BaneSpell || id == RayOfEnfeeblementSpell || id == HideousLaughterSpell || id == BestowCurseSpell || id == IrresistibleDanceSpell
}

// FoeRollTargets is how many creatures one of these spells takes with slot.
func FoeRollTargets(id string, slot int) int {
	switch id {
	case BaneSpell:
		return BaneTargets(slot)
	case HideousLaughterSpell:
		return LaughterTargets(slot)
	}
	return 1
}

// FoeRollSave is the saving throw one of these spells forces.
func FoeRollSave(id string) string {
	switch id {
	case BaneSpell:
		return "charisma"
	case RayOfEnfeeblementSpell:
		return "constitution"
	}
	return "wisdom"
}

// LaughterInstance is the Incapacitated instance one cast of Hideous Laughter
// gives its target.
func LaughterInstance(castID string) ConditionInstance {
	return ConditionInstance{ID: HideousLaughterSpell + ":" + castID, Condition: ConditionIncapacitated, Source: HideousLaughterSource}
}

// HellishRebukeDice is Hellish Rebuke's d10 count with slot.
func HellishRebukeDice(slot int) int { return 2 + max(0, slot-1) }

// RollHellishRebuke rolls the Fire dice for a slot of level 1 to 9.
func RollHellishRebuke(slot int, dice Dice) ([]int, int, error) {
	if slot < 1 || slot > 9 {
		return nil, 0, fmt.Errorf("Hellish Rebuke takes a slot of level 1 to 9")
	}
	return RollCohortDice(HellishRebukeDice(slot), HellishRebukeSides, dice)
}

// DamagePenalty is a die a creature's damage roll subtracts: Ray of
// Enfeeblement's d8. Before and After are the damage around it; it never goes
// below 0.
type DamagePenalty struct {
	Die    int `json:"die"`
	Before int `json:"before"`
	After  int `json:"after"`
}

// ApplyEnfeeblement subtracts Ray of Enfeeblement's d8 from a hit's damage
// roll. A miss rolls nothing.
func ApplyEnfeeblement(r *AttackReceipt, dice Dice) error {
	if r == nil || r.Outcome == "miss" {
		return nil
	}
	rolls, total, err := RollCohortDice(1, EnfeeblementDie, dice)
	if err != nil {
		return err
	}
	before := r.Damage
	r.Damage = max(0, r.Damage-total)
	r.Enfeebled = &DamagePenalty{Die: rolls[0], Before: before, After: r.Damage}
	r.SourceIDs = append(r.SourceIDs, RayOfEnfeeblementSource)
	return nil
}

// MonsterStrengthAttack reports a stat block melee attack that uses Strength:
// its bonus is the Strength modifier plus the Proficiency Bonus. A ranged
// attack, or one whose bonus another ability explains only, is not.
func MonsterStrengthAttack(m Monster, a *MonsterAttack) bool {
	if a == nil || a.Kind != "melee" {
		return false
	}
	return m.Abilities["str"].Modifier+m.ProficiencyBonus == a.Bonus
}

// BanditStrengthAttack reports a Bandit attack that uses Strength.
func BanditStrengthAttack(p BanditProfile) bool {
	m, a, err := p.Record()
	return err == nil && MonsterStrengthAttack(m, a.Attack)
}

// BeastStrengthAttack reports a Beast attack, by action ID, that uses Strength.
func BeastStrengthAttack(p BeastProfile, id string) bool {
	m, attacks, err := p.Record()
	if err != nil {
		return false
	}
	for _, a := range attacks {
		if a.ID == id {
			return MonsterStrengthAttack(m, a.Attack)
		}
	}
	return false
}
