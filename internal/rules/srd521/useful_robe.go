package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// The Robe of Useful Items (SRD 5.2.1 p. 239; adapted, see Attribution): each patch on it is
// a picture of something, and becomes that thing when it is taken off.
const RobeOfUsefulItemsID = "robe-of-useful-items"

// Yield is one thing that a patch becomes, for the engine to put into the character's hands.
type Yield struct {
	// Gear is a row of the Equipment tables, Count how many of it there are, and Name its
	// name here where it differs.
	Gear, Name string
	Count      int
	// Lit is a lantern that is full of oil and burns, or a burning Torch.
	Lit bool
	// GP are coins.
	GP int64
	// Prize is something without rules of its own that is worth money, and About what it is.
	Prize, About string
	// Animal and Vessel are rows of the mounts and of the large vehicles.
	Animal, Vessel string
	// Scroll is a Spell Scroll with a spell that the character chooses.
	Scroll bool
}

// scrollPatchLevel is the highest level of the spell on the robe's scroll.
const scrollPatchLevel = 3

// robePatch is a kind of patch. most is the last face of the 1d100 that gives it, or 0 for
// one of the two that every such robe has.
type robePatch struct {
	most     int
	id, name string
	yields   []Yield
	story    StorySpell
}

var robePatches = []robePatch{
	{id: "lantern", name: "Bullseye Lantern", yields: []Yield{{Gear: BullseyeLantern, Count: 1, Lit: true}}},
	{id: "dagger", name: "Dagger", yields: []Yield{{Gear: "dagger", Count: 1}}},
	{id: "mirror", name: "Mirror", yields: []Yield{{Gear: "mirror", Count: 1}}},
	{id: "pole", name: "Pole", yields: []Yield{{Gear: "pole", Count: 1}}},
	{id: "rope", name: "Rope", yields: []Yield{{Gear: "rope", Count: 1}}},
	{id: "sack", name: "Sack", yields: []Yield{{Gear: "sack", Count: 1}}},

	{most: 8, id: "gold", name: "bag of coins", yields: []Yield{{GP: 100}}},
	{most: 15, id: "coffer", name: "silver coffer", yields: []Yield{{Prize: "Silver Coffer", Count: 1, About: "A silver coffer 1 foot long and 6 inches wide and deep, worth 500 GP."}}},
	{most: 22, id: "door", name: "iron door", story: StorySpell{Asks: "The opening you put the door into, and on which side its bar is", Check: "Can the user reach the opening, and is it at most 10 feet wide and 10 feet high?",
		Effect: "An iron door fills the opening. It shapes itself to fit, hangs on hinges of its own, and is barred on the side that the user chose."}},
	{most: 30, id: "gems", name: "gems", yields: []Yield{{Prize: "Gem (100 GP)", Count: 10, About: "A gem worth 100 GP."}}},
	{most: 44, id: "ladder", name: "wooden ladder", yields: []Yield{{Prize: "Wooden Ladder (24 feet)", Count: 1, About: "A wooden ladder, 24 feet long."}}},
	{most: 51, id: "horse", name: "Riding Horse", yields: []Yield{{Animal: "horse-riding", Name: "Riding Horse", Count: 1}, {Gear: "saddle/variant/riding", Name: "Riding Saddle", Count: 1}}},
	{most: 59, id: "pit", name: "pit", story: StorySpell{Asks: "Where the pit opens", Check: "Is that on the ground within 10 feet of the user?",
		Effect: "An open pit, a 10-foot Cube, is in the ground there."}},
	{most: 68, id: "potions", name: "potions", yields: []Yield{{Gear: healingPotionSlug, Count: 4}}},
	{most: 75, id: "rowboat", name: "Rowboat", yields: []Yield{{Vessel: "rowboat", Name: "Rowboat", Count: 1}}},
	{most: 83, id: "scroll", name: "Spell Scroll", yields: []Yield{{Scroll: true, Count: 1}}, story: StorySpell{Asks: "The spell on the scroll: one of level 1, 2 or 3, such as Fireball"}},
	{most: 90, id: "mastiffs", name: "Mastiffs", yields: []Yield{{Animal: "mastiff", Name: "Mastiff", Count: 2}}},
	{most: 96, id: "window", name: "window", story: StorySpell{Asks: "The wall you put the window into", Check: "Can the user reach that wall, or another vertical surface there?",
		Effect: "A window, 2 feet by 4 feet and up to 2 feet deep, is in the surface."}},
	{most: 100, id: "ram", name: "Portable Ram", yields: []Yield{{Gear: "ram-portable", Count: 1}}},
}

func (p robePatch) power() string { return "robe-patch-" + p.id }
func (p robePatch) part() string  { return p.name + " patch" }

// robePatchesFound rolls the patches of a robe: two of each of the first six kinds and 4d4
// others.
func robePatchesFound(dice Dice) (map[string]int, error) {
	_, n, err := RollCohortDice(4, 4, dice)
	if err != nil {
		return nil, err
	}
	faces, _, err := RollCohortDice(n, 100, dice)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, p := range robePatches {
		out[p.part()] = 0
		if p.most == 0 {
			out[p.part()] = 2
		}
	}
	for _, face := range faces {
		i := slices.IndexFunc(robePatches, func(p robePatch) bool { return p.most > 0 && face <= p.most })
		out[robePatches[i].part()]++
	}
	return out, nil
}

func robeOfUsefulItems() spellItem {
	item := spellItem{place: placeWorn, open: true, contents: robePatchesFound, rolls: "number and kinds of patches",
		power: "you can take a Magic action to detach one of its patches, which becomes the thing it shows; without patches it is an ordinary robe"}
	for _, p := range robePatches {
		most := 2
		if p.most > 0 {
			most = 16
		}
		item.parts = append(item.parts, itemPart{name: p.part(), plural: p.part() + "es", most: most, rare: p.most > 0})
		item.spells = append(item.spells, itemSpell{id: p.power(), part: p.part()})
	}
	return item
}

var usefulItems = map[string]spellItem{RobeOfUsefulItemsID: robeOfUsefulItems()}

var usefulPowers = func() map[string]toldItem {
	out := map[string]toldItem{}
	for _, p := range robePatches {
		if p.story.Effect == "" {
			p.story.Effect = "The patch comes off the robe and is the thing it showed."
		}
		power := wonder("Detach the "+p.part(), p.story)
		power.yields = p.yields
		out[p.power()] = power
	}
	return out
}()

// PowerYields are the things that an item's power puts into its user's hands.
func PowerYields(power string) []Yield { return toldItems[power].yields }

// Item is the record of a thing that is carried: its name, its kind and its properties. now
// is when a lantern was lit.
func (y Yield) Item(now int) (name, kind string, properties map[string]any, err error) {
	if y.Gear == healingPotionSlug {
		return "Potion of Healing", "consumable", map[string]any{"srd521_id": y.Gear}, nil
	}
	if identity := itemIdentityPrefix + y.Gear; strings.Contains(y.Gear, "/variant/") {
		if _, ok := tackWeight(identity); !ok {
			return "", "", nil, fmt.Errorf("no tack %s", identity)
		}
		return y.Name, "misc", map[string]any{"srd521_item": identity}, nil
	}
	properties = map[string]any{"srd521_id": y.Gear}
	listing, err := EquipmentListingFor(EquipmentIdentityForSlug(y.Gear))
	if err != nil {
		return "", "", nil, fmt.Errorf("%s: %w", y.Gear, err)
	}
	if y.Lit {
		fuel := LampFuelSeconds
		if y.Gear == Torch {
			fuel = FlameSeconds
		}
		properties[LampFuelKey] = LampFuel{Remaining: fuel, LitAt: &now}
	}
	return listing.Name, listing.ItemType(), properties, nil
}

// PowerScroll reads the spell that a power's user wants on the scroll it yields. It returns
// nil for a power that yields none, and an error for the user when the scroll can't hold it.
func PowerScroll(power, what string) (*MagicGift, error) {
	if !slices.ContainsFunc(PowerYields(power), func(y Yield) bool { return y.Scroll }) {
		return nil, nil
	}
	name := strings.Trim(strings.TrimSpace(what), `."“”`)
	for _, start := range []string{"spell scroll of ", "scroll of "} {
		if len(name) > len(start) && strings.EqualFold(name[:len(start)], start) {
			name = name[len(start):]
		}
	}
	gift, found, err := MagicGiftNamed(SpellScrollItem + " of " + name)
	switch {
	case name == "":
		return nil, fmt.Errorf("Name one spell of level 1, 2 or 3, such as Fireball.")
	case err != nil:
		return nil, fmt.Errorf("Edda doesn't play a scroll of %s yet. Choose another spell.", name)
	case !found, gift.Item.Scroll == nil:
		return nil, fmt.Errorf("Name one spell of level 1, 2 or 3, such as Fireball.")
	}
	if level := gift.Item.Scroll.Level; level < 1 || level > scrollPatchLevel {
		return nil, fmt.Errorf("The scroll holds a spell of level 1, 2 or 3, and %s has level %d.", cmp.Or(name, "that"), level)
	}
	return &gift, nil
}
