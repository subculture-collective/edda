package srd521

import (
	"fmt"
	"slices"
)

// Robes, a necklace and a rod that do several things at once (SRD 5.2.1 PDF pp. 236-241;
// adapted, see Attribution): the Robe of Stars and of the Archmagi, the Necklace of Prayer
// Beads and the Rod of Alertness.
const (
	RobeOfTheArchmagiID     = "robe-of-the-archmagi"
	NecklaceOfPrayerBeadsID = "necklace-of-prayer-beads"
	RodOfAlertnessID        = "rod-of-alertness"

	// archmagiBase is the base Armor Class that the Robe of the Archmagi gives without armor,
	// and archmagiBonus what it adds to spell save DC and spell attack rolls.
	archmagiBase, archmagiBonus = 15, 2

	// GlowFeet is the radius of the Rod of Alertness's Bright Light once it is planted, which
	// is also as far as its aura goes, and GlowBonus what it adds to Armor Class and saves.
	GlowFeet, GlowBonus = 60, 1

	// DuskShift added to the clock puts dusk, at 18:00, where dawn is.
	DuskShift = 12 * 3600
)

// prayerBeads are the beads of the necklace, by the highest number of 1d20 that finds each.
var prayerBeads = []struct {
	most  int
	name  string
	spell itemSpell
}{
	{6, "Bead of Blessing", itemSpell{id: BlessSpell}},
	{12, "Bead of Curing", itemSpell{id: CureWoundsSpell, at: 2}},
	{16, "Bead of Favor", itemSpell{id: GreaterRestoration}},
	{18, "Bead of Smiting", itemSpell{id: ShiningSmiteSpell}},
	{19, "Bead of Summons", itemSpell{id: GuardianOfFaithSpell}},
	{20, "Bead of Wind Walking", itemSpell{id: WindWalkSpell}},
}

// beadsFound are the dice that say how many beads a necklace has.
var beadsFound = foundDice{count: 1, die: 4, plus: 2}

// prayerNecklace casts one spell from each of its beads.
func prayerNecklace() spellItem {
	n := spellItem{place: placeWorn, classes: []string{"cleric", "druid", "paladin"}, rolls: "number and kinds of beads", contents: rollBeads}
	for _, bead := range prayerBeads {
		spell := bead.spell
		spell.part, spell.daily, spell.time = bead.name, true, CastingBonusAction
		n.spells = append(n.spells, spell)
		n.parts = append(n.parts, itemPart{name: bead.name, plural: "Beads" + bead.name[len("Bead"):], most: beadsFound.count*beadsFound.die + beadsFound.plus, rare: bead.spell.id != BlessSpell && bead.spell.id != CureWoundsSpell && bead.spell.id != GreaterRestoration})
	}
	n.power = "you can take a Bonus Action to cast the spell of one of its magic beads, with no spell slot or component, once for each bead until the next dawn: Bless, Cure Wounds at level 2, Greater Restoration, Shining Smite, Guardian of Faith or Wind Walk; a bead taken off the necklace loses its magic"
	return n
}

// rollBeads rolls how many beads a necklace has and what each is.
func rollBeads(dice Dice) (map[string]int, error) {
	n, err := beadsFound.roll(dice)
	if err != nil {
		return nil, err
	}
	faces, _, err := RollCohortDice(n, 20, dice)
	if err != nil {
		return nil, err
	}
	beads := map[string]int{}
	for _, bead := range prayerBeads {
		beads[bead.name] = 0
	}
	for _, face := range faces {
		at := slices.IndexFunc(prayerBeads, func(b struct {
			most  int
			name  string
			spell itemSpell
		}) bool {
			return face <= b.most
		})
		beads[prayerBeads[at].name]++
	}
	return beads, nil
}

// regalia are the spells and powers of these items.
var regalia = map[string]spellItem{
	RobeOfStarsID: {recharge: recharge{max: 6, die: 6, dusk: true}, unit: "star", place: placeWorn, held: wornEffect{saves: 1},
		power:  "you have +1 to saving throws, you can take a Magic action to take off one of its six stars and cast Magic Missile at level 5 with it, and you can take a Magic action to enter the Astral Plane with everything you wear and carry, and another one there to come back to the space you left",
		spells: []itemSpell{{id: MagicMissileSpell, cost: 1, at: 5}, {id: RobeOfStarsID}}},
	NecklaceOfPrayerBeadsID: prayerNecklace(),
	RodOfAlertnessID: {held: wornEffect{advantage: []string{AdvantageInitiative, "perception"}},
		also:   "you have Advantage on Initiative rolls and Wisdom (Perception) checks while you hold it; " + fmt.Sprintf("once until the next dawn, you can take a Magic action to plant it in the ground for 10 minutes: it sheds Bright Light in a %d-foot radius and Dim Light for another %d feet, and in that Bright Light you and your allies have %+d to Armor Class and saving throws and sense where Invisible creatures are", GlowFeet, GlowFeet, GlowBonus),
		spells: []itemSpell{{id: DetectEvilGoodSpell}, {id: DetectMagicID}, {id: DetectPoisonSpell}, {id: SeeInvisibilitySpell}}},
}

// regaliaPowers are what the storyteller plays of them.
var regaliaPowers = map[string]toldItem{
	RobeOfStarsID: wonder("Enter the Astral Plane", StorySpell{Open: true, Follows: true, Departs: true,
		Effect: "The user is in the Astral Plane, with everything they wear and carry, until they take a Magic action to return. Then they are back in the space they left, or in the nearest unoccupied one."},
		toldUse{ID: "power-return", Label: "Go back to the plane you left (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The user is back in the space they left, or in the nearest unoccupied one."}),
}

func init() {
	wornEffects[RobeOfTheArchmagiID] = wornEffect{attune: true, classes: []string{"sorcerer", "warlock", "wizard"}, base: archmagiBase, spellSaves: true, spellAttack: archmagiBonus, spellDC: archmagiBonus,
		gives: fmt.Sprintf("while you wear it, your base Armor Class without armor is %d plus your Dexterity modifier, you have Advantage on saving throws against spells and other magical effects, and your spell save DC and spell attack bonus are each %d higher", archmagiBase, archmagiBonus)}
	itemActivations[RodOfAlertnessID] = ActionMagic
}

// AtDusk reports an item that regains what it holds at dusk and not at dawn.
func AtDusk(id string) bool { return rechargeOf(id).dusk }

// SpellDCBonus is what the magic items a character wears add to its spell save DC.
func SpellDCBonus(sheet *CharacterSheet) int { return derived(sheet.spellDC...).Value }

// raiseArmorBase gives a character without armor a new base Armor Class, unless its own,
// such as a Mage Armor's or a class's, is higher.
func raiseArmorBase(sheet *CharacterSheet, base Term) {
	ac := sheet.Defenses["armor-class"]
	i := slices.IndexFunc(ac.Derivation, func(t Term) bool {
		return t.SourceID == prefix+"armor/unarmored" || t.SourceID == prefix+"spells/mage-armor"
	})
	if i < 0 {
		raiseArmorFormula(sheet, ac, base)
		return
	}
	if ac.Derivation[i].Value >= base.Value {
		return
	}
	ac.Derivation = slices.Clone(ac.Derivation)
	ac.Value += base.Value - ac.Derivation[i].Value
	ac.Derivation[i] = base
	sheet.Defenses["armor-class"] = ac
}

// Planted reports the live effect of a rod that stands in the ground, where nobody holds it.
func (e PotionEffect) Planted() bool {
	power, worn := e.Power()
	return worn && power.Planted
}

// glows is the light of each rod that the character has planted.
func glows(stats []byte, now int) []ItemLight {
	live, _ := DecodePotionEffects(stats)
	var lights []ItemLight
	for _, e := range live {
		if e.Planted() && e.StartedAt <= now && now < e.ExpiresAt {
			lights = append(lights, ItemLight{Item: e.Item, Name: e.Name(), Source: itemIdentityPrefix + e.Potion, Bright: GlowFeet, Dim: GlowFeet})
		}
	}
	return lights
}

// Glows reports a character in the light of its planted Rod of Alertness.
func Glows(stats []byte, now int) bool { return len(glows(stats, now)) > 0 }
