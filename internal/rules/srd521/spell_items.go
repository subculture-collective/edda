package srd521

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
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
	// full says it regains everything.
	full bool
}

// dawns reports an item that regains charges at dawn.
func (r recharge) dawns() bool { return r.max > 0 && (r.full || r.die > 0 || r.plus > 0) }

// text is what the item regains, in words.
func (r recharge) text() string {
	switch {
	case r.full:
		return "regains them all each dawn"
	case r.die > 0 && r.plus > 0:
		return fmt.Sprintf("regains 1d%d + %d each dawn", r.die, r.plus)
	case r.die > 0:
		return fmt.Sprintf("regains 1d%d each dawn", r.die)
	case r.plus > 0:
		return fmt.Sprintf("regains %d each dawn", r.plus)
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
	also   string
	spells []itemSpell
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
	// feet is the size of the spell's area where the item changes it.
	feet int
	// choices are the only options the item gives the spell, or empty for all.
	choices []string
	// at is the level the item casts it at, or 0 for the spell's own. free says that it
	// needs no Concentration, and seconds how long it lasts where the item says so.
	at      int
	free    bool
	seconds int
	// self limits it to its user, and beasts to Beasts.
	self, beasts bool
	// note is what the item adds to the spell.
	note string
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
	spellItems = map[string]spellItem{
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
		CapeOfTheMountebankID: {place: placeWorn, slot: slotCloak, open: true, spells: []itemSpell{{id: DimensionDoorSpell, daily: true, note: "You leave a cloud of smoke: the space you left is Lightly Obscured until the end of your next turn."}}},
		ChimeOfOpeningID:      {recharge: recharge{max: 10}, place: placeTouched, open: true, uses: true, ends: "cracks and is useless", spells: []itemSpell{{id: KnockSpell, cost: 1, note: "The chime's clear tone, audible out to 300 feet, replaces the spell's knock."}}},
		CircletOfBlastingID:   {place: placeWorn, slot: slotHeadwear, open: true, spells: []itemSpell{{id: ScorchingRaySpell, daily: true, attack: 5}}},
		EyesOfCharmingID:      {recharge: recharge{max: 3, full: true}, place: placeWorn, slot: slotLenses, spells: []itemSpell{{id: CharmPersonSpell, cost: 1, most: 3, dc: 13}}},
		HatOfDisguiseID:       {place: placeWorn, slot: slotHeadwear, spells: []itemSpell{{id: DisguiseSelfSpell, note: "The spell ends if you take off the hat."}}},
		HelmOfLanguagesID:     {place: placeWorn, slot: slotHeadwear, open: true, spells: []itemSpell{{id: ComprehendLanguagesSpell}}},
		HelmOfTelepathyID:     {place: placeWorn, slot: slotHeadwear, also: "you have telepathy out to 30 feet", spells: []itemSpell{{id: DetectThoughtsSpell, daily: true}, {id: SuggestionSpell, daily: true, dc: 13}}},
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
		WandOfSecretsID:        {recharge: detectionCharges, open: true, spells: []itemSpell{{id: WandOfSecretsID, cost: 1}}},
		WandOfEnemyDetectionID: castingWand(false, itemSpell{id: WandOfEnemyDetectionID, cost: 1}),
	}
)

// itemPowers are powers of items that play like a spell and are none: nothing
// is cast, and no class has them.
var itemPowers = map[string]CohortSpell{
	WandOfParalysisID: {ID: WandOfParalysisID, Label: "Paralyzing Ray", Casting: CastingAction, RangeFeet: 60, NoVerbal: true},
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
	case WandOfMagicDetectionID:
		return detectionCharges
	}
	if worn := wornEffects[id].charges; worn.max > 0 {
		return worn
	}
	return spellItems[id].recharge
}

// daily reports an item with a spell it casts once until the next dawn.
func (i spellItem) daily() bool {
	return slices.ContainsFunc(i.spells, func(s itemSpell) bool { return s.daily })
}

// SpellItems are the ids of the items that cast spells.
func SpellItems() []string { return slices.Sorted(maps.Keys(spellItems)) }

// ClockItems are the ids of the items that campaign time changes: those a dawn
// recharges, the Belt of Dwarvenkind and the Ring of Regeneration.
func ClockItems() []string {
	ids := append(slices.DeleteFunc(SpellItems(), func(id string) bool { return !spellItems[id].dawns() && !spellItems[id].daily() }), MissileWandID, WandOfMagicDetectionID, BeltOfDwarvenkindID, RingOfRegenerationID)
	for _, id := range slices.Sorted(maps.Keys(wornEffects)) {
		if wornEffects[id].charges.dawns() {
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
	return prefix + "magic-items/" + id
}

// level is the lowest level the item casts the spell at: the spell's own.
func (s itemSpell) level() int {
	spell, _ := itemSpellRecord(s.id)
	return cmp.Or(s.at, spell.Level)
}

// levels are the spell levels the item can cast it at with what it has left.
func (s itemSpell) levels(item ItemFacts) []int {
	if s.daily && slices.Contains(item.Spent, s.id) {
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
	name, known := itemLabel(item.ID), spellItems[item.ID].spells
	i := slices.IndexFunc(known, func(s itemSpell) bool { return s.id == spell.ID })
	// An item that casts Wish duplicates other spells with it, at their own level.
	wish := i < 0 && spell.ID != WishSpell && slices.ContainsFunc(known, func(s itemSpell) bool { return s.id == WishSpell })
	if wish {
		if !WishDuplicates(spell.ID) {
			return nil, "A Wish can't duplicate " + spell.Label + " in Edda."
		}
		i = slices.IndexFunc(known, func(s itemSpell) bool { return s.id == WishSpell })
	}
	if i < 0 {
		return nil, "The " + name + " does not cast " + spell.Label + "."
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
	switch {
	case cost < s.cost || cost > max(s.cost, s.most):
		return nil, "The " + name + " does not cast " + spell.Label + " at that level."
	case s.daily && slices.Contains(item.Spent, s.id):
		return nil, "The " + name + " can't cast " + spell.Label + " again until the next dawn."
	case cost > 0 && cost > *item.Charges && !item.Attuned:
		return nil, "The " + name + " has too few " + strings.TrimPrefix(spellItems[item.ID].count(0), "0 ") + " left for this."
	case cost > 0 && cost > *item.Charges:
		return nil, fmt.Sprintf("The %s has %s left, and this takes %d.", name, spellItems[item.ID].count(*item.Charges), cost)
	}
	return &ItemCasting{Label: name, Source: itemSource(item.ID), Spell: spell.ID, Wish: wish, Level: level, SaveDC: s.dc, Attack: s.attack, Charges: cost, Daily: s.daily, AreaFeet: s.feet, Choices: s.choices, Dose: spellItems[item.ID].dose, Free: s.free, Seconds: s.seconds, Self: s.self, Beasts: s.beasts, Note: s.note}, ""
}

// SpellItemSpells are the spells the item can cast now, as a caster's sheet lists
// a spell they have.
func SpellItemSpells(item ItemFacts) []Spell {
	if spellItemReason(item) != "" {
		return nil
	}
	var out []Spell
	for _, s := range spellItems[item.ID].spells {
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
		out = append(out, spell)
	}
	return out
}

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
	}
	if area, ok := spell.Area(); ok && c.AreaFeet > 0 {
		cast += fmt.Sprintf(", in a %d-foot %s", c.AreaFeet, titleWord(area.Shape))
	}
	use, takes := spellItems[item.ID], "no spell slot and no component"
	switch {
	case c.Charges > 0 && item.Attuned:
		takes = fmt.Sprintf("%s of the %d left, no spell slot and no component", use.count(c.Charges), *item.Charges)
	case c.Charges > 0:
		takes = use.count(c.Charges) + ", no spell slot and no component"
	}
	note := cast + ". It takes " + takes
	if i := slices.IndexFunc(use.spells, func(s itemSpell) bool { return s.id == spell.ID }); i >= 0 {
		// The caster's own values go without saying.
		if use.spells[i].dc > 0 {
			note += fmt.Sprintf("; save DC %d", c.SaveDC)
		}
		if use.spells[i].attack > 0 {
			note += fmt.Sprintf("; %+d to hit", c.Attack)
		}
	}
	note += "."
	if c.Daily {
		note += " It can't cast it again until the next dawn."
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
	if c.Note != "" {
		note += " " + c.Note
	}
	if c.Charges > 0 && c.Charges == *item.Charges && item.Attuned && use.ends != "" {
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
	unit := "charge"
	if i.uses {
		unit = "use"
	}
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// gives says what the item casts, for a preview and for whoever gives it.
func (i spellItem) gives() string {
	var casts []string
	dc := 0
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
		casts, dc = append(casts, text), max(dc, s.dc)
	}
	verb := "casts"
	if IsItemPower(i.spells[0].id) {
		verb = "makes"
	}
	out := verb + " " + strings.Join(casts, " or ")
	power := toldItems[i.spells[0].id].gives
	if power != "" {
		out = "you can take a Magic action and spend " + i.count(i.spells[0].cost) + ": " + power
	}
	switch i.dose {
	case CastingBonusAction:
		out = "whoever drinks it " + out
	case CastingTenMinutes:
		out = "applied to its user in 10 minutes, it " + out
	case CastingAction:
		out = "poured on the ground, it " + out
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
	if i.max > 0 {
		out += fmt.Sprintf("; it holds %s and %s", i.count(i.max), i.text())
		switch {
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

	hidden, uses bool
	// dose says that the item was used up as it cast.
	dose bool
}

// Dose reports a potion or an oil, of which one is used up.
func (u SpellItemUse) Dose() bool { return u.dose }

// Destroyed reports an item its last charge destroyed.
func (u SpellItemUse) Destroyed() bool { return u.LastRoll == 1 && !u.Plain }

// held is the spell that the item holds for this casting: Wish for one that it duplicates.
func (c *ItemCasting) held() string {
	if c.Wish {
		return WishSpell
	}
	return c.Spell
}

// UseSpellItem takes what the casting costs from the item. A Thief's Use
// Magic Device can keep the charges; when the last one is spent, 1d20 decides
// whether the item is destroyed.
func UseSpellItem(sheet *CharacterSheet, item ItemFacts, casting *ItemCasting, dice Dice) (*SpellItemUse, error) {
	if reason := spellItemReason(item); reason != "" || casting == nil || casting.Charges < 0 || casting.Charges > 0 && casting.Charges > *item.Charges || casting.Daily && slices.Contains(item.Spent, casting.held()) || dice == nil {
		return nil, fmt.Errorf("the item can't cast that now")
	}
	use := &SpellItemUse{ItemID: item.Instance, Item: casting.Label, Spent: item.Spent, hidden: !item.Attuned, uses: spellItems[item.ID].uses, dose: casting.Dose != ""}
	if casting.Daily {
		use.Spent = append(slices.Clone(item.Spent), casting.held())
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
	case spend.Spent == 0 || use.After > 0 || spec.ends == "":
	case spec.uses, spec.sure:
		use.Ends, use.Plain = spec.ends, spec.plain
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
	switch {
	case u.dose:
		return " The " + u.Item + " is used up."
	case u.Charge.Conserved:
		line = fmt.Sprintf(" Use Magic Device: a %d on the d6 spends no charge from the %s", u.Charge.Roll, u.Item)
		if !u.hidden {
			line += fmt.Sprintf("; it has %d left", u.After)
		}
		line += "."
	case u.Charge.Spent > 0:
		line = fmt.Sprintf(" The %s spends %s%s.", u.Item, spellItem{uses: u.uses}.count(u.Charge.Spent), left)
	}
	switch {
	case u.LastRoll > 0:
		line += fmt.Sprintf(" It spent its last charge: 1d20 shows %d", u.LastRoll)
		if u.Ends != "" {
			return line + ", and the " + u.Item + " " + u.Ends + "."
		}
		line += ", so it survives."
	case u.Ends != "":
		line += " That was the last: the " + u.Item + " " + u.Ends + "."
	}
	return line
}
