package srd521

import (
	"fmt"
	"maps"
	"strings"
)

// Wonders (SRD 5.2.1 PDF pp. 210–250; adapted, see Attribution) are items whose own powers
// change the story and not a stat block: shackles against teleporting, a bean that grows
// into anything, a deck that ruins lives. The storyteller plays each power like that of
// any told item (told_items.go). Edda takes the action and the charge, rolls the tables and
// the saves, and keeps what lasts.

// merge is the maps as one.
func merge[V any](all ...map[string]V) map[string]V {
	out := map[string]V{}
	for _, one := range all {
		maps.Copy(out, one)
	}
	return out
}

// shoes is a set of four horseshoes: what they do lasts until somebody takes one off.
func shoes(effect string) toldItem {
	t := wonder("Shoe the horse", StorySpell{Open: true, Follows: true, Asks: "The horse, or the creature like one, that gets the four shoes", Check: reachable + ", and is it a horse or a creature like one?", Effect: "While all four shoes are on its hooves, " + effect + "."},
		toldUse{ID: "power-unshoe", Label: "Take the shoes off (a Magic action for each)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The shoes come off its hooves."})
	t.Casting = CastingMinute
	return t
}

// wonder is a power that takes a Magic action.
func wonder(label string, story StorySpell, uses ...toldUse) toldItem {
	return toldItem{CohortSpell: CohortSpell{Label: label, Casting: CastingAction}, toldSpell: toldSpell{StorySpell: story, Uses: uses}}
}

// utilized is the power with a Utilize action.
func (t toldItem) utilized() toldItem { t.Utilize = true; return t }

// takes is the power with another casting time.
func (t toldItem) takes(casting string) toldItem { t.Casting = casting; return t }

// free is the power without an action.
func (t toldItem) free() toldItem { t.NoAction = true; return t }

// rolling is the power with a table that Edda rolls on.
func (t toldItem) rolling(die int, rows ...toldRow) toldItem { t.die, t.table = die, rows; return t }

// carried is an item that works for anybody who carries it.
func carried(power string, spells ...itemSpell) spellItem {
	return spellItem{place: placeTouched, open: true, power: power, spells: spells}
}

// featherToken is a Feather Token, which is used up.
func featherToken(id, power string) spellItem {
	item := carried("you can take a Magic action to use it up: "+power, itemSpell{id: id})
	item.dose = CastingAction
	return item
}

// supply is an item of so many ounces, pots or beans, each of which does something once.
func supply(unit string, found foundDice, power string, spells ...itemSpell) spellItem {
	item := carried(power, spells...)
	item.recharge, item.uses, item.unit, item.found, item.gone = recharge{max: found.count*found.die + found.plus}, true, unit, found, true
	item.rolls = "number of " + strings.TrimPrefix(countOf(unit, 2), "2 ")
	return item
}

const (
	dimensionalShackles = "dimensional-shackles"
	ironFlask           = "iron-flask"
	bagOfBeans          = "bag-of-beans"
	mirrorWakes         = "mirror-of-life-trapping"
	mirrorTraps         = "mirror-trap"
	sphereControl       = "sphere-of-annihilation"
	deckOfThirteen      = "mysterious-deck"
	deckOfTwentyTwo     = "mysterious-deck-full"
	immovableRod        = "immovable-rod"
	horseshoesOfSpeed   = "horseshoes-of-speed"
	horseshoesOfAZephyr = "horseshoes-of-a-zephyr"
	rodOfSecurity       = "rod-of-security"

	// sphereDC is the DC of the check to control a Sphere of Annihilation.
	sphereDC = 25
)

// wonderItems are the items, and wonderPowers what they do.
var wonderItems = map[string]spellItem{
	dimensionalShackles:       carried("you can take a Utilize action to put them on an Incapacitated creature of Small to Large size, which then can't teleport or travel to another plane", itemSpell{id: dimensionalShackles}),
	"feather-token/anchor":    featherToken("feather-token-anchor", "touch a boat or a ship, and nothing can move it for 24 hours or until you touch it again as another Magic action"),
	"feather-token/bird":      featherToken("feather-token-bird", "it becomes an enormous bird that obeys you, can't attack and carries you for up to a day"),
	"feather-token/fan":       featherToken("feather-token-fan", "on a boat or a ship, a fan makes a wind that speeds it up by 5 miles per hour for 8 hours"),
	"feather-token/swan-boat": featherToken("feather-token-swan-boat", "on water at least 60 feet across, it becomes a boat shaped like a swan for 24 hours, which obeys you"),
	"feather-token/tree":      featherToken("feather-token-tree", "outdoors, on unoccupied ground, it becomes an oak 60 feet tall"),
	"marvelous-pigments":      supply("pot", foundDice{1, 4, 0}, "you can paint for 10 minutes with 1 pot, and whatever you paint within a 20-foot Cube becomes real", itemSpell{id: "marvelous-pigments", cost: 1}),
	"rope-of-climbing":        {open: true, power: "you can take a Magic action to have it move up to 60 feet, fasten, knot or coil itself", spells: []itemSpell{{id: "rope-of-climbing"}}},
	"sovereign-glue":          supply("ounce", foundDice{1, 6, 1}, "you can take a Utilize action to glue two objects together for good with 1 ounce, which covers 1 square foot and sets in 1 minute", itemSpell{id: "sovereign-glue", cost: 1}),
	"universal-solvent":       supply("ounce", foundDice{1, 6, 1}, "you can take a Utilize action to dissolve 1 square foot of any glue with 1 ounce, even Sovereign Glue", itemSpell{id: "universal-solvent", cost: 1}),

	immovableRod: carried("you can take a Utilize action to press its button, which fixes it in place, even in the air, until somebody presses it again; it holds up to 8,000 pounds", itemSpell{id: immovableRod}),
	rodOfSecurity: {open: true, power: "you can take a Magic action to go with up to 199 willing creatures you see to a paradise outside the planes, for 200 days divided by the number of creatures; after that it rests for 10 days",
		spells: []itemSpell{{id: rodOfSecurity, hours: 10 * 24}}},

	bagOfBeans: supply("bean", foundDice{3, 4, 0}, "you can plant 1 bean and water it, and 1 minute later something grows or comes out of the ground: the table is rolled then", itemSpell{id: bagOfBeans, cost: 1}, itemSpell{id: beansBurst, cost: 1, dc: 15}),
	ironFlask: {open: true, power: "you can take a Magic action to trap a creature from another plane that you see within 60 feet in the flask, unless it succeeds on a Wisdom saving throw; whoever lets it out has its obedience for 1 hour",
		spells: []itemSpell{{id: ironFlask, dc: 17}}},
	mirrorWakes: carried("while it hangs on something vertical, you can take a Magic action within 5 feet of it to wake it or let it sleep: awake, it traps other creatures that see themselves in it within 30 feet, unless they succeed on a Charisma saving throw; you can also take a Magic action to talk to a creature in one of its twelve cells, or to let it out",
		itemSpell{id: mirrorWakes}, itemSpell{id: mirrorTraps, dc: 15}, itemSpell{id: "mirror-talk"}, itemSpell{id: "mirror-free"}),
	"mysterious-deck": {place: placeTouched, open: true, power: "say how many cards you draw, then take a Magic action to draw each, no more than 1 hour after the last; each changes your life for good or ill as you draw it",
		spells: []itemSpell{{id: deckOfThirteen, part: smallDeck, stays: true}, {id: deckOfTwentyTwo, part: fullDeck, stays: true}},
		parts:  []itemPart{{name: smallDeck, plural: smallDeck, most: 1}, {name: fullDeck, plural: fullDeck, most: 1, rare: true}}, rolls: "number of cards", contents: rollDeck},
	sphereControl: carried(fmt.Sprintf("within 60 feet of it you can take a Magic action to try to take control of it with a DC %d Intelligence (Arcana) check, and then a Bonus Action to move it: it destroys whatever it touches", sphereDC),
		itemSpell{id: sphereControl, check: sphereDC, fails: "the sphere moves 10 feet straight toward you"}, itemSpell{id: sphereDevours, dc: 19}),
	"eversmoking-bottle": carried("you can take a Magic action to open or close it: while it is open, thick smoke fills a 60-foot Emanation around it, which grows by 10 feet each minute up to 120 feet and is Heavily Obscured", itemSpell{id: "eversmoking-bottle"}),
	horseshoesOfSpeed:    carried("they are a set of four: a Magic action for each fixes it to the hoof of a horse or a similar creature, or takes it off, and with all four on, its Speed is 30 feet higher", itemSpell{id: horseshoesOfSpeed}),
	horseshoesOfAZephyr:  carried("they are a set of four: a Magic action for each fixes it to the hoof of a horse or a similar creature, or takes it off, and with all four on, it floats 4 inches above any surface, even water or lava, leaves no tracks, ignores Difficult Terrain and can travel for 12 hours a day without Exhaustion", itemSpell{id: horseshoesOfAZephyr}),
	"folding-boat":       carried("you can take a Magic action to unfold it into a Rowboat or a Keelboat, or fold it into a box again when nobody is aboard", itemSpell{id: "folding-boat"}),
	"instant-fortress": {place: placeTouched, power: "you can take a Magic action to make it grow into a tower of adamantine, 20 feet square and 30 feet high, whose door obeys only you, and to shrink it again once it is empty",
		spells: []itemSpell{{id: "instant-fortress"}}},
	"apparatus-of-the-crab": carried("this iron barrel is a vessel for two creatures of Medium size or smaller: inside, you can take a Utilize action to move up to two of its ten levers, which make it walk, swim, dive, shine and strike with its claws", itemSpell{id: "apparatus-of-the-crab"}),
	"bag-of-devouring":      carried("you can take a Utilize action to put something in it or reach into it, like into a Bag of Holding", itemSpell{id: "bag-of-devouring"}),
	"deck-of-illusions": {recharge: recharge{max: 34}, uses: true, unit: "card", gone: true, found: foundDice{1, 20, 14}, rolls: "number of cards", place: placeTouched, open: true,
		power: "you can take a Magic action to draw a card at random and throw it up to 30 feet away: the illusion of a creature stands on it until the card is moved", spells: []itemSpell{{id: "deck-of-illusions", cost: 1}}},
	"dust-of-dryness":           supply("pinch", foundDice{1, 6, 4}, "you can take a Utilize action to turn up to a 15-foot Cube of water into a marble-sized pellet with 1 pinch; smashing the pellet lets the water out again", itemSpell{id: "dust-of-dryness", cost: 1}, itemSpell{id: dustParches, cost: 1, dc: 13}),
	"decanter-of-endless-water": carried("you can take a Magic action to pour fresh or salt water from it: 1 gallon, 5 gallons, or 30 gallons that gush out in a 30-foot Line", itemSpell{id: "decanter-of-endless-water"}, itemSpell{id: geyserStrikes, dc: 13}),
}

// smallDeck and fullDeck are the two kinds of Mysterious Deck.
const (
	smallDeck = "13 cards"
	fullDeck  = "22 cards"
)

// rollDeck is which Mysterious Deck somebody finds: 75 percent have thirteen cards.
func rollDeck(dice Dice) (map[string]int, error) {
	_, face, err := RollCohortDice(1, 100, dice)
	if face > 75 {
		return map[string]int{smallDeck: 0, fullDeck: 1}, err
	}
	return map[string]int{smallDeck: 1, fullDeck: 0}, err
}

const (
	reachable     = "Is it within the user's reach"
	seaCraft      = "The boat or ship"
	painting      = "Is it all within a 20-foot Cube that the user stays in, without anything alive in it?"
	ropeGoes      = "What the rope does: where its end goes, and whether it fastens, knots or unknots itself"
	ropeReach     = "Is that place within the rope's 60 feet?"
	sphereTouches = "What it touches there. A creature succeeds on a DC 19 Dexterity saving throw or takes 8d10 Force damage. In a planar portal or an extradimensional space: roll 1d100. 1–50 the sphere is destroyed, 51–85 it goes through, 86–100 everything within 180 feet of it goes to a random plane"
	crabMoves     = "Which one or two levers you move, and whether up or down"
	mirrorAt      = "Is the mirror hanging on something vertical, and is the user within 5 feet of it?"
)

var wonderPowers = map[string]toldItem{
	dimensionalShackles: wonder("Shackling", StorySpell{Open: true, Follows: true, Asks: "The creature, and who besides you can take the shackles off", Check: "Is that creature within reach, Incapacitated, and Small, Medium or Large?",
		Effect: "The shackles fit themselves to the creature. While it wears them it can't teleport or go to another plane by any means of its own, but it can go through a portal. Once every 30 days it can make a DC 30 Strength (Athletics) check: on a success it breaks free, and the shackles are destroyed."},
		toldUse{ID: "power-unshackle", Label: "Take the shackles off (Utilize action)", Quiet: true, Takes: ActionUtilize, Ends: true, Does: "The shackles come off."}).utilized(),
	"feather-token-anchor": wonder("Anchor", StorySpell{Seconds: storyDay, Follows: true, Asks: seaCraft, Check: reachable + ", and is it a boat or a ship?",
		Effect: "Nothing can move the vessel."},
		toldUse{ID: "power-weigh", Label: "Touch the vessel again, so that it can move (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The vessel can move again."}),
	"feather-token-bird": wonder("Bird", StorySpell{Seconds: storyDay, Follows: true, Asks: "Whom or what the bird carries, and where to", Check: "Is there room for an enormous bird, and does it carry no more than 1,000 pounds?",
		Effect: "An enormous bird, a Roc that can't attack, appears in an unoccupied space and obeys the user's simple commands. It carries up to 500 pounds at 16 miles per hour, for up to 144 miles in a day and with a rest of 1 hour after every 3 hours, or up to 1,000 pounds at half that speed. It disappears once it has flown as far as it can in a day, or at 0 Hit Points."},
		toldUse{ID: "power-command", Label: "Command the bird (no action)", Asks: "What the bird does now"},
		toldUse{ID: "power-dismiss", Label: "Dismiss the bird (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The bird disappears."}),
	"feather-token-fan": wonder("Fan", StorySpell{Seconds: 8 * storyHour, Follows: true, Asks: seaCraft + " that you are on", Check: "Is the user on a boat or a ship?",
		Effect: "A giant fan floats above the vessel and fills the sails with a strong wind, which makes it 5 miles per hour faster."},
		toldUse{ID: "power-dismiss", Label: "Dismiss the fan (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The fan disappears."}),
	"feather-token-swan-boat": wonder("Swan Boat", StorySpell{Seconds: storyDay, Follows: true, Asks: "The water, who comes aboard, and where the boat goes", Check: "Is it a body of water at least 60 feet across?",
		Effect: "A boat 50 feet long and 20 feet wide, shaped like a swan, appears on the water. It moves by itself at 6 miles per hour, and turns up to 90 degrees at a command."},
		toldUse{ID: "power-command", Label: "Command the boat to move or turn (Magic action)", Asks: "Where the boat goes", Takes: ActionMagic},
		toldUse{ID: "power-dismiss", Label: "Dismiss the boat (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The boat disappears."}),
	"feather-token-tree": wonder("Tree", StorySpell{Asks: "Where the tree grows", Check: "Is the user outdoors, and is that place unoccupied ground?",
		Effect: "The token disappears, and an ordinary oak stands there, 60 feet tall, with a trunk 5 feet across and branches that spread 20 feet to every side."}),
	"marvelous-pigments": wonder("Painting", StorySpell{Asks: "What you paint, and where", Check: painting,
		Effect: "What the user painted becomes real: a door on a wall opens on whatever is behind it, and a pit is a pit, no deeper than the Cube. No object is worth more than 25 GP, and all of them together no more than 500 GP. Whatever should be worth more looks real, but up close it turns out to be paste or something else without value. Painted energy, such as fire, fades at once and harms nobody."}).takes(CastingTenMinutes),
	"rope-of-climbing": wonder("Command the rope", StorySpell{Open: true, Once: true, Asks: ropeGoes, Check: ropeReach,
		Effect: "The rope is 60 feet long and holds up to 3,000 pounds. Its far end moves 10 feet at once, and 10 feet more at the start of each of the user's later turns until it is there. It can fasten itself to an object or let go of it. Knotted, it is 50 feet long and gives Advantage on ability checks to climb it. It has AC 20 and 20 Hit Points, regains 1 Hit Point every 5 minutes, and is destroyed at 0."},
		toldUse{ID: "power-command", Label: "Give the rope another command (Magic action)", Asks: ropeGoes, Check: ropeReach, Takes: ActionMagic},
		toldUse{ID: "power-coil", Label: "Have the rope coil itself (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The rope lets go and coils itself, ready to be carried."}),
	"sovereign-glue": wonder("Gluing", StorySpell{Asks: "The two objects that you glue together, and where", Check: "Are both within the user's reach, and does 1 ounce cover the place, which is at most 1 square foot?",
		Effect: "The glue sets in 1 minute. After that nothing parts the two but Universal Solvent, Oil of Etherealness or a Wish."}).utilized(),
	"universal-solvent": wonder("Dissolving", StorySpell{Asks: "Where you pour it", Check: reachable + ", and is it at most 1 square foot?",
		Effect: "It dissolves 1 square foot of glue at once, even Sovereign Glue."}).utilized(),

	immovableRod: wonder("Fixing the rod", StorySpell{Open: true, Here: true, Asks: "Where you fix the rod, and what for", Check: "Can the user hold the rod there?",
		Effect: "The rod stays exactly where it is, even in the air, until somebody takes a Utilize action to press its button again. It holds up to 8,000 pounds; more than that makes it fall. A creature that takes a Utilize action and succeeds on a DC 30 Strength (Athletics) check moves it up to 10 feet."},
		toldUse{ID: "power-release", Label: "Press the button again (Utilize action)", Quiet: true, Takes: ActionUtilize, Ends: true, Does: "The rod is free, and in the user's hand."}).utilized(),
	rodOfSecurity: wonder("Paradise", StorySpell{Open: true, Follows: true, Departs: true, Asks: "Who comes with you, and what your paradise looks like", Check: "Does the user see each of them, are they all willing, and are they at most 200 creatures with the user?",
		Tells:  "How many days they can stay: 200 divided by the number of creatures, rounded down",
		Effect: "The user and the others are at once in a paradise that lies outside the planes. It has whatever food and water they need, and nothing there can hurt them. For each hour there, a visitor regains Hit Points as if they had spent 1 Hit Point Die, and nobody grows older. Nothing takes anybody there or away but the rod. When the time is over or the user takes a Magic action to end it, all of them are back where they were, or in the nearest unoccupied space."},
		toldUse{ID: "power-return", Label: "Go back (Magic action, or because the time is over)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "Everybody is back where they were."}),

	bagOfBeans: wonder("Plant a bean", StorySpell{Asks: "Where you plant the bean", Check: "Is it dirt or sand, and does the user water the bean?", Effect: "The bean is gone. The storyteller plays what came of it."}).takes(CastingMinute).rolling(100, beans...),
	ironFlask: wonder("Trapping", StorySpell{Open: true, Follows: true, Saves: "wisdom", Resisted: "It isn't trapped.", Eased: "Has the flask trapped that creature before?", Asks: "The creature that you trap",
		Check:  "Does the user see it within 60 feet, does it come from another plane than this one, and is the flask empty?",
		Effect: "The creature is in the flask until somebody lets it out. In there it doesn't age and needs no air, food or drink. Identify shows that there is a creature in the flask, but not which."},
		toldUse{ID: "power-release", Label: "Take out the stopper and let the creature go (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The creature comes out and obeys the user's commands for 1 hour, in whatever language they are. Without commands, or with one that would likely kill or jail it, it only defends itself. After that hour it does as its nature tells it."}),
	mirrorWakes: wonder("Wake the mirror", StorySpell{Open: true, Here: true, Asks: "Where the mirror hangs", Check: mirrorAt,
		Effect: "Any creature but the user that sees itself in the mirror within 30 feet can be trapped in one of its twelve cells. The mirror has AC 11 and 10 Hit Points, and lets everybody out when it breaks."},
		toldUse{ID: "power-sleep", Label: "Let the mirror sleep (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The mirror traps nobody any more. Whoever is in it stays there."}),
	mirrorTraps: wonder("A creature sees itself", StorySpell{Needs: mirrorWakes, Saves: "charisma", Resisted: "It isn't trapped.", Eased: "Does that creature know what the mirror does?", Asks: "The creature that sees itself in the mirror",
		Check:  "Is it within 30 feet of the mirror, and is it a creature other than a Construct, which always resists?",
		Effect: "The creature is trapped with all it wears and carries, in a cell of endless fog where it doesn't age and needs no food, drink or sleep. It gets out only with magic that travels between planes, or when somebody lets it out. If the twelve cells were full, one other prisoner at random is free."}).free(),
	"mirror-talk": wonder("Talk to a prisoner", StorySpell{Asks: "The creature or the number of its cell, and what you say", Check: "Is the user within 5 feet of the mirror, and does the mirror hold that creature?",
		Tells: "What the creature says", Effect: "The prisoner appears in the mirror, and the two can talk."}),
	"mirror-free": wonder("Free a prisoner", StorySpell{Asks: "The creature that you let out", Check: "Is the user within 5 feet of the mirror, and does the mirror hold that creature?",
		Effect: "The creature appears with its belongings in the nearest unoccupied space, facing away from the mirror."}),
	deckOfThirteen:  wonder("Draw a card", drawing).rolling(100, smallDeckCards...),
	deckOfTwentyTwo: wonder("Draw a card", drawing).rolling(100, fullDeckCards...),
	sphereControl: wonder("Take control of the sphere", StorySpell{Seconds: 6, Once: true, Asks: "Where the sphere is", Check: "Is the user within 60 feet of it?",
		Effect: "The user controls the sphere until the start of their next turn, and whoever controlled it before no longer does. The sphere, 2 feet across, destroys all matter that it swallows, but for most Artifacts. Whatever it only touches takes 8d10 Force damage, and a creature at 0 Hit Points from it is gone but for its belongings."},
		toldUse{ID: "power-glide", Label: "With a Talisman of the Sphere, move the sphere (Magic action): 10 feet, and 10 feet for each point of your Intelligence modifier, not only in a straight line", Asks: "Where the sphere goes", Takes: ActionMagic, Tells: sphereTouches},
		toldUse{ID: "power-move", Label: "Move the sphere (Bonus Action): 5 feet for each point of your Intelligence modifier, at least 5 feet", Asks: "Where the sphere goes", Takes: EndsWithBonus, Tells: sphereTouches}),

	"eversmoking-bottle": wonder("Open the bottle", StorySpell{Open: true, Here: true, Asks: "Where you open it", Check: "Is there air for the smoke to spread in?",
		Effect: "Thick smoke fills a 60-foot Emanation around the bottle, which is Heavily Obscured. For each minute that the bottle stays open it grows by 10 feet, up to 120 feet."},
		toldUse{ID: "power-close", Label: "Close the bottle (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The cloud grows no more. It hangs in place and is gone after 10 minutes, or after 1 minute in a strong wind."}),
	horseshoesOfSpeed:   shoes("the creature's Speed is 30 feet higher"),
	horseshoesOfAZephyr: shoes("the creature moves normally while it floats 4 inches above a surface, so it can cross or stand above water, lava or anything else that is not solid; it leaves no tracks, ignores Difficult Terrain, and can travel for up to 12 hours a day without gaining Exhaustion from it"),
	"folding-boat": wonder("Unfold the boat", StorySpell{Open: true, Here: true, Asks: "Whether it becomes a Rowboat or a Keelboat, and where", Check: "Is there room for that vessel?",
		Effect: "The box unfolds into the vessel, with the weight and the statistics of an ordinary one. What was in the box is in the boat. If the vessel drops to 0 Hit Points, the Folding Boat is destroyed."},
		toldUse{ID: "power-fold", Label: "Fold it into a box again (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "With nobody aboard, it folds into a box 12 inches long. What fits in the box is in it, and the rest stays outside."}),
	"instant-fortress": wonder("Grow the fortress", StorySpell{Open: true, Here: true, Asks: "Where the tower grows", Check: "Is there ground for a tower 20 feet square and 30 feet high?",
		Effect: "A tower of adamantine stands there, 20 feet square and 30 feet high, with arrow slits on every side, two floors, a ladder or stairs up to a trapdoor in the roof with its battlement, and one door that faces the user. Creatures there are pushed out unharmed, and so are loose objects. The door opens and shuts at the user's command as a Bonus Action, and neither Knock nor anything like it opens it. The roof, the door and each wall have AC 20, 100 Hit Points, Immunity to Bludgeoning, Piercing and Slashing damage but from siege equipment, and Resistance to all other damage. Only a Wish repairs it, and then all of it."},
		toldUse{ID: "power-door", Label: "Open or shut the door (Bonus Action)", Quiet: true, Takes: EndsWithBonus, Does: "The door obeys."},
		toldUse{ID: "power-shrink", Label: "Shrink the fortress (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "Once nobody is inside, the tower shrinks into a cube 1 inch across."}),
	"apparatus-of-the-crab": wonder("Move the levers", StorySpell{Open: true, Once: true, Here: true, Asks: crabMoves, Check: "Is the user inside the barrel? Its hidden catch takes a DC 20 Intelligence (Investigation) check to find.",
		Effect: "With its legs out, the barrel is a giant lobster of iron, a Large object with AC 20, 200 Hit Points, a Speed and a Swim Speed of 30 feet, and Immunity to Poison and Psychic damage. It holds two creatures and air for 10 hours, divided by how many breathe it. It floats, and dives to 900 feet; deeper than that it takes 2d6 Bludgeoning damage a minute. The levers, up or down: 1 legs out or in; 2 front shutter open or closed; 3 side shutters open or closed; 4 claws out or in; 5 each claw strikes at +8 for 2d6 Bludgeoning damage, or seizes (Grappled, escape DC 15); 6 forward or backward; 7 a quarter turn left or right; 8 light, 30 feet bright and 30 feet dim, on or off; 9 dive or rise up to 20 feet; 10 rear hatch open or sealed."},
		toldUse{ID: "power-levers", Label: "Move one or two levers again (Utilize action)", Asks: crabMoves, Takes: ActionUtilize},
		toldUse{ID: "power-leave", Label: "Get out (no action)", Quiet: true, Ends: true, Does: "The user climbs out through the rear hatch."}).utilized(),
	"bag-of-devouring": wonder("Reach into the bag", StorySpell{Asks: "What you put in it, or what you reach for", Check: "Does it fit in the bag?",
		Tells:  "What happens. Animal or vegetable matter that is all in the bag is devoured. For a creature that reaches in, roll 1d100: on 1–50 it is pulled inside, takes a DC 15 Strength (Athletics) check to get out (DC 20 for somebody who pulls), and is devoured if it starts a turn there. The bag holds 1 cubic foot of other things, and once a day spits them out on another plane",
		Effect: "The bag looks like a Bag of Holding, and is the mouth of a gigantic creature. If it is pierced or torn it is destroyed, and what is in it is on the Astral Plane."}).utilized(),
	"deck-of-illusions": wonder("Draw a card", StorySpell{Open: true, Many: true, Illusion: true, Asks: "Where you throw the card", Check: "Is that place on the ground within 30 feet?",
		Effect: "The illusion of that creature stands over the card. It looks and behaves like a real one, and can do no harm. Anything passes through it, so touching it shows what it is. A creature that takes a Study action finds out with a DC 15 Intelligence (Investigation) check. It lasts until it is dispelled or the card is moved, and the card is blank then."},
		toldUse{ID: "power-illusion", Label: "Move an illusion within 30 feet of its card (Magic action)", Asks: "Where the illusion goes, and what it does", Check: "Does the user see it within 120 feet?", Takes: ActionMagic},
		toldUse{ID: "power-card", Label: "Take the card away (no action)", Quiet: true, Ends: true, Does: "The illusion is gone, and the card is blank."}).rolling(100, illusions...),
	"dust-of-dryness": wonder("Dry up water", StorySpell{Open: true, Many: true, Follows: true, Asks: "The water that you dry up", Check: "Is it within the user's reach, and is it water?",
		Effect: "Up to a 15-foot Cube of water becomes a pellet the size of a marble, which lies where the user sprinkled the dust and weighs next to nothing."},
		toldUse{ID: "power-smash", Label: "Smash the pellet on something hard (Utilize action)", Quiet: true, Takes: ActionUtilize, Ends: true, Does: "All the water that the dust soaked up is there again, and the pellet is gone."}).utilized(),
	"decanter-of-endless-water": wonder("Pour water", StorySpell{Asks: "Splash (1 gallon), fountain (5 gallons) or geyser (30 gallons), fresh or salt water, and what it is for", Check: "For a geyser: is what it aims at in a Line 30 feet long and 1 foot wide, and does an object to knock over weigh at most 200 pounds, with nobody wearing or carrying it?",
		Effect: "The water pours out until the start of the user's next turn."}),
}

// drawing is what drawing one card from a Mysterious Deck asks and does.
var drawing = StorySpell{Asks: "How many cards you mean to draw in all, and which one this is", Check: "Is it no more than 1 hour since the last card, and within the number that the user named first?",
	Effect: "The card's magic works at once. A drawn card is back in the deck afterwards, but for the Fool and the Jester: if one of those comes up again, draw another. If the user doesn't draw all the cards they named, the rest fly from the deck and work all at once."}

func rows(most []int, texts ...string) []toldRow {
	out := make([]toldRow, len(texts))
	for i, text := range texts {
		out[i] = toldRow{most[i], text}
	}
	return out
}

var beans = rows([]int{1, 10, 20, 30, 40, 50, 60, 70, 80, 90, 95, 100},
	"5d4 toadstools. Whoever eats one rolls a die. Odd: a DC 15 Constitution saving throw, or 5d6 Poison damage and Poisoned for 1 hour. Even: 5d6 Temporary Hit Points for 1 hour.",
	"A geyser of water, beer, mayonnaise, tea, vinegar, wine or oil spouts 30 feet high for 1d4 minutes.",
	"A Treant. Roll a die: odd, it is Chaotic Evil; even, Chaotic Good.",
	"A stone statue of the user rises, alive but unable to move, and threatens them. It tells everybody who comes near that the user is a villain, and where to find them on this plane. After 24 hours it is only stone.",
	"A campfire with green flames, which burns for 24 hours or until somebody puts it out.",
	"Three Shrieker Fungi.",
	"1d4 + 4 bright-pink toads. A toad that somebody touches turns into a Large or smaller monster that acts by its nature, and is gone in pink smoke after 1 minute.",
	"A hungry Bulette burrows up and attacks.",
	"A fruit tree with 1d10 + 20 fruit, of which 1d8 work as random potions. The tree is gone after 1 hour; picked fruit keeps its magic for 30 days.",
	"A nest of 1d4 + 3 rainbow eggs. Whoever eats one makes a DC 20 Constitution saving throw. Success: their lowest ability score rises by 1 for good. Failure: 10d6 Force damage.",
	"A pyramid 60 feet square bursts out of the ground. In its burial chamber lies a Mummy, a Mummy Lord or another Undead, with treasure in its sarcophagus.",
	"A giant beanstalk grows as high as the storyteller likes, and leads wherever they like: to a great view, a cloud giant's castle or another plane.")

var illusions = rows([]int{3, 6, 9, 12, 15, 18, 21, 24, 27, 30, 33, 36, 39, 42, 45, 48, 51, 54, 57, 60, 63, 66, 69, 72, 75, 78, 81, 84, 87, 90, 93, 96, 100},
	"an Adult Red Dragon.", "an Archmage.", "an Assassin.", "a Bandit Captain.", "a Basilisk.", "a Berserker.", "a Bugbear Warrior.", "a Cloud Giant.", "a Druid.", "an Erinyes.", "an Ettin.", "a Fire Giant.", "a Frost Giant.",
	"a Gnoll Warrior.", "a Goblin Warrior.", "a Guardian Naga.", "a Hill Giant.", "a Hobgoblin Warrior.", "an Incubus.", "an Iron Golem.", "a Knight.", "a Kobold Warrior.", "a Lich.", "a Medusa.", "a Night Hag.", "an Ogre.", "an Oni.",
	"a Priest.", "a Succubus.", "a Troll.", "a Veteran Warrior.", "a Wyvern.", "whoever drew the card.")

// The cards of a Mysterious Deck.
const (
	cardBalance = "Balance. The user can raise one ability score by 2, to at most 22, if they lower another one that is above 5 by 2."
	cardComet   = "Comet. In their next fight against Hostile creatures the user can choose one of them as they roll Initiative. If the user brings it to 0 Hit Points in that fight, they have Advantage on Death Saving Throws for 1 year."
	cardDonjon  = "Donjon. The user disappears, with all they carry but Artifacts, into a sphere outside the planes, where time stands still for them until somebody finds and frees them. No Divination magic finds them, but a Wish shows where they are. They draw no more cards."
	cardEuryale = "Euryale. The user is cursed with −2 to saving throws. Only a god or the Fates card ends it."
	cardFates   = "Fates. Once before they die, the user can undo one event as if it had never happened."
	cardFlames  = "Flames. A powerful devil becomes the user's enemy, torments them and wants to kill them in the end, until one of the two is dead."
	cardFool    = "Fool. The user has Disadvantage on D20 Tests for 72 hours, and draws another card, which doesn't count as one of those they named."
	cardGem     = "Gem. Twenty-five pieces of jewelry worth 2,000 GP each, or fifty gems worth 1,000 GP each, lie at the user's feet."
	cardJester  = "Jester. The user has Advantage on D20 Tests for 72 hours, or can draw two cards more than they named."
	cardKey     = "Key. The user has a magic weapon of the storyteller's choice, Rare or better, that they are proficient with."
	cardKnight  = "Knight. A Knight of the user's alignment appears within 30 feet and serves them loyally until death."
	cardMoon    = "Moon. The user can cast Wish 1d3 times."
	cardPuzzle  = "Puzzle. The user's Intelligence or Wisdom drops by 1d4 + 1 for good, to no less than 1. They can draw one card more than they named."
	cardRogue   = "Rogue. Somebody of the storyteller's choice becomes Hostile to the user, who doesn't know who it is. Only a Wish or a god ends that."
	cardRuin    = "Ruin. The user loses all wealth but their magic items: what they carry, and businesses, buildings and land too."
	cardSage    = "Sage. Once within a year, the user can ask one question in meditation and learns the true answer."
	cardSkull   = "Skull. An Avatar of Death appears next to the user and fights only them, until it or the user is dead: AC 20, half the user's Hit Point maximum, Speed and Fly Speed 60 feet, and scythe blows that always hit for 1d8 + 3 Slashing and 1d8 Necrotic damage. An ally who hurts it faces one of their own. Whoever it kills can't be brought back to life."
	cardStar    = "Star. One of the user's ability scores rises by 2, to at most 24."
	cardSun     = "Sun. The user has a magic item of the storyteller's choice, and gains 10 Temporary Hit Points each dawn until they die."
	cardTalons  = "Talons. Every magic item that the user wears or carries falls to dust. Artifacts vanish instead."
	cardThrone  = "Throne. The user gains proficiency and Expertise in History, Insight, Intimidation or Persuasion, and owns a small keep somewhere, which monsters hold for now."
	cardVoid    = "Void. The user's soul is in an object somewhere, with powerful guards, and their body lies still, without needs. A Wish shows where the object is, but doesn't bring the soul back. They draw no more cards."
)

var (
	smallDeckCards = rows([]int{8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 100},
		cardEuryale, cardFlames, cardJester, cardKey, cardKnight, cardMoon, cardRogue, cardRuin, cardSkull, cardStar, cardSun, cardThrone, cardVoid)
	fullDeckCards = rows([]int{5, 10, 14, 18, 23, 27, 31, 36, 41, 46, 51, 56, 60, 64, 68, 73, 77, 82, 87, 91, 96, 100},
		cardBalance, cardComet, cardDonjon, cardEuryale, cardFates, cardFlames, cardFool, cardGem, cardJester, cardKey, cardKnight, cardMoon, cardPuzzle, cardRogue, cardRuin, cardSage, cardSkull, cardStar, cardSun, cardTalons, cardThrone, cardVoid)
)
