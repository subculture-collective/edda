package srd521

import (
	"fmt"
	"slices"
	"strconv"
)

// Story spells change the world around the character instead of anyone's Hit
// Points or rolls: a servant, a passage through a wall, a hut for the night.
// Edda pays their cost, keeps their time and tells the storyteller what they
// do. The storyteller plays what comes of them.
const (
	FloatingDiskSpell      = "floating-disk"
	UnseenServantSpell     = "unseen-servant"
	PhantomSteedSpell      = "phantom-steed"
	TinyHutSpell           = "tiny-hut"
	MagnificentMansion     = "magnificent-mansion"
	DemiplaneSpell         = "demiplane"
	RopeTrickSpell         = "rope-trick"
	ArcaneLockSpell        = "arcane-lock"
	StoneShapeSpell        = "stone-shape"
	FabricateSpell         = "fabricate"
	PasswallSpell          = "passwall"
	MirageArcaneSpell      = "mirage-arcane"
	ControlWeatherSpell    = "control-weather"
	SequesterSpell         = "sequester"
	SecretChestSpell       = "secret-chest"
	CreationSpell          = "creation"
	MoveEarthSpell         = "move-earth"
	CreateDestroyWater     = "create-or-destroy-water"
	AwakenSpell            = "awaken"
	FindThePathSpell       = "find-the-path"
	ArcaneLockDustMinGP    = 25
	SequesterDustMinGP     = 5000
	MansionDoorMinGP       = 15
	AwakenAgateMinGP       = 1000
	FindPathToolsMinGP     = 100
	SecretChestMinGP       = 5000
	SecretChestReplicaGP   = 50
	SecretChestSafeDays    = 60
	secretChestDailyChance = 5
	GoldDustID             = "gold-dust"
	GemDustID              = "gem-dust"
	MiniatureDoorID        = "miniature-door"
	AgateID                = "agate"
	DivinationToolsID      = "divination-tools"
	RareChestID            = "rare-chest"
	ChestReplicaID         = "miniature-chest"
	// CastingEightHours is Awaken's casting time.
	CastingEightHours = "eight-hours"
)

// Later uses of a live story spell. None spends a slot.
const (
	// StoryEnd dismisses a spell with a time span (SRD 5.2.1 p. 106).
	StoryEnd = "end-magic"
	// StoryCommand is the Bonus Action that commands an Unseen Servant.
	StoryCommand = "command-servant"
	// StoryWeather and StoryArea change what Control Weather and Move Earth do
	// once their last change is complete.
	StoryWeather = "change-weather"
	StoryArea    = "new-area"
	// StoryRecall and StoryHide move a Secret Chest between the planes.
	StoryRecall = "recall-chest"
	StoryHide   = "hide-chest"
	// StoryFold folds up the cloth of a Well of Many Worlds, which closes its portal.
	StoryFold = "fold-cloth"
)

const (
	storyHour = 3600
	storyDay  = 24 * storyHour
)

// StorySpell is one story spell's contract.
type StorySpell struct {
	CohortSpell
	// Seconds is how long the effect lasts without concentration, or 0 for an
	// instantaneous spell and one that lasts until dispelled.
	Seconds int
	// Dispelled marks a spell that lasts until something dispels it.
	Dispelled bool
	// Open marks what stays until somebody closes it: the portal of a Well of Many Worlds.
	Open bool
	// Effect is what the spell does. It calls the character "the caster", for
	// the player and the storyteller alike.
	Effect string
	// Asks names what the player has to say about the casting, and Check the
	// question that decides whether it can be done. Tells names what the
	// storyteller answers besides.
	Asks, Check, Tells string
	// Room marks Demiplane's choice between a new room and an earlier one.
	Room bool
	// Here ends the spell when the caster goes to another location.
	Here bool
	// Once ends the caster's earlier casting of the spell.
	Once bool
	// Ward marks a spell that waits where it was cast (place_wards.go), and Renews
	// one that lasts until dispelled once it is cast there on enough days in a row.
	Ward, Renews bool
	// Ground marks a ward that works on whoever is there (holy_ground.go).
	Ground bool
	// Wall marks a spell that shuts creatures in or off (wall_spells.go), and Barrier
	// one that stops only some creatures or spells (barrier_spells.go).
	Wall, Barrier bool
	// Lift marks a spell that holds a creature or an object by magic (lift_spells.go).
	Lift bool
	// Stays marks an instantaneous spell whose product Edda keeps track of (clone.go).
	Stays bool
	// Shape marks a spell that gives creatures other shapes (shape_spells.go).
	Shape bool
	// Serves marks a spell that gives its caster a servant (service_spells.go).
	Serves bool
	// Told marks an older spell that the storyteller plays (told_spells.go).
	Told bool
	// Illusion marks one that creatures can take for real, and Message one that carries
	// up to MessageWords words.
	Illusion, Message bool
	// Fails is what a casting does when the storyteller's answer is no, for a spell whose
	// caster finds that out only by casting it.
	Fails string
	// Saves is the ability with which the creature that the casting is about saves, and
	// Resisted what a success means. Then nothing else happens.
	Saves, Resisted string
	// Needs is a spell of the same caster that this one works through and ends with.
	Needs string
	// Follows says that it stays with the caster wherever they go, and Kept that it ends once
	// the item that did it is put away.
	Follows, Kept bool
	// Departs says that it takes the caster out of the fight that they are in.
	Departs bool
	// Many says that an item can do it again while it still lasts from the last time.
	Many bool
	// Eased asks whether the creature that makes the saving throw has Advantage on it.
	Eased string
	// Breaks is the number that the storyteller says a check must reach, and Check the die
	// roll that Edda makes against it (told_items.go).
	Breaks string
}

// storySpells are the spells that change the scene, the travel spells, those that
// take the caster out of the world, Dream, the wards on places, the walls, the barriers,
// the spells that the caster directs, the ones that lift, Contingency, Clone, the
// ones that give other shapes, those that give a servant, Wind Walk, Magic Jar and Astral
// Projection.
var storySpells = slices.Concat(sceneSpells, travelSpells, etherealSpells, dreamSpells, placeWardSpells, holyGroundSpells, wallSpells, barrierSpells, directedSpells, liftSpells, contingencySpells, cloneSpells, shapeSpells, serviceSpells, cloudSpells, jarSpells, astralSpells)

var sceneSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: FloatingDiskSpell, Label: "Floating Disk", Level: 1, Casting: CastingAction, Ritual: true, RangeFeet: 30, Somatic: true, MaterialText: "a drop of mercury"}, Seconds: storyHour,
		Effect: "A disk of force, 3 feet across, floats 3 feet above the ground and carries up to 500 pounds. It follows the caster and stays within 20 feet, over uneven ground, stairs and slopes, but not across a drop or rise of 10 feet or more. The spell ends if the disk carries more, or if the caster is more than 100 feet from it. What it carried then falls to the ground."},
	{CohortSpell: CohortSpell{ID: UnseenServantSpell, Label: "Unseen Servant", Level: 1, Casting: CastingAction, Ritual: true, RangeFeet: 60, Somatic: true, MaterialText: "a bit of string and of wood"}, Seconds: storyHour,
		Effect: "An Invisible, mindless force of Medium size does simple tasks that the caster commands: fetching, cleaning, mending, folding clothes, lighting fires, serving food, pouring drinks. It moves up to 15 feet for each command, has a Strength of 2 and can't attack. The spell ends if the servant (AC 10, 1 Hit Point) is destroyed, or if a task would take it more than 60 feet from the caster."},
	{CohortSpell: CohortSpell{ID: PhantomSteedSpell, Label: "Phantom Steed", Level: 3, Casting: CastingMinute, Ritual: true, RangeFeet: 30, Somatic: true}, Seconds: storyHour,
		Effect: "A Large, half-real horse with saddle, bit and bridle carries the caster or a creature the caster chooses. It is a Riding Horse with a Speed of 100 feet, and it travels 13 miles in an hour. Its gear vanishes when it is carried more than 10 feet away. The spell ends if the steed takes any damage. When the spell ends, the steed fades, and the rider has 1 minute to dismount."},
	{CohortSpell: CohortSpell{ID: TinyHutSpell, Label: "Tiny Hut", Level: 3, Casting: CastingMinute, Ritual: true, Somatic: true, MaterialText: "a crystal bead"}, Seconds: 8 * storyHour, Here: true, Once: true,
		Effect: "A dome reaches 10 feet from the caster and stays where it was cast. It fails if it can't hold every creature in that area. The creatures and objects inside when it was cast pass through it freely. It keeps out all others, and spells of level 3 or lower. Inside it is comfortable and dry in any weather, with Dim Light or Darkness as the caster likes. Nobody can see in, but those inside can see out. The spell ends if the caster leaves the dome or casts it again."},
	{CohortSpell: CohortSpell{ID: MagnificentMansion, Label: "Magnificent Mansion", Level: 7, Casting: CastingMinute, RangeFeet: 300, Somatic: true, MaterialText: "a miniature door worth 15+ GP", Costly: true}, Seconds: storyDay,
		Effect: "A shimmering door, 5 feet wide and 10 feet tall, leads to a furnished dwelling outside this world, with as many as fifty 10-foot Cubes of rooms, laid out as the caster likes. Only the caster and the creatures named at the casting can enter. The caster opens or closes the door from within 30 feet, and nobody can find it while it is closed. Inside there is food for a banquet of 100 people, and 100 servants who obey the caster, can't be harmed, can't harm anyone and can't leave. What the spell made turns to smoke outside. When the spell ends, everyone and everything else inside is put out beside the door."},
	{CohortSpell: CohortSpell{ID: DemiplaneSpell, Label: "Demiplane", Level: 8, Casting: CastingAction, RangeFeet: 60, Somatic: true, NoVerbal: true}, Seconds: storyHour, Room: true,
		Asks: "The surface the door is on, and for a new room whether it is wood or stone", Check: "Is there a flat, solid surface within 60 feet that you can see and that has space for a Medium door?",
		Effect: "A shadowy door that can be opened and closed leads to an empty room, 30 feet long, wide and high, of wood or stone. When the spell ends, the door vanishes and what is in the room stays there. A creature inside can choose to be thrown out through the door as it vanishes, and lands Prone beside it. A later casting can open the same room again."},
	{CohortSpell: CohortSpell{ID: RopeTrickSpell, Label: "Rope Trick", Level: 2, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a segment of rope"}, Seconds: storyHour,
		Effect: "One end of a rope the caster touches rises until the rope hangs straight down or its end reaches a ceiling. At the top an Invisible opening, 3 feet by 5 feet, leads to a space outside this world that holds up to eight creatures of Medium size or smaller. They climb the rope to reach it, and can pull the rope in after them. No attack, spell or other effect passes in or out, but those inside see out through the opening. Everything inside drops out when the spell ends."},
	{CohortSpell: CohortSpell{ID: ArcaneLockSpell, Label: "Arcane Lock", Level: 2, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "gold dust worth 25+ GP, consumed", Costly: true}, Dispelled: true,
		Asks: "The door, window, gate, container or hatch you lock, who else can open it, and a password if you set one", Check: "Is that a door, window, gate, container or hatch, closed and within your reach?",
		Effect: "The lock can't be opened by any means that isn't magic. The caster and the creatures named at the casting open and close it freely. A password, if the caster set one, unlocks it for 1 minute when somebody says it within 5 feet."},
	{CohortSpell: CohortSpell{ID: StoneShapeSpell, Label: "Stone Shape", Level: 4, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "soft clay"},
		Asks: "The stone you touch, and the shape you give it", Check: "Is that stone within your reach, and is it an object of Medium size or smaller, or a section no more than 5 feet long, wide and deep? The new shape can have up to two hinges and a latch, but no finer mechanism.",
		Effect: "The caster forms a stone object of Medium size or smaller, or a section of stone up to 5 feet long, wide and deep, into another shape for good: a weapon, a statue, a coffer, a passage through a wall, a door sealed shut."},
	{CohortSpell: CohortSpell{ID: FabricateSpell, Label: "Fabricate", Level: 4, Casting: CastingTenMinutes, RangeFeet: 120, Somatic: true},
		Asks: "The raw materials, and what you make of them", Check: "Can you see enough of that material within 120 feet, and is the product made of nothing else? It can be Large at most (a 10-foot Cube), or Medium (a 5-foot Cube) if it is metal, stone or another mineral. It can't be a creature or a magic item. Weapons, armor and other things that take a high degree of skill need proficiency with the Artisan's Tools for them.",
		Effect: "The caster turns raw materials into something made of them, for good: a bridge from trees, a rope from hemp, clothes from flax or wool. It is as good as its materials."},
	{CohortSpell: CohortSpell{ID: PasswallSpell, Label: "Passwall", Level: 5, Casting: CastingAction, RangeFeet: 30, Somatic: true, MaterialText: "a pinch of sesame seeds"}, Seconds: storyHour,
		Asks: "The wall, ceiling or floor you open, and how large the opening is", Check: "Can you see a point on that surface within 30 feet, is it wood, plaster or stone, and is the opening at most 5 feet wide, 8 feet tall and 20 feet deep?",
		Effect: "A passage opens through wood, plaster or stone, up to 5 feet wide, 8 feet tall and 20 feet deep. It doesn't weaken the structure around it. When it closes, everyone and everything still in it is put out safely beside the surface."},
	{CohortSpell: CohortSpell{ID: MirageArcaneSpell, Label: "Mirage Arcane", Level: 7, Casting: CastingTenMinutes, RangeFeet: 5280, Somatic: true}, Seconds: 10 * storyDay,
		Asks: "The terrain, up to 1 mile square, and what you make it seem to be", Check: "Can you see that terrain, and does the illusion leave the creatures there as they are? It can change terrain and structures and add structures, but it can't disguise, hide or add creatures.",
		Effect: "Terrain up to 1 mile square looks, sounds, smells and feels like other terrain, and its structures can look different or new ones appear. The illusion can make clear ground Difficult Terrain, or the reverse, or block the way. A piece of it that is taken out of the area disappears. A creature with Truesight sees the true terrain, but still feels and hears the illusion."},
	{CohortSpell: CohortSpell{ID: ControlWeatherSpell, Label: "Control Weather", Level: 8, Casting: CastingTenMinutes, Concentration: 8 * storyHour, Somatic: true, MaterialText: "burning incense"},
		Asks: "What you change: the precipitation, the temperature, the wind", Check: "Are you outdoors, unless a Wish casts this, and does each of them change by no more than one stage from the weather now? The wind can also change direction.", Tells: "The weather once the change is complete",
		Effect: "The caster changes the weather within 5 miles. Precipitation: clear; light clouds; overcast or ground fog; rain, hail or snow; torrential rain, driving hail or a blizzard. Temperature: heat wave; hot; warm; cool; cold; freezing. Wind: calm; moderate; strong; gale; storm. Each can move one stage at a time. The spell ends early if the caster goes indoors. When it ends, the weather slowly returns to normal."},
	{CohortSpell: CohortSpell{ID: SequesterSpell, Label: "Sequester", Level: 7, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "gem dust worth 5,000+ GP, consumed", Costly: true}, Dispelled: true,
		Asks: "The object or willing creature you touch, and what ends the spell early if you want that", Check: "Is it within your reach, and willing if it is a creature? What ends the spell has to happen, or be visible, within 1 mile of it.",
		Effect: "An object or a willing creature is Invisible, and no Divination spell or other magic can target, detect or view it. A creature is also Unconscious, doesn't age, and needs no food, water or air. The spell ends if the target takes any damage, or when what the caster named at the casting happens."},
	{CohortSpell: CohortSpell{ID: SecretChestSpell, Label: "Secret Chest", Level: 4, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a chest worth 5,000+ GP and a Tiny replica of it worth 50+ GP", Costly: true}, Dispelled: true, Once: true,
		Asks: "What you put in the chest", Check: "Is all of it nonliving and within your reach, and does it fit in 12 cubic feet (3 by 2 by 2 feet)?",
		Effect: "The chest and what is in it go to the Ethereal Plane. The caster can call it back beside them by touching the replica, and send it away again. After 60 days there is a growing chance each day that the spell ends. It also ends if the replica is destroyed or the caster casts it again. If the chest is on the Ethereal Plane then, it stays there."},
	{CohortSpell: CohortSpell{ID: CreationSpell, Label: "Creation", Level: 5, Casting: CastingMinute, RangeFeet: 30, Somatic: true, MaterialText: "a paintbrush"},
		Asks: "The object you create", Check: "Have you seen a thing of that form and material, and does it fit in %s? It is an object, not a creature, and has no magic.",
		Effect: "The caster makes an object of shadow material that fits in %s. It lasts as long as its material allows. A spell that uses it as a Material component fails."},
	{CohortSpell: CohortSpell{ID: MoveEarthSpell, Label: "Move Earth", Level: 6, Casting: CastingAction, Concentration: 2 * storyHour, RangeFeet: 120, Somatic: true, MaterialText: "a miniature shovel"},
		Asks: "The area, and how you reshape it", Check: "Is that area within 120 feet, no more than 40 feet on a side, and of dirt, sand or clay, not natural stone or stonework? No part can rise, sink or reach by more than half the area's longest side.",
		Effect: "The caster reshapes dirt, sand or clay in an area up to 40 feet on a side: higher or lower ground, a trench, a wall, a pillar, each up to half the area's longest side. It happens slowly, so it can't usually trap or hurt anyone. Rocks, plants and buildings move with the ground, and a building that becomes unstable might collapse."},
	{CohortSpell: CohortSpell{ID: CreateDestroyWater, Label: "Create or Destroy Water", Level: 1, Casting: CastingAction, RangeFeet: 30, Somatic: true, MaterialText: "a mix of water and sand"},
		Asks: "The water, fog or container, or the place where it rains", Check: "Is that within 30 feet, and if the water is in a container or goes into one, is the container open?",
		Effect: "The caster creates or destroys water."},
	{CohortSpell: CohortSpell{ID: AwakenSpell, Label: "Awaken", Level: 5, Casting: CastingEightHours, RangeFeet: 5, Somatic: true, MaterialText: "an agate worth 1,000+ GP, consumed", Costly: true}, Seconds: 30 * storyDay,
		Asks: "The Beast or plant you touch, and the language you teach it", Check: "Is it within your reach, and is it a Beast or Plant creature with an Intelligence of 3 or less, or a natural plant that isn't a creature? Do you know the language?", Tells: "What it is like now that it can think and speak, and for a natural plant which stat block it has, such as Awakened Shrub or Awakened Tree",
		Effect: "A Beast or plant has an Intelligence of 10 for good, and speaks one language the caster knows. A natural plant is now a Plant creature that can move its limbs and has senses like a human's. It is Charmed by the caster for 30 days, or until the caster or their allies damage it. Then it chooses its own attitude toward the caster."},
	{CohortSpell: CohortSpell{ID: FindThePathSpell, Label: "Find the Path", Level: 6, Casting: CastingMinute, Concentration: storyDay, Somatic: true, MaterialText: "divination tools worth 100+ GP", Costly: true},
		Asks: "The location you name", Check: "Are you familiar with that location, is it on the plane you are on, does it stay in one place, and is it one specific place?", Tells: "How far away it is, in what direction, and where the most direct route goes first",
		Effect: "The caster senses the most direct physical route to one location. While they are on the same plane, they know how far away it is and in what direction, and at every choice of paths they know which is the most direct. The spell doesn't show what dangers the route holds."},
}

// StorySpellByID returns a story spell's contract.
func StorySpellByID(id string) (StorySpell, bool) {
	if id == WellOfManyWorldsID {
		return openWell(), true
	}
	i := slices.IndexFunc(storySpells, func(s StorySpell) bool { return s.ID == id })
	if i < 0 {
		return StorySpell{}, false
	}
	return storySpells[i], true
}

// IsStorySpell reports a spell the story path plays.
func IsStorySpell(id string) bool {
	_, ok := StorySpellByID(id)
	return ok
}

// StorySpellIDs are the story spells in order.
func StorySpellIDs() []string {
	out := make([]string, len(storySpells))
	for i, s := range storySpells {
		out[i] = s.ID
	}
	return out
}

func storySpellContracts() []CohortSpell {
	out := make([]CohortSpell, len(storySpells))
	for i, s := range storySpells {
		out[i] = s.CohortSpell
	}
	return out
}

// Modes of Create or Destroy Water.
const (
	WaterCreate  = "create-water"
	WaterRain    = "rain"
	WaterDestroy = "destroy-water"
	WaterFog     = "destroy-fog"
)

// creationMaterials are Creation's materials, with how long each lasts.
var creationMaterials = []struct {
	id, label string
	seconds   int
}{
	{"vegetable", "Vegetable matter, such as cloth, rope or wood", storyDay},
	{"stone", "Stone or crystal", 12 * storyHour},
	{"precious-metal", "Precious metal", storyHour},
	{"gem", "Gems", 600},
	{"adamantine", "Adamantine or mithral", 60},
}

// storyChoices are the ways to cast a story spell.
func storyChoices(id string) []SpellChoice {
	switch id {
	case CreationSpell:
		out := make([]SpellChoice, len(creationMaterials))
		for i, m := range creationMaterials {
			out[i] = SpellChoice{ID: m.id, Label: m.label + " (lasts " + timeLeft(m.seconds) + ")"}
		}
		return out
	case CreateDestroyWater:
		return []SpellChoice{{ID: WaterCreate, Label: "Create water in an open container"}, {ID: WaterRain, Label: "Create water that falls as rain and puts out open flames"}, {ID: WaterDestroy, Label: "Destroy water in an open container"}, {ID: WaterFog, Label: "Destroy fog"}}
	case TeleportSpell:
		return []SpellChoice{{ID: TeleportCreatures, Label: "Go there, alone or with up to eight others"}, {ID: TeleportObject, Label: "Send one object there"}}
	case WordOfRecallSpell:
		return []SpellChoice{{ID: RecallReturn, Label: "Return to your sanctuary, alone or with up to five others"}, {ID: RecallPrepare, Label: "Make this place your sanctuary"}}
	case GateSpell:
		return []SpellChoice{{ID: GateOpen, Label: "Open a portal to a place on another plane"}, {ID: GateName, Label: "Open it beside a creature you name, which comes through"}}
	case DreamSpell:
		return []SpellChoice{{ID: DreamVisit, Label: "Talk with the sleeper"}, {ID: DreamNightmare, Label: "Terrify the sleeper with a message of up to ten words"}}
	}
	return slices.Concat(placeWardChoices(id), wallChoices(id), barrierChoices(id), directedChoices(id), liftChoices(id), cloneChoices(id), truePolymorphChoices(id), toldPowerChoices(id))
}

func storyChoiceRequired(id string) bool { return len(storyChoices(id)) > 0 }

// Lasts reports a spell whose effect goes on after the casting.
func (s StorySpell) Lasts() bool {
	return s.Seconds > 0 || s.Endless() || s.Concentration > 0 || s.ID == CreationSpell || wildItems[s.ID].wild != nil || s.Stays || s.Serves
}

// Endless reports a spell or a power that no span of time ends.
func (s StorySpell) Endless() bool { return s.Dispelled || s.Open }

// Span is how long a casting with choice at slot lasts in seconds, extended by
// Extended Spell or not. It is 0 for an instantaneous spell and one that lasts until
// dispelled.
func (s StorySpell) Span(choice string, slot int, extended bool) int {
	seconds := max(s.Seconds, s.Concentration)
	if s.Permanent(slot) {
		return 0
	}
	if s.ID == AnimalMessengerSpell {
		seconds = MessengerSeconds(slot)
	}
	if s.ID == PlanarBindingSpell {
		seconds = bindingDays[max(slot, s.Level)] * storyDay
	}
	if s.ID == MagicCircleSpell {
		seconds += circleHoursPerSlot * storyHour * max(0, slot-s.Level)
	}
	for _, m := range creationMaterials {
		if s.ID == CreationSpell && m.id == choice {
			seconds = m.seconds
		}
	}
	if extended {
		// The cap never shortens a longer spell.
		seconds = max(seconds, min(metamagicDayCap, 2*seconds))
	}
	return seconds
}

// Scales reports a spell whose limits depend on its slot.
func (s StorySpell) Scales() bool {
	return s.ID == CreationSpell || s.ID == CreateDestroyWater || s.ID == GlyphSpell || s.ID == PrivateSanctumSpell || s.ID == WallOfIceSpell || s.ID == HallowSpell
}

// AsksFor is what the player says of a casting or use with choice.
func (s StorySpell) AsksFor(choice string) string {
	if s.ID == CloneSpell && cloneUse(choice) {
		return cloneAsks(choice)
	}
	if s.Told {
		return s.toldLabel(choice)
	}
	switch choice {
	case StoryOrder:
		return "What you order it to do now"
	case StoryBargain:
		return "The service you ask it for"
	}
	return s.Asks
}

// CheckFor is the question that decides a casting with choice at slot.
func (s StorySpell) CheckFor(choice string, slot int) string {
	switch s.ID {
	case CreationSpell:
		return fmt.Sprintf(s.Check, creationCube(slot))
	case PrivateSanctumSpell:
		return fmt.Sprintf(s.Check, sanctumSide(slot))
	case ControlWaterSpell:
		return waterCheck(choice)
	case CloneSpell:
		if cloneUse(choice) {
			return cloneCheck(choice)
		}
	}
	if s.Lift {
		return liftCheck(s.ID, choice)
	}
	if s.Told {
		return s.toldCheck(choice)
	}
	if choice == StoryBargain {
		return allyAgrees
	}
	return s.Check
}

func creationCube(slot int) string {
	return fmt.Sprintf("a %d-foot Cube", 5+5*max(0, slot-5))
}

// EffectFor is what a casting with choice at slot does.
func (s StorySpell) EffectFor(choice string, slot int) string {
	switch s.ID {
	case CreationSpell:
		return fmt.Sprintf(s.Effect, creationCube(slot))
	case CreateDestroyWater:
		above := max(0, slot-1)
		gallons, cube := 10+10*above, 30+5*above
		switch choice {
		case WaterCreate:
			return fmt.Sprintf("Up to %d gallons of clean water fill an open container.", gallons)
		case WaterRain:
			return fmt.Sprintf("Water falls as rain in a %d-foot Cube and puts out the open flames there.", cube)
		case WaterDestroy:
			return fmt.Sprintf("Up to %d gallons of water in an open container are gone.", gallons)
		case WaterFog:
			return fmt.Sprintf("The fog in a %d-foot Cube is gone.", cube)
		}
	case ImprisonmentSpell:
		return prisonEffect(choice)
	case PhantasmalForceSpell:
		return phantasmStory(choice)
	case BlindnessDeafnessSpell:
		return senseEffect(choice)
	case EnlargeReduceSpell:
		return resizeEffect(choice)
	case CloneSpell:
		return cloneEffect(choice)
	case TruePolymorphSpell:
		return truePolymorphEffect(choice)
	case TeleportSpell:
		if choice == TeleportObject {
			return "One object of Large size or smaller, within 10 feet and in sight, is at once in a place the caster knows on the same plane. An unwilling creature can't be holding or carrying it. How well the caster knows the place decides whether it arrives there."
		}
	case WordOfRecallSpell:
		if choice == RecallPrepare {
			return "This place becomes the caster's sanctuary. Any later casting can take them back here. A sanctuary they prepared before is one no longer."
		}
	case GateSpell:
		if choice == GateName {
			return s.Effect + gateNamed
		}
	case DreamSpell:
		if choice == DreamNightmare {
			return s.Effect + " A terrifying messenger says no more than ten words, and the sleeper makes a Wisdom saving throw. On a failure it gains no benefit from its rest and takes 3d6 Psychic damage when it wakes. That ends the spell."
		}
	}
	if s.Told {
		return s.toldEffect(choice)
	}
	if s.Ward {
		return placeWardEffect(s.ID, choice, slot)
	}
	if s.Wall && s.Effect == "" {
		return wallEffect(s.ID, choice, slot)
	}
	if s.Barrier && s.Effect == "" {
		return barrierEffect(s.ID, choice, slot)
	}
	if s.Lift {
		return liftEffect(s.ID)
	}
	if s.Serves {
		return servesEffect(s.ID, choice)
	}
	return s.Effect
}

// Uses are the later uses of the spell while it is live. hidden says whether a
// Secret Chest is on the Ethereal Plane.
func (s StorySpell) Uses(hidden bool) []SpellChoice {
	var out []SpellChoice
	use := func(id, label string) { out = append(out, SpellChoice{ID: id, Label: label, Slotless: true}) }
	switch s.ID {
	case UnseenServantSpell:
		use(StoryCommand, "Command your servant (Bonus Action)")
	case ControlWeatherSpell:
		use(StoryWeather, "Change the weather again (no action)")
	case MoveEarthSpell:
		use(StoryArea, "Reshape a new area (no action)")
	case SecretChestSpell:
		if hidden {
			use(StoryRecall, "Call your chest back (Magic action)")
		} else {
			use(StoryHide, "Send your chest away again (Magic action)")
		}
	case TransportPlantsSpell, GateSpell, TeleportCircleSpell, WellOfManyWorldsID:
		step, send := travelUses(s.ID)
		use(StoryStep, step)
		use(StorySend, send)
		if s.Open {
			use(StoryFold, "Fold the cloth up, which closes the portal (Magic action)")
		}
	case TreeStrideSpell:
		use(StoryStride, "Go from one tree to another (10 feet of movement, once a turn)")
	case BlinkSpell:
		use(StoryBlinkBack, "Come back to another space within 10 feet (no action)")
	case DreamSpell:
		use(StoryEnterDream, "Enter the dream, if the creature sleeps now (no action)")
	case ResilientSphereSpell:
		use(StoryRoll, "Roll the sphere you are in (action)")
	case beadBursts:
		use(StoryRoll, "Roll the sphere you are in (Utilize action)")
	case ControlWaterSpell:
		out = append(out, waterUses()...)
		use(StorySpring, "Creatures are in your whirlpool (no action)")
	case FaithfulHoundSpell:
		use(StoryHound, "Move your hound up to 30 feet (Magic action)")
	case ProjectImageSpell:
		use(StoryImage, "Direct your image (Magic action)")
	case GlyphSpell, SymbolSpell, GuardsWardsSpell, AntipathySympathySpell:
		use(StorySpring, "Something sets off your "+s.Label+" (no action)")
	case MirageArcaneSpell:
		use(StoryTerrain, "Say whom the terrain of your "+s.Label+" slows or stops (no action)")
	case ForbiddanceSpell, HallowSpell:
		use(StoryGround, "Say who is on the ground of your "+s.Label+" (no action)")
	case ContingencySpell:
		use(StorySpring, "What sets off your Contingency happens (no action)")
	case TelekinesisSpell, LevitateSpell:
		out = append(out, liftUses(s.ID)...)
	case CloneSpell:
		out = append(out, cloneUses()...)
	case MagicJarSpell:
		out = append(out, jarUses()...)
	case AstralProjectionSpell:
		use(StoryHome, "Dismiss the spell: everyone wakes in their own body (Magic action)")
	case ShapechangeSpell, AnimalShapesSpell:
		out = append(out, shapeUses(s.ID)...)
	case PlanarBindingSpell, SimulacrumSpell, PlanarAllySpell:
		out = append(out, servesUses(s.ID)...)
	}
	ends := false
	if s.Told {
		for _, u := range toldSpells[s.ID].Uses {
			use(u.ID, u.Label)
			ends = ends || u.Ends
		}
	}
	if s.Illusion {
		use(FoesNotice, "Ask what your enemies make of your "+s.Label+" (no action)")
	}
	// A caster dismisses a spell with a time span; what Awaken, Power Word Stun and a
	// spell without a duration did stays, and ending concentration has a button of its own.
	// A Teleportation Circle closes by itself after a round.
	if s.Concentration == 0 && s.ID != AwakenSpell && s.ID != PowerWordStunSpell && s.ID != IceStormSpell && s.ID != TeleportCircleSpell && !IsAfterEffect(s.ID) && !ends && !(IsItemPower(s.ID) && !s.Kept) && (s.Seconds > 0 || s.ID == CreationSpell) {
		use(StoryEnd, "Dismiss "+s.Label+" (no action)")
	}
	return out
}

// StoryUse reports a later use of a live story spell.
func StoryUse(choice string) bool {
	switch choice {
	case StoryEnd, StoryFold, StoryCommand, StoryWeather, StoryArea, StoryRecall, StoryHide, StoryStep, StorySend, StoryStride, StoryBlinkBack, StoryEnterDream, StorySpring, StoryGround, StoryTerrain, StoryRoll, StoryHound, StoryImage, StoryShift, StoryHome, FoesNotice:
		return true
	}
	return WaterAgain(choice) != "" || liftLater(choice) || cloneUse(choice) || servesUse(choice) || JarUse(choice)
}

// StoryAgain reports a use that changes what a live concentration spell does.
func StoryAgain(choice string) bool {
	return choice == StoryWeather || choice == StoryArea || WaterAgain(choice) != "" || liftLater(choice)
}

// storyUseOf reports a later use this spell has.
func storyUseOf(id, choice string) bool {
	s, ok := LastingSpellByID(id)
	return ok && StoryUse(choice) && slices.ContainsFunc(append(s.Uses(true), s.Uses(false)...), func(c SpellChoice) bool { return c.ID == choice })
}

// StoryAsks reports a casting or use that needs the storyteller's answer first.
func (s StorySpell) StoryAsks(choice string) bool {
	// The caster looks for trees when they stride, not when they cast.
	if s.ID == TreeStrideSpell {
		return choice == StoryStride
	}
	if s.Lift {
		return LiftTells(choice)
	}
	if s.Told {
		return s.toldAsks(choice)
	}
	return s.Asks != "" && (!StoryUse(choice) || StoryAgain(choice) || cloneUse(choice) || servesUse(choice) || choice == StoryShift)
}

// WeatherDelay rolls the 1d4 x 10 minutes Control Weather's change takes.
func WeatherDelay(dice Dice) (int, error) {
	_, total, err := RollCohortDice(1, 4, dice)
	return total * 600, err
}

// MoveEarthDelay is how long one of Move Earth's changes takes.
const MoveEarthDelay = 600

// SecretChestEnds rolls how long after the casting a Secret Chest ends: from
// the 61st day on, a chance of 5 percent more each day.
func SecretChestEnds(dice Dice) (int, error) {
	for later := 1; ; later++ {
		_, d100, err := RollCohortDice(1, 100, dice)
		if err != nil {
			return 0, err
		}
		if d100 <= secretChestDailyChance*later {
			return (SecretChestSafeDays + later) * storyDay, nil
		}
	}
}

// ProjectStoryUse lists later uses of a live story spell with the caster's
// spells, also for one they no longer have.
func ProjectStoryUse(sheet *CharacterSheet, id string, uses []SpellChoice) {
	if spell, ok := LastingSpellByID(id); ok && len(uses) > 0 {
		if sheet.Spellcasting == nil {
			sheet.Spellcasting = itemSpellcasting()
		}
		listFollowUps(sheet.Spellcasting, spell.CohortSpell, uses)
	}
}

// TimeLeft says seconds in hours and minutes, or in days once there are two.
func TimeLeft(seconds int) string {
	if days := seconds / storyDay; days >= 2 {
		return strconv.Itoa(days) + " days"
	}
	return timeLeft(seconds)
}
