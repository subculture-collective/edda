package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Named magic weapons (SRD 5.2.1 "Magic Items A-Z", pp. 218-253; adapted, see
// Attribution). Each is an Equipment weapon in the hand; this file says what
// its magic adds to an attack made with it. The +1, +2 and +3 weapons, which
// only have a bonus, are in magic_items.go.
const (
	DefenderID          = "defender"
	DragonSlayerID      = "dragon-slayer"
	FlameTongueID       = "flame-tongue"
	FrostBrandID        = "frost-brand"
	GiantSlayerID       = "giant-slayer"
	HolyAvengerID       = "holy-avenger"
	MaceOfDisruptionID  = "mace-of-disruption"
	MaceOfSmitingID     = "mace-of-smiting"
	NineLivesStealerID  = "nine-lives-stealer"
	ScimitarOfSpeedID   = "scimitar-of-speed"
	SwordOfLifeStealing = "sword-of-life-stealing"
	SwordOfSharpnessID  = "sword-of-sharpness"
	SwordOfWoundingID   = "sword-of-wounding"
	ViciousWeaponID     = "vicious-weapon"
	VorpalSwordID       = "vorpal-sword"
	WeaponOfWarningID   = "weapon-of-warning"
	// WarningFeet is how far a Weapon of Warning helps its owner's allies.
	WarningFeet          = 30
	WeaponItemSaveDC     = 15
	DestroyedHitPoints   = 25
	NineLivesHitPoints   = 100
	WoundingRounds       = 600
	NineLivesSides       = 8
	vorpalUnsevered      = 30
	smitingConstruct     = 14
	smitingConstructPlus = 3
	// ItemLivesKey holds a Nine Lives Stealer's charges in its item's
	// properties, rolled the first time they matter.
	ItemLivesKey = "srd521_lives"
	// ItemLitKey marks a burning Flame Tongue in its item's properties. The
	// database takes it off a weapon that leaves the hand.
	ItemLitKey = "srd521_lit"
	// SpeedOption attacks with a Scimitar of Speed as a Bonus Action.
	SpeedOption = "speed"
)

// weaponItem is what one named magic weapon adds to an attack.
type weaponItem struct {
	// attune says the magic needs attunement, and classes who can attune to it.
	attune  bool
	classes []string
	// lit says the magic works only while the weapon burns.
	lit bool
	// bonus is to attack and damage rolls.
	bonus int
	// dice of sides are extra damage on a hit against the creature types in
	// against, or any creature when that is empty. damage is their type, or ""
	// for the weapon's own.
	dice, sides int
	damage      string
	against     []string
	// twenty is extra damage of twentyType on a natural 20, which a Critical Hit
	// doesn't double, against any creature type but those in spares.
	twenty     int
	twentyType string
	spares     []string
	// held is what it gives while it is held.
	held wornEffect
	// name is what players call one made from a weapon: "Vicious %s". It is ""
	// for an item only one weapon makes.
	name string
	// gives says what it does, and what Edda leaves out.
	gives string
}

var weaponItems = map[string]weaponItem{
	DefenderID:          {attune: true, bonus: 3, name: "Defender %s", gives: "+3 to attack and damage rolls made with it; moving that bonus to your Armor Class is not played yet"},
	DragonSlayerID:      {bonus: 1, dice: 3, sides: 6, against: []string{"dragon"}, name: "Dragon Slayer %s", gives: "+1 to attack and damage rolls made with it, and 3d6 extra damage to a Dragon it hits"},
	FlameTongueID:       {attune: true, lit: true, dice: 2, sides: 6, damage: "fire", held: wornEffect{attune: true, bright: 40, dim: 40, lit: true}, name: "Flame Tongue %s", gives: "flames you light or put out with a Bonus Action while you hold it, which deal 2d6 extra Fire damage on a hit, shed Bright Light for 40 feet and Dim Light for 40 feet more, and go out when you put it away"},
	FrostBrandID:        {attune: true, dice: 1, sides: 6, damage: "cold", held: wornEffect{attune: true, damage: "fire"}, name: "Frost Brand %s", gives: "1d6 extra Cold damage on a hit, and Resistance to Fire damage while you hold it; its light and its power over flames are not played yet"},
	GiantSlayerID:       {bonus: 1, dice: 2, sides: 6, against: []string{"giant"}, name: "Giant Slayer %s", gives: "+1 to attack and damage rolls made with it, and a Giant it hits takes 2d6 extra damage and makes a DC 15 Strength saving throw or has the Prone condition"},
	HolyAvengerID:       {attune: true, classes: []string{"paladin"}, bonus: 3, dice: 2, sides: 10, damage: "radiant", against: []string{"fiend", "undead"}, name: "Holy Avenger %s", gives: "+3 to attack and damage rolls made with it, and 2d10 extra Radiant damage to a Fiend or an Undead it hits; its aura against magic is not played yet"},
	MaceOfDisruptionID:  {attune: true, dice: 2, sides: 6, damage: "radiant", against: []string{"fiend", "undead"}, held: wornEffect{attune: true, bright: 20, dim: 20}, gives: "2d6 extra Radiant damage to a Fiend or an Undead it hits; one left with 25 Hit Points or fewer makes a DC 15 Wisdom saving throw or is destroyed, and is Frightened until the end of your next turn if it succeeds; it sheds Bright Light for 20 feet and Dim Light for 20 feet more while you hold it"},
	MaceOfSmitingID:     {bonus: 1, twenty: 7, twentyType: "bludgeoning", gives: "+1 to attack and damage rolls made with it, or +3 against a Construct; a 20 on the d20 deals 7 extra Bludgeoning damage, or 14 to a Construct, which is destroyed if that leaves it with 25 Hit Points or fewer"},
	NineLivesStealerID:  {attune: true, bonus: 2, name: "Nine Lives Stealer %s", gives: "+2 to attack and damage rolls made with it; a creature with fewer than 100 Hit Points that you attack with a 20 on the d20 makes a DC 15 Constitution saving throw or is slain, once for each of its 1d8 + 1 charges"},
	ScimitarOfSpeedID:   {attune: true, bonus: 2, gives: "+2 to attack and damage rolls made with it, and one attack with it as a Bonus Action on each of your turns"},
	SwordOfLifeStealing: {attune: true, twenty: 15, twentyType: "necrotic", spares: []string{"construct", "undead"}, name: "%s of Life Stealing", gives: "a 20 on the d20 deals 15 extra Necrotic damage, and you gain as many Temporary Hit Points as the creature takes; Constructs and Undead are spared"},
	SwordOfSharpnessID:  {attune: true, twenty: 14, twentyType: "slashing", name: "%s of Sharpness", gives: "a 20 on the d20 deals 14 extra Slashing damage; the Exhaustion it causes and its damage to objects are not played yet"},
	SwordOfWoundingID:   {attune: true, dice: 2, sides: 6, damage: "necrotic", name: "%s of Wounding", gives: "2d6 extra Necrotic damage on a hit, and the creature makes a DC 15 Constitution saving throw or can't regain Hit Points for 1 hour, saving again at the end of each of its turns"},
	ViciousWeaponID:     {dice: 2, sides: 6, name: "Vicious %s", gives: "2d6 extra damage on a hit"},
	VorpalSwordID:       {attune: true, bonus: 3, name: "Vorpal %s", gives: "+3 to attack and damage rolls made with it, and it ignores Resistance to Slashing damage; a 20 on the d20 cuts off the creature's head, which kills it, or deals 30 extra Slashing damage to one that has no head to lose, is Huge or larger or is immune to Slashing damage"},
	WeaponOfWarningID:   {attune: true, name: "%s of Warning", gives: "while you have it within reach, you and your allies within 30 feet have Advantage on Initiative rolls, and it wakes whoever of you sleeps naturally when a fight begins"},
}

// IsWeaponItem reports the family of a named magic weapon Edda plays.
func IsWeaponItem(family string) bool { _, ok := weaponItems[family]; return ok }

// text says what a named magic weapon does, and whether one that burns is lit.
func (w weaponItem) text(m MagicItem) string {
	switch {
	case w.attune && !m.Attuned || w.attune && !w.lit:
		return w.gives + "; you must be attuned to it"
	case w.lit && m.Lit:
		return w.gives + "; it is burning"
	case w.lit:
		return w.gives + "; it is not burning"
	}
	return w.gives
}

// wielded reports a named weapon whose magic works for its wielder.
func (m MagicItem) wielded() (weaponItem, bool) {
	w, ok := weaponItems[m.Family]
	return w, ok && (m.Attuned || !w.attune) && (m.Lit || !w.lit)
}

// ActiveWeaponItem is the named magic weapon a record is, whose magic works for
// whoever wields it.
func ActiveWeaponItem(properties []byte) (MagicItem, bool) {
	m, ok := ReadMagicItem(properties)
	if !ok {
		return m, false
	}
	_, ok = m.wielded()
	return m, ok
}

// WeaponItemReceipt is what a named magic weapon did with one attack.
type WeaponItemReceipt struct {
	// Family is the item's catalogue family, ItemID the character's own record
	// and Item its name.
	Family string `json:"family"`
	ItemID string `json:"item_id"`
	Item   string `json:"item"`
	// Extra is its damage on a hit, and Twenty its damage on a natural 20: each
	// is a separate damage part, not included in the attack's Damage.
	Extra  *ExtraDamage `json:"extra,omitempty"`
	Twenty *ExtraDamage `json:"twenty,omitempty"`
	// Save is the creature's saving throw, and Slain says the weapon ended it.
	Save  *SaveRoll `json:"save,omitempty"`
	Slain bool      `json:"slain,omitempty"`
	// Effect says what followed the damage.
	Effect string `json:"effect,omitempty"`
}

// Source is the item's rule.
func (r *WeaponItemReceipt) Source() string { return itemIdentityPrefix + r.Family }

// Parts are the item's damage parts.
func (r *WeaponItemReceipt) Parts() []*ExtraDamage {
	if r == nil {
		return nil
	}
	return []*ExtraDamage{r.Extra, r.Twenty}
}

// Taken is the damage the creature took from the item's magic.
func (r *WeaponItemReceipt) Taken() int {
	taken := 0
	for _, part := range r.Parts() {
		if part != nil {
			taken += part.Taken
		}
	}
	return taken
}

// NewWeaponItem starts the receipt of an attack made with a named weapon.
func NewWeaponItem(m MagicItem, itemID string) *WeaponItemReceipt {
	return &WeaponItemReceipt{Family: m.Family, ItemID: itemID, Item: m.Name}
}

// WeaponItemBonus is a named weapon's bonus to attack and damage rolls against
// a creature of this type.
func WeaponItemBonus(family, creatureType string) int {
	if family == MaceOfSmitingID && creatureType == "construct" {
		return smitingConstructPlus
	}
	return weaponItems[family].bonus
}

// ApplyWeaponItem rolls what the weapon's magic adds to a hit: dice, which a
// Critical Hit doubles, and the flat damage of a natural 20. weaponType is the
// weapon's own damage type and creatureType the target's, "" when it is unknown.
func ApplyWeaponItem(r *AttackReceipt, weaponType, creatureType string, dice Dice) error {
	if r == nil || r.WeaponItem == nil || r.Outcome == "miss" {
		return nil
	}
	w, ok := weaponItems[r.WeaponItem.Family]
	if !ok {
		return fmt.Errorf("%s is no magic weapon Edda plays", r.WeaponItem.Item)
	}
	r.SourceIDs = append(r.SourceIDs, r.WeaponItem.Source())
	if w.dice > 0 && (len(w.against) == 0 || slices.Contains(w.against, creatureType)) {
		before := r.Damage
		extra, err := rollExtra(r, w.sides, w.dice, dice)
		if err != nil {
			return err
		}
		r.Damage = before
		extra.DamageType = cmp.Or(w.damage, weaponType)
		r.WeaponItem.Extra = extra
	}
	if r.Die == 20 && w.twenty > 0 && !slices.Contains(w.spares, creatureType) {
		flat := w.twenty
		if r.WeaponItem.Family == MaceOfSmitingID && creatureType == "construct" {
			flat = smitingConstruct
		}
		r.WeaponItem.Twenty = &ExtraDamage{Dice: []int{}, Damage: flat, DamageType: w.twentyType}
	}
	return nil
}

// headless are the creature types Edda rules have no head they need: a Vorpal
// Sword deals its extra damage to them instead.
var headless = []string{"construct", "elemental", "ooze", "plant", "undead"}

// FlamesReason names why the actor can't light or put out a Flame Tongue now, or
// "": their own, in the hand and attuned to.
func FlamesReason(item ItemFacts) string {
	if !item.Owned || item.ID != FlameTongueID || !item.Held || !item.Attuned {
		return "You must hold the weapon and be attuned to it."
	}
	return ""
}

// SpeedAttackReason names why the weapon has no Bonus Action attack of its own,
// or "".
func SpeedAttackReason(item *WeaponItemReceipt) string {
	if item == nil || item.Family != ScimitarOfSpeedID {
		return "This Bonus Action attack needs a Scimitar of Speed you are attuned to."
	}
	return ""
}

// Beheads says whether a Vorpal Sword's natural 20 kills a creature of this type
// and size. A creature whose type is unknown keeps its head: Edda can't tell
// whether it has one. The source leaves the size to the GM; Edda rules that a
// Huge or larger creature is too big.
func Beheads(creatureType, size string, slashingImmune bool) bool {
	return creatureType != "" && !slashingImmune && !slices.Contains(headless, creatureType) && size != "huge" && size != "gargantuan"
}

// ApplyVorpal adds the damage of a natural 20 that took no head.
func ApplyVorpal(r *AttackReceipt) {
	if r != nil && r.WeaponItem != nil {
		r.WeaponItem.Twenty = &ExtraDamage{Dice: []int{}, Damage: vorpalUnsevered, DamageType: "slashing"}
	}
}

// SeversAt reports an attack roll that a Vorpal Sword cuts a head off with.
func SeversAt(r *AttackReceipt) bool {
	return r != nil && r.WeaponItem != nil && r.WeaponItem.Family == VorpalSwordID && r.Outcome != "miss" && r.Die == 20
}

// weaponItemExample names one weapon a family is made from: "Vicious Longsword".
func weaponItemExample(family string) string {
	if w, ok := weaponItems[family]; ok && w.name != "" {
		return fmt.Sprintf(w.name, "Longsword")
	}
	return ""
}

// weaponItemNames are examples of the named weapons made from several kinds of
// weapon, for the storyteller's tool.
func weaponItemNames() string {
	var names []string
	for family := range weaponItems {
		if name := weaponItemExample(family); name != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}
