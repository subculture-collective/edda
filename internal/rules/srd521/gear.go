package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Adventuring gear (SRD 5.2.1 pp. 94-100; adapted, see Attribution): what a character can
// do with a piece of it beyond wearing it, reading it or lighting it. One action kind
// covers every use. Its entry names the item and the use, as in "<item ID>:throw".
const GearUse = "use-gear"

// GearDeed is the rule that a use of gear follows.
type GearDeed string

const (
	// GearThrow is a flask, vial or net thrown in place of one attack.
	GearThrow GearDeed = "throw"
	// GearBind ties up a creature that can't help it, and GearFix fastens the Manacles
	// of one to a spike.
	GearBind GearDeed = "bind"
	GearFix  GearDeed = "fix"
	// GearLay puts something on the ground, and GearLight sets fire to poured Oil.
	GearLay   GearDeed = "lay"
	GearLight GearDeed = "light"
	// GearCoat puts poison on a weapon or on ammunition.
	GearCoat GearDeed = "coat"
	// GearTake gives the character an effect that lasts.
	GearTake GearDeed = "take"
	// GearStabilize is the Healer's Kit.
	GearStabilize GearDeed = "stabilize"
	// GearAnchor is the Climber's Kit.
	GearAnchor GearDeed = "anchor"
	// GearWater fills a vessel with water or empties it.
	GearWater GearDeed = "water"
	// GearTell needs no more than a check, a noise or some time. The storyteller takes it
	// from there.
	GearTell GearDeed = "tell"
)

// What using a piece of gear takes in a fight. Outside one it takes no more than its time.
const (
	GearAttack  = "attack"
	GearUtilize = "utilize"
	GearBonus   = "bonus"
	// GearReaction calls a magic item back that a creature got out of.
	GearReaction = "reaction"
	// GearWork can't be done in a fight.
	GearWork = "work"
)

// GearAction is one use of a piece of gear.
type GearAction struct {
	Slug, Use string
	Label     string
	Deed      GearDeed
	Cost      string
	// Range is how far it reaches in feet, where that matters.
	Range int
	// Ability, Skill and DC are the check it asks of the character, and Seconds the time
	// it takes outside a fight.
	Ability, Skill string
	DC             int
	Seconds        int
	// Uses says how many times one of the item can be used, or 0 when it is never used up.
	Uses int
	// Blunt says it needs something blunt to hammer with.
	Blunt bool
	// Loud ends a creature's hiding.
	Loud bool
	// Done and Fails say what came of a use that the storyteller takes from there.
	Done, Fails string
}

// Entry is the entry of the action for the item with ID item.
func (a GearAction) Entry(item string) string { return item + ":" + a.Use }

// SourceID is the record of the item.
func (a GearAction) SourceID() string { return EquipmentIdentityForSlug(a.Slug) }

// gearUses are the uses in the order in which a character is offered them.
var gearUses = slices.Concat([]GearAction{
	{Slug: "acid", Use: "throw", Label: "Throw Acid", Deed: GearThrow, Cost: GearAttack, Range: 20, Uses: 1},
	{Slug: "alchemists-fire", Use: "throw", Label: "Throw Alchemist's Fire", Deed: GearThrow, Cost: GearAttack, Range: 20, Uses: 1},
	{Slug: "holy-water", Use: "throw", Label: "Throw Holy Water", Deed: GearThrow, Cost: GearAttack, Range: 20, Uses: 1},
	{Slug: "net", Use: "throw", Label: "Throw a Net", Deed: GearThrow, Cost: GearAttack, Range: 15, Uses: 1},

	{Slug: "poison-basic", Use: "coat", Label: "Coat a weapon with Basic Poison", Deed: GearCoat, Cost: GearBonus, Uses: 1},
	{Slug: "antitoxin", Use: "drink", Label: "Drink Antitoxin", Deed: GearTake, Cost: GearBonus, Uses: 1},
	{Slug: "perfume", Use: "apply", Label: "Apply Perfume", Deed: GearTake, Cost: GearUtilize, Uses: 1},
	{Slug: "healers-kit", Use: "stabilize", Label: "Stabilize a creature with the Healer's Kit", Deed: GearStabilize, Cost: GearUtilize, Range: 5, Uses: HealersKitMaxUses},

	{Slug: "rope", Use: "bind", Label: "Bind a creature with the Rope", Deed: GearBind, Cost: GearUtilize, Range: 5, Ability: "dexterity", Skill: "sleight-of-hand", DC: 10, Uses: 1},
	{Slug: "chain", Use: "bind", Label: "Wrap the Chain around a creature", Deed: GearBind, Cost: GearUtilize, Range: 5, Ability: "strength", Skill: "athletics", DC: 13, Uses: 1},
	{Slug: "manacles", Use: "bind", Label: "Put the Manacles on a creature", Deed: GearBind, Cost: GearUtilize, Range: 5, Ability: "dexterity", Skill: "sleight-of-hand", DC: 13, Uses: 1},
	{Slug: "spikes-iron", Use: "fix", Label: "Fasten a creature's Manacles to an Iron Spike", Deed: GearFix, Cost: GearUtilize, Range: 5, Uses: 10, Blunt: true},

	{Slug: "ball-bearings", Use: "spill", Label: "Spill the Ball Bearings", Deed: GearLay, Cost: GearUtilize, Range: 10, Uses: 1},
	{Slug: "caltrops", Use: "spread", Label: "Spread the Caltrops", Deed: GearLay, Cost: GearUtilize, Range: 5, Uses: 1},
	{Slug: "hunting-trap", Use: "set", Label: "Set the Hunting Trap", Deed: GearLay, Cost: GearUtilize, Range: 5, Uses: 1},
	{Slug: "oil", Use: "pour", Label: "Pour Oil on the ground", Deed: GearLay, Cost: GearUtilize, Range: 5, Uses: 1},
	{Slug: "tinderbox", Use: "light-oil", Label: "Light the poured Oil", Deed: GearLight, Cost: GearBonus, Range: 5},

	{Slug: "tinderbox", Use: "fire", Label: "Light a fire with the Tinderbox (1 minute)", Deed: GearTell, Cost: GearWork, Seconds: 60,
		Done: "You light a fire with the Tinderbox. It takes you 1 minute."},

	{Slug: "climbers-kit", Use: "anchor", Label: "Anchor yourself with the Climber's Kit", Deed: GearAnchor, Cost: GearUtilize},
	{Slug: "climbers-kit", Use: "undo", Label: "Undo your anchor", Deed: GearAnchor, Cost: GearBonus},
	{Slug: "grappling-hook", Use: "hook", Label: "Throw the Grappling Hook at a ledge, railing or other catch", Deed: GearTell, Cost: GearUtilize, Range: 50, Ability: "dexterity", Skill: "acrobatics", DC: 13,
		Done: "The Grappling Hook catches on, up to 50 feet away.", Fails: "The Grappling Hook doesn't catch."},
	{Slug: "rope", Use: "knot", Label: "Tie a knot with the Rope", Deed: GearTell, Cost: GearUtilize, Ability: "dexterity", Skill: "sleight-of-hand", DC: 10,
		Done: "You tie the Rope in a knot that holds. Bursting the Rope takes a DC 20 Strength (Athletics) check.", Fails: "The knot in the Rope doesn't hold."},
	{Slug: "string", Use: "knot", Label: "Tie a knot in the String", Deed: GearTell, Cost: GearUtilize, Done: "You tie a knot in your 10 feet of String."},
	{Slug: "spikes-iron", Use: "jam", Label: "Hammer in an Iron Spike to jam a door shut", Deed: GearTell, Cost: GearUtilize, Uses: 10, Blunt: true,
		Done: "You hammer an Iron Spike in, and the door is jammed shut."},
	{Slug: "spikes-iron", Use: "hammer", Label: "Hammer an Iron Spike into wood, earth or the like for a Rope or Chain", Deed: GearTell, Cost: GearUtilize, Uses: 10, Blunt: true,
		Done: "You hammer an Iron Spike in. A Rope or Chain can be tied to it."},
	{Slug: "bell", Use: "ring", Label: "Ring the Bell (heard up to 60 feet away)", Deed: GearTell, Cost: GearUtilize, Loud: true,
		Done: "You ring the Bell. It can be heard up to 60 feet away."},
	{Slug: "block-and-tackle", Use: "hoist", Label: "Hoist something with the Block and Tackle", Deed: GearTell, Cost: GearWork},
	{Slug: "ladder", Use: "climb", Label: "Set up the Ladder (10 feet)", Deed: GearTell, Cost: GearWork,
		Done: "You set up the Ladder. It is 10 feet tall, and whoever moves up or down it has to climb."},
	{Slug: "shovel", Use: "dig", Label: "Dig a hole 5 feet on each side (1 hour)", Deed: GearTell, Cost: GearWork, Seconds: 3600,
		Done: "You dig for 1 hour. In soil or the like the hole is 5 feet on each side."},
	{Slug: "mirror", Use: "peek", Label: "Look around a corner with the Mirror", Deed: GearTell, Cost: GearUtilize,
		Done: "You hold the Mirror past the corner and look at what it shows, without showing yourself."},
	{Slug: "mirror", Use: "signal", Label: "Signal with light from the Mirror", Deed: GearTell, Cost: GearUtilize,
		Done: "You catch the light in the Mirror and flash a signal."},
	{Slug: "spyglass", Use: "look", Label: "Look through the Spyglass", Deed: GearTell, Cost: GearUtilize,
		Done: "Through the Spyglass, what you look at is twice its size."},
	{Slug: "magnifying-glass", Use: "fire", Label: "Light tinder with the Magnifying Glass (about 5 minutes of sunlight)", Deed: GearTell, Cost: GearWork, Seconds: 300,
		Done: "You hold the Magnifying Glass over the tinder for 5 minutes. If the light is as bright as sunlight, the tinder catches fire."},
	{Slug: "pole", Use: "touch", Label: "Touch something up to 10 feet away with the Pole", Deed: GearTell, Cost: GearUtilize, Range: 10,
		Done: "You touch it with the end of the Pole, from up to 10 feet away."},
	{Slug: "lock", Use: "fasten", Label: "Fasten the Lock and keep the key", Deed: GearTell, Cost: GearUtilize, Uses: 1,
		Done: "You fasten the Lock and keep its key. Without the key it takes Thieves' Tools and a DC 15 Dexterity (Sleight of Hand) check to open."},
	{Slug: "tent", Use: "pitch", Label: "Pitch the Tent", Deed: GearTell, Cost: GearWork,
		Done: "You pitch the Tent. Two Small or Medium creatures can sleep in it."},
}, vesselUses())

// vesselUses are what a character does with everything that holds liquid.
func vesselUses() []GearAction {
	var out []GearAction
	for _, c := range containers {
		if c.Ounces > 0 {
			out = append(out,
				GearAction{Slug: c.Slug, Use: "fill", Label: fmt.Sprintf("Fill the %s with water (%s)", c.Name, LiquidText(c.Ounces)), Deed: GearWater, Cost: GearUtilize},
				GearAction{Slug: c.Slug, Use: "pour-out", Label: fmt.Sprintf("Pour the water out of the %s", c.Name), Deed: GearWater, Cost: GearUtilize})
		}
	}
	return out
}

// GearActionsOf are the uses of the item with slug.
func GearActionsOf(slug string) []GearAction {
	var out []GearAction
	for _, a := range gearUses {
		if a.Slug == slug {
			out = append(out, a)
		}
	}
	return out
}

// GearActionOf is one use of the item with slug.
func GearActionOf(slug, use string) (GearAction, bool) {
	i := slices.IndexFunc(gearUses, func(a GearAction) bool { return a.Slug == slug && a.Use == use })
	if i < 0 {
		return GearAction{}, false
	}
	return gearUses[i], true
}

// GearRank is the place of a use among the others.
func GearRank(a GearAction) int {
	return slices.IndexFunc(gearUses, func(b GearAction) bool { return a.Slug == b.Slug && a.Use == b.Use })
}

// ThrownGear is what a thrown flask, vial or net does to a target that fails its Dexterity
// saving throw against ThrownGearDC.
type ThrownGear struct {
	Dice, Sides int
	Type        string
	// Only are the creature types it hurts, or none when it hurts every creature.
	Only []string
	// Objects says it can be thrown at an object, which has no Dexterity and fails.
	Objects bool
	// Burns sets the target on fire, and Holds restrains it in the Net.
	Burns, Holds bool
}

var thrownGear = map[string]ThrownGear{
	"acid":            {Dice: 2, Sides: 6, Type: "acid", Objects: true},
	"alchemists-fire": {Dice: 1, Sides: 4, Type: "fire", Objects: true, Burns: true},
	"holy-water":      {Dice: 2, Sides: 8, Type: "radiant", Only: []string{"fiend", "undead"}},
	"net":             {Holds: true},
}

// ThrownGearOf is what the thrown item with slug does.
func ThrownGearOf(slug string) (ThrownGear, bool) {
	t, ok := thrownGear[slug]
	return t, ok
}

// ThrownGearDC is the DC of the save against thrown gear.
func ThrownGearDC(dexterity, proficiency int) int { return 8 + dexterity + proficiency }

// Hurts reports whether a creature of the type takes its damage.
func (t ThrownGear) Hurts(creatureType string) bool {
	return len(t.Only) == 0 || slices.ContainsFunc(t.Only, func(one string) bool { return strings.EqualFold(one, creatureType) })
}

// Text says what it does to a target that fails its save.
func (t ThrownGear) Text() string {
	if t.Holds {
		return "or have the Restrained condition until it escapes. A Huge or larger creature succeeds automatically"
	}
	text := fmt.Sprintf("or take %dd%d %s damage", t.Dice, t.Sides, proficiencyName(t.Type))
	if len(t.Only) > 0 {
		text += " if it is a Fiend or an Undead"
	}
	if t.Burns {
		text += " and start burning: 1d4 Fire damage at the start of each of its turns until it takes an action to put the fire out"
	}
	return text
}

// What holds a creature. Each is the source of the conditions that its item gives.
const (
	NetSource      = prefix + "items/net"
	RopeSource     = prefix + "items/rope"
	ChainSource    = prefix + "items/chain"
	ManaclesSource = prefix + "items/manacles"
	TrapSource     = prefix + "items/hunting-trap"
)

// ConditionManacled and ConditionTrapped aren't in the glossary. A manacled creature has
// Disadvantage on attack rolls. One in a Hunting Trap has a Speed of 0 for as long as the
// chain holds it: the chain is 3 feet long, which is less than a space.
const (
	ConditionManacled = "manacled"
	ConditionTrapped  = "trapped"
)

// AttackerManacled is why a manacled creature has Disadvantage on an attack roll.
const AttackerManacled = "attacker is Manacled"

// AnchorFeet is how far a character can fall or move from the anchor of its Climber's Kit.
const AnchorFeet = 25

const gearInstance = "gear:"

// The Net can be cut open.
const (
	NetArmorClass = 10
	NetHitPoints  = 5
)

// NetImmune are the damage types that do nothing to the Net.
var NetImmune = []string{"bludgeoning", "poison", "psychic"}

// GearEscape is one check that gets a creature out of what holds it.
type GearEscape struct {
	Ability, Skill string
	DC             int
	// Breaks says the item is no use after it.
	Breaks bool
	// Does ends the sentence "It takes its action and ...".
	Does string
}

// Check names the check.
func (g GearEscape) Check() string {
	return fmt.Sprintf("DC %d %s", g.DC, CheckTitle(g.Ability, g.Skill))
}

// GearHold is what an item does to the creature it holds.
type GearHold struct {
	Slug, Source, Condition string
	// Name is what the text calls it.
	Name    string
	Escapes []GearEscape
	// Harm is the Piercing damage of each failed check, from the Hunting Trap.
	Harm int
	// Once is how many seconds a creature that failed can't try again. Tied says that a
	// magic item lets go when its user does.
	Once int
	Tied bool
}

var gearHolds = []GearHold{
	{Slug: "net", Source: NetSource, Condition: ConditionRestrained, Name: "Net", Escapes: []GearEscape{{Ability: "strength", Skill: "athletics", DC: 10, Does: "gets out of the Net"}}},
	{Slug: "rope", Source: RopeSource, Condition: ConditionRestrained, Name: "Rope", Escapes: []GearEscape{
		{Ability: "dexterity", Skill: "acrobatics", DC: 15, Does: "slips out of the Rope"},
		{Ability: "strength", Skill: "athletics", DC: 20, Breaks: true, Does: "bursts the Rope"},
	}},
	{Slug: "chain", Source: ChainSource, Condition: ConditionRestrained, Name: "Chain", Escapes: []GearEscape{
		{Ability: "dexterity", Skill: "acrobatics", DC: 18, Does: "slips out of the Chain"},
		{Ability: "strength", Skill: "athletics", DC: 20, Breaks: true, Does: "bursts the Chain"},
	}},
	{Slug: "manacles", Source: ManaclesSource, Condition: ConditionManacled, Name: "Manacles", Escapes: []GearEscape{
		{Ability: "dexterity", Skill: "sleight-of-hand", DC: 20, Does: "slips out of the Manacles"},
		{Ability: "strength", Skill: "athletics", DC: 25, Breaks: true, Does: "bursts the Manacles"},
	}},
	{Slug: "hunting-trap", Source: TrapSource, Condition: ConditionTrapped, Name: "Hunting Trap", Harm: 1, Escapes: []GearEscape{
		{Ability: "strength", Skill: "athletics", DC: 13, Does: "breaks free of the Hunting Trap"},
	}},
	{Slug: ropeEntangles, Source: prefix + "items/" + ropeEntangles, Condition: ConditionRestrained, Name: "Rope of Entanglement", Tied: true, Escapes: []GearEscape{
		{Ability: "dexterity", Skill: "acrobatics", DC: 15, Does: "slips out of the Rope of Entanglement"},
		{Ability: "strength", Skill: "athletics", DC: 15, Does: "gets out of the Rope of Entanglement"},
	}},
	{Slug: bandsHold, Source: prefix + "items/" + bandsHold, Condition: ConditionRestrained, Name: "Iron Bands", Once: 24 * 3600, Escapes: []GearEscape{
		{Ability: "strength", Skill: "athletics", DC: 20, Breaks: true, Does: "breaks the Iron Bands"},
	}},
}

// GearHoldOf is how the item with slug holds a creature.
func GearHoldOf(slug string) (GearHold, bool) {
	i := slices.IndexFunc(gearHolds, func(h GearHold) bool { return h.Slug == slug })
	if i < 0 {
		return GearHold{}, false
	}
	return gearHolds[i], true
}

// GearHoldFrom is what the source of a condition holds a creature with.
func GearHoldFrom(source string) (GearHold, bool) {
	i := slices.IndexFunc(gearHolds, func(h GearHold) bool { return h.Source == source })
	if i < 0 {
		return GearHold{}, false
	}
	return gearHolds[i], true
}

// Instance is the condition of a creature that the item with ID held holds.
func (h GearHold) Instance(held string) ConditionInstance {
	return ConditionInstance{ID: gearInstance + held, Condition: h.Condition, Source: h.Source}
}

// Fixed is the Restrained condition of a creature whose Manacles are fastened to something
// that is fixed in place.
func (h GearHold) Fixed(held string) ConditionInstance {
	return ConditionInstance{ID: gearInstance + held + ":fixed", Condition: ConditionRestrained, Source: h.Source}
}

// HeldGear is the ID of the item behind a condition instance, or "" when no gear is.
func HeldGear(i ConditionInstance) string {
	id, found := strings.CutPrefix(i.ID, gearInstance)
	if _, gear := GearHoldFrom(i.Source); !gear || !found {
		return ""
	}
	return strings.TrimSuffix(id, ":fixed")
}

// IsGearHold reports the ID of a condition instance that a piece of gear gives.
func IsGearHold(id string) bool { return strings.HasPrefix(id, gearInstance) }

// EscapeWith is the check with skill that gets a creature out of the gear that gives it a
// condition.
func EscapeWith(i ConditionInstance, skill string) (GearEscape, bool) {
	hold, _ := GearHoldFrom(i.Source)
	at := slices.IndexFunc(hold.Escapes, func(e GearEscape) bool { return e.Skill == skill })
	if at < 0 {
		return GearEscape{}, false
	}
	return hold.Escapes[at], true
}

// GroundGear is what lies on the ground and what it does to whoever comes into it. A
// creature makes the save the first time it enters on a turn.
type GroundGear struct {
	Slug, Name string
	// Feet is how far it reaches from the character's space: one square or two.
	Feet int
	DC   int
	// Prone, Harm (dice or a number of Piercing damage) and Halts, a Speed of 0 until the
	// start of the creature's next turn, are what a failed save brings.
	Prone       bool
	Dice, Sides int
	Harm        int
	Halts       bool
	// Catches holds the creature. A Hunting Trap snaps shut on one creature only.
	Catches bool
	// Gather is how long it takes to pick up again, in seconds, and Lost says it can't be.
	Gather int
	Lost   bool
}

var groundGear = []GroundGear{
	{Slug: "ball-bearings", Name: "Ball Bearings", Feet: 10, DC: 10, Prone: true, Gather: 600},
	{Slug: "caltrops", Name: "Caltrops", Feet: 5, DC: 15, Harm: 1, Halts: true, Gather: 600},
	{Slug: "hunting-trap", Name: "Hunting Trap", Feet: 5, DC: 13, Dice: 1, Sides: 4, Halts: true, Catches: true},
	{Slug: "oil", Name: "poured Oil", Feet: 5, Lost: true},
}

// GroundGearOf is what the item with slug does on the ground.
func GroundGearOf(slug string) (GroundGear, bool) {
	i := slices.IndexFunc(groundGear, func(g GroundGear) bool { return g.Slug == slug })
	if i < 0 {
		return GroundGear{}, false
	}
	return groundGear[i], true
}

// Burning Oil on the ground deals its damage once a turn to a creature that enters it or
// ends its turn there, until the end of the turn 2 rounds after it was lit.
const (
	BurningOilFire   = 5
	BurningOilRounds = 2
)

// Text says what it does to whoever comes into it.
func (g GroundGear) Text() string {
	text := fmt.Sprintf("A creature that enters it for the first time on a turn makes a DC %d Dexterity saving throw ", g.DC)
	switch {
	case g.Slug == "oil":
		return fmt.Sprintf("Once lit, it burns until the end of the turn 2 rounds later and deals %d Fire damage, once a turn, to a creature that enters it or ends its turn there", BurningOilFire)
	case g.Prone:
		return text + "or has the Prone condition"
	case g.Catches:
		return text + "or takes 1d4 Piercing damage, stops, and is held by the trap's chain until it breaks free with a DC 13 Strength (Athletics) check; each failed check deals 1 Piercing damage"
	}
	return text + fmt.Sprintf("or takes %d Piercing damage and has a Speed of 0 until the start of its next turn", g.Harm)
}

// GearReceipt is what using a piece of gear did.
type GearReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Item         string `json:"item"`
	Use          string `json:"use"`
	Target       string `json:"target,omitempty"`
	// Save is the target's saving throw and Check the character's own check.
	Save  *SaveRoll     `json:"save,omitempty"`
	Check *CheckReceipt `json:"check,omitempty"`
	// Dice and Damage are the damage it dealt.
	Dice       []int              `json:"dice,omitempty"`
	Damage     int                `json:"damage,omitempty"`
	DamageType string             `json:"damage_type,omitempty"`
	Resisted   *ResistanceReceipt `json:"resisted,omitempty"`
	Left       int                `json:"left"`
	TimeBefore int                `json:"time_before"`
	TimeAfter  int                `json:"time_after"`
	Reason     string             `json:"reason"`
	SourceIDs  []string           `json:"source_ids"`
}

// LeftGearKey keeps the gear of a character that is out of its hands.
const LeftGearKey = "srd521_left_gear"

// LeftGear is a piece of the character's gear that lies somewhere or holds a creature. The
// character can get it back where it is.
type LeftGear struct {
	ID string `json:"id"`
	// ItemID is the row it came from, and Properties what a new row for it needs.
	ItemID     string          `json:"item_id"`
	Slug       string          `json:"slug"`
	Name       string          `json:"name"`
	Properties json.RawMessage `json:"properties"`
	Location   string          `json:"location_id"`
	// Laid says that it lies on the ground, ready for whoever comes into it.
	Laid bool `json:"laid,omitempty"`
	// Holds is the creature that it holds, by its ID, and Holder its name. Fixed says that
	// its Manacles are fastened to a spike.
	Holds  string `json:"holds,omitempty"`
	Holder string `json:"holder,omitempty"`
	Fixed  bool   `json:"fixed,omitempty"`
	// Worn is the damage that a Net has taken.
	Worn int `json:"worn,omitempty"`
	// Kept says that it is a magic item that stays among the character's things: it obeys its
	// user from afar.
	Kept bool `json:"kept,omitempty"`
}

// Hold is how it holds a creature.
func (g LeftGear) Hold() GearHold {
	h, _ := GearHoldOf(g.Slug)
	return h
}

// Instances are the conditions that it gives the creature it holds.
func (g LeftGear) Instances() []ConditionInstance {
	if g.Holds == "" {
		return nil
	}
	h := g.Hold()
	out := []ConditionInstance{h.Instance(g.ID)}
	if g.Fixed {
		out = append(out, h.Fixed(g.ID))
	}
	return out
}

// DecodeLeftGear reads the gear a character left.
func DecodeLeftGear(stats []byte) ([]LeftGear, error) {
	var kept struct {
		Left []LeftGear `json:"srd521_left_gear"`
	}
	if err := json.Unmarshal(stats, &kept); err != nil {
		return nil, fmt.Errorf("read the gear a character left: %w", err)
	}
	return kept.Left, nil
}

// LeftGearLines tell the storyteller what a character left at its location: gear on the ground
// and gear that holds a creature.
func LeftGearLines(stats []byte, location string) []string {
	left, _ := DecodeLeftGear(stats)
	var out []string
	for _, g := range left {
		switch {
		case g.Location != location:
		case g.Holds != "":
			line := fmt.Sprintf("%s is held by the character's %s", g.Holder, g.Name)
			if g.Fixed {
				line += ", fastened to an Iron Spike"
			}
			out = append(out, line)
		case g.Laid:
			out = append(out, fmt.Sprintf("the character's %s: set out on the ground", g.Name))
		default:
			out = append(out, fmt.Sprintf("the character's %s: left here", g.Name))
		}
	}
	return out
}

// GearSlug is the slug of the plain item behind an identity, or "".
func GearSlug(identity string) string {
	if ammunition, found := strings.CutPrefix(identity, AmmunitionVariantPrefix); found {
		return ammunition
	}
	slug, found := strings.CutSuffix(strings.TrimPrefix(identity, prefix+"items/"), "/variant/standard")
	if !found || !strings.HasPrefix(identity, prefix+"items/") {
		return ""
	}
	return slug
}

// ParseGearEntry reads "<ID>:<use>", with ":fast-hands" after it for a Thief's Bonus Action.
func ParseGearEntry(entry string) (id, use string, fast, ok bool) {
	id, use, ok = strings.Cut(entry, ":")
	if rest, found := strings.CutSuffix(use, ":"+FastHandsEntry); found {
		use, fast = rest, true
	}
	return id, use, fast, ok && id != "" && use != "" && !strings.Contains(use, ":")
}

// GearTakeBack gets a piece of gear back that the character left, and frees whoever it holds.
const GearTakeBack = "take-back"

// blunt are the items other than weapons that drive in a spike.
var blunt = []string{"smiths-tools", "carpenters-tools", "masons-tools"}

// Blunt reports an item that can hammer in a spike: a Light Hammer, another weapon that deals
// Bludgeoning damage or a craftsman's hammer.
func Blunt(slug string) bool {
	if w, ok := LookupWeapon(slug); ok {
		return !w.Ranged() && w.Damage.Type == "bludgeoning"
	}
	return slices.Contains(blunt, slug)
}

// GearUsesKey counts what is left of a Healer's Kit or a bundle of Iron Spikes.
func GearUsesKey(slug string) string {
	if slug == "healers-kit" {
		return HealersKitUsesKey
	}
	return "srd521_uses_left"
}

// HealersKitUsesKey counts the uses that a Healer's Kit has left.
const HealersKitUsesKey = "srd521_healers_kit_uses"

// GearCostText says what a use takes in a fight.
func GearCostText(cost string) string {
	switch cost {
	case GearAttack:
		return "in place of one attack"
	case GearUtilize:
		return "Utilize action"
	case GearBonus:
		return "Bonus Action"
	case GearReaction:
		return "Reaction"
	}
	return "not in a fight"
}

// WeaponPoisonKey keeps the Basic Poison on a weapon or a stack of ammunition.
const WeaponPoisonKey = "srd521_poison"

// PoisonedAmmunition is how many pieces of ammunition one vial of Basic Poison coats.
const PoisonedAmmunition = 3

// Basic Poison deals 1d4 Poison damage and dries up after a minute.
const (
	basicPoisonSides   = 4
	basicPoisonSeconds = 60
	basicPoisonSource  = prefix + "items/poison-basic"
)

// WeaponPoison is the Basic Poison on a weapon or on pieces of ammunition.
type WeaponPoison struct {
	ID        string `json:"id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
	// Left is how many more hits it is good for: one for a weapon, one a piece for
	// ammunition.
	Left int `json:"left"`
}

// PoisonFits reports what a Basic Poison can go on: a weapon that itself deals Piercing or
// Slashing damage, or ammunition that does.
func PoisonFits(slug string) (weapon, ammunition bool) {
	if w, ok := LookupWeapon(slug); ok {
		return w.Ammunition == "none" && (w.Damage.Type == "piercing" || w.Damage.Type == "slashing"), false
	}
	return false, slices.Contains([]string{"arrows", "bolts", "needles", "bullets-firearm"}, slug)
}

// CoatWith is the poison that a vial puts on a weapon, or on up to three of the quantity
// pieces of ammunition.
func CoatWith(actionID, slug string, quantity, now int) WeaponPoison {
	p := WeaponPoison{ID: actionID, StartedAt: now, ExpiresAt: now + basicPoisonSeconds, Left: 1}
	if _, ammunition := PoisonFits(slug); ammunition {
		p.Left = min(PoisonedAmmunition, quantity)
	}
	return p
}

// Live reports poison that still works at campaign second now.
func (p *WeaponPoison) Live(now int) bool {
	return p != nil && p.Left > 0 && p.StartedAt <= now && now < p.ExpiresAt
}

// Damage is what the poison adds to a hit.
func (p *WeaponPoison) Damage(dice Dice) (rolled []int, amount int, err error) {
	return RollCohortDice(1, basicPoisonSides, dice)
}

// WeaponPoisonSource is the rule of the poison on a weapon.
const WeaponPoisonSource = basicPoisonSource

// DecodeWeaponPoison reads the poison on an item, or nil.
func DecodeWeaponPoison(properties []byte) (*WeaponPoison, error) {
	var kept struct {
		Poison *WeaponPoison `json:"srd521_poison"`
	}
	if err := json.Unmarshal(properties, &kept); err != nil {
		return nil, fmt.Errorf("read the poison on an item: %w", err)
	}
	return kept.Poison, nil
}

// AntitoxinID and PerfumeID are no potions, but what they give a character is kept with its
// potions, for an hour.
const (
	AntitoxinID = "antitoxin"
	PerfumeID   = "perfume"
)

// GearEffect is what a vial of Antitoxin or Perfume gives from campaign second now.
func GearEffect(slug, actionID string, now int) (PotionEffect, bool) {
	p, ok := potions[slug]
	return PotionEffect{ID: actionID, Potion: slug, StartedAt: now, ExpiresAt: now + p.Seconds}, ok && (slug == AntitoxinID || slug == PerfumeID)
}

// GearEffectText says what a vial of Antitoxin or Perfume gives.
func GearEffectText(slug string) string { return "It gives you " + potions[slug].gives + "." }

// HoistPounds is what a character can hoist with a Block and Tackle: four times the weight
// it can normally lift, which is 30 pounds for each point of Strength.
func HoistPounds(sheet *CharacterSheet) int {
	lift := 30 * sheet.Abilities["strength"].Score
	if CarryingSize(sheet) == "large" {
		lift *= 2
	}
	return 4 * lift
}

// CheckTitle names an ability check, as in "Dexterity (Sleight of Hand)".
func CheckTitle(ability, skill string) string {
	if skill == "" {
		return proficiencyName(ability)
	}
	return fmt.Sprintf("%s (%s)", proficiencyName(ability), proficiencyName(skill))
}
