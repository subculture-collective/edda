package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Items that don't always do what their user wants (SRD 5.2.1 PDF pp. 219, 230 and 253): a
// fan that tears, an orb with a will of its own, and a book that hurts whoever can't read it.

const (
	WindFanID        = "wind-fan"
	DragonOrbID      = "dragon-orb"
	ManualOfGolemsID = "manual-of-golems"

	orbGaze = "dragon-orb-gaze"
	orbCall = "dragon-orb-call"

	// ItemControlKey holds who has the upper hand between a Dragon Orb and whoever is
	// attuned to it: OrbControlled, OrbCharms, or nothing yet.
	ItemControlKey = "srd521_control"
	OrbControlled  = "controlled"
	OrbCharms      = "charms"
	// OrbSaveDC is the DC of the user's save, and orbSuggestsDC of the orb's own Suggestion.
	OrbSaveDC     = 15
	orbSuggestsDC = 18

	// golemSlots is how many spell slots of golemSlotLevel somebody needs to use a manual.
	golemSlots, golemSlotLevel = 2, 5
	golemHarmDice              = 6

	// castingDays begins the casting time of work that takes whole days.
	castingDays = "days-"
)

// WorkDays is how many days a casting time takes that is counted in days of work, or 0.
func WorkDays(casting string) int {
	days, ok := strings.CutPrefix(casting, castingDays)
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(days)
	return n
}

// golem is a row of the manual's table: which golem it makes, how long that takes and what
// the supplies cost. most is the highest number on the d20 for it.
type golem struct {
	kind           string
	most, days, gp int
}

var golems = []golem{{"clay", 5, 30, 65_000}, {"flesh", 17, 60, 50_000}, {"iron", 18, 120, 100_000}, {"stone", 20, 90, 80_000}}

func (g golem) id() string   { return ManualOfGolemsID + "-" + g.kind }
func (g golem) name() string { return titleWord(g.kind) + " Golem" }

// rollGolem is which golem a manual makes that somebody finds or buys.
func rollGolem(dice Dice) (map[string]int, error) {
	face := dice.Intn(20)
	if face < 0 || face >= 20 {
		return nil, fmt.Errorf("invalid golem die")
	}
	i := slices.IndexFunc(golems, func(g golem) bool { return face+1 <= g.most })
	return map[string]int{golems[i].name(): 1}, nil
}

func golemManual() (spellItem, map[string]toldItem) {
	book, powers := carried("a spellcaster with at least two level 5 spell slots can work through it without interruption and make the golem it describes, which obeys them; the book then burns, and anybody else who tries to read it takes 6d6 Psychic damage"), map[string]toldItem{}
	book.contents, book.rolls, book.ends = rollGolem, "golem", "burns in eldritch flames, and its ashes wake the golem"
	for _, g := range golems {
		book.parts = append(book.parts, itemPart{name: g.name(), plural: g.name(), most: 1, rare: true})
		book.spells = append(book.spells, itemSpell{id: g.id(), part: g.name(), gp: g.gp, time: castingDays + strconv.Itoa(g.days), scholar: true, burns: true})
		powers[g.id()] = wonder("Make a "+g.name(), StorySpell{Open: true, Many: true, Follows: true, Effect: "The user works through the book and makes a " + g.name() + ". The ashes of the burned book, sprinkled on it, wake it. It is under the user's control, and it understands and obeys their commands until it is destroyed. It has the " + g.name() + "'s stat block."},
			toldUse{ID: powerUse + "gone", Label: "The golem is destroyed or lost", Quiet: true, Ends: true, Does: "The golem serves you no longer."}).gifted("you can make a " + g.name() + " that obeys you")
	}
	return book, powers
}

// willfulItems are the spells and powers of these items, and willfulPowers what the
// storyteller plays of them.
var willfulItems, willfulPowers = func() (map[string]spellItem, map[string]toldItem) {
	manual, powers := golemManual()
	powers[orbGaze] = wonder("Peer into the orb", StorySpell{Effect: "The user looks into the depths of the orb, and it does not break their will: they control it for as long as they are attuned to it."}).gifted("you try to bend the orb to your will")
	powers[orbCall] = wonder("Call Dragons", StorySpell{Seconds: 3600, Follows: true, Effect: "The orb sends out a telepathic call that reaches 40 miles in every direction. Chromatic dragons in range feel compelled to come to the orb as soon as they can by the most direct route, and can be Hostile toward the user for that. Dragon gods such as Tiamat don't feel it."}).gifted("every chromatic dragon within 40 miles feels compelled to come to the orb")
	orb := spellItem{recharge: recharge{max: 7, die: 4, plus: 3}, place: placeTouched,
		power: fmt.Sprintf("you can take a Magic action to peer into it, and make a DC %d Charisma saving throw: on a success you control it for as long as you are attuned to it, and on a failure it has you Charmed for as long, you can't end the Attunement, and it casts Suggestion on you at will (save DC %d). Whoever controls it can cast Cure Wounds at level 9 for 4 charges, Daylight for 1, Death Ward for 2, Scrying for 3 and Detect Magic for none from it, and once an hour take a Magic action to call every chromatic dragon within 40 miles to it", OrbSaveDC, orbSuggestsDC),
		spells: []itemSpell{{id: orbGaze, gaze: OrbSaveDC}, {id: CureWoundsSpell, cost: 4, at: 9, ruled: true}, {id: DaylightSpell, cost: 1, ruled: true}, {id: DeathWardSpell, cost: 2, ruled: true},
			{id: DetectMagicID, ruled: true}, {id: ScryingSpell, cost: 3, dc: 18, ruled: true}, {id: orbCall, hours: 1, ruled: true}}}
	return map[string]spellItem{
		WindFanID:        {open: true, spells: []itemSpell{{id: GustOfWindSpell, dc: 13, wears: 20}}},
		DragonOrbID:      orb,
		ManualOfGolemsID: manual,
	}, powers
}()

// gifted says to its user what a power does.
func (t toldItem) gifted(gives string) toldItem {
	t.gives = gives
	return t
}

// refuses says why the item won't do this for whoever holds it, or "".
func (s itemSpell) refuses(item ItemFacts) string {
	name := itemLabel(item.ID)
	switch {
	case s.gaze > 0 && item.Control == OrbControlled:
		return "You already control the " + name + "."
	case s.gaze > 0 && item.Control == OrbCharms, s.ruled && item.Control == OrbCharms:
		return "The " + name + " has you Charmed for as long as you are attuned to it."
	case s.ruled && item.Control != OrbControlled:
		return "Peer into the " + name + " first: it does this only for somebody who controls it."
	}
	return ""
}

// controlText is what is between the item and whoever is attuned to it, for the storyteller
// and its user.
func controlText(control string) string {
	switch control {
	case OrbControlled:
		return "; its user controls it"
	case OrbCharms:
		return fmt.Sprintf("; its user is Charmed by it: they can't end the Attunement, and it casts Suggestion on them (Wisdom saving throw, DC %d) to serve its own evil ends", orbSuggestsDC)
	}
	return ""
}

// ReadsGolems reports whether the character can use a Manual of Golems, which only a
// spellcaster with enough slots can.
func ReadsGolems(sheet *CharacterSheet) bool {
	_, slots := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", golemSlotLevel))
	_, pact := resourceUses(sheet, fmt.Sprintf("pact-slot-%d", golemSlotLevel))
	return slots+pact >= golemSlots
}

// Fit settles what the casting takes from this character. Whoever can't read the item's
// book only hurts themselves with it.
func (c *ItemCasting) Fit(sheet *CharacterSheet) {
	if !c.Scholar || ReadsGolems(sheet) {
		return
	}
	c.Harms, c.GP, c.Time = golemHarmDice, 0, CastingMinute
	c.Fails = "you aren't a spellcaster with at least two level 5 spell slots: the book tears at your mind"
}

// Torn reports an item that failed because of its earlier uses, and is destroyed.
func (u *SpellItemUse) Torn() bool { return u != nil && u.Failed && (u.Wears > 0 || u.Wild) }

// TornItemCast is the receipt of a cast that fails because its item tears. It casts nothing
// and ends nothing.
func TornItemCast(b *Build, sheet *CharacterSheet, entry string, use *SpellItemUse, now int) *CohortCastReceipt {
	r := failedCast(b, sheet, entry, now)
	r.Charges, r.SourceIDs = use, []string{SpellsFromItemsSource}
	r.Reason = r.Label + ": no spell is cast." + use.Line()
	return r
}
