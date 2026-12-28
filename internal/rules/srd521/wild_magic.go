package srd521

import (
	"fmt"
	"maps"
	"slices"
)

// Wild magic: a Wand of Wonder and the failures of a Hat of Many Spells (SRD 5.2.1 PDF pp.
// 224-225 and 251-252; adapted, see Attribution). A die decides what comes out of them. A
// spell that comes out is one more casting, which takes no action: its user aims it at once,
// or the magic is lost.

const (
	WandOfWonderID    = "wand-of-wonder"
	HatOfManySpellsID = "hat-of-many-spells"
	// WonderStone turns the creature nearest to the point into stone, WonderGems shoots gems
	// out of the wand and WonderBurst blinds whoever is around its user.
	WonderStone = "wonder-stone"
	WonderGems  = "wonder-gems"
	WonderBurst = "wonder-burst"

	// ItemPendingKey holds the spell that has come out of such an item, and ItemFadesKey the
	// campaign second at which something pulled out of the hat is gone.
	ItemPendingKey = "srd521_pending"
	ItemFadesKey   = "srd521_fades_at"
	// PendingSeconds is how long a spell waits for its user to aim it: until the turn is over.
	PendingSeconds = SaveSeconds - 1

	wonderFeet = 120
	wonderDC   = 15
	// hatMostGP is the most that a Material component of a spell from the hat costs.
	hatMostGP = 1000
	// prizeSeconds is how long a magic item from the hat lasts.
	prizeSeconds = 3600
)

// PendingSpell is a spell that has come out of an item and waits to be aimed.
type PendingSpell struct {
	Spell  string `json:"spell"`
	Choice string `json:"choice,omitempty"`
	// Until is the last campaign second at which it can be aimed.
	Until int `json:"until"`
	// Count is the number of gems that the wand shoots.
	Count int `json:"count,omitempty"`
	// Last says that the wand crumbles afterwards.
	Last bool `json:"last,omitempty"`
}

// WildEffect is what the dice made of the magic.
type WildEffect struct {
	// Face is the d100, and Die and Second the second die and its face, or 0 without one.
	Face, Die, Second int
	// Text says what happens. The storyteller keeps it in mind for Seconds.
	Text    string
	Seconds int
	// Spell comes out of the item with this choice, Count times for gems.
	Spell, Choice string
	Count         int
	// Condition is what its user gets: for Lasts seconds, or without them until the end of
	// their next turn, or its start with AtStart.
	Condition string
	Lasts     int
	AtStart   bool
	// Shrinks says that its user is reduced for a minute.
	Shrinks bool
	// Harm is the damage that its user takes.
	Harm DamageDice
	// Yields come out of the hat, and Rarity is that of a magic item that does.
	Yields []Yield
	Rarity string
}

// Rolled names the dice: “1d100 shows 7, 1d10 shows 5”.
func (w WildEffect) Rolled() string {
	text := fmt.Sprintf("1d100 shows %d", w.Face)
	if w.Die > 0 {
		text += fmt.Sprintf(", 1d%d shows %d", w.Die, w.Second)
	}
	return text
}

// wildRow is a row of such a table, up to the face most. A row with a die has rows of its own.
type wildRow struct {
	most int
	die  int
	rows []wildRow
	WildEffect
}

func wildSpell(most int, spell, choice string) wildRow {
	return wildRow{most: most, WildEffect: WildEffect{Spell: spell, Choice: choice}}
}

func wildTold(most, seconds int, text string) wildRow {
	return wildRow{most: most, WildEffect: WildEffect{Seconds: seconds, Text: text}}
}

func wildYield(most int, yields ...Yield) wildRow {
	return wildRow{most: most, WildEffect: WildEffect{Yields: yields}}
}

// wildBeast is a creature that nobody controls.
func wildBeast(most int, name, where string) wildRow {
	return wildTold(most, storyHour, fmt.Sprintf("A magically formed %s appears in a free space as close to %s as possible. Nobody controls it: it acts as such a creature does, and disappears after 1 hour or when it drops to 0 Hit Points.", name, where))
}

const awesome = "Something awesome just happened, or so its user believes."

var wonderTable = []wildRow{
	{most: 20, die: 10, rows: []wildRow{wildSpell(2, DarknessSpell, ""), wildSpell(4, FaerieFireSpell, ""), wildSpell(6, FireballSpell, ""), wildSpell(8, SlowSpell, ""), wildSpell(10, StinkingCloudSpell, "")}},
	{most: 25, WildEffect: WildEffect{Text: awesome, Condition: ConditionStunned, AtStart: true}},
	wildSpell(30, GustOfWindSpell, ""),
	{most: 35, WildEffect: WildEffect{Text: "The magic strikes back at its user.", Harm: DamageDice{"psychic", 1, 6}}},
	wildTold(40, 60, "Heavy rain falls in a Cylinder of 60-foot radius, 120 feet high, around the point. The area is Lightly Obscured."),
	wildTold(45, 600, "A cloud of 600 oversized butterflies fills a Cylinder of 30-foot radius, 60 feet high, around the point. The area is Heavily Obscured."),
	wildSpell(50, LightningBoltSpell, ""),
	wildSpell(55, EnlargeReduceSpell, EnlargeChoice),
	{most: 60, die: 4, rows: []wildRow{wildBeast(1, "Rhinoceros", "the point"), wildBeast(2, "Elephant", "the point"), wildBeast(4, "Rat", "the point")}},
	wildTold(64, 60, "Grass covers the ground in a circle of 60-foot radius around the point. Grass that grew there already is ten times its normal size."),
	wildTold(68, 0, "An object that nobody wears or carries, within 120 feet of the point and no larger than 10 feet in any dimension, disappears into the Ethereal Plane. The storyteller chooses it. Without one, nothing happens."),
	{most: 72, WildEffect: WildEffect{Text: "Its user shrinks as if by Reduce, for 1 minute.", Shrinks: true}},
	wildTold(77, 24*storyHour, "Leaves grow from the creature nearest to the point. Unless they are picked off, they turn brown and fall off after 24 hours."),
	wildSpell(82, WonderBurst, ""),
	wildSpell(87, InvisibilitySpell, ""),
	wildSpell(92, WonderGems, ""),
	{most: 97, die: 4, rows: []wildRow{wildSpell(1, PolymorphSpell, "black-bear"), wildSpell(2, PolymorphSpell, "giant-wasp"), wildSpell(4, PolymorphSpell, "frog")}},
	wildSpell(100, WonderStone, ""),
}

var hatTable = []wildRow{
	{most: 50, die: 10, rows: []wildRow{wildSpell(1, EnlargeReduceSpell, EnlargeChoice), wildSpell(2, EnlargeReduceSpell, ReduceChoice), wildSpell(3, FaerieFireSpell, ""), wildSpell(4, FireballSpell, ""),
		wildSpell(5, GustOfWindSpell, ""), wildSpell(6, InvisibilitySpell, ""), wildSpell(7, LightningBoltSpell, ""), wildSpell(8, PhantasmalForceSpell, ""), wildSpell(9, PolymorphSpell, ""), wildSpell(10, StinkingCloudSpell, "")}},
	{most: 55, WildEffect: WildEffect{Text: awesome, Condition: ConditionStunned}},
	wildTold(60, 60, "A harmless swarm of butterflies fills a 10-foot Cube within 30 feet of the user of the hat."),
	{most: 65, die: 4, rows: []wildRow{wildYield(1, Yield{Gear: "acid", Count: 1}), wildYield(2, Yield{Gear: "alchemists-fire", Count: 1}), wildYield(3, Yield{Gear: "crowbar", Count: 1}), wildYield(4, Yield{Gear: Torch, Count: 1, Lit: true})}},
	{most: 70, WildEffect: WildEffect{Text: "It is a bout of magic sickness.", Condition: ConditionPoisoned, Lasts: storyHour}},
	{most: 75, WildEffect: WildEffect{Text: "Its user turns to stone for a moment.", Condition: ConditionPetrified}},
	{most: 80, die: 4, rows: []wildRow{wildYield(1, Yield{Gear: "dagger", Count: 1}), wildYield(2, Yield{Gear: "rope", Count: 1}, Yield{Gear: "grappling-hook", Count: 1}), wildYield(3, Yield{Gear: "caltrops", Count: 1}),
		wildYield(4, Yield{Prize: "Gem (50 GP)", Count: 1, About: "A gem worth 50 GP."})}},
	{most: 85, die: 4, rows: []wildRow{wildBeast(1, "Camel", hatUser), wildBeast(2, "Constrictor Snake", hatUser), wildBeast(3, "Elephant", hatUser), wildBeast(4, "Mule", hatUser)}},
	wildTold(90, 60, "A Hostile Swarm of Bats flies out of the hat into the space of its user, and attacks them."),
	wildTold(95, 2*SaveSeconds, "An upright two-way portal, 10 feet across, opens in a free space within 30 feet of the user of the hat. It leads to another plane of existence, which the storyteller chooses, and closes at the end of the user's next turn."),
	{most: 100, die: 6, rows: []wildRow{{most: 3, WildEffect: WildEffect{Rarity: "common"}}, {most: 5, WildEffect: WildEffect{Rarity: "uncommon"}}, {most: 6, WildEffect: WildEffect{Rarity: "rare"}}}},
}

const hatUser = "the user of the hat"

// RollWild rolls what comes out of the item.
func RollWild(id string, dice Dice) (*WildEffect, error) {
	table := map[string][]wildRow{WandOfWonderID: wonderTable, HatOfManySpellsID: hatTable}[id]
	if table == nil {
		return nil, fmt.Errorf("no wild magic in %s", id)
	}
	_, face, err := RollCohortDice(1, 100, dice)
	if err != nil {
		return nil, err
	}
	row := table[slices.IndexFunc(table, func(r wildRow) bool { return face <= r.most })]
	die, second := row.die, 0
	if die > 0 {
		if _, second, err = RollCohortDice(1, die, dice); err != nil {
			return nil, err
		}
		row = row.rows[slices.IndexFunc(row.rows, func(r wildRow) bool { return second <= r.most })]
	}
	effect := row.WildEffect
	effect.Face, effect.Die, effect.Second = face, die, second
	if effect.Spell == WonderGems {
		_, tens, err := RollCohortDice(1, 4, dice)
		if err != nil {
			return nil, err
		}
		effect.Count = 10 * tens
	}
	return &effect, nil
}

// WildPrize is a magic item of that rarity for the hat to give, of all that Edda plays: first
// a kind of item, and then one of that kind. It is gone at the second that its record says.
func WildPrize(rarity string, now int, dice Dice) (MagicGift, error) {
	gifts, err := magicGifts()
	if err != nil {
		return MagicGift{}, err
	}
	kinds := map[string]map[string]MagicGift{}
	for _, gift := range gifts {
		if family := gift.Item.Family; gift.Item.Listing.Rarity == rarity && HarmsHolder(family) == "" {
			if kinds[family] == nil {
				kinds[family] = map[string]MagicGift{}
			}
			kinds[family][gift.Item.Name] = gift
		}
	}
	pick := func(names []string) (string, error) {
		_, n, err := RollCohortDice(1, len(names), dice)
		if err != nil {
			return "", err
		}
		return names[n-1], nil
	}
	if len(kinds) == 0 {
		return MagicGift{}, fmt.Errorf("no %s magic item", rarity)
	}
	family, err := pick(slices.Sorted(maps.Keys(kinds)))
	if err != nil {
		return MagicGift{}, err
	}
	name, err := pick(slices.Sorted(maps.Keys(kinds[family])))
	if err != nil {
		return MagicGift{}, err
	}
	gift := kinds[family][name]
	holds, err := gift.Item.Contents(dice)
	if err != nil {
		return MagicGift{}, err
	}
	gift.Properties = merge(gift.Properties, holds, map[string]any{ItemFadesKey: now + prizeSeconds})
	return gift, nil
}

// wildItems cast what the dice give them. wild are the spells that can come out.
var wildItems = map[string]spellItem{
	WandOfWonderID: {recharge: wandCharges, ends: "crumbles into dust",
		power:  "you can take a Magic action and spend 1 charge to aim it at a point within 120 feet: 1d100 decides what happens, from a Fireball to 600 butterflies, with save DC 15",
		spells: []itemSpell{{id: WandOfWonderID, cost: 1}},
		wild: []itemSpell{{id: DarknessSpell, dc: wonderDC, reach: wonderFeet}, {id: FaerieFireSpell, dc: wonderDC, reach: wonderFeet}, {id: FireballSpell, dc: wonderDC, reach: 150}, {id: SlowSpell, dc: wonderDC, reach: wonderFeet},
			{id: StinkingCloudSpell, dc: wonderDC, reach: wonderFeet}, {id: GustOfWindSpell, dc: wonderDC}, {id: LightningBoltSpell, dc: wonderDC}, {id: WonderBurst, dc: wonderDC}, {id: WonderStone, dc: wonderDC}, {id: WonderGems, dc: wonderDC},
			{id: EnlargeReduceSpell, dc: wonderDC, reach: wonderFeet, choices: []string{EnlargeChoice}, note: "Its target is the creature nearest to the point, or you if the spell can't affect that one."},
			{id: InvisibilitySpell, dc: wonderDC, self: true},
			{id: PolymorphSpell, dc: wonderDC, reach: wonderFeet, choices: []string{"black-bear", "giant-wasp", "frog"}, note: "Its target is the creature nearest to the point."}}},
	HatOfManySpellsID: {classes: []string{"wizard"},
		also:  "it is a Spellcasting Focus for your Wizard spells",
		power: "once between rests you can try to pull a level 1+ Wizard spell out of it that you don't know, of a level you can cast: it takes a spell slot of the spell's level and an Intelligence (Arcana) check, DC 10 + that level. On a failure 1d100 decides what comes out instead",
		wild: []itemSpell{{id: EnlargeReduceSpell, choices: []string{EnlargeChoice, ReduceChoice}}, {id: FaerieFireSpell}, {id: FireballSpell}, {id: GustOfWindSpell}, {id: InvisibilitySpell, self: true}, {id: LightningBoltSpell},
			{id: PhantasmalForceSpell}, {id: PolymorphSpell}, {id: StinkingCloudSpell}}},
}

var wildPowers = map[string]toldItem{
	WandOfWonderID:    wonder("Release a random effect", StorySpell{Many: true, Asks: "The point within 120 feet that you aim the wand at", Effect: "The wand does something that nobody could foresee."}),
	HatOfManySpellsID: wonder("What came out of the hat", StorySpell{Many: true, Effect: "It came out of the hat instead of a spell."}),
}

// pending is the spell that has come out of the item and waits, or nil.
func (i ItemFacts) pending() *itemSpell {
	p := i.Pending
	if p == nil {
		return nil
	}
	n := slices.IndexFunc(spellItems[i.ID].wild, func(s itemSpell) bool {
		return s.id == p.Spell && (p.Choice == "" || slices.Contains(s.choices, p.Choice))
	})
	if n < 0 {
		return nil
	}
	s := spellItems[i.ID].wild[n]
	if p.Choice != "" {
		s.choices = []string{p.Choice}
	}
	if p.Spell == WonderGems {
		s.note = fmt.Sprintf("%d gems worth 1 GP each fly out. Together they deal %d Bludgeoning damage, divided equally among the creatures in the Line.", p.Count, p.Count)
	}
	s.pending = p
	return &s
}

// AfflictsOutside reports a spell or power whose hold on a creature Edda settles outside a
// fight too, where nobody's turns are tracked.
func AfflictsOutside(id string) bool { return IsHeldSpell(id) || id == WonderStone }

// WonderPetrified is the Petrified instance of a creature that a Wand of Wonder has turned to
// stone.
func WonderPetrified(castID string) ConditionInstance {
	return ConditionInstance{ID: WonderStone + ":petrified:" + castID, Condition: ConditionPetrified, Source: SourceID(WonderStone)}
}

// GemHarm is the Bludgeoning damage of the wand's gems to each creature in their way.
func GemHarm(gems, creatures int) int { return gems / max(1, creatures) }

// ShrunkByWonder is the effect of a Wand of Wonder that reduces its user.
func ShrunkByWonder(actionID string, now int) PotionEffect {
	return PotionEffect{ID: actionID, Potion: WandOfWonderID, Spell: EnlargeReduceSpell, Choice: ReduceChoice, StartedAt: now, ExpiresAt: now + 60}
}

func (e PotionEffect) shrunk() bool { return e.Potion == WandOfWonderID }

// PullReason says why its wizard can't pull that spell out of a Hat of Many Spells, or "".
func PullReason(b *Build, sheet *CharacterSheet, item ItemRecord, spell CohortSpell) string {
	level, b := wizardPart(b, CasterClassLevel(sheet))
	switch {
	case b == nil:
		return "Only a Wizard can pull a spell out of the Hat of Many Spells."
	case item.Strained:
		return "You have pulled a spell out of the Hat of Many Spells since your last rest."
	case !hatHolds(spell):
		return spell.Label + " can't be pulled out of the Hat of Many Spells. It gives a Wizard spell of level 1 or higher, but none that costs more than 1,000 GP or that answers something as a Reaction."
	case knowsSpell(b, level, spell.ID):
		return "You know " + spell.Label + " already. The hat gives a spell that you don't know."
	case spell.Level > min(9, (level+1)/2):
		return fmt.Sprintf("%s has level %d, and you can't cast spells of that level yet.", spell.Label, spell.Level)
	case CastSlotsLeft(sheet, spell.Level) < 1:
		return fmt.Sprintf("It takes a level %d spell slot, and you have none left.", spell.Level)
	}
	return ""
}

func wizardPart(b *Build, level int) (int, *Build) {
	switch {
	case b.Multi() && b.Is("wizard"):
		part, own := b.Part("wizard", level)
		return own, part
	case !b.Is("wizard"):
		return 0, nil
	}
	return level, b
}

// knowsSpell reports a spell that is in the Wizard's spellbook, wherever that is, or that
// they have prepared.
func knowsSpell(b *Build, level int, id string) bool {
	return b.Features != nil && b.Features.Spellbook != nil && slices.Contains(b.Features.Spellbook.Book, id) || CohortEntitledAt(b, level, id)
}

// hatHolds reports a spell that the hat gives. A spell that answers something at once has
// nothing to answer when it comes out of a hat.
func hatHolds(spell CohortSpell) bool {
	pieces, _ := SpellPieces(spell.ID)
	return spell.Level > 0 && spell.ID != WishSpell && SpellOnClassList("wizard", spell.ID) && (spell.Level > WishDuplicateMaxLevel || WishDuplicates(spell.ID)) &&
		!slices.ContainsFunc(pieces, func(p SpellPiece) bool { return p.GP > hatMostGP })
}

// PullSpells are the spells that the Wizard can try to pull out of the hat now, by name.
func PullSpells(b *Build, sheet *CharacterSheet, item ItemRecord) []Spell {
	if spellItemReason(item.ItemFacts) != "" {
		return nil
	}
	var out []Spell
	for _, contract := range cohortSpellContracts() {
		if spell, ok := ItemSpell(contract.ID, contract.Level); ok && PullReason(b, sheet, item, contract) == "" {
			out = append(out, spell)
		}
	}
	return out
}

// FailedPull is the record of a spell that didn't come out of the hat. It takes the slot.
func FailedPull(b *Build, sheet *CharacterSheet, entry string, use *SpellItemUse, slot, now int) (*CohortCastReceipt, error) {
	r := failedCast(b, sheet, entry, now)
	if CastSlotsLeft(sheet, slot) < 1 {
		return nil, fmt.Errorf("slot unavailable")
	}
	spendSlot(b, sheet, slot)
	r.SlotLevel, r.SlotsAfter = slot, r.SlotsBefore-1
	r.Charges, r.SourceIDs = use, []string{itemSource(HatOfManySpellsID), SpellsFromItemsSource}
	r.Reason = fmt.Sprintf("%s: it doesn't come out of the hat, and the level %d spell slot is spent.%s", r.Label, slot, use.Line())
	return r, nil
}
