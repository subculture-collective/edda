package srd521

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Working magic items (SRD 5.2.1 pp. 102-103 and "Magic Items A-Z"; adapted,
// see Attribution). An item record names the catalogue variant it is in
// srd521_item, the Equipment it is made from in srd521_base, and in srd521_id
// the short id every other action reads: the base item's for a weapon or a
// suit of armor, the item's own for anything else. This file says which of
// them Edda plays and what they give while they are worn.
const (
	// WornItemsKey holds the character's worn magic items in its stats. The
	// database keeps it in step with the item records
	// (migrations/00083_srd521_worn_items.sql); nothing else writes it.
	WornItemsKey = "srd521_worn"
	// ItemResistanceKey is the damage type of a Ring or Armor of Resistance.
	ItemResistanceKey = "srd521_resistance"

	BracersOfDefenseID  = "bracers-of-defense"
	RingOfResistanceID  = "ring-of-resistance"
	ArmorOfResistanceID = "armor-of-resistance"
	GiantStrengthBeltID = "belt-of-giant-strength"
	HeadbandID          = "headband-of-intellect"

	// MagicWeaponFamily is the family of the +1, +2 and +3 weapons.
	MagicWeaponFamily = "weapon-1-2-or-3"
	magicArmorFamily  = "armor-1-2-or-3"
	magicShieldFamily = "shield-1-2-or-3"
	shieldSlug        = "shield"

	// WearingItemsSource is the rule for putting magic items on.
	WearingItemsSource = prefix + "magic-items/wearing-and-wielding-items"
)

// wornEffect is what one magic item gives while it is worn, and attuned to if
// it needs that. The base record is never written: without the item the sheet
// is the character's own again.
type wornEffect struct {
	// slot is the place only one item can take: a character wears one pair of
	// gloves, one pair of bracers, one item of headwear, one pair of lenses and
	// one cloak. Rings and belts have no limit in the source.
	slot   string
	attune bool
	// armorClass and saves are flat bonuses. unarmored says the Armor Class
	// bonus needs no armor and no Shield.
	armorClass, saves int
	unarmored         bool
	// score is what the item sets ability to, if that is higher.
	ability string
	score   int
	// resist says the record's own damage type is resisted, and damage is one the
	// item always resists.
	resist bool
	damage string
	// spellAttack is a bonus to spell attack rolls, and pastHalfCover says they
	// ignore Half Cover.
	spellAttack   int
	pastHalfCover bool
	// spellDC is a bonus to the spell save DC, base the base Armor Class without armor, and
	// classes are the only ones who can attune to the item.
	spellDC, base int
	classes       []string

	// The rest are worn_effects.go's. checks is a bonus to every ability check,
	// and skillBonus one to checks with skill.
	checks, skillBonus int
	skill              string
	// raise adds to ability, to a maximum of 20, and proficiency to the Proficiency
	// Bonus.
	raise, proficiency int
	// advantage are the skills it gives Advantage on, Initiative, or what a check
	// involves. athletics is a bonus to Strength (Athletics) checks to climb or
	// swim.
	advantage []string
	athletics int
	// darkvision adds feet to the wearer's, sight is a Darkvision of its own,
	// truesight a Truesight and swim a Swim Speed. climbs and swims say that Speed
	// is equal to the wearer's own.
	darkvision, sight, truesight, swim int
	climbs, swims                      bool
	// saveAgainst is the condition whose saves it gives Advantage on, and language
	// one its wearer knows.
	saveAgainst, language string
	// immune are the damage types and conditions the wearer is immune to.
	immune []string
	// nourishes says the wearer needs no food or drink.
	nourishes bool
	// light armor asks for no Strength and is quiet, trained armor needs no
	// training, and noCritical armor turns a Critical Hit into a normal one.
	light, trained, noCritical bool
	// striding boots let no armor reduce the wearer's Speed and jump once a turn,
	// and mending says a Death Saving Throw rolls at least 10 and a Hit Point Die
	// gives back twice as much.
	striding, mending bool
	// bows is a bonus to damage rolls with a Longbow or a Shortbow, which the item
	// also gives proficiency with.
	bows int
	// caster says only a spellcaster can attune to it, and acts that it has a use
	// of its own that takes an action.
	caster, acts bool
	// charges are what it holds for what it does.
	charges recharge
	// spellSaves is Advantage on saving throws against spells.
	spellSaves bool
	// iceWalk says ice and snow are no Difficult Terrain, and elusive that checks
	// to notice the wearer have Disadvantage.
	iceWalk, elusive bool
	// arrows is a bonus to Armor Class against ranged attack rolls.
	arrows int
	// displaces says attack rolls against the wearer have Disadvantage.
	displaces bool
	// bright and dim are the feet of light it sheds while it is held, and lit that it
	// does so only while it burns.
	bright, dim int
	lit         bool
	// tells is what the storyteller has to know about it.
	tells string
	// gives says what it does, where the rest of this record doesn't.
	gives string
}

// text says what a held item gives, or "".
func (e wornEffect) text() string {
	var gives []string
	if e.spellAttack > 0 {
		gives = append(gives, fmt.Sprintf("%+d to spell attack rolls", e.spellAttack))
	}
	if e.pastHalfCover {
		gives = append(gives, "your spell attacks ignore Half Cover")
	}
	if e.damage != "" {
		gives = append(gives, "Resistance to "+titleWord(e.damage)+" damage")
	}
	if e.climbs {
		gives = append(gives, "a Climb Speed equal to your Speed, also along ceilings with your hands free")
	}
	if slices.Contains(e.immune, WebSource) {
		gives = append(gives, "no web of any sort can catch you")
	}
	return strings.Join(gives, " and ")
}

const (
	slotCloak    = "cloak"
	slotGloves   = "pair of gloves or gauntlets"
	slotBracers  = "pair of bracers"
	slotHeadwear = "item of headwear"
	slotLenses   = "pair of lenses or goggles"
)

// wornEffects are the worn items Edda plays, by family or family/variant.
var wornEffects = map[string]wornEffect{
	CloakOfProtectionID:                     {slot: slotCloak, attune: true, armorClass: 1, saves: 1},
	RingOfProtectionID:                      {attune: true, armorClass: 1, saves: 1},
	RingOfJumpingID:                         {attune: true},
	GauntletsOfOgrePowerID:                  {slot: slotGloves, attune: true, ability: "strength", score: GauntletsStrength},
	HeadbandID:                              {slot: slotHeadwear, attune: true, ability: "intelligence", score: 19},
	BracersOfDefenseID:                      {slot: slotBracers, attune: true, armorClass: 2, unarmored: true},
	RingOfResistanceID:                      {resist: true},
	ArmorOfResistanceID:                     {attune: true, resist: true},
	GiantStrengthBeltID + "/hill":           {attune: true, ability: "strength", score: 21},
	GiantStrengthBeltID + "/frost-or-stone": {attune: true, ability: "strength", score: 23},
	GiantStrengthBeltID + "/fire":           {attune: true, ability: "strength", score: 25},
	GiantStrengthBeltID + "/cloud":          {attune: true, ability: "strength", score: 27},
	GiantStrengthBeltID + "/storm":          {attune: true, ability: "strength", score: 29},
}

// itemResistances are the damage types of a Ring or Armor of Resistance: the
// tables of both leave out Bludgeoning, Piercing and Slashing.
var itemResistances = []string{"acid", "cold", "fire", "force", "lightning", "necrotic", "poison", "psychic", "radiant", "thunder"}

// ringGems are the gemstones in a Ring of Resistance, one for each of itemResistances.
var ringGems = []string{"a pearl", "a tourmaline", "a garnet", "a sapphire", "a citrine", "a jet", "an amethyst", "a jade", "a topaz", "a spinel"}

// MagicItem is an item record that names a catalogued magic item.
type MagicItem struct {
	Listing MagicListing
	// Family is the catalogue family, such as "armor-1-2-or-3", and Variant
	// its variant, such as "plus-1".
	Family, Variant string
	// Base is the slug of the Equipment the item is made from, or "".
	Base string
	// Bonus is a +1, +2 or +3 weapon's, armor's or Shield's.
	Bonus int
	// Resistance is the damage type a Ring or Armor of Resistance resists.
	Resistance string
	// Absorbed counts the levels an Ioun Stone of Absorption has canceled.
	Absorbed int
	// Stored are the spells that a Ring of Spell Storing or an Ioun Stone of Reserve holds.
	Stored []StoredSpell
	// Scroll is a Spell Scroll's spell and level, or nil when the record names
	// none that fits its catalogue variant.
	Scroll  *ScrollFacts
	Attuned bool
	// Slays is the creature type Ammunition of Slaying is meant for.
	Slays string
	// Lit says a Flame Tongue is burning.
	Lit bool
	// Sides are the planes that a Cubic Gate's sides are keyed to, or nil for a cube whose
	// planes nobody has set.
	Sides []string
	// Parts are what is on or in the item, such as the gems of a Helm of Brilliance.
	Parts map[string]int
	// Size is which size a Carpet of Flying has, or 0 for one that nobody rolled.
	Size int
	// Control is who has the upper hand, a Dragon Orb or whoever is attuned to it.
	Control string
	// Name is what players call the item: "+1 Longsword", "Ring of Fire
	// Resistance".
	Name string
}

// ReadMagicItem reads the magic item an item record names. It is false for
// ordinary gear and for a record whose identities disagree.
func ReadMagicItem(properties []byte) (MagicItem, bool) {
	var record struct {
		ID         string          `json:"srd521_id"`
		Item       string          `json:"srd521_item"`
		Base       string          `json:"srd521_base"`
		Resistance string          `json:"srd521_resistance"`
		Absorbed   int             `json:"srd521_absorbed"`
		Slays      string          `json:"srd521_slays"`
		Stored     json.RawMessage `json:"srd521_stored"`
		Parts      map[string]int  `json:"srd521_parts"`
		Attuned    bool            `json:"srd521_attuned"`
		Lit        bool            `json:"srd521_lit"`
		Size       int             `json:"srd521_size"`
		Control    string          `json:"srd521_control"`
		Scroll     *struct {
			Spell string `json:"spell"`
			Level *int   `json:"level"`
		} `json:"srd521_scroll"`
	}
	if json.Unmarshal(properties, &record) != nil {
		return MagicItem{}, false
	}
	if record.Item == "" {
		record.Item = EquipmentIdentityForSlug(record.ID)
	}
	listing, err := MagicListingFor(record.Item)
	if err != nil {
		return MagicItem{}, false
	}
	_, variant, _ := strings.Cut(strings.TrimPrefix(listing.Identity, itemIdentityPrefix), "/variant/")
	m := MagicItem{Listing: listing, Family: rowSlug(listing.Identity), Variant: variant, Resistance: record.Resistance, Absorbed: record.Absorbed, Slays: record.Slays, Attuned: record.Attuned, Lit: record.Lit, Name: listing.Name}
	if record.Attuned {
		m.Control = record.Control
	}
	m.Stored, _ = decodeStored(m.castID(), record.Stored)
	m.Parts, _ = partsOf(m.castID(), record.Parts)
	if listing.NeedsBase() {
		if record.Base == "" && record.ID != "" {
			record.Base = EquipmentIdentityForSlug(record.ID)
		}
		base, err := listing.Incorporated(record.Base)
		if err != nil {
			return MagicItem{}, false
		}
		m.Base = rowSlug(base.Identity)
		if listing.ammunition {
			// Arrows and bolts are variants of one row.
			m.Base = base.CreationID()
		}
		m.Name = listing.TradeName(base)
		if n, err := strconv.Atoi(strings.TrimPrefix(variant, "plus-")); err == nil && n >= 1 && n <= 3 {
			m.Bonus = n
			m.Name = fmt.Sprintf("+%d %s", n, base.Name)
		}
		switch {
		case m.Family == MithralArmorID, m.Family == AdamantineArmorID:
			m.Name = strings.TrimSuffix(listing.Name, "Armor") + base.Name
		case m.Family == SentinelShieldID, m.Family == GlamouredLeatherID, m.Family == ElvenChainID && m.Base == "chain-mail", m.Family == DwarvenPlateID && m.Base == "plate-armor":
			m.Name = listing.Name
		case m.Family == ElvenChainID:
			m.Name = "Elven Chain Shirt"
		case m.Family == DwarvenPlateID:
			m.Name = "Dwarven Half Plate"
		case weaponItems[m.Family].name != "":
			m.Name = fmt.Sprintf(weaponItems[m.Family].name, base.Name)
		case weaponItems[m.Family].gives != "":
			m.Name = listing.Name
		}
		if m.Family == AmmunitionOfSlayingID && m.Slays != "" {
			m.Name = base.Name + " of " + titleWord(m.Slays) + " Slaying"
		}
		if m.Family == ArmorOfResistanceID && m.Resistance != "" {
			m.Name = base.Name + " of " + titleWord(m.Resistance) + " Resistance"
		}
	}
	if record.ID != "" && record.ID != m.Slug() {
		return MagicItem{}, false
	}
	if m.Family == CarpetOfFlyingID && record.Size > 0 {
		m.Size = carpetAt(record.Size)
	}
	if m.Family == CubicGateID {
		m.Sides = readSides(properties)
	}
	if m.Family == WandOfTheWarMageID {
		m.Bonus, _ = strconv.Atoi(strings.TrimPrefix(variant, "plus-"))
		m.Name = fmt.Sprintf("+%d Wand of the War Mage", m.Bonus)
	}
	if m.Family == RingOfResistanceID && m.Resistance != "" {
		m.Name = "Ring of " + titleWord(m.Resistance) + " Resistance"
	}
	if s := record.Scroll; m.Family == SpellScrollID && s != nil && s.Level != nil {
		level, printed := scrollVariantLevel(listing.Identity)
		if spell, ok := itemSpellRecord(s.Spell); ok && printed && level == *s.Level && (level == spell.Level || spell.Level > 0 && level > spell.Level) {
			m.Scroll = &ScrollFacts{Spell: spell.ID, Level: level}
			m.Name = SpellScrollItem + " of " + spell.Label
			if level > spell.Level {
				m.Name += fmt.Sprintf(" (level %d)", level)
			}
		}
	}
	if m.Family == GiantStrengthBeltID {
		m.Name = "Belt of " + giantName(m.Variant) + " Giant Strength"
	}
	if m.Family == PotionOfGiantStrengthID || m.Family == PotionOfResistanceID && slices.Contains(itemResistances, m.Resistance) {
		m.Name = potionName(m.Family, m.Variant, m.Resistance)
	}
	return m, true
}

// Slug is the srd521_id of the item's record: the base item's for a weapon or
// armor, and its own family's for anything else.
func (m MagicItem) Slug() string {
	if m.Base != "" {
		return m.Base
	}
	return m.Family
}

// worn is what the item gives while worn. It is false for an item Edda doesn't
// play as a worn one.
func (m MagicItem) worn() (wornEffect, bool) {
	if e, ok := wornEffects[m.Family]; ok {
		return e, !e.resist || slices.Contains(itemResistances, m.Resistance)
	}
	if e, ok := wornEffects[m.Family+"/"+m.Variant]; ok {
		return e, true
	}
	if item, ok := spellItems[m.castID()]; ok && item.place == placeWorn {
		worn := item.held
		worn.slot, worn.attune = item.slot, !item.open
		return worn, true
	}
	switch m.Family {
	case magicArmorFamily, magicShieldFamily:
		return wornEffect{armorClass: m.Bonus}, true
	}
	return wornEffect{}, false
}

// passive is what the item gives while it is worn or held.
func (m MagicItem) passive() (wornEffect, bool) {
	if e, ok := m.worn(); ok {
		return e, true
	}
	if m.Family == WandOfTheWarMageID {
		return wornEffect{attune: true, spellAttack: m.Bonus, pastHalfCover: true}, true
	}
	item := spellItems[m.castID()]
	if held := item.held; held.text() != "" || len(held.advantage) > 0 || held.bright > 0 {
		held.attune = !item.open
		return held, true
	}
	w, ok := weaponItems[m.Family]
	return w.held, ok && w.held.attune
}

// Armor reports magic armor or a magic Shield Edda plays, which is put on and
// taken off like the armor it is made from.
func (m MagicItem) Armor() bool {
	_, ok := m.worn()
	return ok && m.Base != "" && IsWearable(m.Base)
}

// WornGear reports a ring, cloak, belt or other item that is worn but is no
// armor.
func (m MagicItem) WornGear() bool {
	_, ok := m.worn()
	return ok && m.Base == ""
}

// castID is the item's id among those that cast spells: its family, or for a kind of
// Ioun Stone that casts, its family and variant.
func (m MagicItem) castID() string {
	if id := m.Family + "/" + m.Variant; IsSpellItem(id) {
		return id
	}
	return m.Family
}

// Contents rolls what such an item holds when somebody finds it, for its record.
func (m MagicItem) Contents(dice Dice) (map[string]any, error) { return RollContents(m.castID(), dice) }

// CastsSpells reports an item that casts spells.
func (m MagicItem) CastsSpells() bool { return IsSpellItem(m.castID()) }

// Source is the item's SRD identity.
func (m MagicItem) Source() string { return itemIdentityPrefix + m.Family }

// Slot names the place only one item can take, or "".
func (m MagicItem) Slot() string {
	e, _ := m.worn()
	return e.slot
}

// NeedsAttunement reports an item that gives nothing until its wearer is
// attuned to it.
func (m MagicItem) NeedsAttunement() bool {
	e, ok := m.passive()
	return ok && e.attune || m.CastsSpells() && !spellItems[m.castID()].open || weaponItems[m.Family].attune || carriedMagicItems[m.Family].attune
}

// handItem is what a magic item is in the hand: a magic weapon, or a wand, rod
// or staff Edda plays, which is also an Arcane Focus. A staff is a Quarterstaff
// as well.
func (m MagicItem) handItem() (HandItem, bool) {
	if _, named := weaponItems[m.Family]; named || m.Family == MagicWeaponFamily {
		weapon, ok := LookupWeapon(m.Base)
		return HandItem{Slug: m.Base, Name: m.Name, Weapon: weapon.ID, SourceID: m.Listing.Identity}, ok
	}
	item, casts := spellItems[m.castID()]
	if m.Family == MissileWandID || m.Family == WandOfTheWarMageID || casts && item.place == placeHeld {
		hand := HandItem{Slug: m.Family, Name: m.Name, Focus: FocusArcane, SourceID: m.Listing.Identity}
		if item.staff {
			hand.Weapon = focusStaff
		}
		if m.Family == HatOfManySpellsID {
			if hand.Focus = FocusHat; !m.Attuned {
				hand.Focus = ""
			}
		}
		return hand, true
	}
	return HandItem{}, false
}

// Playable reports an item whose magic Edda applies.
func (m MagicItem) Playable() bool {
	_, worn := m.worn()
	_, held := m.handItem()
	_, potion := m.potion()
	_, shot := m.Shot()
	_, carried := carriedMagicItems[m.Family]
	return worn || held || potion || shot || carried || abilityBooks[m.Family] != "" || m.CastsSpells() || m.Family == healingPotionSlug || m.Family == PotionOfPoisonID || m.Scroll != nil && ItemCastGap(m.Scroll.Spell) == ""
}

// Usable reports an item with an action of its own: a potion or an oil, a manual
// or tome to study, the Ring of Jumping's spell, the Wand of Magic Detection's, a
// Flame Tongue's flames and a worn item with a use of its own.
func (m MagicItem) Usable() bool {
	_, potion := m.potion()
	_, _, lights := LightToggle(m.Family, m.Lit)
	return lights || potion || abilityBooks[m.Family] != "" || wornEffects[m.Family].acts || wornPowers[m.Family].Planted || m.Family == RingOfJumpingID
}

// WeaponBonus is a magic weapon's bonus to its attack and damage rolls, 0 for
// any other record. A staff, or a named weapon that needs it, gives its own only
// to whoever is attuned to it.
func WeaponBonus(properties []byte) int {
	m, ok := ReadMagicItem(properties)
	switch {
	case !ok:
		return 0
	case m.Family == MagicWeaponFamily:
		return m.Bonus
	case m.Attuned && spellItems[m.castID()].weapon > 0:
		return spellItems[m.castID()].weapon
	}
	w, on := m.wielded()
	if !on {
		return 0
	}
	return w.bonus
}

// Gives says what the item does, for a preview and for whoever gives it.
func (m MagicItem) Gives() string {
	if SpellStoreSize(m.castID()) > 0 {
		return m.gives() + "; " + holdsText(m.castID(), m.Stored)
	}
	return m.gives() + m.absorbedText() + partsText(m.castID(), m.Parts) + controlText(m.Control)
}

func (m MagicItem) gives() string {
	text := ""
	if item, ok := spellItems[m.castID()]; ok {
		if p, both := m.potion(); both {
			return "applied to its target, it gives " + p.Gives() + "; " + item.gives()
		}
		if m.Sides != nil {
			return item.gives() + "; its sides are keyed to " + SidesText(m.Sides)
		}
		return item.gives()
	}
	if w, ok := weaponItems[m.Family]; ok {
		return w.text(m)
	}
	if ability := abilityBooks[m.Family]; ability != "" {
		return bookGives(ability)
	}
	if item, ok := carriedMagicItems[m.Family]; ok {
		if item.attune {
			return item.gives + "; you must be attuned to it"
		}
		return item.gives
	}
	if shot, ok := m.Shot(); ok {
		return shot.Gives()
	}
	if p, ok := m.potion(); ok {
		if p.ID == OilOfSharpnessID {
			return fmt.Sprintf("it coats one nonmagical Melee weapon, or up to %d pieces of nonmagical ammunition, that deals Slashing or Piercing damage: %s", CoatedPieces, p.Gives())
		}
		if p.Apply > 0 {
			return "applied to its target, it gives " + p.Gives()
		}
		return "whoever drinks it gets " + p.Gives()
	}
	if e, ok := m.worn(); ok {
		switch {
		case e.gives != "":
			text = e.gives
		case m.Family == magicShieldFamily:
			text = fmt.Sprintf("+%d to Armor Class beside the Shield's own +2 while you hold it", m.Bonus)
		case m.Family == magicArmorFamily:
			text = fmt.Sprintf("+%d to Armor Class while you wear it", m.Bonus)
		case e.unarmored:
			text = fmt.Sprintf("+%d to Armor Class while you wear them with no armor and no Shield", e.armorClass)
		case e.armorClass > 0:
			text = fmt.Sprintf("+%d to Armor Class and saving throws while you wear it", e.armorClass)
		case e.score > 0:
			text = fmt.Sprintf("your %s is %d while you wear it, unless your own is higher", abilityLabels[e.ability], e.score)
		case e.resist:
			text = "Resistance to " + titleWord(m.Resistance) + " damage while you wear it"
			if i := slices.Index(itemResistances, m.Resistance); m.Family == RingOfResistanceID && i >= 0 {
				text += "; its gemstone, " + ringGems[i] + ", shows the type"
			}
		case m.Family == RingOfJumpingID:
			text = "you can cast Jump on yourself with a Bonus Action while you wear it"
		}
		if m.Size > 0 {
			text += "; " + carpetSizes[m.Size-1].text()
		}
		if e.attune {
			text += "; you must be attuned to it"
		}
		return text
	}
	switch m.Family {
	case WandOfTheWarMageID:
		e, _ := m.passive()
		return e.text() + " while you hold it; you must be attuned to it"
	case SpellScrollID:
		if m.Scroll != nil {
			cast := "at level " + strconv.Itoa(m.Scroll.Level)
			if m.Scroll.Level == 0 {
				cast = "as a cantrip"
			}
			return "a spellcaster whose class spell list has the spell can cast it once, " + cast + ", with no spell slot or Material component"
		}
	case MagicWeaponFamily:
		return fmt.Sprintf("+%d to attack and damage rolls made with it", m.Bonus)
	case MissileWandID:
		return fmt.Sprintf("casts Magic Missile from its %d charges", MissileWandMax)
	case PotionOfPoisonID:
		return poisonGives
	case healingPotionSlug:
		if potion, err := HealingPotionFor(m.Listing.Identity); err == nil {
			return "whoever drinks it regains " + potion.Heals() + " Hit Points"
		}
	}
	return ""
}

// Weight is the item's listed weight: its base's for a magic weapon or armor,
// and the basic Potion of Healing's for the stronger ones.
// The source lists none for most other magic items, which then count as
// nothing. known is false when a base's own weight isn't listed.
func (m MagicItem) Weight(quantity int) (weight Pounds, known bool) {
	record := CargoRecord{Identity: EquipmentIdentityForSlug(m.Base), ListedUnit: true, Quantity: quantity}
	if m.Listing.ammunition {
		// The catalogue weighs a bundle, not a piece.
		unit, exact := AmmunitionPieceWeight(m.Base)
		return unit.Times(int64(quantity)), exact
	}
	if m.Base == "" {
		if m.Family != healingPotionSlug {
			return WholePounds(0), true
		}
		record.Identity = EquipmentIdentityForSlug(healingPotionSlug)
	}
	weight, err := CargoWeight(record)
	return weight, err == nil
}

// wornItem is one element of the stats' worn items.
type wornItem struct {
	MagicItem
	id     string
	effect wornEffect
}

// readWornItems reads the character's worn magic items that Edda plays. None of them does
// anything inside an Antimagic Field.
func readWornItems(stats []byte) ([]wornItem, error) {
	var envelope struct {
		Worn []json.RawMessage `json:"srd521_worn"`
	}
	if len(stats) == 0 || Quelled(stats) {
		return nil, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("invalid worn magic items")
	}
	worn, inForm := formWears(readBuild(stats))
	var items []wornItem
	for _, raw := range envelope.Worn {
		var row struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &row) != nil || row.ID == "" {
			return nil, fmt.Errorf("invalid worn magic items")
		}
		m, ok := ReadMagicItem(raw)
		if !ok || inForm && !slices.Contains(worn, row.ID) {
			continue
		}
		if e, ok := m.passive(); ok {
			if m.Family == BeltOfDwarvenkindID && SpeciesNamed(stats) != "dwarf" {
				e.sight, e.damage, e.saveAgainst = 60, "poison", ConditionPoisoned
			}
			items = append(items, wornItem{m, row.ID, e})
		}
	}
	// An item that raises a score comes before one that sets it, and one with a
	// Darkvision of its own before one that adds to it, so the order of the
	// records changes nothing.
	slices.SortStableFunc(items, func(a, b wornItem) int {
		return cmp.Or(cmp.Compare(b.effect.raise, a.effect.raise), cmp.Compare(b.effect.sight, a.effect.sight))
	})
	return items, nil
}

// wearing is the suit of armor and the Shield a build wears.
type wearing struct {
	Armor  string `json:"armor"`
	Shield bool   `json:"shield"`
}

func readWearing(stats []byte) wearing {
	if _, inForm := formWears(readBuild(stats)); inForm {
		// The armor and the Shield have merged into the form.
		return wearing{}
	}
	var envelope struct {
		Build struct {
			wearing
			Feats *wearing `json:"feat_selection"`
		} `json:"srd521"`
	}
	_ = json.Unmarshal(stats, &envelope)
	w := envelope.Build.wearing
	if f := envelope.Build.Feats; f != nil {
		w = *f
	}
	if w.Armor == "none" {
		w.Armor = ""
	}
	return w
}

// on reports the item gives its bonus now: attuned to if it needs that, and
// for armor and a Shield, the one the build wears. A weapon is among the worn
// items only while it is held.
func (i wornItem) on(w wearing) bool {
	switch {
	case i.effect.attune && !i.Attuned:
		return false
	case i.Base == shieldSlug:
		return w.Shield
	case IsWearable(i.Base):
		return i.Base == w.Armor
	}
	return true
}

// applyWornItems adds what the character's worn magic items give. Of two items
// of one kind only the first counts, and an item that sets a score changes
// nothing when the character's own is as high.
func applyWornItems(sheet *CharacterSheet, stats []byte, inForm bool) error {
	items, err := readWornItems(stats)
	if err != nil || len(items) == 0 {
		return err
	}
	w := readWearing(stats)
	trained := slices.Contains(ArmorTraining(readBuild(stats)), "shields")
	seen := map[string]bool{}
	for _, i := range items {
		kind := i.Family + "/" + i.Variant
		if i.effect.resist {
			kind += "/" + i.Resistance
		}
		if seen[kind] || !i.on(w) {
			continue
		}
		seen[kind] = true
		source := itemIdentityPrefix + i.Family
		// A Shield's magic adds to a benefit that needs training with Shields. The Armor
		// Class of a Shapechange form takes the place of the armor's.
		if i.effect.armorClass > 0 && (!inForm || i.Base != shieldSlug && !IsWearable(i.Base)) && (!i.effect.unarmored || (w.Armor == "" && !w.Shield)) && (i.Base != shieldSlug || trained) {
			if ac, ok := sheet.Defenses["armor-class"]; ok {
				sheet.Defenses["armor-class"] = derived(append(slices.Clone(ac.Derivation), Term{Label: i.Name, Value: i.effect.armorClass, SourceID: source})...)
			}
		}
		if i.effect.base > 0 && !inForm && w.Armor == "" {
			raiseArmorBase(sheet, Term{Label: i.Name + " base Armor Class", Value: i.effect.base, SourceID: source})
		}
		if i.effect.saves > 0 {
			for name, save := range sheet.Saves {
				sheet.Saves[name] = derived(append(slices.Clone(save.Derivation), Term{Label: i.Name, Value: i.effect.saves, SourceID: source})...)
			}
		}
		own, score := sheet.Abilities[i.effect.ability], i.effect.score
		if i.effect.raise > 0 {
			score = min(iounHighest, own.Score+i.effect.raise)
		}
		if i.effect.ability != "" {
			sheet.setScore(i.effect.ability, score, i.Name, source)
		}
		applyWornBonuses(sheet, i, source)
		if i.effect.resist || i.effect.damage != "" {
			ends := "when you take it off or your attunement to it ends"
			if _, held := i.handItem(); held {
				ends = "when you put it away or your attunement to it ends"
			}
			sheet.Resistances = append(sheet.Resistances, ResistanceSource{ID: "worn-item:" + i.id, DamageType: cmp.Or(i.effect.damage, i.Resistance), Name: i.Name, Origin: "magic item", Ends: ends})
		}
		if i.effect.spellAttack > 0 {
			sheet.spellAttack = append(sheet.spellAttack, Term{Label: i.Name, Value: i.effect.spellAttack, SourceID: source})
		}
		if i.effect.spellDC > 0 {
			sheet.spellDC = append(sheet.spellDC, Term{Label: i.Name, Value: i.effect.spellDC, SourceID: source})
		}
		sheet.pastHalfCover = sheet.pastHalfCover || i.effect.pastHalfCover
	}
	return nil
}

// ownScore is an ability score without the items that set it.
func (s *CharacterSheet) ownScore(ability string) int {
	if score, ok := s.ownScores[ability]; ok {
		return score
	}
	return s.Abilities[ability].Score
}

// setAsideWornItems takes the worn magic items' part out of the sheet: what
// merges into a Wild Shape form has no effect in it.
func setAsideWornItems(sheet *CharacterSheet) {
	fromWorn := func(source string) bool {
		family, ok := strings.CutPrefix(source, itemIdentityPrefix)
		_, worn := wornEffects[family]
		return ok && worn
	}
	item := func(t Term) bool {
		family, ok := strings.CutPrefix(t.SourceID, itemIdentityPrefix)
		if !ok {
			return false
		}
		return fromWorn(t.SourceID) || family == GiantStrengthBeltID || family == PotionOfGiantStrengthID || family == IounStoneID || family == magicArmorFamily || family == magicShieldFamily
	}
	without := func(v Value) Value {
		if !slices.ContainsFunc(v.Derivation, item) {
			return v
		}
		return derived(slices.DeleteFunc(slices.Clone(v.Derivation), item)...)
	}
	for name, a := range sheet.Abilities {
		sheet.Abilities[name] = Ability{Score: sheet.ownScore(name), Modifier: without(a.Modifier)}
	}
	sheet.ownScores, sheet.spellAttack, sheet.spellDC, sheet.pastHalfCover = nil, nil, nil, false
	sheet.checkBonus, sheet.itemAdvantage, sheet.itemBonus = nil, nil, nil
	sheet.itemSave = maps.Clone(sheet.itemSave)
	maps.DeleteFunc(sheet.itemSave, func(_ string, t Term) bool { return fromWorn(t.SourceID) })
	sheet.noCritical, sheet.lightArmor, sheet.trainedArmor = "", false, false
	sheet.striding, sheet.mending, sheet.bows = false, "", Term{}
	sheet.spellSave, sheet.arrowShield, sheet.tells = Term{}, Term{}, nil
	sheet.Proficiency, sheet.nourished = without(sheet.Proficiency), ""
	if sheet.FocusSaveDC != nil {
		dc := without(*sheet.FocusSaveDC)
		sheet.FocusSaveDC = &dc
	}
	sheet.Capabilities = slices.DeleteFunc(slices.Clone(sheet.Capabilities), func(c Capability) bool { return fromWorn(c.SourceID) })
	sheet.Senses = slices.DeleteFunc(slices.Clone(sheet.Senses), func(s SheetSense) bool { return s.ID == TruesightSense && fromWorn(s.Source) })
	for name, v := range sheet.Saves {
		sheet.Saves[name] = without(v)
	}
	for name, v := range sheet.Skills {
		sheet.Skills[name] = without(v)
	}
	for name, v := range sheet.Defenses {
		sheet.Defenses[name] = without(v)
	}
	sheet.PassivePerception.Value = without(sheet.PassivePerception.Value)
	if c := sheet.Spellcasting; c != nil {
		c.Modifier = without(c.Modifier)
	}
	sheet.Resistances = slices.DeleteFunc(slices.Clone(sheet.Resistances), func(r ResistanceSource) bool { return strings.HasPrefix(r.ID, "worn-item:") })
}

// WithWorn returns the stats as they will be once an item is worn or taken
// off, for a preview: the database writes the same list when the record
// changes.
func WithWorn(stats []byte, id string, properties []byte, worn bool) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	var items []map[string]json.RawMessage
	if raw := envelope[WornItemsKey]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("invalid worn magic items")
		}
	}
	key, err := json.Marshal(id)
	if err != nil {
		return nil, err
	}
	items = slices.DeleteFunc(items, func(i map[string]json.RawMessage) bool { return string(i["id"]) == string(key) })
	if worn {
		item := map[string]json.RawMessage{}
		if err := json.Unmarshal(properties, &item); err != nil {
			return nil, fmt.Errorf("item properties are unreadable")
		}
		item["id"] = key
		items = append(items, item)
	}
	if len(items) == 0 {
		delete(envelope, WornItemsKey)
	} else if envelope[WornItemsKey], err = json.Marshal(items); err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

// WithAttuned returns the stats as they will be once the character attunes to an
// item it wears, or ends the Attunement, for a preview. An item it doesn't wear
// changes nothing.
func WithAttuned(stats []byte, id string, attuned bool) ([]byte, error) {
	var envelope struct {
		Worn []map[string]json.RawMessage `json:"srd521_worn"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("invalid worn magic items")
	}
	for _, item := range envelope.Worn {
		var worn string
		if json.Unmarshal(item["id"], &worn) != nil || worn != id {
			continue
		}
		item[ItemAttunedKey] = json.RawMessage(strconv.FormatBool(attuned))
		properties, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		return WithWorn(stats, id, properties, true)
	}
	return stats, nil
}
