package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Travel spells carry the caster, and whoever comes along, to another place
// (SRD 5.2.1 pp. 123, 135, 153, 168-170 and 175; adapted, see Attribution). They are story
// spells: the player says where to, and the storyteller says how well the
// character knows it.
const (
	TeleportSpell        = "teleport"
	PlaneShiftSpell      = "plane-shift"
	TransportPlantsSpell = "transport-via-plants"
	WordOfRecallSpell    = "word-of-recall"
	TreeStrideSpell      = "tree-stride"
	GateSpell            = "gate"
	DimensionDoorSpell   = "dimension-door"

	// DimensionDoorRange is how many feet away a Dimension Door can end.
	DimensionDoorRange = 500

	ForkedRodID    = "forked-metal-rod"
	ForkedRodMinGP = 250

	// PlaneKey names the plane a location or a forked rod belongs to, among its
	// properties. A location without one is on the Material Plane, and a rod
	// without one isn't attuned.
	PlaneKey = "srd521_plane"
	// MaterialPlane is the plane of a place nobody has named another for.
	MaterialPlane = "Material Plane"

	// TreeStrideFeet is how far apart the two trees can be, and
	// TreeStrideMovement what entering one and leaving the other costs.
	TreeStrideFeet     = 500
	TreeStrideMovement = 10
	// PlantStepMovement is what stepping into a linked plant costs.
	PlantStepMovement = 5

	GateDiamondMinGP = 5000
	// GateFeet is how far away a Gate can open, and GateMinFeet and GateMaxFeet are how
	// wide it is.
	GateFeet    = 60
	GateMinFeet = 5
	GateMaxFeet = 20

	// CircleOpenSeconds is how long a Teleportation Circle stays open: until the end of
	// its caster's next turn.
	CircleOpenSeconds = 6
)

// Ways to cast a travel spell, and the later uses of one.
const (
	TeleportCreatures = "with-creatures"
	TeleportObject    = "send-object"
	RecallPrepare     = "prepare-sanctuary"
	RecallReturn      = "return-to-sanctuary"
	// StoryStep goes through what a spell opened: a linked plant, a Gate or a
	// Teleportation Circle. StorySend has others go through while the caster stays.
	StoryStep = "step-through"
	StorySend = "send-through"
	// StoryStride goes from one tree to another with Tree Stride.
	StoryStride = "tree-stride"
	// GateOpen opens a Gate to a place, and GateName one beside a creature the caster
	// names.
	GateOpen = "open-portal"
	GateName = "name-creature"
)

var travelSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: TeleportSpell, Label: "Teleport", Level: 7, Casting: CastingAction, RangeFeet: 10},
		Effect: "The caster and up to eight willing creatures they can see within 10 feet, or one object of Large size or smaller, are at once in a place the caster knows on the same plane. How well they know it decides whether they arrive there."},
	{CohortSpell: CohortSpell{ID: PlaneShiftSpell, Label: "Plane Shift", Level: 7, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a forked metal rod worth 250+ GP, attuned to a plane of existence", Costly: true},
		Effect: "The caster and up to eight willing creatures who link hands with them go to another plane of existence. The caster names a destination in general terms, and they appear in it or near it."},
	{CohortSpell: CohortSpell{ID: TransportPlantsSpell, Label: "Transport via Plants", Level: 6, Casting: CastingAction, RangeFeet: 10, Somatic: true}, Seconds: 60, Here: true,
		Effect: "A Large or larger plant that isn't a creature is linked with another plant on the same plane, at any distance, which the caster has seen or touched. Any creature can step into the first plant and out of the other with 5 feet of movement."},
	{CohortSpell: CohortSpell{ID: WordOfRecallSpell, Label: "Word of Recall", Level: 6, Casting: CastingAction, RangeFeet: 5},
		Effect: "The caster and up to five willing creatures within 5 feet are at once in the sanctuary the caster prepared by casting this spell there."},
	{CohortSpell: CohortSpell{ID: DimensionDoorSpell, Label: "Dimension Door", Level: 4, Casting: CastingAction, RangeFeet: DimensionDoorRange},
		Effect: "The caster is at once at the exact spot they want, up to 500 feet away. It can be one they see, one they picture, or one they describe by distance and direction. One willing creature within 5 feet can come along and arrives within 5 feet of that spot. If a creature is in either space, or objects fill it completely, everybody who travels takes 4d6 Force damage and stays where they are."},
	{CohortSpell: CohortSpell{ID: TreeStrideSpell, Label: "Tree Stride", Level: 5, Casting: CastingAction, Concentration: 60, Somatic: true},
		Asks: "Where you want to come out", Check: "Is a living tree at least your size within 5 feet of you, and does another living tree of the same kind and at least your size stand there, within 500 feet?",
		Effect: "Once on each of their turns the caster can enter a living tree at least their size and come out of another of the same kind within 500 feet. That takes 10 feet of movement. The caster knows where all the trees of that kind within 500 feet are."},
	{CohortSpell: CohortSpell{ID: GateSpell, Label: "Gate", Level: 9, Casting: CastingAction, Concentration: 60, RangeFeet: GateFeet, Somatic: true, MaterialText: "a diamond worth 5,000+ GP", Costly: true},
		Effect: "A round portal, 5 to 20 feet across, links an unoccupied space the caster sees within 60 feet with one precise place on another plane. The caster chooses its size and which way it faces, and the other place is visible through it. The portal has a front and a back on both planes. Whoever goes through the front on either side is at once on the other plane, in the nearest unoccupied space.",
		Tells:  "Through the portal"},
}

// gateNamed is what a Gate that opens beside a named creature does besides.
const gateNamed = " It opens beside the creature the caster names, if that is on another plane, and brings it at once to the nearest unoccupied space on the caster's side. The caster has no power over the creature. It does as it likes: it can leave, attack the caster or help."

// openCircle is a Teleportation Circle that has been drawn, as the way through it.
func openCircle() (StorySpell, bool) {
	spell, ok := CohortSpellByID(TeleportCircleSpell)
	return StorySpell{CohortSpell: spell, Seconds: CircleOpenSeconds, Here: true,
		Effect: "A portal is open in the circle until the end of the caster's next turn. Any creature that enters it is at once within 5 feet of the permanent circle it leads to, or in the nearest unoccupied space."}, ok
}

// travelUses are the later uses of a way that a spell opened.
func travelUses(id string) (step, send string) {
	switch id {
	case TransportPlantsSpell:
		return "Step through the plant (5 feet of movement)", "Others go through the plant, and you stay (no action)"
	case GateSpell:
		return "Go through the front of the portal (movement)", "Others go through the portal, and you stay (no action)"
	case WellOfManyWorldsID:
		return "Go through the portal (movement)", "Others go through the portal, and you stay (no action)"
	case TeleportCircleSpell:
		return "Step into the circle (5 feet of movement)", "Others go into the circle, and you stay (no action)"
	}
	return "", ""
}

// Trip is one way a spell takes its caster to another place.
type Trip struct {
	// Company is how many willing creatures can come along, or 0 for any number.
	// Feet is how near they have to be, or 0 for anywhere in the place.
	Company, Feet int
	// Object sends an object, and the caster stays.
	Object bool
	// Link only opens the way. Nobody goes yet.
	Link bool
	// Chosen lets the player name the destination.
	Chosen bool
	// Familiar rolls on the Teleportation Outcome table.
	Familiar bool
	// Planes goes to another plane. Any other chosen destination is on the
	// caster's own plane.
	Planes bool
	// Plane is the only plane it goes to, or "".
	Plane string
	// Rod goes only to the plane that a forked metal rod is attuned to.
	Rod bool
	// Keyed are the only planes that a Cubic Gate goes to, or nil for any plane.
	Keyed []string
	// Strays is how near a creature has to be to go along when the check with an Amulet of
	// the Planes fails, or 0 for a trip without a check.
	Strays int
	// Portal is a Gate: it has a width and a front, and shows what is behind it.
	Portal bool
	// Fated says that nobody chooses where it goes: the storyteller decides, and the player
	// finds out.
	Fated bool
	// Named names a creature on another plane, not a place, and brings it here.
	Named bool
	// Others sends the company through and leaves the caster where they are.
	Others bool
	// Stay leaves everyone where they are: on the Border Ethereal of the place, or
	// as a cloud.
	Stay bool
	// Alone takes nobody but the caster.
	Alone bool
	// Exact is a Dimension Door: it ends at the very spot the caster wants, also one in
	// the place where they are, and does harm when that spot is taken.
	Exact bool
}

// Trip is what a casting at slot, or a use, with choice does to where its caster
// is.
func (s StorySpell) Trip(choice string, slot int) (Trip, bool) {
	switch s.ID {
	case TeleportSpell:
		switch choice {
		case TeleportCreatures:
			return Trip{Company: 8, Feet: 10, Chosen: true, Familiar: true}, true
		case TeleportObject:
			return Trip{Object: true, Feet: 10, Chosen: true, Familiar: true}, true
		}
	case DimensionDoorSpell:
		return Trip{Company: 1, Feet: 5, Chosen: true, Exact: true}, !StoryUse(choice)
	case PlaneShiftSpell:
		if !StoryUse(choice) {
			return Trip{Company: 8, Feet: 5, Chosen: true, Planes: true, Rod: true}, true
		}
	case TransportPlantsSpell, TeleportCircleSpell:
		switch {
		case choice == StoryStep:
			return Trip{}, true
		case choice == StorySend:
			return Trip{Others: true}, true
		case !StoryUse(choice) && s.ID == TransportPlantsSpell:
			return Trip{Link: true, Feet: 10, Chosen: true}, true
		}
	case GateSpell:
		switch choice {
		case StoryStep:
			return Trip{Planes: true, Portal: true}, true
		case StorySend:
			return Trip{Planes: true, Portal: true, Others: true}, true
		case GateOpen:
			return Trip{Link: true, Feet: GateFeet, Chosen: true, Planes: true, Portal: true}, true
		case GateName:
			return Trip{Link: true, Feet: GateFeet, Chosen: true, Planes: true, Portal: true, Named: true}, true
		}
	case WellOfManyWorldsID:
		switch choice {
		case StoryStep:
			return Trip{Planes: true, Portal: true}, true
		case StorySend:
			return Trip{Planes: true, Portal: true, Others: true}, true
		case "":
			return Trip{Link: true, Feet: 5, Chosen: true, Planes: true, Portal: true, Fated: true}, true
		}
	case WordOfRecallSpell:
		if choice == RecallReturn {
			return Trip{Company: 5, Feet: 5}, true
		}
	case EtherealnessSpell:
		if !StoryUse(choice) {
			return etherealTrip(slot), true
		}
	case AstralProjectionSpell:
		if !StoryUse(choice) {
			return Trip{Company: astralCompany, Feet: astralFeet, Chosen: true, Planes: true, Plane: AstralPlane}, true
		}
	case WindWalkSpell:
		if !StoryUse(choice) {
			return Trip{Stay: true, Company: windWalkCompany, Feet: windWalkFeet}, true
		}
	}
	return Trip{}, false
}

// Thing is what the player has to name besides the destination, or "".
func (t Trip) Thing() string {
	switch {
	case t.Object:
		return "The object you send"
	case t.Fated:
		return "The solid surface where you lay the cloth, within 5 feet"
	case t.Link && t.Portal:
		return "Where the portal stands, within 60 feet, and which way its front faces"
	case t.Link:
		return "The plant here, and the plant it leads to"
	}
	return ""
}

// Asks is the question that decides whether the trip can be made, or "" for one
// that only needs to know who comes along.
func (t Trip) Asks() string {
	switch {
	case t.Object:
		return "Does the character know that place, and is it on the plane they are on? Is the object Large or smaller, in sight within 10 feet, and not held or carried by an unwilling creature?"
	case t.Named:
		return "Is that the creature's own name, not a pseudonym, a title or a nickname, and is the creature on another plane? Can the character see the space for the portal, within 60 feet and unoccupied? Say no if a god or another ruler of a plane keeps such portals from opening where the creature is."
	case t.Fated:
		return fmt.Sprintf("Is there a solid surface within 5 feet of the character with room for a cloth %d feet across?", WellFeet)
	case t.Link && t.Portal:
		return "Is that one precise place on another plane? Can the character see the space for the portal, within 60 feet and unoccupied? Say no if a god or another ruler of a plane is there, or rules there, and keeps such portals from opening."
	case t.Link:
		return "Is the first plant Large or larger, within 10 feet and not a creature, and has the character seen or touched the other one, on this plane?"
	case t.Plane != "":
		return "Can astral bodies leave for the " + t.Plane + " from here? Say no only if something keeps creatures from travelling between planes."
	case t.Rod:
		return "Does the character name a place on another plane, and is a forked metal rod they have attuned to that plane?"
	case t.Strays > 0:
		return "Is that place on another plane, and is the character familiar with it?"
	case t.Chosen && t.Planes:
		return "Does the character name a place on another plane?"
	case t.Exact:
		return fmt.Sprintf("Is that spot within %d feet of the character, on the plane they are on? Does the character see it or picture it, or do they say how far away it is and in which direction?", DimensionDoorRange)
	case t.Chosen:
		return "Does the character know that place, and is it on the plane they are on?"
	}
	return ""
}

// Degrees of familiarity with Teleport's destination (SRD 5.2.1 p. 169).
const (
	FamiliarCircle = "permanent-circle"
	FamiliarObject = "linked-object"
	FamiliarVery   = "very-familiar"
	FamiliarCasual = "seen-casually"
	FamiliarOnce   = "viewed-once-or-described"
	FamiliarFalse  = "false-destination"
)

// Familiarity is one row of the Teleportation Outcome table: the highest number
// of each outcome, or 0 for one that can't happen.
type Familiarity struct {
	ID, Label, Means            string
	mishap, similar, off, right int
}

var familiarities = []Familiarity{
	{FamiliarCircle, "Permanent circle", "a permanent teleportation circle whose sigils the character knows", 0, 0, 0, 100},
	{FamiliarObject, "Linked object", "the character has an object taken from there within the last six months", 0, 0, 0, 100},
	{FamiliarVery, "Very familiar", "visited often, studied carefully, or in sight now", 5, 13, 24, 100},
	{FamiliarCasual, "Seen casually", "seen more than once, but not very familiar", 33, 43, 53, 100},
	{FamiliarOnce, "Viewed once or described", "seen once, perhaps by magic, or known from a description or a map", 43, 53, 73, 100},
	{FamiliarFalse, "False destination", "the place doesn't exist, or no longer does", 50, 100, 0, 0},
}

// Familiarities are the rows of the table, best first.
func Familiarities() []Familiarity { return slices.Clone(familiarities) }

// FamiliarityByID is one row of the table.
func FamiliarityByID(id string) (Familiarity, bool) {
	i := slices.IndexFunc(familiarities, func(f Familiarity) bool { return f.ID == id })
	if i < 0 {
		return Familiarity{}, false
	}
	return familiarities[i], true
}

// Outcomes of a roll on the table.
const (
	ArrivalMishap  = "mishap"
	ArrivalSimilar = "similar-area"
	ArrivalOff     = "off-target"
	ArrivalOn      = "on-target"
)

// Outcome reads d100 on the row.
func (f Familiarity) Outcome(d100 int) string {
	switch {
	case d100 <= f.mishap:
		return ArrivalMishap
	case d100 <= f.similar:
		return ArrivalSimilar
	case d100 <= f.off:
		return ArrivalOff
	}
	return ArrivalOn
}

// Odds says the row in words, as the character believes it to be: nobody knows
// that a destination is false.
func (f Familiarity) Odds() string {
	if f.ID == FamiliarFalse {
		f, _ = FamiliarityByID(FamiliarOnce)
	}
	if f.mishap == 0 {
		return f.Label + ": you arrive there."
	}
	return fmt.Sprintf("%s: a mishap on 1–%d, a similar place on %d–%d, off target on %d–%d and there on %d–100.", f.Label, f.mishap, f.mishap+1, f.similar, f.similar+1, f.off, f.off+1)
}

// ArrivalRoll is one roll on the Teleportation Outcome table. A mishap has the
// damage that each traveller, or the object, takes.
type ArrivalRoll struct {
	D100    int    `json:"d100"`
	Outcome string `json:"outcome"`
}

// compass are the directions of an off-target arrival, by 1d8.
var compass = []string{"east", "southeast", "south", "southwest", "west", "northwest", "north", "northeast"}

// RollArrival rolls 1d100 on the row.
func (f Familiarity) RollArrival(dice Dice) (ArrivalRoll, error) {
	_, d100, err := RollCohortDice(1, 100, dice)
	return ArrivalRoll{D100: d100, Outcome: f.Outcome(d100)}, err
}

// RollMishap rolls the 3d10 Force damage of one mishap for one traveller.
func RollMishap(dice Dice) ([]int, int, error) { return RollCohortDice(3, 10, dice) }

// RollCollision rolls the 4d6 Force damage of a Dimension Door to a spot that is taken,
// for one traveller.
func RollCollision(dice Dice) ([]int, int, error) { return RollCohortDice(4, 6, dice) }

// RollOffTarget rolls how many miles from the destination an off-target arrival
// is, and in what direction.
func RollOffTarget(dice Dice) (miles int, direction string, err error) {
	if _, miles, err = RollCohortDice(2, 12, dice); err != nil {
		return 0, "", err
	}
	_, d8, err := RollCohortDice(1, 8, dice)
	if err != nil {
		return 0, "", err
	}
	return miles, compass[d8-1], nil
}

// PlaneName is a plane as it is shown, without "the", and MaterialPlane when
// nobody named one.
func PlaneName(plane string) string {
	words := strings.Fields(plane)
	if len(words) > 1 && strings.EqualFold(words[0], "the") {
		words = words[1:]
	}
	if len(words) == 0 || len(words) == 1 && strings.EqualFold(words[0], "material") {
		return MaterialPlane
	}
	return strings.Join(words, " ")
}

// SamePlane compares two planes by name.
func SamePlane(a, b string) bool { return strings.EqualFold(PlaneName(a), PlaneName(b)) }

// PlaneOf is the plane that a location's properties name, or "" for the
// Material Plane.
func PlaneOf(properties []byte) string {
	var place struct {
		Plane string `json:"srd521_plane"`
	}
	if json.Unmarshal(properties, &place) != nil || SamePlane(place.Plane, MaterialPlane) {
		return ""
	}
	return PlaneName(place.Plane)
}
