package srd521

import "fmt"

// Animate Objects (SRD 5.2.1 PDF pp. 108-109; adapted, see Attribution): a level
// 5 spell of Concentration that turns objects into Constructs. They are summons
// (summons.go) with the Animated Object stat block printed with the spell, at
// the caster's spell attack modifier and spellcasting ability modifier and the
// slot of the cast.
const (
	AnimateObjectsSpell = "animate-objects"
	AnimatedObjectKind  = "animated-object"
	// AnimatedObjectRevision pins the stat block in animatedObjectRecord.
	AnimatedObjectRevision = "animated-object-1"

	AnimateObjectsRangeFeet   = 120
	AnimateObjectsCommandFeet = 500
	AnimateObjectsSeconds     = 60

	// RevertedObjectKey marks the row of an object the spell no longer animates, or of a
	// giant insect that is gone (db.SettleFleeting). Its damage field is what was left when the
	// object dropped to 0 Hit Points: it carries over to the object.
	RevertedObjectKey = "srd521_reverted_object"

	// The sizes the stat block depends on. ObjectMedium is Medium or smaller.
	ObjectMedium = "medium"
	ObjectLarge  = "large"
	ObjectHuge   = "huge"
)

var animateObjectsSpells = []CohortSpell{{ID: AnimateObjectsSpell, Label: "Animate Objects", Level: 5, Casting: CastingAction, Concentration: AnimateObjectsSeconds, RangeFeet: AnimateObjectsRangeFeet, Somatic: true}}

// animatedSize is what an object's size gives its stat block, and how many of
// the caster's objects it counts as.
type animatedSize struct {
	count, hp    int
	dice, sides  int
	castModifier bool
}

var animatedSizes = map[string]animatedSize{
	ObjectMedium: {count: 1, hp: 10, dice: 1, sides: 4},
	ObjectLarge:  {count: 2, hp: 20, dice: 2, sides: 6, castModifier: true},
	ObjectHuge:   {count: 3, hp: 40, dice: 2, sides: 12, castModifier: true},
}

// ObjectCount is how many objects one of this size counts as against the
// caster's spellcasting ability modifier, or 0 for a size that can't be animated.
func ObjectCount(size string) int { return animatedSizes[size].count }

// NewAnimatedObject is the Construct the spell makes of an object at campaign
// second now, with the caster's spell attack bonus and spellcasting ability
// modifier.
func NewAnimatedObject(size, caster, cast string, slot, attackBonus, modifier, now int) (Summon, Monster, error) {
	s := Summon{Profile: SummonProfile, Kind: AnimatedObjectKind, Version: AnimatedObjectRevision, Source: AnimateObjectsSpell, CasterID: caster, CastID: cast,
		ControlledUntil: now + AnimateObjectsSeconds, Size: size, Slot: slot, AttackBonus: attackBonus, Modifier: modifier}
	if now < 0 {
		return Summon{}, Monster{}, fmt.Errorf("unsupported summon")
	}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, err
	}
	m, err := s.Record()
	return s, m, err
}

// Animated reports an object Animate Objects turned into a Construct.
func (s Summon) Animated() bool { return s.Source == AnimateObjectsSpell }

// Commanded reports a creature its caster commands, with a Bonus Action or a word, and
// that takes the Dodge action without a command.
func (s Summon) Commanded() bool { return s.Raised() || s.Fleeting() || s.Transformed() || s.Serves() }

// SharesInitiative reports a creature that acts on its caster's Initiative
// count, right after the caster.
func (s Summon) SharesInitiative() bool {
	return s.Steed() || s.Fleeting() || s.Transformed() || s.Copied()
}

// animatedObjectRecord is the Animated Object at the bond's size.
func animatedObjectRecord(s Summon) (Monster, error) {
	size, ok := animatedSizes[s.Size]
	if !ok || s.Version != AnimatedObjectRevision || s.Kind != AnimatedObjectKind || s.Slot < 5 || s.Slot > 9 || s.Modifier < 1 {
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	score := func(score, modifier int) MonsterAbility {
		return MonsterAbility{Score: score, Modifier: modifier, Save: modifier}
	}
	return Monster{ID: AnimatedObjectKind, Name: "Animated Object", SourcePages: []int{109}, Sizes: []string{s.Size}, Type: "construct", Alignment: "unaligned",
		AC: 15, HP: MonsterHP{Average: size.hp}, Speeds: map[string]int{"walk": 30},
		Abilities: map[string]MonsterAbility{
			"str": score(16, 3), "dex": score(10, 0), "con": score(10, 0),
			"int": score(3, -4), "wis": score(3, -4), "cha": score(1, -5),
		},
		Senses:              MonsterSenses{PassivePerception: 6, Special: map[string]int{"blindsight": 30}},
		Immunities:          []string{"poison", "psychic"},
		ConditionImmunities: []string{ConditionCharmed, "exhaustion", ConditionFrightened, ConditionParalyzed, ConditionPoisoned}}, nil
}

// resolveObjectSlam is the Animated Object's Slam: the caster's spell attack,
// Force damage by size, with one more die for each slot level above 5.
func resolveObjectSlam(s Summon, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	m, err := s.Record()
	if err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("an animated object's attack needs an actual target")
	}
	size := animatedSizes[s.Size]
	bonus := 3
	if size.castModifier {
		bonus += s.Modifier
	}
	r, err := resolveAttackRollN("srd-5.2.1", "Slam", derived(term("Slam (your spell attack)", s.AttackBonus, "spells/"+AnimateObjectsSpell)), bonus, size.dice+s.Slot-5, size.sides, "force", armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, m.ID)
	return r, nil
}
