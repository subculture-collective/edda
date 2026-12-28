package srd521

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Items that cast spells (SRD 5.2.1 PDF pp. 205-206 and 209-251; adapted, see
// Attribution): an item casts from its charges, once until the next dawn or at
// will. The item sets the spell's level and usually its save DC, spends no spell
// slot and needs no component at all. Whoever is attuned to it knows its charges.
const (
	WandOfBindingID        = "wand-of-binding"
	WandOfFearID           = "wand-of-fear"
	WandOfFireballsID      = "wand-of-fireballs"
	WandOfLightningBoltsID = "wand-of-lightning-bolts"
	WandOfParalysisID      = "wand-of-paralysis"
	WandOfPolymorphID      = "wand-of-polymorph"
	WandOfWebID            = "wand-of-web"

	BootsOfLevitationID     = "boots-of-levitation"
	CapeOfTheMountebankID   = "cape-of-the-mountebank"
	CloakOfArachnidaID      = "cloak-of-arachnida"
	ChimeOfOpeningID        = "chime-of-opening"
	CircletOfBlastingID     = "circlet-of-blasting"
	CrystalBallID           = "crystal-ball"
	CrystalBallOfMindsID    = "crystal-ball-of-mind-reading"
	CrystalBallOfTelepathID = "crystal-ball-of-telepathy"
	CrystalBallOfTruthID    = "crystal-ball-of-true-seeing"
	EyesOfCharmingID        = "eyes-of-charming"
	HatOfDisguiseID         = "hat-of-disguise"
	HelmOfLanguagesID       = "helm-of-comprehending-languages"
	HelmOfTelepathyID       = "helm-of-telepathy"
	HelmOfTeleportationID   = "helm-of-teleportation"
	MedallionOfThoughtsID   = "medallion-of-thoughts"
	RingOfAnimalsID         = "ring-of-animal-influence"
	RingOfTelekinesisID     = "ring-of-telekinesis"
	RingOfWaterWalkingID    = "ring-of-water-walking"
	RingOfThreeWishesID     = "ring-of-three-wishes"
	RodOfResurrectionID     = "rod-of-resurrection"

	PotionOfAnimalFriendshipID = "potion-of-animal-friendship"
	PotionOfClairvoyanceID     = "potion-of-clairvoyance"
	PotionOfMindReadingID      = "potion-of-mind-reading"
	OilOfEtherealnessID        = "oil-of-etherealness"

	StaffOfCharmingID  = "staff-of-charming"
	StaffOfFireID      = "staff-of-fire"
	StaffOfFrostID     = "staff-of-frost"
	StaffOfHealingID   = "staff-of-healing"
	StaffOfInsectsID   = "staff-of-swarming-insects"
	StaffOfWoodlandsID = "staff-of-the-woodlands"
	WandOfTheWarMageID = "wand-of-the-war-mage-1-2-or-3"

	// SpellsFromItemsSource is the rule for a spell cast from an item.
	SpellsFromItemsSource = prefix + "magic-items/spells-cast-from-items"

	// wandFearFeet is the length of the Wand of Fear's Cone. The spell's own is
	// 30 feet.
	wandFearFeet = 60

	// lastChargeDie is rolled when the last charge is spent. On a 1 the item is
	// destroyed.
	lastChargeDie = 20
)

// recharge is what an item holds and what it regains each dawn, up to max.
type recharge struct {
	max, die, plus int
	// full says it regains everything, and dusk that it does so at dusk.
	full, dusk bool
}

// dawns reports an item that regains charges at dawn.
func (r recharge) dawns() bool { return r.max > 0 && (r.full || r.die > 0 || r.plus > 0) }

// text is what the item regains, in words.
func (r recharge) text() string {
	when := "dawn"
	if r.dusk {
		when = "dusk"
	}
	switch {
	case r.full:
		return "regains them all each " + when
	case r.die > 0 && r.plus > 0:
		return fmt.Sprintf("regains 1d%d + %d each %s", r.die, r.plus, when)
	case r.die > 0:
		return fmt.Sprintf("regains 1d%d each %s", r.die, when)
	case r.plus > 0:
		return fmt.Sprintf("regains %d each %s", r.plus, when)
	}
	return "regains none"
}

// itemPlace is where an item must be to cast.
type itemPlace int

const (
	placeHeld itemPlace = iota
	placeWorn
	// placeTouched is anywhere its owner carries it.
	placeTouched
)

// spellItem is one item that casts spells.
type spellItem struct {
	recharge
	// dose is the casting time of a potion or an oil, which is used up as it casts, or "".
	dose  string
	place itemPlace
	// slot is the place only one worn item can take.
	slot string
	// open says anyone can use it without attunement; caster that only a
	// spellcaster can attune to it, and classes that only these classes can.
	open, caster bool
	classes      []string
	// staff says it is also a Quarterstaff in the hand, with this bonus to its
	// attack and damage rolls.
	staff  bool
	weapon int
	// held is what it gives while it is held.
	held wornEffect
	// ends is what a 1 after the last charge does to it. With uses the item has a
	// number of uses instead of charges: it happens at the last one, with no roll,
	// and the item stays.
	ends string
	uses bool
	// sure says the last charge does that without a roll.
	sure bool
	// plain says it then loses its magic and stays as an ordinary object.
	plain bool
	// also is what else the item gives, which Edda tells and doesn't play.
	also string
	// power is what the item gives in its own words, for one whose power is no spell.
	power  string
	spells []itemSpell
	// wild are the spells that can come out of an item whose magic a die decides.
	wild []itemSpell
	// stores is how many levels of spells it holds that others cast into it. It casts those
	// and no others.
	stores int
	// unit is what the item holds in place of charges: beads. gone says that it is used up
	// with the last one, and found how many whoever finds or buys it gets.
	unit  string
	gone  bool
	found foundDice
	// parts are what is on or in the item: gems, or patches. Each is known by its name.
	parts []itemPart
	// rolls names what is rolled when somebody gets the item, for a preview: "number of
	// beads".
	rolls string
	// contents rolls the parts, for an item whose parts come from a table.
	contents func(dice Dice) (map[string]int, error)
}

// foundDice are the dice that say how many of something an item holds.
type foundDice struct{ count, die, plus int }

// roll is how many it holds.
func (f foundDice) roll(dice Dice) (int, error) {
	if f.die == 0 {
		return f.plus, nil
	}
	_, total, err := RollCohortDice(f.count, f.die, dice)
	return total + f.plus, err
}

// itemPart is one kind of part: its name, the plural, how many an item is found with, and
// the most that it can have.
type itemPart struct {
	name, plural string
	found        foundDice
	most         int
	// rare is a part that an item has none of unless somebody rolled its contents.
	rare bool
}

// ItemPartsKey holds what is on or in an item.
const ItemPartsKey = "srd521_parts"

// partsOf reads the parts of an item. An item with parts and none saved has the most of
// each. It is false for parts that the item can't have.
func partsOf(id string, saved map[string]int) (map[string]int, bool) {
	kinds := spellItems[id].parts
	if len(kinds) == 0 {
		return nil, len(saved) == 0
	}
	out := map[string]int{}
	for _, kind := range kinds {
		n, ok := saved[kind.name]
		if saved == nil && !kind.rare {
			n = kind.most
		} else if ok && (n < 0 || n > kind.most) {
			return nil, false
		}
		out[kind.name] = n
	}
	for name := range saved {
		if !slices.ContainsFunc(kinds, func(p itemPart) bool { return p.name == name }) {
			return nil, false
		}
	}
	return out, true
}

// partsText says what an item still has on or in it, for whoever owns it.
func partsText(id string, parts map[string]int) string {
	var has []string
	for _, kind := range spellItems[id].parts {
		if n := parts[kind.name]; n > 0 {
			has = append(has, kind.count(n))
		}
	}
	switch {
	case len(spellItems[id].parts) == 0:
		return ""
	case len(has) == 0:
		return "; nothing is left of what it held"
	}
	return "; it has " + joinWords(has)
}

func (p itemPart) count(n int) string {
	if p.name == p.plural { // "13 cards" counts itself
		return p.name
	}
	if n == 1 {
		return "1 " + p.name
	}
	return fmt.Sprintf("%d %s", n, cmp.Or(p.plural, p.name+"s"))
}

// RollContents rolls what the item holds when somebody finds or buys it, as its record
// keeps it. It is nil for an item that always holds the same.
func RollContents(id string, dice Dice) (map[string]any, error) {
	item := spellItems[id]
	switch {
	case id == CubicGateID:
		planes, err := RollSides(dice)
		return map[string]any{ItemPlanesKey: planes}, err
	case id == CarpetOfFlyingID:
		return rollCarpet(dice)
	case item.contents != nil:
		parts, err := item.contents(dice)
		return map[string]any{ItemPartsKey: parts}, err
	case item.found != foundDice{}:
		n, err := item.found.roll(dice)
		return map[string]any{ItemChargesKey: n}, err
	case len(item.parts) > 0:
		parts := map[string]int{}
		for _, kind := range item.parts {
			n, err := kind.found.roll(dice)
			if err != nil {
				return nil, err
			}
			parts[kind.name] = n
		}
		return map[string]any{ItemPartsKey: parts}, nil
	}
	return nil, nil
}

// itemSpell is one spell an item casts, or a power of its own.
type itemSpell struct {
	id string
	// cost is the charges it takes. most is the charges it can take: each one
	// above cost raises the spell's level by one. 0 allows no more than cost.
	cost, most int
	// daily says the item casts it once until the next dawn. With no cost and not
	// daily it casts it at will.
	daily bool
	// dc is the item's save DC and attack its attack bonus.
	dc, attack int
	// thrown says that its attack roll uses the user's Dexterity and Proficiency Bonus.
	thrown bool
	// feet is the size of the spell's area where the item changes it, and reach its range.
	feet, reach int
	// choices are the only options the item gives the spell, or empty for all.
	choices []string
	// time is the casting time where the item changes it, or "".
	time string
	// at is the level the item casts it at, or 0 for the spell's own. free says that it
	// needs no Concentration, and seconds how long it lasts where the item says so.
	at      int
	free    bool
	seconds int
	// self limits it to its user, and beasts to Beasts.
	self, beasts bool
	// dark says it works only in Dim Light or Darkness, and mind that whoever changes shape
	// with it keeps their Intelligence, Wisdom and Charisma.
	dark, mind bool
	// check is the DC of the Intelligence (Arcana) check that its user makes first, or 0. A
	// failure casts nothing, and does what fails says, or what an Amulet of the Planes does.
	check int
	fails string
	// rest is the die of the hours before the item can do it again, and hours are added to
	// that. Both are 0 for one that needs no rest.
	rest, hours int
	// part names what of the item this takes, or "" for nothing: one of it is used up, or
	// with daily, one of it does nothing more until the next dawn. stays says that it is not
	// used up either way.
	part  string
	stays bool
	// note is what the item adds to the spell.
	note string
	// wears is the percentage by which each use raises the chance that the next one before
	// a dawn fails, which destroys the item.
	wears int
	// gaze is the DC of the Charisma saving throw that its user makes for control of the
	// item, or 0, and ruled says that it takes that control.
	gaze  int
	ruled bool
	// gp is what the supplies cost, scholar says that it needs somebody who can read a
	// Manual of Golems, and burns that the item is gone afterwards.
	gp             int
	scholar, burns bool
	// stored is the spell that somebody cast into the item, or nil.
	stored *StoredSpell
	// pending is what the item keeps of a spell that has come out of it, or nil.
	pending *PendingSpell
}

// castingWand is a wand of 7 charges that can crumble.
func castingWand(caster bool, spells ...itemSpell) spellItem {
	return spellItem{recharge: wandCharges, caster: caster, ends: "crumbles into ashes", spells: spells}
}

// castingStaff is a staff of 10 charges that casts with its user's own values.
func castingStaff(ends string, spells ...itemSpell) spellItem {
	return spellItem{recharge: recharge{max: 10, die: 6, plus: 4}, staff: true, classes: staffClasses, ends: ends, spells: spells}
}

// resisting is a staff only four classes attune to, which gives a Resistance.
func (i spellItem) resisting(damage string) spellItem {
	i.classes, i.held = []string{"druid", "sorcerer", "warlock", "wizard"}, wornEffect{damage: damage}
	return i
}

// crystalBall casts Scrying. sensor is what a greater one gives its user while the spell
// lasts, and through are the spells that it casts through the spell's sensor.
func crystalBall(sensor string, through ...itemSpell) spellItem {
	ball := spellItem{place: placeTouched, spells: append([]itemSpell{{id: ScryingSpell, dc: 17}}, through...)}
	if sensor != "" {
		ball.also, ball.spells[0].note = "while the Scrying lasts you "+sensor, "You "+sensor+"."
	}
	return ball
}

var (
	wandCharges = recharge{max: 7, die: 6, plus: 1}
	// detectionCharges are the Wand of Magic Detection's: 3, and 1d3 each dawn.
	detectionCharges = recharge{max: WandMaxCharges, die: 3}
	// staffClasses are the full casters, who alone attune to most staffs.
	staffClasses = []string{"bard", "cleric", "druid", "sorcerer", "warlock", "wizard"}
	// spellItems are the items Edda plays, by catalogue family.
	spellItems = merge(wildItems, wonderItems, strikeItems, regalia, willfulItems, holeItems, usefulItems, map[string]spellItem{
		WandOfBindingID:        castingWand(false, itemSpell{id: HoldMonsterSpell, cost: 5, dc: 17}, itemSpell{id: HoldPersonSpell, cost: 2, dc: 17}),
		WandOfFearID:           castingWand(false, itemSpell{id: CommandSpell, cost: 1, dc: 15, choices: []string{CommandFlee, CommandGrovel}}, itemSpell{id: FearSpell, cost: 3, dc: 15, feet: wandFearFeet}),
		WandOfFireballsID:      castingWand(true, itemSpell{id: FireballSpell, cost: 1, most: 3, dc: 15}),
		WandOfLightningBoltsID: castingWand(true, itemSpell{id: LightningBoltSpell, cost: 1, most: 3, dc: 15}),
		WandOfParalysisID:      castingWand(true, itemSpell{id: WandOfParalysisID, cost: 1, dc: 15}),
		WandOfPolymorphID:      castingWand(true, itemSpell{id: PolymorphSpell, cost: 1, dc: 15}),
		WandOfWebID:            castingWand(true, itemSpell{id: WebSpell, cost: 1, dc: 13}),

		BootsOfLevitationID: {place: placeWorn, slot: slotFeet, spells: []itemSpell{{id: LevitateSpell, choices: []string{FloatSelf}}}},
		CloakOfArachnidaID: {place: placeWorn, slot: slotCloak, held: wornEffect{damage: "poison", climbs: true, immune: []string{WebSource}},
			spells: []itemSpell{{id: WebSpell, daily: true, dc: 13, note: "The webs fill twice the spell's normal area: two 20-foot Cubes side by side."}}},
		CloakOfTheBatID: {place: placeWorn, slot: slotCloak, held: wornEffect{advantage: []string{"stealth"}},
			spells: []itemSpell{{id: PolymorphSpell, daily: true, self: true, dark: true, mind: true, choices: []string{"bat"}, note: "You keep your Intelligence, Wisdom and Charisma as a Bat."}}},
		CapeOfTheMountebankID: {place: placeWorn, slot: slotCloak, open: true, spells: []itemSpell{{id: DimensionDoorSpell, daily: true, note: "You leave a cloud of smoke: the space you left is Lightly Obscured until the end of your next turn."}}},
		ChimeOfOpeningID:      {recharge: recharge{max: 10}, place: placeTouched, open: true, uses: true, ends: "cracks and is useless", spells: []itemSpell{{id: KnockSpell, cost: 1, note: "The chime's clear tone, audible out to 300 feet, replaces the spell's knock."}}},
		CircletOfBlastingID:   {place: placeWorn, slot: slotHeadwear, open: true, spells: []itemSpell{{id: ScorchingRaySpell, daily: true, attack: 5}}},
		EyesOfCharmingID:      {recharge: recharge{max: 3, full: true}, place: placeWorn, slot: slotLenses, spells: []itemSpell{{id: CharmPersonSpell, cost: 1, most: 3, dc: 13}}},
		HatOfDisguiseID:       {place: placeWorn, slot: slotHeadwear, spells: []itemSpell{{id: DisguiseSelfSpell, note: "The spell ends if you take off the hat."}}},
		HelmOfLanguagesID:     {place: placeWorn, slot: slotHeadwear, open: true, spells: []itemSpell{{id: ComprehendLanguagesSpell}}},
		HelmOfTelepathyID:     {place: placeWorn, slot: slotHeadwear, also: "you have telepathy out to 30 feet", spells: []itemSpell{{id: DetectThoughtsSpell, daily: true}, {id: SuggestionSpell, daily: true, dc: 13}}},
		AmuletOfThePlanesID:   {place: placeWorn, spells: []itemSpell{{id: PlaneShiftSpell, check: AmuletDC}}},
		CubeOfForceID: {recharge: recharge{max: 10, die: 6}, place: placeTouched, spells: []itemSpell{{id: MageArmorSpell, cost: 1}, {id: ShieldSpell, cost: 1}, {id: TinyHutSpell, cost: 3},
			{id: PrivateSanctumSpell, cost: 4}, {id: ResilientSphereSpell, cost: 4, dc: 17}, {id: WallOfForceSpell, cost: 5}}},
		CubicGateID: {recharge: detectionCharges, place: placeTouched, open: true, spells: []itemSpell{{id: GateSpell, cost: 1}, {id: PlaneShiftSpell, cost: 1}}},
		WellOfManyWorldsID: {place: placeTouched, open: true,
			power:  fmt.Sprintf("you can take a Magic action to unfold it on a solid surface, where it is a portal, %d feet across, to a place on another plane or world that the GM chooses; it stays open until somebody folds the cloth up, and it can't open another portal for 1d%d hours", WellFeet, wellRestDie),
			spells: []itemSpell{{id: WellOfManyWorldsID, rest: wellRestDie}}},
		HelmOfTeleportationID: {recharge: recharge{max: 3, die: 3}, place: placeWorn, slot: slotHeadwear, spells: []itemSpell{{id: TeleportSpell, cost: 1}}},
		MedallionOfThoughtsID: {recharge: recharge{max: 5, die: 4}, place: placeWorn, spells: []itemSpell{{id: DetectThoughtsSpell, cost: 1, dc: 13}}},
		RingOfAnimalsID:       {recharge: recharge{max: 3, die: 3}, place: placeWorn, open: true, spells: []itemSpell{{id: AnimalFriendshipSpell, cost: 1, dc: 13}, {id: FearSpell, cost: 1, dc: 13, beasts: true, note: "It affects only Beasts."}, {id: SpeakWithAnimalsSpell, cost: 1}}},
		RingOfTelekinesisID:   {place: placeWorn, spells: []itemSpell{{id: TelekinesisSpell}}},
		RingOfThreeWishesID:   {recharge: recharge{max: 3}, place: placeWorn, open: true, sure: true, ends: "loses its magic and is an ordinary ring", plain: true, spells: []itemSpell{{id: WishSpell, cost: 1}}},
		RingOfWaterWalkingID:  {place: placeWorn, open: true, spells: []itemSpell{{id: WaterWalkSpell, self: true}}},
		RodOfResurrectionID:   {recharge: recharge{max: 5, plus: 1}, ends: "disappears in a harmless burst of radiance", spells: []itemSpell{{id: HealSpell, cost: 1}, {id: ResurrectionSpell, cost: 5}}},

		// A potion casts as it is drunk, and an oil when it is on its user or on the ground.
		PotionOfAnimalFriendshipID: {dose: CastingBonusAction, place: placeTouched, open: true, spells: []itemSpell{{id: AnimalFriendshipSpell, at: 3, dc: 13}}},
		PotionOfClairvoyanceID:     {dose: CastingBonusAction, place: placeTouched, open: true, spells: []itemSpell{{id: ClairvoyanceSpell, free: true}}},
		PotionOfMindReadingID:      {dose: CastingBonusAction, place: placeTouched, open: true, spells: []itemSpell{{id: DetectThoughtsSpell, dc: 13, free: true, seconds: 600}}},
		OilOfEtherealnessID:        {dose: CastingTenMinutes, place: placeTouched, open: true, spells: []itemSpell{{id: EtherealnessSpell, seconds: potionHour}}},
		OilOfSlipperinessID:        {dose: CastingAction, place: placeTouched, open: true, spells: []itemSpell{{id: GreaseSpell, seconds: 8 * potionHour}}},

		StaffOfFireID:  castingStaff("crumbles into cinders and is gone", itemSpell{id: BurningHandsSpell, cost: 1}, itemSpell{id: FireballSpell, cost: 3}, itemSpell{id: WallOfFireSpell, cost: 4}).resisting("fire"),
		StaffOfFrostID: castingStaff("turns to water and is gone", itemSpell{id: ConeOfColdSpell, cost: 5}, itemSpell{id: FogCloudSpell, cost: 1}, itemSpell{id: IceStormSpell, cost: 4}, itemSpell{id: WallOfIceSpell, cost: 4}).resisting("cold"),
		StaffOfHealingID: {recharge: recharge{max: 10, die: 6, plus: 4}, staff: true, classes: []string{"bard", "cleric", "druid"}, ends: "vanishes in a flash of light, lost forever",
			spells: []itemSpell{{id: CureWoundsSpell, cost: 1, most: 4}, {id: LesserRestoration, cost: 2}, {id: MassCureWoundsSpell, cost: 5}}},
		StaffOfInsectsID: castingStaff("is consumed by a swarm of insects, which then disperses", itemSpell{id: GiantInsectSpell, cost: 4}, itemSpell{id: InsectPlagueSpell, cost: 5}),
		StaffOfCharmingID: {recharge: recharge{max: 10, die: 8, plus: 2}, staff: true, classes: staffClasses, ends: "crumbles to dust and is gone",
			spells: []itemSpell{{id: CharmPersonSpell, cost: 1}, {id: CommandSpell, cost: 1}, {id: ComprehendLanguagesSpell, cost: 1}}},
		StaffOfWoodlandsID: {recharge: recharge{max: 6, die: 6}, staff: true, weapon: 2, held: wornEffect{spellAttack: 2}, classes: []string{"druid"}, ends: "loses its magic and is an ordinary Quarterstaff", plain: true,
			spells: []itemSpell{{id: AnimalFriendshipSpell, cost: 1}, {id: AwakenSpell, cost: 5}, {id: BarkskinSpell, cost: 2}, {id: LocateAnimalsOrPlants, cost: 2}, {id: PassWithoutTrace, cost: 2}, {id: SpeakWithAnimalsSpell, cost: 1}, {id: SpeakWithPlantsSpell, cost: 3}, {id: WallOfThornsSpell, cost: 6}}},

		CrystalBallID:           crystalBall(""),
		CrystalBallOfMindsID:    crystalBall("", itemSpell{id: SensorThoughts, dc: 17}),
		CrystalBallOfTelepathID: crystalBall("can speak by telepathy with the creatures that its sensor sees within 30 feet of it", itemSpell{id: SensorSuggestion, daily: true, dc: 17}),
		CrystalBallOfTruthID:    crystalBall("have Truesight with a range of 120 feet centered on its sensor"),

		SendingStonesID:        {place: placeTouched, open: true, also: "the stones are a pair, and whoever bears the other one hears you", spells: []itemSpell{{id: StoneSending, daily: true}}},
		WandOfMagicDetectionID: {recharge: detectionCharges, open: true, spells: []itemSpell{{id: DetectMagicID, cost: 1}}},
		WandOfSecretsID:        {recharge: detectionCharges, open: true, spells: []itemSpell{{id: WandOfSecretsID, cost: 1}}},
		WandOfEnemyDetectionID: castingWand(false, itemSpell{id: WandOfEnemyDetectionID, cost: 1}),
	})
)

// itemPowers are powers of items that play like a spell and are none: nothing
// is cast, and no class has them.
var itemPowers = map[string]CohortSpell{
	WandOfParalysisID:  {ID: WandOfParalysisID, Label: "Paralyzing Ray", Casting: CastingAction, RangeFeet: 60, NoVerbal: true},
	WellOfManyWorldsID: {ID: WellOfManyWorldsID, Label: "Well of Many Worlds", Casting: CastingAction, RangeFeet: 5, NoVerbal: true},
}

func init() {
	afflictions[WandOfParalysisID] = Affliction{Source: SourceID(WandOfParalysisID), Ability: "constitution", Seconds: 60, Repeat: true}
}

// IsItemPower reports an item's own power, which casts no spell.
func IsItemPower(id string) bool { _, ok := itemPowers[id]; return ok && toldItems[id].casts == "" }

// IsSpellItem reports an item that casts spells.
func IsSpellItem(id string) bool { _, ok := spellItems[id]; return ok }

// rechargeOf is what the item holds and regains: a spell item, a Ring of
// Evasion, or one of the two wands that need no Attunement.
func rechargeOf(id string) recharge {
	switch id {
	case MissileWandID:
		return wandCharges
	}
	if worn := wornEffects[id].charges; worn.max > 0 {
		return worn
	}
	return spellItems[id].recharge
}

// daily reports an item whose uses since the last dawn count: it casts a spell once until
// the next one, or wears out with each.
func (i spellItem) daily() bool {
	return slices.ContainsFunc(i.spells, func(s itemSpell) bool { return s.daily || s.wears > 0 })
}

// SpellItems are the ids of the items that cast spells.
func SpellItems() []string {
	ids := slices.Collect(maps.Keys(spellItems))
	for i, id := range ids {
		ids[i], _, _ = strings.Cut(id, "/")
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// ClockItems are the ids of the items that campaign time changes: those a dawn
// recharges, the Belt of Dwarvenkind and the Ring of Regeneration.
func ClockItems() []string {
	ids := append(slices.DeleteFunc(SpellItems(), func(id string) bool { return !spellItems[id].dawns() && !spellItems[id].daily() }), MissileWandID, BeltOfDwarvenkindID, RingOfRegenerationID)
	for _, id := range slices.Sorted(maps.Keys(wornEffects)) {
		if wornEffects[id].charges.dawns() {
			ids = append(ids, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(wornPowers)) {
		if wornPowers[id].Daily {
			ids = append(ids, id)
		}
	}
	return ids
}

// MaxCharges is how many charges the item holds, or 0 for an item with none.
func MaxCharges(id string) int { return rechargeOf(id).max }

// KnownCharges is what an item has left and what it holds, for whoever is
// attuned to it. Nobody else knows: most is then 0.
func KnownCharges(properties []byte) (charges *int, most int) {
	item, ok := ReadMagicItem(properties)
	if !ok || !item.Attuned || item.Family == MissileWandID || MaxCharges(item.Family) == 0 {
		return nil, 0
	}
	record, ok := DecodeItemRecord("", properties, true, false)
	if !ok {
		return nil, 0
	}
	return record.Charges, MaxCharges(item.Family)
}

// Recharge applies the dawns the item hasn't had: it regains charges, and its
// daily spells can be cast again. It rolls nothing for a full item and still
// records the event.
func Recharge(item *ItemFacts, events []WandRechargeEvent, dice Dice) ([]ItemRecharge, error) {
	r := rechargeOf(item.ID)
	charged := r.dawns() && item.Charges != nil && *item.Charges >= 0 && *item.Charges <= r.max
	if !charged && len(item.Spent) == 0 {
		return nil, nil
	}
	var out []ItemRecharge
	for _, event := range events {
		if slices.Contains(item.Recharged, event.ID) {
			continue
		}
		recharged := ItemRecharge{ItemID: item.Instance, Spells: item.Spent, WandRecharge: WandRecharge{EventID: event.ID, SourceIDs: []string{itemSource(item.ID)}}}
		if charged {
			before, after := *item.Charges, *item.Charges
			switch {
			case before == r.max:
			case r.full:
				after = r.max
			default:
				if r.die > 0 {
					roll := dice.Intn(r.die)
					if roll < 0 || roll >= r.die {
						return nil, fmt.Errorf("invalid item recharge die")
					}
					recharged.Die = roll + 1
				}
				after = min(r.max, before+recharged.Die+r.plus)
			}
			recharged.Before, recharged.After, item.Charges = before, after, &after
		}
		item.Spent, item.Recharged = nil, RecordRecharge(item.Recharged, event.ID)
		out = append(out, recharged)
	}
	return out, nil
}

// itemSource is the item's SRD identity in receipts.
func itemSource(id string) string {
	if id == MissileWandID {
		return MissileWandSource
	}
	id, _, _ = strings.Cut(id, "/")
	return prefix + "magic-items/" + id
}

// level is the lowest level the item casts the spell at: the spell's own.
func (s itemSpell) level() int {
	spell, _ := itemSpellRecord(s.id)
	return cmp.Or(s.at, spell.Level)
}

// spent reports a spell that the item can't cast before the next dawn, or for which nothing
// of it is left.
func (s itemSpell) spent(item ItemFacts) bool {
	times := 1
	if s.part != "" {
		if times = item.Parts[s.part]; times == 0 {
			return true
		}
	}
	return s.daily && s.used(item) >= times
}

// used is how often the item did this since the last dawn.
func (s itemSpell) used(item ItemFacts) int {
	used := 0
	for _, id := range item.Spent {
		if id == s.id {
			used++
		}
	}
	return used
}

// levels are the spell levels the item can cast it at with what it has left.
func (s itemSpell) levels(item ItemFacts) []int {
	if s.spent(item) || s.refuses(item) != "" {
		return nil
	}
	if s.cost == 0 {
		return []int{s.level()}
	}
	var out []int
	for spent := s.cost; spent <= max(s.cost, s.most) && spent <= *item.Charges; spent++ {
		out = append(out, s.level()+spent-s.cost)
	}
	return out
}

// spellItemReason says why nothing can be cast from the item now, or "".
func spellItemReason(item ItemFacts) string {
	name, use := itemLabel(item.ID), spellItems[item.ID]
	switch {
	case !item.Owned || !IsSpellItem(item.ID):
		return "Edda casts no spell from that item."
	case !use.open && !item.Attuned:
		return "You must be attuned to the " + name + "."
	case use.place == placeHeld && !item.Held:
		return "You must hold the " + name + "."
	case use.place == placeWorn && !item.Worn:
		if item.ID == ReserveStoneID {
			return "The " + name + " must orbit your head."
		}
		return "You must wear the " + name + "."
	case use.max > 0 && (item.Charges == nil || *item.Charges < 0 || *item.Charges > use.max):
		return "The charges of the " + name + " are not known."
	}
	return ""
}

// SpellItemCasting is the item's casting of the spell at the level, or at its
// lowest for level 0. reason says why it can't cast it now.
func SpellItemCasting(item ItemFacts, spell CohortSpell, level int) (casting *ItemCasting, reason string) {
	if reason := spellItemReason(item); reason != "" {
		return nil, reason
	}
	name, known := itemLabel(item.ID), item.casts()
	// An item can hold the same spell twice, at different levels.
	i := slices.IndexFunc(known, func(s itemSpell) bool {
		return s.id == spell.ID && (s.stored == nil || level == 0 || s.at == level)
	})
	// An item that casts Wish duplicates other spells with it, at their own level.
	wish := i < 0 && spell.ID != WishSpell && slices.ContainsFunc(known, func(s itemSpell) bool { return s.id == WishSpell })
	if wish {
		if !WishDuplicates(spell.ID) {
			return nil, "A Wish can't duplicate " + spell.Label + " in Edda."
		}
		i = slices.IndexFunc(known, func(s itemSpell) bool { return s.id == WishSpell })
	}
	if i < 0 && item.ID == HatOfManySpellsID {
		return &ItemCasting{Label: name, Source: itemSource(item.ID), Spell: spell.ID, Level: spell.Level, PaidSlot: spell.Level, Pulled: true, CheckDC: 10 + spell.Level,
			Fails: "the spell doesn't come out of the hat, and 1d100 decides what does"}, ""
	}
	if i < 0 {
		does := "cast "
		if SpellStoreSize(item.ID) > 0 {
			does = "hold "
		}
		return nil, "The " + name + " does not " + does + spell.Label + "."
	}
	s := known[i]
	lowest := s.level()
	if wish {
		lowest = spell.Level
	}
	if level == 0 {
		level = lowest
	}
	cost := s.cost + level - lowest
	if reason := s.refuses(item); reason != "" {
		return nil, reason
	}
	switch {
	case cost < s.cost || cost > max(s.cost, s.most):
		return nil, "The " + name + " does not cast " + spell.Label + " at that level."
	case s.spent(item) && !s.daily, s.part != "" && item.Parts[s.part] == 0:
		return nil, "The " + name + " has no " + s.part + " left."
	case s.spent(item) && IsItemPower(spell.ID):
		return nil, "The " + name + " can't do that again until the next dawn."
	case s.spent(item):
		return nil, "The " + name + " can't cast " + spell.Label + " again until the next dawn."
	case cost > 0 && cost > *item.Charges && !item.countsShown():
		return nil, "The " + name + " has too few " + strings.TrimPrefix(spellItems[item.ID].count(0), "0 ") + " left for this."
	case cost > 0 && cost > *item.Charges:
		return nil, fmt.Sprintf("The %s has %s left, and this takes %d.", name, spellItems[item.ID].count(*item.Charges), cost)
	}
	return &ItemCasting{Label: name, Source: itemSource(item.ID), Spell: spell.ID, Wish: wish, Level: level, SaveDC: s.dc, Attack: s.attack, Thrown: s.thrown, Charges: cost, Daily: s.daily, AreaFeet: s.feet, Reach: s.reach, Choices: s.choices, Dose: spellItems[item.ID].dose, Time: s.time, Free: s.free, Seconds: s.seconds, Self: s.self, Beasts: s.beasts, CheckDC: s.check, Fails: s.fails, Note: s.note, Stored: s.stored, Dark: s.dark, Mind: s.mind,
		Wears: min(100, s.wears*s.used(item)), Gaze: s.gaze, GP: s.gp, Scholar: s.scholar, Pending: s.pending}, ""
}

// SpellItemSpells are the spells the item can cast now, as a caster's sheet lists
// a spell they have.
func SpellItemSpells(item ItemFacts) []Spell {
	if spellItemReason(item) != "" {
		return nil
	}
	var out []Spell
	for _, s := range item.casts() {
		levels := s.levels(item)
		spell, ok := ItemSpell(s.id, s.level())
		if !ok || len(levels) == 0 {
			continue
		}
		if s.level() > 0 {
			spell.SlotLevels = levels
		}
		spell.GrantedAction = IsItemPower(s.id)
		if len(s.choices) > 0 {
			spell.Choices = slices.DeleteFunc(spell.Choices, func(c SpellChoice) bool { return !slices.Contains(s.choices, c.ID) })
		}
		if i := slices.IndexFunc(out, func(o Spell) bool { return o.ID == spell.ID }); i >= 0 {
			// The item holds it twice.
			out[i].SlotLevels = append(out[i].SlotLevels, levels...)
			slices.Sort(out[i].SlotLevels)
			out[i].SlotLevels = slices.Compact(out[i].SlotLevels)
			continue
		}
		out = append(out, spell)
	}
	return out
}

// countsShown reports that the item's holder knows how many charges are left: whoever is
// attuned to an item learns that. A Wand of Magic Detection, which needs no Attunement, tells it.
func (i ItemFacts) countsShown() bool { return i.Attuned || i.ID == WandOfMagicDetectionID }

// CastNote says what casting the spell from the item costs and rolls.
func (c *ItemCasting) CastNote(item ItemFacts, spell CohortSpell) string {
	cast := "Cast " + spell.Label + " from the " + c.Label
	if c.Level > 0 {
		cast += fmt.Sprintf(" at level %d", c.Level)
	}
	switch c.Dose {
	case CastingBonusAction:
		cast = "Drink the " + c.Label + ", which casts " + spell.Label
		if c.Level > spell.Level {
			cast += fmt.Sprintf(" at level %d", c.Level)
		}
	case CastingTenMinutes:
		cast = "Apply the " + c.Label + " to yourself and what you wear and carry, which takes 10 minutes and has the effect of " + spell.Label
	case CastingAction:
		cast = "Pour the " + c.Label + " on the ground, where it has the effect of " + spell.Label
	}
	if IsItemPower(spell.ID) {
		cast = fmt.Sprintf("Use the %s: %s, which casts no spell", c.Label, spell.Label)
		if spell.Label == c.Label {
			cast = fmt.Sprintf("Use the %s, which casts no spell", c.Label)
		}
	}
	if area, ok := spell.Area(); ok && c.AreaFeet > 0 {
		cast += fmt.Sprintf(", in a %d-foot %s", c.AreaFeet, titleWord(area.Shape))
	}
	use, takes := spellItems[item.ID], "no spell slot and no component"
	switch {
	case c.Charges > 0 && item.countsShown():
		takes = fmt.Sprintf("%s of the %d left, no spell slot and no component", use.count(c.Charges), *item.Charges)
	case c.Charges > 0:
		takes = use.count(c.Charges) + ", no spell slot and no component"
	case c.Pulled:
		cast, takes = "Try to pull "+spell.Label+" out of the "+c.Label, fmt.Sprintf("a level %d spell slot and no component", c.PaidSlot)
	case c.Pending != nil:
		cast, takes = "Aim "+spell.Label+", which has come out of the "+c.Label, "no action, no spell slot and no component"
	}
	note := cast + ". It takes " + takes
	if c.Stored != nil {
		note += fmt.Sprintf("; save DC %d; %+d to hit; %s modifier %+d, all of whoever cast it into the %s. It leaves the %s", c.SaveDC, c.Attack, abilityLabels[c.Stored.Ability], c.Stored.Modifier, c.Label, c.Label)
	} else if waits := item.pending(); c.Pending != nil && waits != nil {
		if waits.dc > 0 {
			note += fmt.Sprintf("; save DC %d", c.SaveDC)
		}
	} else if i := slices.IndexFunc(use.spells, func(s itemSpell) bool { return s.id == spell.ID }); i >= 0 {
		// The caster's own values go without saying.
		if use.spells[i].dc > 0 {
			note += fmt.Sprintf("; save DC %d", c.SaveDC)
		}
		if use.spells[i].attack > 0 {
			note += fmt.Sprintf("; %+d to hit", c.Attack)
		}
	}
	note += "."
	power := IsItemPower(spell.ID)
	i := slices.IndexFunc(use.spells, func(s itemSpell) bool { return s.id == spell.ID })
	switch {
	case i >= 0 && use.spells[i].part != "" && c.Daily:
		note += " That " + use.spells[i].part + " can't cast it again until the next dawn."
	case c.Daily && power:
		note += " It can't do that again until the next dawn."
	case c.Daily:
		note += " It can't cast it again until the next dawn."
	case i >= 0 && use.spells[i].part != "" && !use.spells[i].stays:
		note += " It uses up one " + use.spells[i].part + "."
	}
	if i >= 0 && item.ID != WellOfManyWorldsID {
		if s := use.spells[i]; s.hours > 0 && s.rest == 0 {
			note += " It can't do that again for " + TimeLeft(s.hours*3600) + "."
		}
	}
	if c.Dose != "" {
		note += " It is used up."
		if c.Free {
			note += " The spell needs no Concentration."
		}
		if c.Seconds > 0 {
			note += " It lasts " + TimeLeft(c.Seconds) + "."
		}
	}
	if c.CheckDC > 0 {
		if c.Fails != "" {
			return note + fmt.Sprintf(" Make a DC %d Intelligence (Arcana) check first. On a failure %s.", c.CheckDC, c.Fails)
		}
		note += fmt.Sprintf(" Make a DC %d Intelligence (Arcana) check first. On a failure it casts nothing: you and each creature and object within %d feet of you go to a random place, most often on the plane you named.", c.CheckDC, AmuletFeet)
	}
	switch {
	case c.Harms > 0:
		return note + fmt.Sprintf(" But %s for %dd6 Psychic damage, and makes nothing.", c.Fails, c.Harms)
	case c.Gaze > 0:
		note += fmt.Sprintf(" Make a DC %d Charisma saving throw first. On a success you control the %s for as long as you are attuned to it. On a failure it has you Charmed for as long, and you can't end the Attunement.", c.Gaze, c.Label)
	case c.GP > 0:
		note += fmt.Sprintf(" The supplies cost %s, and you work without interruption for %d days with the book at hand, resting no more than 8 hours a day. Then it %s.", FormatCoinValue(int64(c.GP)*GoldValueCP), WorkDays(c.Time), use.ends)
	case c.Wears > 0:
		note += fmt.Sprintf(" It was used since the last dawn, so there is a %d percent chance that it doesn't work and tears.", c.Wears)
	case i >= 0 && use.spells[i].wears > 0:
		note += fmt.Sprintf(" Each further use before the next dawn adds a %d percent chance that it doesn't work and tears.", use.spells[i].wears)
	}
	if c.Note != "" {
		note += " " + c.Note
	}
	if c.Charges > 0 && c.Charges == *item.Charges && item.countsShown() && use.ends != "" {
		if use.gone {
			return note + " That is the last of them, and the " + c.Label + " is used up."
		}
		if use.uses {
			return note + " That is the last of them: the " + c.Label + " " + use.ends + "."
		}
		if use.sure {
			return note + " That is the last of them: the " + c.Label + " then " + use.ends + "."
		}
		note += " That is the last of them: 1d20 is rolled, and on a 1 the " + c.Label + " " + use.ends + "."
	}
	return note
}

// count words a number of the item's charges or uses.
func (i spellItem) count(n int) string {
	return countOf(i.word(), n)
}

// word is what the item holds: charges, uses or beads.
func (i spellItem) word() string {
	if i.uses {
		return cmp.Or(i.unit, "use")
	}
	return cmp.Or(i.unit, "charge")
}

func countOf(unit string, n int) string {
	switch {
	case n == 1:
		return "1 " + unit
	case strings.HasSuffix(unit, "ch"):
		return fmt.Sprintf("%d %ses", n, unit)
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// gives says what the item casts, for a preview and for whoever gives it.
func (i spellItem) gives() string {
	if i.stores > 0 {
		return i.storing()
	}
	var casts []string
	dc, check := 0, 0
	for _, s := range i.spells {
		spell, _ := itemSpellRecord(s.id)
		text := spell.Label
		switch {
		case len(s.choices) > 0:
			var labels []string
			for _, choice := range spell.Choices() {
				if slices.Contains(s.choices, choice.ID) {
					label, _, _ := strings.Cut(choice.Label, ":")
					labels = append(labels, label)
				}
			}
			text += " (" + strings.Join(labels, " or ") + " only)"
		case s.feet > 0:
			text += fmt.Sprintf(" in a %d-foot Cone", s.feet)
		case s.beasts:
			text += " (affecting only Beasts)"
		case s.self:
			text += " on yourself"
		}
		if s.attack > 0 {
			text += fmt.Sprintf(" (%+d to hit)", s.attack)
		}
		if s.at > spell.Level {
			text += fmt.Sprintf(" at level %d", s.at)
		}
		if s.free {
			text += " with no Concentration"
		}
		if s.seconds > 0 {
			text += " for " + TimeLeft(s.seconds)
		}
		switch {
		case s.cost > 0:
			text += " for " + i.count(s.cost)
			if s.most > s.cost {
				text += fmt.Sprintf(" at level %d, one level higher for each extra charge up to %d in all", spell.Level, s.most)
			}
		case s.daily:
			text += " once until the next dawn"
		}
		casts, dc, check = append(casts, text), max(dc, s.dc), max(check, s.check)
	}
	// The Hat of Many Spells casts only what it holds this time.
	var first itemSpell
	if len(i.spells) > 0 {
		first = i.spells[0]
	}
	verb := "casts"
	if IsItemPower(first.id) {
		verb = "makes"
	}
	out := verb + " " + strings.Join(casts, " or ")
	power := toldItems[first.id].gives
	if i.power != "" {
		power, out = i.power, i.power
	} else if power != "" {
		out = "you can take a Magic action and spend " + i.count(first.cost) + ": " + power
	}
	switch i.dose {
	case CastingBonusAction:
		out = "whoever drinks it " + out
	case CastingTenMinutes:
		out = "applied to its user in 10 minutes, it " + out
	case CastingAction:
		if i.power == "" {
			out = "poured on the ground, it " + out
		}
	}
	switch i.place {
	case placeHeld:
		out = "while you hold it, " + out
	case placeWorn:
		out = "while you wear it, " + out
	}
	if dc > 0 {
		out += fmt.Sprintf(" (save DC %d)", dc)
	}
	if power == "" {
		out += ", with no spell slot or component"
	}
	if wears := first.wears; wears > 0 {
		out += fmt.Sprintf("; each further use before the next dawn adds a %d percent chance that it doesn't work and tears for good", wears)
	}
	if check > 0 && i.power == "" {
		out += fmt.Sprintf(", if you succeed on a DC %d Intelligence (Arcana) check; a failure takes you and everything within %d feet of you to a random place", check, AmuletFeet)
	}
	if i.max > 0 {
		out += fmt.Sprintf("; it holds %s and %s", i.count(i.max), i.text())
		if i.found.die > 0 {
			out = strings.TrimSuffix(out, i.count(i.max)+" and "+i.text()) + "at most " + i.count(i.max)
		}
		switch {
		case i.gone:
			out += ", and is used up with the last one"
		case i.uses:
			out += ", and spending the last one leaves it useless"
		case i.sure:
			out += ", and after the last one it " + i.ends
		case i.ends != "":
			out += ", and spending the last one risks destroying it"
		}
	}
	if i.also != "" {
		out += "; " + i.also
	}
	if held := i.held.text(); held != "" {
		out += "; " + held
		if i.place == placeWorn {
			out += " while you wear it"
		} else {
			out += " while you hold it"
		}
	}
	if i.staff {
		out += "; it is also a Quarterstaff"
		if i.weapon > 0 {
			out += fmt.Sprintf(" with %+d to attack and damage rolls", i.weapon)
		}
	}
	if !i.open {
		out += "; you must be attuned to it"
	}
	return out
}

// CanAttuneTo says why a character can't attune to the item, or "": some
// items need a spellcaster, which is someone with a spell of their own, or a
// class.
func CanAttuneTo(sheet *CharacterSheet, id string) string {
	item := spellItems[id]
	if w, ok := weaponItems[id]; ok {
		item.classes = w.classes
	} else if only := wornEffects[id].classes; only != nil {
		item.classes = only
	}
	switch {
	case (item.caster || wornEffects[id].caster || id == WandOfTheWarMageID) && !castsOwnSpells(sheet):
		return "Only a spellcaster can attune to the " + itemLabel(id) + "."
	case len(item.classes) > 0 && !slices.ContainsFunc(item.classes, func(class string) bool { return sheet.hasClass(class) }):
		classes := titleWord(item.classes[0])
		for i, class := range item.classes[1:] {
			if i == len(item.classes)-2 {
				classes += " or " + titleWord(class)
				break
			}
			classes += ", " + titleWord(class)
		}
		return "Only a " + classes + " can attune to the " + itemLabel(id) + "."
	}
	return ""
}

// castsOwnSpells reports a character who can cast a spell with its own traits
// or features. A live spell an item cast doesn't count.
func castsOwnSpells(sheet *CharacterSheet) bool {
	return sheet != nil && sheet.Spellcasting != nil && slices.ContainsFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return !s.GrantedAction })
}

// SpellItemUse is what a casting took from its item.
type SpellItemUse struct {
	ItemID string      `json:"item_id"`
	Item   string      `json:"item"`
	Charge ChargeSpend `json:"charge"`
	Before int         `json:"charges_before"`
	After  int         `json:"charges_after"`
	// Spent are the item's spells it can't cast again until the next dawn.
	Spent []string `json:"spent,omitempty"`
	// LastRoll is the d20 of the last charge, or 0 when charges remain.
	LastRoll int `json:"last_roll,omitempty"`
	// Ends is what became of the item at its last charge, or "", and Plain says it
	// stays as an ordinary object.
	Ends  string `json:"ends,omitempty"`
	Plain bool   `json:"plain,omitempty"`
	// Check is the ability check that the item asks of its user first, against CheckDC, and
	// Failed says it failed: then the item casts nothing.
	Check   *CheckReceipt `json:"check,omitempty"`
	CheckDC int           `json:"check_dc,omitempty"`
	Failed  bool          `json:"failed,omitempty"`
	// Percent is the d100 that shows whether an item worn by its earlier uses fails, which it
	// does up to Wears.
	Percent int `json:"percent,omitempty"`
	Wears   int `json:"wears,omitempty"`
	// Save is its user's own saving throw for control of the item, and Control who has it.
	Save    *SaveRoll `json:"save,omitempty"`
	Control string    `json:"control,omitempty"`
	// Became is what came of that, for whoever used the item.
	Became string `json:"-"`
	// RestHours is how many hours pass before the item can do it again, or 0.
	RestHours int `json:"rest_hours,omitempty"`
	// Parts are what is left on or in an item that gave one of them for this, and Part names
	// that one.
	Parts map[string]int `json:"parts,omitempty"`
	Part  string         `json:"part,omitempty"`
	// Left are the spells still in an item that stored this one, which has room for Room
	// more levels of its Size.
	Left []StoredSpell `json:"-"`
	Room int           `json:"room,omitempty"`
	Size int           `json:"size,omitempty"`
	// Wild says that something else than the spell came out of the item.
	Wild bool `json:"wild,omitempty"`

	hidden bool
	// unit is what the item holds.
	unit string
	// dose says that the item was used up as it cast, and gone that nothing of it is left.
	dose, gone bool
	// portal says that it opened one.
	portal bool
}

// Dose reports a potion or an oil, of which one is used up.
func (u SpellItemUse) Dose() bool { return u.dose }

// Destroyed reports an item its last charge destroyed.
func (u SpellItemUse) Destroyed() bool { return u.LastRoll == 1 && !u.Plain || u.gone }

// held is the spell that the item holds for this casting: Wish for one that it duplicates.
func (c *ItemCasting) held() string {
	if c.Wish {
		return WishSpell
	}
	return c.Spell
}

// itemRest is the die of the hours that an item rests after a power, or 0, and the hours
// added to it.
func itemRest(item, spell string) (die, hours int) {
	for _, s := range spellItems[item].spells {
		if s.id == spell {
			return s.rest, s.hours
		}
	}
	return 0, 0
}

// ItemRests reports a power after which the item rests for hours.
func ItemRests(item, spell string) bool {
	die, hours := itemRest(item, spell)
	return die+hours > 0
}

// itemPartFor is what of the item a casting takes, or "".
func itemPartFor(item, spell string) string {
	for _, s := range spellItems[item].spells {
		if s.id == spell {
			return s.part
		}
	}
	return ""
}

// partStays reports a casting that needs a part of the item and doesn't use it up.
func partStays(item, spell string) bool {
	return slices.ContainsFunc(spellItems[item].spells, func(s itemSpell) bool { return s.id == spell && s.stays })
}

// UseSpellItem takes what the casting costs from the item. A Thief's Use
// Magic Device can keep the charges; when the last one is spent, 1d20 decides
// whether the item is destroyed.
func UseSpellItem(sheet *CharacterSheet, item ItemFacts, casting *ItemCasting, dice Dice) (*SpellItemUse, error) {
	if reason := spellItemReason(item); reason != "" || casting == nil || casting.Charges < 0 || casting.Charges > 0 && casting.Charges > *item.Charges || casting.Daily && itemPartFor(item.ID, casting.Spell) == "" && slices.Contains(item.Spent, casting.held()) || dice == nil {
		return nil, fmt.Errorf("the item can't cast that now")
	}
	use := &SpellItemUse{ItemID: item.Instance, Item: casting.Label, Spent: item.Spent, hidden: !item.countsShown() && spellItems[item.ID].unit == "", unit: spellItems[item.ID].word(), dose: casting.Dose != ""}
	if casting.Pending != nil {
		if casting.Pending.Last {
			use.gone, use.Ends = true, spellItems[item.ID].ends
		}
		return use, nil
	}
	if casting.Daily {
		use.Spent = append(slices.Clone(item.Spent), casting.held())
	}
	if i := slices.IndexFunc(spellItems[item.ID].spells, func(s itemSpell) bool { return s.id == casting.Spell }); i >= 0 {
		s := spellItems[item.ID].spells[i]
		if casting.Harms > 0 {
			use.Failed = true
			return use, nil
		}
		if s.wears > 0 {
			use.Spent, use.Wears = append(slices.Clone(item.Spent), s.id), casting.Wears
		}
		if casting.Wears > 0 {
			_, percent, err := RollCohortDice(1, 100, dice)
			if err != nil {
				return nil, err
			}
			if use.Percent = percent; percent <= casting.Wears {
				use.Failed, use.gone, use.Ends = true, true, "tears into useless, nonmagical tatters"
				return use, nil
			}
		}
		if s.burns {
			use.gone, use.Ends = true, spellItems[item.ID].ends
			return use, nil
		}
	}
	if die, hours := itemRest(item.ID, casting.Spell); die+hours > 0 {
		if die > 0 {
			_, rolled, err := RollCohortDice(1, die, dice)
			if err != nil {
				return nil, err
			}
			hours += rolled
		}
		use.RestHours, use.portal = hours, casting.Spell == WellOfManyWorldsID
	}
	if part := itemPartFor(item.ID, casting.Spell); part != "" {
		if item.Parts[part] < 1 {
			return nil, fmt.Errorf("the item has no %s left", part)
		}
		if !casting.Daily && !partStays(item.ID, casting.Spell) {
			use.Part, use.Parts = part, maps.Clone(item.Parts)
			use.Parts[part]--
		}
	}
	if by := casting.Stored; by != nil {
		i := slices.Index(item.Stored, *by)
		if i < 0 {
			return nil, fmt.Errorf("the item doesn't hold that spell")
		}
		use.Left = slices.Delete(slices.Clone(item.Stored), i, i+1)
		use.Size = SpellStoreSize(item.ID)
		use.Room = use.Size - storedLevels(use.Left)
		return use, nil
	}
	if casting.Charges == 0 {
		return use, nil
	}
	spend, err := SpendCharges(sheet, casting.Charges, dice)
	if err != nil {
		return nil, err
	}
	use.Charge, use.Before, use.After = spend, *item.Charges, *item.Charges-spend.Spent
	spec := spellItems[item.ID]
	switch {
	case spend.Spent == 0 || use.After > 0 || spec.ends == "" && !spec.gone:
	case spec.gone:
		use.gone, use.Ends = true, "is used up"
	case spec.uses, spec.sure:
		use.Ends, use.Plain = spec.ends, spec.plain
		use.gone = spec.sure && !spec.plain
	default:
		roll := dice.Intn(lastChargeDie)
		if roll < 0 || roll >= lastChargeDie {
			return nil, fmt.Errorf("invalid last-charge roll")
		}
		if use.LastRoll = roll + 1; use.LastRoll == 1 {
			use.Ends, use.Plain = spec.ends, spec.plain
		}
	}
	return use, nil
}

// Line says how the item paid, for the receipt's reason, or "" for a spell it
// casts at will.
func (u *SpellItemUse) Line() string {
	left := fmt.Sprintf(" and has %d left", u.After)
	if u.hidden {
		left = ""
	}
	line := ""
	if u.Size > 0 && u.Room == u.Size {
		return fmt.Sprintf(" The spell leaves the %s, which holds none now.", u.Item)
	}
	if u.Size > 0 {
		return fmt.Sprintf(" The spell leaves the %s, which has room for %d of its %s now.", u.Item, u.Room, levelsText(u.Size))
	}
	if u.portal {
		line = fmt.Sprintf(" The %s can't open another portal for %s.", u.Item, TimeLeft(u.RestHours*3600))
	} else if u.RestHours > 0 {
		line = fmt.Sprintf(" The %s can't do that again for %s.", u.Item, TimeLeft(u.RestHours*3600))
	}
	if u.Part != "" {
		left := "none"
		if n := u.Parts[u.Part]; n > 0 {
			left = strconv.Itoa(n)
		}
		line += fmt.Sprintf(" That takes one %s from the %s, which has %s left.", u.Part, u.Item, left)
	}
	if u.Check != nil {
		how := "succeeds"
		if u.Failed {
			how = "fails"
		}
		line += fmt.Sprintf(" Intelligence (Arcana) check %d vs DC %d %s.", u.Check.Total, u.CheckDC, how)
	}
	switch {
	case u.dose:
		return " The " + u.Item + " is used up."
	case u.Charge.Conserved:
		line += fmt.Sprintf(" Use Magic Device: a %d on the d6 spends no charge from the %s", u.Charge.Roll, u.Item)
		if !u.hidden {
			line += fmt.Sprintf("; it has %d left", u.After)
		}
		line += "."
	case u.Charge.Spent > 0:
		line += fmt.Sprintf(" The %s spends %s%s.", u.Item, countOf(cmp.Or(u.unit, "charge"), u.Charge.Spent), left)
	}
	switch {
	case u.LastRoll > 0:
		line += fmt.Sprintf(" It spent its last charge: 1d20 shows %d", u.LastRoll)
		if u.Ends != "" {
			return line + ", and the " + u.Item + " " + u.Ends + "."
		}
		line += ", so it survives."
	case u.Wears > 0 && !u.Failed:
		line += fmt.Sprintf(" It was used since the last dawn: 1d100 shows %d, over %d, so it works.", u.Percent, u.Wears)
	case u.Wears > 0:
		line += fmt.Sprintf(" It was used since the last dawn: 1d100 shows %d, and on %d or less it fails: the %s %s.", u.Percent, u.Wears, u.Item, u.Ends)
	case u.Ends != "" && u.Charge.Spent == 0:
		line += " The " + u.Item + " " + u.Ends + "."
	case u.Ends != "":
		line += " That was the last: the " + u.Item + " " + u.Ends + "."
	}
	return line
}
