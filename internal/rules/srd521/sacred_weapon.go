package srd521

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Sacred Weapon, the Oath of Devotion's level 3 Channel Divinity option (SRD
// 5.2.1 PDF p. 56; adapted, see Attribution). When the Paladin takes the Attack
// action it may expend one use of Channel Divinity to imbue one Melee weapon it
// is holding. For 10 minutes, or until it uses the feature again, the weapon
// adds the Charisma modifier (at least +1) to its attack rolls; each hit deals
// its normal damage type or Radiant, chosen for that hit; and it sheds Bright
// Light 20 feet and Dim Light 20 feet beyond that. The imbuement ends early if
// the Paladin no longer carries the weapon, and the Paladin may end it with no
// action.
//
// Edda records the imbuement on the weapon item, so an item the Paladin no
// longer has never carries it. Activating costs no action of its own: it
// needs the Attack action still to be taken or under way this turn. It ends by
// choice, on a new activation, when the weapon is dropped or lost to a Wild
// Shape and after 10 minutes; a weapon that is only stowed is still carried.
// It lights the scene while the weapon is in hand.
const (
	ChannelSacredWeapon = "sacred-weapon"
	FeatureSacredWeapon = "sacred-weapon"
	// SacredWeaponEnd is the entry that ends the imbuement, at no cost.
	SacredWeaponEnd = ChannelSacredWeapon + ":end"
	// SacredWeaponKey is the weapon item property that holds the imbuement.
	SacredWeaponKey = "srd521_sacred_weapon"
	// SacredWeaponSeconds is its duration: 10 minutes.
	SacredWeaponSeconds = 600
	// SacredBrightFeet and SacredDimFeet are the light the weapon sheds.
	SacredBrightFeet = 20
	SacredDimFeet    = 20
	// SacredRadiantOption is the weapon attack option that makes each hit deal
	// Radiant damage instead of the weapon's normal type.
	SacredRadiantOption = "sacred-radiant"

	sacredWeaponSource = channelDivinitySrcPrefix + "paladin/oath-of-devotion/sacred-weapon"
)

// SacredWeaponEffect is one live imbuement on a weapon item.
type SacredWeaponEffect struct {
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// Live reports an imbuement that covers campaign second now for caster.
func (e *SacredWeaponEffect) Live(caster string, now int) bool {
	return e != nil && e.CastID != "" && e.CasterID != "" && e.CasterID == caster && e.StartedAt <= now && now < e.ExpiresAt && e.ExpiresAt-e.StartedAt == SacredWeaponSeconds
}

// DecodeSacredWeapon reads an item's imbuement, or nil. An unreadable record is
// nil, never a live one.
func DecodeSacredWeapon(properties []byte) *SacredWeaponEffect {
	var stored struct {
		Effect *SacredWeaponEffect `json:"srd521_sacred_weapon"`
	}
	if json.Unmarshal(properties, &stored) != nil {
		return nil
	}
	return stored.Effect
}

// SacredWeaponAttackBonus is the Charisma modifier added to the weapon's attack
// rolls, at least +1.
func SacredWeaponAttackBonus(sheet *CharacterSheet) int {
	if sheet == nil {
		return 1
	}
	return max(1, sheet.Abilities["charisma"].Modifier.Value)
}

// SacredWeaponTerm is the imbued weapon's bonus to its attack rolls. It is not
// added to damage.
func SacredWeaponTerm(bonus int) Term {
	return term("Sacred Weapon", bonus, "character/feature/paladin/oath-of-devotion/sacred-weapon")
}

// SacredWeaponImbuable reports a weapon the feature can imbue: a Melee weapon
// the table knows.
func SacredWeaponImbuable(id string) bool {
	w, ok := LookupWeapon(id)
	return ok && id != Torch && !w.Ranged()
}

// SacredWeaponLightText names the light an imbued weapon sheds.
func SacredWeaponLightText() string {
	return fmt.Sprintf("it sheds Bright Light in a %d-foot radius and Dim Light for %d feet beyond", SacredBrightFeet, SacredDimFeet)
}

// SacredWeaponEntry is the Channel Divinity entry that imbues one weapon item:
// "sacred-weapon:<item id>".
func SacredWeaponEntry(item string) string { return ChannelSacredWeapon + ":" + item }

// SacredWeaponItem reads the item ID an entry names.
func SacredWeaponItem(entry string) (string, bool) {
	item, ok := strings.CutPrefix(entry, ChannelSacredWeapon+":")
	return item, ok && item != "" && !strings.Contains(item, ":")
}
