package srd521

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Spells of the class lists whose saving throw decides what a creature does or
// where it is, and Maze, which needs none (SRD 5.2.1 PDF pp. 112, 114, 117,
// 119, 125, 139 and 148; adapted, see Attribution).
const (
	// BanishmentSpell is a level 4 Action, range 30 feet, Concentration up to 1
	// minute. An extraplanar creature held for the whole minute doesn't return.
	BanishmentSpell = "banishment"

	// MazeSpell is a level 8 Action, range 60 feet, Concentration up to 10
	// minutes. No saving throw keeps a creature out; a Study action and a DC 20
	// Intelligence (Investigation) check get it out.
	MazeSpell = "maze"
	MazeDC    = 20

	// DivineWordSpell is a level 7 Bonus Action, range 30 feet, Verbal only.
	DivineWordSpell = "divine-word"

	// ContagionSpell is a level 5 Action, Touch. Three repeated saves of either
	// kind settle it: three successes end it, three failures hold it 7 days.
	ContagionSpell   = "contagion"
	ContagionSeconds = 7 * 24 * 3600
	contagionDice    = 11

	// CompulsionSpell is a level 4 Action, range 30 feet, Concentration up to 1
	// minute. A Bonus Action names the direction every Charmed creature moves
	// in on its next turn. A fight tracks distances rather than a map, so the
	// directions are the three that change a distance each in their own way.
	CompulsionSpell = "compulsion"
	CompelToward    = "compel-toward"
	CompelAway      = "compel-away"
	CompelAside     = "compel-aside"

	// HeatMetalSpell is a level 2 Action, range 60 feet, Concentration up to 1
	// minute. On later turns a Bonus Action deals its damage again.
	HeatMetalSpell = "heat-metal"
	HeatWeapon     = "heat-weapon"
	HeatArmor      = "heat-armor"
	// HeatObject heats any other manufactured metal object, which the player names.
	HeatObject = "heat-object"

	// CalmEmotionsSpell is a level 2 Action, range 60 feet, a 20-foot-radius
	// Sphere, Concentration up to 1 minute.
	CalmEmotionsSpell = "calm-emotions"
	// CalmIndifferent is the order a creature Calm Emotions made Indifferent
	// follows: it stands down on each of its turns.
	CalmIndifferent = "calm-indifferent"
	// CalmWard is the spell cast around the caster for its other effect, which
	// needs no ruled area.
	CalmWard = "calm-ward"
)

// saveSpells are this wave's spells. The Circle path casts them all.
var saveSpells = []CohortSpell{
	{ID: BanishmentSpell, Label: "Banishment", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true, MaterialText: "a pentacle"},
	{ID: MazeSpell, Label: "Maze", Level: 8, Casting: CastingAction, Concentration: 600, RangeFeet: 60, Somatic: true},
	{ID: DivineWordSpell, Label: "Divine Word", Level: 7, Casting: CastingBonusAction, RangeFeet: 30},
	{ID: ContagionSpell, Label: "Contagion", Level: 5, Casting: CastingAction, RangeFeet: 5, Somatic: true},
	{ID: CompulsionSpell, Label: "Compulsion", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true},
	{ID: HeatMetalSpell, Label: "Heat Metal", Level: 2, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true, MaterialText: "a piece of iron and a flame"},
	{ID: CalmEmotionsSpell, Label: "Calm Emotions", Level: 2, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true},
}

func init() {
	afflictions[BanishmentSpell] = Affliction{Source: SourceID(BanishmentSpell), Ability: "charisma", Seconds: 60, Concentration: true}
	afflictions[MazeSpell] = Affliction{Source: SourceID(MazeSpell), NoSave: true, Seconds: 600, Concentration: true}
	afflictions[DivineWordSpell] = Affliction{Source: SourceID(DivineWordSpell), Ability: "charisma"}
	afflictions[ContagionSpell] = Affliction{Source: SourceID(ContagionSpell), Ability: "constitution", Seconds: ContagionSeconds, Repeat: true}
	// Compulsion's repeated save follows its forced movement, not a turn's end.
	afflictions[CompulsionSpell] = Affliction{Source: SourceID(CompulsionSpell), Ability: "wisdom", Seconds: 60, Creator: true, Concentration: true}

	areaSpells[CalmEmotionsSpell] = AreaSpell{Shape: "sphere", SizeFeet: 20, Ability: "charisma"}
}

// saveChoices are this wave's explicit options.
func saveChoices(id string) []SpellChoice {
	switch id {
	case ContagionSpell:
		out := make([]SpellChoice, 0, len(abilityNames))
		for _, ability := range abilityNames {
			out = append(out, SpellChoice{ID: ability, Label: "Disadvantage on " + strings.ToUpper(ability[:1]) + ability[1:] + " saving throws while Poisoned"})
		}
		return out
	case CompulsionSpell:
		return []SpellChoice{
			{ID: CompelAway, Label: "Direction: away from you (Bonus Action; no slot)", Slotless: true},
			{ID: CompelToward, Label: "Direction: toward you (Bonus Action; no slot)", Slotless: true},
			{ID: CompelAside, Label: "Direction: to one side of you (Bonus Action; no slot)", Slotless: true},
		}
	case CalmEmotionsSpell:
		return []SpellChoice{{ID: CalmWard, Label: "Around you: you and your allies are immune to Charmed and Frightened"}}
	case HeatMetalSpell:
		return []SpellChoice{
			{ID: HeatWeapon, Label: "Heat the metal weapon it holds"},
			{ID: HeatArmor, Label: "Heat the metal armor it wears"},
			{ID: HeatObject, Label: "Heat another metal object you can see: say which one"},
			{ID: CohortRepeat, Label: "Deal the damage again (Bonus Action; no slot)", Slotless: true},
		}
	}
	return nil
}

// saveChoiceRequired reports a spell of this wave that can't be cast without a
// choice.
func saveChoiceRequired(id string) bool { return id == ContagionSpell || id == HeatMetalSpell }

// Compels reports a direction Compulsion gives.
func Compels(choice string) bool {
	return choice == CompelToward || choice == CompelAway || choice == CompelAside
}

// AsideFeet is how far away a creature is, to the nearest 5 feet, that was from
// feet away and has moved moved feet to one side.
func AsideFeet(from, moved int) int {
	return int(math.Round(math.Hypot(float64(from), float64(moved))/5)) * 5
}

// ManyTargets reports an affliction with no limit on how many creatures in
// range it takes.
func ManyTargets(spell string) bool {
	return spell == DivineWordSpell || spell == CompulsionSpell || itemStrikes[spell].many
}

// BanishmentTargets is how many creatures Banishment takes with slot.
func BanishmentTargets(slot int) int { return max(1, slot-3) }

// SendsAway reports an affliction that takes the creature to a demiplane, where
// no one can target it, and brings it back to the space it left.
func SendsAway(spell string) bool { return spell == BanishmentSpell || spell == MazeSpell }

// Extraplanar reports a creature type that Banishment's whole minute sends
// home: an Aberration, a Celestial, an Elemental, a Fey or a Fiend.
func Extraplanar(kind string) bool { return kind == "aberration" || ForcedHome(kind) }

// ForcedHome reports a creature type Divine Word forces back to its plane
// whatever its Hit Points: a Celestial, an Elemental, a Fey or a Fiend.
func ForcedHome(kind string) bool {
	return slices.Contains([]string{"celestial", "elemental", "fey", "fiend"}, kind)
}

// DivineWordEffect is what a failed save does to a creature with hp Hit
// Points: it dies, or has the conditions for the seconds. A creature of more
// than 50 Hit Points suffers nothing.
type DivineWordEffect struct {
	Dies       bool
	Conditions []string
	Seconds    int
	// Span words Seconds.
	Span string
}

// DivineWordAt reads the Divine Word Effects table (SRD 5.2.1 PDF p. 125).
func DivineWordAt(hp int) DivineWordEffect {
	switch {
	case hp <= 20:
		return DivineWordEffect{Dies: true}
	case hp <= 30:
		return DivineWordEffect{Conditions: []string{ConditionBlinded, ConditionDeafened, ConditionStunned}, Seconds: 3600, Span: "1 hour"}
	case hp <= 40:
		return DivineWordEffect{Conditions: []string{ConditionBlinded, ConditionDeafened}, Seconds: 600, Span: "10 minutes"}
	case hp <= 50:
		return DivineWordEffect{Conditions: []string{ConditionDeafened}, Seconds: 60, Span: "1 minute"}
	}
	return DivineWordEffect{}
}

// RollContagion rolls Contagion's 11d8 Necrotic damage.
func RollContagion(dice Dice) ([]int, int, error) { return RollCohortDice(contagionDice, 8, dice) }

// HeatMetalDice is how many d8 Heat Metal deals with slot.
func HeatMetalDice(slot int) int { return max(2, slot) }

// HeatedObject is a metal object that a live Heat Metal keeps red-hot, with the creatures
// that are in contact with it.
type HeatedObject struct {
	What string `json:"what"`
	// Touching are all of them. Held are those that can drop it, and Worn those that hold or
	// wear it and can't.
	Touching []string `json:"touching,omitempty"`
	Held     []string `json:"held,omitempty"`
	Worn     []string `json:"worn,omitempty"`
}

// metalWeapons and metalArmor are the manufactured metal objects among the
// Gear a stat block prints. A weapon with a wooden shaft or stock and a Shield
// are left out: the SRD doesn't say they are metal.
var (
	metalWeapons = strings.Fields("dagger daggers greatsword longsword mace morningstar rapier scimitar shortsword sickle")
	metalArmor   = strings.Fields("breastplate chain-mail chain-shirt half-plate-armor plate-armor ring-mail scale-mail splint-armor")
)

// HeatedGear is the metal weapon or armor choice names among a stat block's
// Gear, or "" when it has none.
func HeatedGear(gear []string, choice string) string {
	metal := metalWeapons
	if choice == HeatArmor {
		metal = metalArmor
	} else if choice != HeatWeapon {
		return ""
	}
	for _, name := range gear {
		// "Daggers (3)" is a kind of weapon and how many.
		kind, _, _ := strings.Cut(name, " (")
		if slices.Contains(metal, strings.ReplaceAll(strings.ToLower(kind), " ", "-")) {
			return kind
		}
	}
	return ""
}

// Labels of the Disadvantage these spells give a creature's rolls.
const (
	HeatMetalDisadvantage = "Heat Metal: it still holds or wears the red-hot metal, so it has Disadvantage"
	SearedDisadvantage    = "Heat Metal: you still hold or wear the red-hot metal"
	ContagionDisadvantage = "Contagion: Disadvantage on saving throws with the ability chosen at the cast"
)

// saveLine words what a failed save against one of these spells did.
func saveLine(spell, choice string) string {
	switch spell {
	case BanishmentSpell:
		return "is banished to a harmless demiplane while you concentrate, for up to 1 minute: it is Incapacitated there, and no one can target it"
	case MazeSpell:
		return "is banished to a labyrinth on a demiplane while you concentrate, for up to 10 minutes: no one can target it, and on each of its turns it takes a Study action to find the way out"
	case ContagionSpell:
		return fmt.Sprintf("is Poisoned, with Disadvantage on %s saving throws meanwhile, and saves again at the end of each of its turns: three successes end the spell, three failures hold it for 7 days", strings.ToUpper(choice[:1])+choice[1:])
	case CompulsionSpell:
		return "is Charmed by you while you concentrate, for up to 1 minute: a Bonus Action names the direction it must move in on its next turn, after which it saves again"
	}
	return ""
}
