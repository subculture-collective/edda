package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Magic items that work by being worn, carried or held (SRD 5.2.1 "Magic Items
// A-Z", pp. 209-248; adapted, see Attribution): bonuses, Advantage, senses,
// Speeds and immunities. Those that set a score or an Armor Class are in
// magic_items.go, and those that cast are in spell_items.go.
const (
	AdamantineArmorID      = "adamantine-armor"
	BootsOfElvenkindID     = "boots-of-elvenkind"
	BootsOfWinterlandsID   = "boots-of-the-winterlands"
	BootsOfStridingID      = "boots-of-striding-and-springing"
	BracersOfArcheryID     = "bracers-of-archery"
	BroochOfShieldingID    = "brooch-of-shielding"
	CloakOfElvenkindID     = "cloak-of-elvenkind"
	DwarvenPlateID         = "dwarven-plate"
	ElvenChainID           = "elven-chain"
	EyesOfMinuteSeeingID   = "eyes-of-minute-seeing"
	EyesOfTheEagleID       = "eyes-of-the-eagle"
	GlamouredLeatherID     = "glamoured-studded-leather"
	GlovesOfSwimmingID     = "gloves-of-swimming-and-climbing"
	GlovesOfThieveryID     = "gloves-of-thievery"
	GogglesOfNightID       = "goggles-of-night"
	IounStoneID            = "ioun-stone"
	LuckstoneID            = "stone-of-good-luck-luckstone"
	MithralArmorID         = "mithral-armor"
	MantleOfResistanceID   = "mantle-of-spell-resistance"
	AmuletAgainstMagicID   = "amulet-of-proof-against-detection-and-location"
	PearlOfPowerID         = "pearl-of-power"
	PeriaptAgainstPoison   = "periapt-of-proof-against-poison"
	PeriaptOfHealthID      = "periapt-of-health"
	PeriaptOfWoundsID      = "periapt-of-wound-closure"
	RingOfEvasionID        = "ring-of-evasion"
	ScarabOfProtectionID   = "scarab-of-protection"
	RingOfFeatherFallID    = "ring-of-feather-falling"
	RingOfFreeActionID     = "ring-of-free-action"
	RingOfRegenerationID   = "ring-of-regeneration"
	RingOfSwimmingID       = "ring-of-swimming"
	RingOfWarmthID         = "ring-of-warmth"
	RobeOfEyesID           = "robe-of-eyes"
	CloakOfMantaRayID      = "cloak-of-the-manta-ray"
	NecklaceOfAdaptationID = "necklace-of-adaptation"
	RobeOfStarsID          = "robe-of-stars"
	SentinelShieldID       = "sentinel-shield"
	SpiderSlippersID       = "slippers-of-spider-climbing"

	// An Ioun Stone raises a score by iounRaise, to iounHighest at most, and
	// MaxIounStones orbit a head at once.
	iounRaise, iounHighest = 2, 20
	// masteryRaise is what an Ioun Stone of Mastery adds to the Proficiency Bonus.
	masteryRaise = 1
	// raisedProficiency ends the label of what it adds to a number.
	raisedProficiency = " (Proficiency Bonus)"
	MaxIounStones     = 3

	slotFeet = "pair of boots"

	// AdvantageInitiative is the roll beside a skill, or beside what a check
	// involves (check_circumstances.go), that an item gives Advantage on.
	AdvantageInitiative = "initiative"
	// TalismanOfTheSphereID gives Advantage on the checks that a Sphere of Annihilation asks.
	TalismanOfTheSphereID = "talisman-of-the-sphere"
)

func init() {
	for id, effect := range map[string]wornEffect{
		TalismanOfTheSphereID:  {attune: true, advantage: []string{sphereControl}, gives: "Advantage on the check to take control of a Sphere of Annihilation, and while you control one, you can take a Magic action to move it 10 feet and another 10 feet for each point of your Intelligence modifier, not only in a straight line"},
		LuckstoneID:            {attune: true, saves: 1, checks: 1, gives: "+1 to ability checks and saving throws while you carry it"},
		BootsOfElvenkindID:     {slot: slotFeet, advantage: []string{"stealth"}, gives: "Advantage on Dexterity (Stealth) checks while you wear them, and silent steps", tells: "the character's steps make no sound, whatever it walks on"},
		CloakOfElvenkindID:     {slot: slotCloak, attune: true, elusive: true, advantage: []string{"stealth"}, gives: "Advantage on Dexterity (Stealth) checks while you wear it, and Wisdom (Perception) checks made to perceive you have Disadvantage", tells: "Wisdom (Perception) checks made to perceive the character have Disadvantage"},
		EyesOfTheEagleID:       {slot: slotLenses, advantage: []string{InvolvesSight}, gives: "Advantage on Wisdom (Perception) checks that rely on sight while you wear them"},
		GlovesOfThieveryID:     {slot: slotGloves, skill: "sleight-of-hand", skillBonus: 5, gives: "+5 to Dexterity (Sleight of Hand) checks while you wear them, which nobody can perceive"},
		EyesOfMinuteSeeingID:   {slot: slotLenses, advantage: []string{InvolvesCloseLook}, sight: 1, gives: "Darkvision and Advantage on Intelligence (Investigation) checks to examine something, both within 1 foot, while you wear them"},
		GogglesOfNightID:       {slot: slotLenses, darkvision: 60, gives: "Darkvision out to 60 feet while you wear them, or 60 feet farther than your own"},
		CloakOfMantaRayID:      {slot: slotCloak, attune: true, swim: 60, gives: "you can breathe underwater while you wear it, and have a Swim Speed of 60 feet", tells: "the character can breathe underwater"},
		NecklaceOfAdaptationID: {attune: true, saveAgainst: ConditionPoisoned, immune: []string{WithoutAir}, gives: "you can breathe normally in any environment while you wear it, and you have Advantage on saving throws made to avoid or end the Poisoned condition", tells: "the character breathes normally in any environment, such as underwater, in smoke or where there is no air"},
		RingOfSwimmingID:       {swim: 40, gives: "a Swim Speed of 40 feet while you wear it"},
		PeriaptAgainstPoison:   {attune: true, immune: []string{"poison", ConditionPoisoned}, gives: "Immunity to the Poisoned condition and Poison damage while you wear it"},
		BroochOfShieldingID:    {attune: true, damage: "force", immune: []string{MagicMissileSpell}, gives: "Resistance to Force damage and Immunity to damage from Magic Missile while you wear it"},
		BootsOfWinterlandsID:   {slot: slotFeet, attune: true, damage: "cold", iceWalk: true, immune: []string{AgainstExtremeCold}, gives: "Resistance to Cold damage while you wear them; ice and snow are no Difficult Terrain to you, and temperatures of 0 degrees Fahrenheit or lower don't harm you", tells: "ice and snow don't slow the character, and extreme cold doesn't harm it"},

		BootsOfStridingID:  {slot: slotFeet, attune: true, striding: true, gives: "no armor reduces your Speed while you wear them, and once on each of your turns you can jump up to 30 feet for 10 feet of movement"},
		SpiderSlippersID:   {slot: slotFeet, attune: true, climbs: true, gives: "a Climb Speed equal to your Speed while you wear them; you move on walls and ceilings with your hands free, but not on a slippery surface, such as one covered by ice or oil", tells: "the character walks on walls and ceilings with its hands free, but not on ice, oil or another slippery surface"},
		GlovesOfSwimmingID: {slot: slotGloves, attune: true, climbs: true, swims: true, athletics: 5, gives: "a Climb Speed and a Swim Speed equal to your Speed while you wear them, and +5 to Strength (Athletics) checks made to climb or swim"},
		BracersOfArcheryID: {slot: slotBracers, attune: true, bows: 2, gives: "proficiency with the Longbow and Shortbow and +2 to damage rolls made with them while you wear them"},
		RobeOfEyesID:       {attune: true, advantage: []string{InvolvesSight}, sight: 120, truesight: 120, gives: "Advantage on Wisdom (Perception) checks that rely on sight, and Darkvision and Truesight out to 120 feet, while you wear it; a Light spell cast on the robe, or a Daylight spell cast within 5 feet of it, gives you the Blinded condition for 1 minute, with a Constitution saving throw at the end of each of your turns (DC 11 for Light, DC 15 for Daylight)", tells: "the robe sees in every direction; a Light spell cast on it, or a Daylight spell cast within 5 feet of it, blinds the character for a minute"},
		PeriaptOfWoundsID:  {attune: true, mending: true, gives: "a 9 or lower on your Death Saving Throw counts as a 10 while you wear it, and each Hit Point Die you spend gives back twice as many Hit Points"},
		PeriaptOfHealthID:  {attune: true, acts: true, charges: recharge{max: 1, full: true}, saveAgainst: ConditionPoisoned, gives: "you can take a Magic action to regain 2d4 + 2 Hit Points while you wear it, once until the next dawn, and you have Advantage on saving throws to avoid or end the Poisoned condition"},
		PearlOfPowerID:     {attune: true, caster: true, acts: true, charges: recharge{max: 1, full: true}, gives: "you can take a Magic action to regain an expended spell slot of level 3 or lower while you carry it, once until the next dawn"},

		RingOfEvasionID:      {attune: true, charges: recharge{max: 3, die: 3}, gives: "when you fail a Dexterity saving throw while you wear it, you can take a Reaction and spend 1 of its 3 charges to succeed instead; it regains 1d3 each dawn"},
		ScarabOfProtectionID: {attune: true, armorClass: 1, spellSaves: true, charges: recharge{max: 12}, gives: "+1 to Armor Class and Advantage on saving throws against spells while it is on your person; when you fail a saving throw against a Necromancy spell or a harmful effect of an Undead, you can take a Reaction and spend 1 of its 12 charges to succeed instead, and it crumbles into powder with the last one"},
		RingOfFeatherFallID:  {attune: true, gives: "you take no damage from falling while you wear it: you descend 60 feet each round"},
		RingOfFreeActionID:   {attune: true, gives: "Difficult Terrain costs you no extra movement while you wear it, and magic can neither reduce your Speeds nor give you the Paralyzed or Restrained condition"},
		RingOfRegenerationID: {attune: true, gives: "you regain 1d6 Hit Points every 10 minutes while you wear it, if you have at least 1 Hit Point; a lost body part regrows in 1d6 + 1 days if you have at least 1 Hit Point the whole time", tells: "a body part the character loses regrows after 1d6 + 1 days, as long as it has at least 1 Hit Point the whole time"},
		RingOfWarmthID:       {attune: true, immune: []string{AgainstExtremeCold}, gives: "it takes 2d8 from any Cold damage dealt to you while you wear it, and temperatures of 0 degrees Fahrenheit or lower don't harm you or what you wear and carry", tells: "extreme cold doesn't harm the character or what it wears and carries"},

		MantleOfResistanceID: {slot: slotCloak, attune: true, spellSaves: true, gives: "Advantage on saving throws against spells while you wear it"},
		AmuletAgainstMagicID: {attune: true, gives: "Divination spells can't target you while you wear it, and magical scrying sensors can't perceive you", tells: "Divination spells can't target the character, and magical scrying sensors can't perceive it"},

		CloakOfDisplacementID: {slot: slotCloak, attune: true, displaces: true, gives: "attack rolls against you have Disadvantage while you wear it, but not from when you take damage until the start of your next turn, and not while your Speed is 0", tells: "the cloak makes the character appear to stand near where it really is"},

		GlovesOfSnaringID:     {slot: slotGloves, attune: true, gives: "when an attack roll with a ranged or thrown weapon hits you while you wear them and have a free hand, you can take a Reaction to lower the damage by 1d10 plus your Dexterity modifier, and catch the missile if that takes it to 0"},
		ArrowCatchingShieldID: {attune: true, arrows: arrowShieldArmor, gives: "another +2 to Armor Class against ranged attack rolls while you wield it, and when a ranged attack roll hits a target within 5 feet of you, you can take a Reaction to become the target instead"},

		SentinelShieldID:   {advantage: []string{AdvantageInitiative, "perception"}, gives: "Advantage on Initiative rolls and Wisdom (Perception) checks while you hold it"},
		ElvenChainID:       {armorClass: 1, trained: true, gives: "+1 to Armor Class while you wear it, and you count as trained with it"},
		MithralArmorID:     {light: true, gives: "it asks for no Strength and gives no Disadvantage on Dexterity (Stealth) checks"},
		AdamantineArmorID:  {noCritical: true, gives: "a Critical Hit against you is a normal hit while you wear it"},
		DwarvenPlateID:     {armorClass: 2, gives: "+2 to Armor Class while you wear it; when something moves you along the ground against your will, you can take a Reaction to lower that distance by up to 10 feet, which the narrator applies in the story", tells: "when something moves the character along the ground against its will, it can take a Reaction to be moved up to 10 feet less"},
		GlamouredLeatherID: {armorClass: 1, gives: "+1 to Armor Class while you wear it"},

		IounStoneID + "/protection":   {attune: true, armorClass: 1, gives: "+1 to Armor Class while it orbits your head"},
		IounStoneID + "/regeneration": {attune: true, gives: "you regain 15 Hit Points at the end of each hour it orbits your head, if you have at least 1 Hit Point"},
		IounStoneID + "/awareness":    {attune: true, advantage: []string{AdvantageInitiative, "perception"}, gives: "Advantage on Initiative rolls and Wisdom (Perception) checks while it orbits your head"},

		IounStoneID + "/mastery":    {attune: true, proficiency: masteryRaise, gives: "+1 to your Proficiency Bonus while it orbits your head"},
		IounStoneID + "/sustenance": {attune: true, nourishes: true, gives: "you need no food or drink while it orbits your head", tells: "the character needs no food or drink"},

		AmuletOfHealthID: {attune: true, ability: "constitution", score: 19},
		// readWornItems adds what the belt gives a wearer who is no dwarf.
		BeltOfDwarvenkindID: {attune: true, ability: "constitution", raise: iounRaise, language: "Dwarvish", advantage: []string{InvolvesDwarves}, gives: "+2 to your Constitution, to a maximum of 20, you know Dwarvish, and you have Advantage on Charisma (Persuasion) checks to interact with dwarves and duergar while you wear it; if you aren't a dwarf, also Darkvision out to 60 feet, Resistance to Poison damage and Advantage on saving throws to avoid or end the Poisoned condition; while you are attuned to it, there is a 50 percent chance at each dawn that it grows you a full beard, or a thicker one"},
	} {
		wornEffects[id] = effect
	}
	for variant, ability := range map[string]string{"agility": "dexterity", "fortitude": "constitution", "insight": "wisdom", "intellect": "intelligence", "leadership": "charisma", "strength": "strength"} {
		wornEffects[IounStoneID+"/"+variant] = wornEffect{attune: true, ability: ability, raise: iounRaise, gives: "+2 to your " + abilityLabels[ability] + ", to a maximum of 20, while it orbits your head"}
	}
}

// raiseProficiency adds n to the Proficiency Bonus and to every number on the sheet it
// is part of. Whatever is worked out from the sheet later reads the raised bonus.
func raiseProficiency(sheet *CharacterSheet, n int, name, source string) {
	before := sheet.Proficiency.Value
	name += raisedProficiency
	raised := func(v Value) Value {
		more := 0
		for _, t := range v.Derivation {
			label := strings.ToLower(t.Label)
			switch {
			case t.SourceID == jackOfAllTradesSource:
				more += (before+n)/2 - before/2
			case !strings.Contains(label, "proficiency") && !strings.Contains(label, "expertise"):
			case t.Value == 2*before:
				more += 2 * n
			case t.Value == before:
				more += n
			}
		}
		if more == 0 {
			return v
		}
		return derived(append(slices.Clone(v.Derivation), Term{Label: name, Value: more, SourceID: source})...)
	}
	for id, v := range sheet.Skills {
		sheet.Skills[id] = raised(v)
	}
	for id, v := range sheet.Saves {
		sheet.Saves[id] = raised(v)
	}
	if v, ok := sheet.Defenses["initiative"]; ok {
		sheet.Defenses["initiative"] = raised(v)
	}
	sheet.PassivePerception.Value = raised(sheet.PassivePerception.Value)
	if sheet.FocusSaveDC != nil {
		dc := raised(*sheet.FocusSaveDC)
		sheet.FocusSaveDC = &dc
	}
	sheet.Proficiency = derived(append(slices.Clone(sheet.Proficiency.Derivation), Term{Label: name, Value: n, SourceID: source})...)
}

// proficiencyRaise is what the magic items a character wears add to its Proficiency
// Bonus.
func proficiencyRaise(stats []byte) int {
	items, err := readWornItems(stats)
	if err != nil {
		return 0
	}
	w := readWearing(stats)
	for _, i := range items {
		if i.effect.proficiency > 0 && i.on(w) {
			return i.effect.proficiency
		}
	}
	return 0
}

// applyWornBonuses adds what a worn item gives beside its Armor Class, saving
// throws, score and Resistance.
func applyWornBonuses(sheet *CharacterSheet, i wornItem, source string) {
	e := i.effect
	add := func(v Value, n int) Value {
		return derived(append(slices.Clone(v.Derivation), Term{Label: i.Name, Value: n, SourceID: source})...)
	}
	if e.checks > 0 {
		for name, skill := range sheet.Skills {
			sheet.Skills[name] = add(skill, e.checks)
		}
		if initiative, ok := sheet.Defenses["initiative"]; ok {
			sheet.Defenses["initiative"] = add(initiative, e.checks)
		}
		sheet.PassivePerception.Value = add(sheet.PassivePerception.Value, e.checks)
		sheet.checkBonus = append(sheet.checkBonus, Term{Label: i.Name, Value: e.checks, SourceID: source})
	}
	if e.proficiency > 0 {
		raiseProficiency(sheet, e.proficiency, i.Name, source)
	}
	if e.nourishes {
		sheet.nourished = i.Name
	}
	if e.skill != "" {
		sheet.Skills[e.skill] = add(sheet.Skills[e.skill], e.skillBonus)
	}
	if e.athletics > 0 {
		if sheet.itemBonus == nil {
			sheet.itemBonus = map[string]Term{}
		}
		for _, roll := range []string{InvolvesClimbing, InvolvesSwimming} {
			sheet.itemBonus[roll] = Term{Label: i.Name, Value: e.athletics, SourceID: source}
		}
	}
	for _, roll := range e.advantage {
		if sheet.itemAdvantage == nil {
			sheet.itemAdvantage = map[string]Term{}
		}
		if _, has := sheet.itemAdvantage[roll]; has {
			continue
		}
		sheet.itemAdvantage[roll] = Term{Label: i.Name, SourceID: source}
		if roll == "perception" {
			sheet.PassivePerception.Value = derived(append(slices.Clone(sheet.PassivePerception.Derivation), Term{Label: "Advantage on Wisdom (Perception) checks: " + i.Name, Value: 5, SourceID: source})...)
		}
	}
	if e.darkvision+e.sight > 0 {
		own, at := 0, slices.IndexFunc(sheet.Senses, func(s SheetSense) bool { return s.ID == "darkvision" })
		if at >= 0 {
			own = sheet.Senses[at].Feet
		}
		if feet := max(own, e.sight) + e.darkvision; feet > own {
			sheet.Senses = append(slices.DeleteFunc(slices.Clone(sheet.Senses), func(s SheetSense) bool { return s.ID == "darkvision" }), SheetSense{ID: "darkvision", Label: "Darkvision", Feet: feet, Source: source})
		}
	}
	if e.truesight > 0 {
		sheet.Senses = append(sheet.Senses, SheetSense{ID: TruesightSense, Label: "Truesight (" + i.Name + ")", Feet: e.truesight, Source: source})
	}
	if e.saveAgainst != "" {
		if sheet.itemSave == nil {
			sheet.itemSave = map[string]Term{}
		}
		if _, has := sheet.itemSave[e.saveAgainst]; !has {
			sheet.itemSave[e.saveAgainst] = Term{Label: i.Name, SourceID: source}
		}
	}
	if e.language != "" {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"item-language:" + strings.ToLower(e.language), "You know " + e.language + " (" + i.Name + ")", source, false})
	}
	sheet.SwimSpeed = max(sheet.SwimSpeed, e.swim)
	if e.climbs {
		sheet.ClimbSpeed = max(sheet.ClimbSpeed, sheet.SpeedFeet())
	}
	if e.swims {
		sheet.SwimSpeed = max(sheet.SwimSpeed, sheet.SpeedFeet())
	}
	if i.Family == SpiderSlippersID {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"item:" + i.Family, i.Name + ": move on walls and ceilings with your hands free, but not on ice, oil or another slippery surface", source, false})
	}
	if e.striding {
		sheet.striding = true
		sheet.Capabilities = append(sheet.Capabilities, Capability{JumpSpell, i.Name + ": jump up to 30 feet once on each of your turns for 10 feet of movement", source, false})
	}
	if e.mending {
		sheet.mending = source
	}
	if e.arrows > 0 {
		sheet.arrowShield = Term{Label: i.Name, Value: e.arrows, SourceID: source}
	}
	if e.bows > 0 {
		sheet.bows = Term{Label: i.Name, Value: e.bows, SourceID: source}
	}
	if e.noCritical {
		sheet.noCritical = i.Name
	}
	if e.spellSaves && sheet.spellSave.Label == "" {
		sheet.spellSave = Term{Label: i.Name, SourceID: source}
	}
	if e.tells != "" {
		sheet.tells = append(sheet.tells, i.Name+": "+e.tells)
	}
	sheet.lightArmor, sheet.trainedArmor = sheet.lightArmor || e.light, sheet.trainedArmor || e.trained
}

// ItemAdvantage is the worn item that gives a roll Advantage: a skill's check,
// AdvantageInitiative, or InvolvesSight for a check that relies on sight.
func (s *CharacterSheet) ItemAdvantage(roll string) (Term, bool) {
	item, has := s.itemAdvantage[roll]
	return item, has
}

// NoCriticalHits names the worn item that turns every Critical Hit against the
// character into a normal hit, or "".
func (s *CharacterSheet) NoCriticalHits() string { return s.noCritical }

// wornNow is the first worn item that matches and gives its benefit at campaign
// second now. What merged into the shape of a creature has no effect.
func wornNow(stats []byte, now int, matches func(wornItem) bool) (wornItem, bool) {
	if !json.Valid(stats) {
		return wornItem{}, false
	}
	items, err := readWornItems(stats)
	b := readBuild(stats)
	if _, wears := formWears(b); err != nil || len(items) == 0 || GearAway(b, now) && !wears {
		return wornItem{}, false
	}
	w := readWearing(stats)
	if at := slices.IndexFunc(items, func(i wornItem) bool { return i.on(w) && matches(i) }); at >= 0 {
		return items[at], true
	}
	return wornItem{}, false
}

// WornImmunity names the worn item, or the shape the character has, that makes the
// character immune to a damage type or a condition, and its source, or "".
func WornImmunity(stats []byte, to string, now int) (name, source string) {
	if f := ShapeForm(readBuild(stats), now); f != nil && (slices.Contains(f.Monster.Immunities, to) || slices.Contains(f.Monster.ConditionImmunities, to)) {
		return "The shape of " + f.WithArticle(), f.Monster.ID
	}
	if item, on := wornNow(stats, now, func(i wornItem) bool { return slices.Contains(i.effect.immune, to) }); on {
		return item.Name, WearingItemsSource
	}
	return "", ""
}

// WornRing is the item record and the name of a worn ring of the family that
// works now, or "".
func WornRing(stats []byte, family string, now int) (id, name string) {
	item, _ := wornNow(stats, now, func(i wornItem) bool { return i.Family == family })
	return item.id, item.Name
}

// ItemLight is the light that something a character holds sheds.
type ItemLight struct {
	Item, Name, Source string
	Bright, Dim        int
}

// HeldLights are the lights of the magic items in the character's hands, for as long
// as it holds them.
func HeldLights(stats []byte, now int) []ItemLight {
	lights := glows(stats, now)
	b := readBuild(stats)
	if _, wears := formWears(b); GearAway(b, now) && !wears {
		return lights
	}
	items, err := readWornItems(stats)
	if err != nil {
		return lights
	}
	w := readWearing(stats)
	for _, i := range items {
		if i.effect.bright+i.effect.dim > 0 && (i.Lit || !i.effect.lit) && i.on(w) {
			lights = append(lights, ItemLight{Item: i.id, Name: i.Name, Source: itemIdentityPrefix + i.Family, Bright: i.effect.bright, Dim: i.effect.dim})
		}
	}
	return lights
}

// SpellSaveItem is the worn item that gives Advantage on saving throws against
// spells, or an empty Term.
func (s *CharacterSheet) SpellSaveItem() Term {
	if s == nil {
		return Term{}
	}
	return s.spellSave
}

// SpringingBoots reports a character who can jump up to 30 feet for 10 feet of
// movement at campaign second now, because of the boots they wear.
func SpringingBoots(stats []byte, now int) bool {
	_, on := wornNow(stats, now, func(i wornItem) bool { return i.effect.striding })
	return on
}

// BowItem is what the worn items add to damage rolls with w, which they also give
// proficiency with. Its Value is 0 for none.
func (s *CharacterSheet) BowItem(w Weapon) Term {
	if w.ID != "longbow" && w.ID != "shortbow" {
		return Term{}
	}
	return s.bows
}

// Mending is the source of the worn item that turns a Death Saving Throw's 9 or
// lower into a 10 and doubles what a Hit Point Die gives back, or "".
func (s *CharacterSheet) Mending() string {
	if s == nil {
		return ""
	}
	return s.mending
}

// HitDieHeals is what a spent Hit Point Die that would restore amount gives back:
// twice as much with a Periapt of Wound Closure.
func (s *CharacterSheet) HitDieHeals(amount int) int {
	if s.Mending() != "" {
		return 2 * amount
	}
	return amount
}

// Unhindered reports a character whom Difficult Terrain doesn't slow, whose
// Speeds no magic reduces and whom no magic paralyzes or restrains: one under a
// live Freedom of Movement, or with a Ring of Free Action on. byRing says only
// the ring does it, which gives neither the spell's Swim Speed nor its escape
// from a nonmagical restraint.
func Unhindered(stats []byte, now int) (free, byRing bool) {
	if spell, err := DecodeFreedomOfMovement(stats); err == nil && spell.Live(now) {
		return true, false
	}
	ring, _ := WornRing(stats, RingOfFreeActionID, now)
	return ring != "", ring != ""
}

// WornDarkvision is the character's Darkvision in feet with what it wears, from
// the feet it has without.
func WornDarkvision(stats []byte, own int) int {
	if !json.Valid(stats) {
		return own
	}
	items, err := readWornItems(stats)
	if err != nil {
		return own
	}
	w, more := readWearing(stats), 0
	for _, i := range items {
		if i.on(w) {
			own, more = max(own, i.effect.sight), max(more, i.effect.darkvision)
		}
	}
	return own + more
}

// ItemImmunity is the receipt of damage a worn item's wearer, or a creature in
// another's shape, is immune to (WornImmunity).
func ItemImmunity(name, source, damageType string, amount int) *ResistanceReceipt {
	return &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: amount, Applied: []ResistedDamage{}, Reason: fmt.Sprintf("Immunity to %s damage (%s): %d becomes 0.", titleWord(damageType), name, amount), SourceIDs: []string{source}}
}
