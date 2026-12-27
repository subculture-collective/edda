package srd521

import (
	"fmt"
	"math"
	"slices"
)

// Worn items whose Magic action gives the wearer an effect that lasts (SRD 5.2.1
// PDF pp. 215, 239 and 253; adapted, see Attribution): flight or the Invisible
// condition. The live effect is kept with the potions the character drank
// (PotionsKey), names the item it comes from and ends once that item is off.
const (
	CloakOfInvisibilityID = "cloak-of-invisibility"
	RingOfInvisibilityID  = "ring-of-invisibility"
	WingedBootsID         = "winged-boots"
	WingsOfFlyingID       = "wings-of-flying"

	// ItemReadyKey is the campaign second at which Wings of Flying can be used
	// again.
	ItemReadyKey = "srd521_ready_at"

	// ItemUseFree is the encounter spend of an item use that takes no action.
	ItemUseFree = "item-use-free"
	// EndsWithBonus and EndsFreely are what it takes to end a WornPower early,
	// beside ActionMagic.
	EndsWithBonus = "bonus"
	EndsFreely    = "no-action"
)

// WornPower is what one such item does.
type WornPower struct {
	ID, Name string
	// Spell is the spell its effect is read with, FlySpell or InvisibilitySpell,
	// and Feet the Fly Speed.
	Spell string
	Feet  int
	// Seconds is how long the effect lasts, or 0 for one that lasts until it is
	// ended.
	Seconds int
	// End is the action that ends it early, or "" for one that can't be ended.
	End string
	// RestDie is the die that says how many hours after its end the item can't be
	// used.
	RestDie int

	does, ends string
}

var wornPowers = map[string]WornPower{
	WingedBootsID:         {Spell: FlySpell, Feet: 30, Seconds: 3600, does: "gain a Fly Speed of 30 feet for 1 hour; if you are flying when it ends, you descend 30 feet each round and land unharmed"},
	WingsOfFlyingID:       {Spell: FlySpell, Feet: FlySpeedFeet, Seconds: 3600, End: ActionMagic, RestDie: 12, does: "turn the cloak into wings that give you a Fly Speed of 60 feet for 1 hour, or until you take a Magic action to end it; if you are aloft when they go, you fall, and they can't be used again for 1d12 hours", ends: "the wings turn back into a cloak"},
	CloakOfInvisibilityID: {Spell: InvisibilitySpell, Seconds: 3600, End: EndsFreely, does: "pull up its hood and have the Invisible condition for 1 hour, or until you pull the hood down or take the cloak off; attacking or casting doesn't end it", ends: "you pull the hood down, and you are visible again"},
	RingOfInvisibilityID:  {Spell: InvisibilitySpell, End: EndsWithBonus, does: "have the Invisible condition until you take the ring off or take a Bonus Action to become visible again; attacking or casting doesn't end it", ends: "you are visible again"},
}

func init() {
	for id, charges := range map[string]recharge{WingedBootsID: {max: 4, die: 4}, WingsOfFlyingID: {}, CloakOfInvisibilityID: {max: 3, die: 3}, RingOfInvisibilityID: {}} {
		slot, use := map[string]string{WingedBootsID: slotFeet, WingsOfFlyingID: slotCloak, CloakOfInvisibilityID: slotCloak}[id], "you can take a Magic action"
		if charges.max > 0 {
			use += fmt.Sprintf(" and spend 1 of its %d charges", charges.max)
		}
		gives := use + " while you wear it to " + wornPowers[id].does
		if charges.max > 0 {
			gives += "; it " + charges.text()
		}
		wornEffects[id] = wornEffect{slot: slot, attune: true, acts: true, charges: charges, gives: gives}
		itemActivations[id] = ActionMagic
	}
}

// WornPowerOf is the lasting effect of the item family's Magic action.
func WornPowerOf(family string) (WornPower, bool) {
	p, ok := wornPowers[family]
	p.ID, p.Name = family, ItemLabel(family)
	return p, ok
}

// Source is the item's SRD identity.
func (p WornPower) Source() string { return itemIdentityPrefix + p.ID }

// lasts is the effect while it is live, for the sheet.
func (p WornPower) lasts() string {
	effect := "Invisible"
	if p.Feet > 0 {
		effect = fmt.Sprintf("a Fly Speed of %d feet", p.Feet)
	}
	switch p.End {
	case ActionMagic:
		return effect + ", until you end it with a Magic action or its hour is over"
	case EndsWithBonus:
		return effect + ", until you end it with a Bonus Action"
	case EndsFreely:
		return effect + ", until you end it, which takes no action, or its hour is over"
	}
	return effect + ", until its hour is over"
}

// Does says what the Magic action gives, and Ends what ending it early does.
func (p WornPower) Does() string { return p.does }
func (p WornPower) Ends() string { return p.ends }

// Start is the effect of the item record from campaign second now.
func (p WornPower) Start(actionID, item string, now int) PotionEffect {
	e := PotionEffect{ID: actionID, Potion: p.ID, Item: item, Spell: p.Spell, StartedAt: now, ExpiresAt: now + p.Seconds}
	if p.Seconds == 0 {
		e.ExpiresAt = math.MaxInt32
	}
	return e
}

// Power is what the effect's item does, or false for a potion's effect.
func (e PotionEffect) Power() (WornPower, bool) {
	if e.Item == "" {
		return WornPower{}, false
	}
	return WornPowerOf(e.Potion)
}

// Name is the potion, the item or the spell of a glyph that gives the effect.
func (e PotionEffect) Name() string {
	if power, ok := e.Power(); ok {
		return power.Name
	}
	if e.Stored() {
		held := HeldSpell{ID: e.Spell, Choice: e.Choice, Slot: e.Slot}
		return held.Name() + " (Glyph of Warding)"
	}
	p, _ := e.potion()
	return p.Name
}

// LiveWornPower is the live effect of one of the character's item records, or
// nil.
func LiveWornPower(stats []byte, item string, now int) *PotionEffect {
	live, _ := DecodePotionEffects(stats)
	at := slices.IndexFunc(live, func(e PotionEffect) bool {
		return e.Item != "" && e.Item == item && e.StartedAt <= now && now < e.ExpiresAt
	})
	if at < 0 {
		return nil
	}
	return &live[at]
}

// WornStill reports whether the item behind the effect is still worn and
// attuned. A potion needs nothing worn.
func (e PotionEffect) WornStill(stats []byte) bool {
	if e.Item == "" {
		return true
	}
	items, err := readWornItems(stats)
	w := readWearing(stats)
	return err == nil && slices.ContainsFunc(items, func(i wornItem) bool { return i.id == e.Item && i.Family == e.Potion && i.on(w) })
}

// EndedWornPowers is each live effect whose item is no longer worn and attuned or
// has merged into a Wild Shape form, so that it ends at campaign second now.
func EndedWornPowers(stats []byte, now int) []PotionEffect {
	effects, err := DecodePotionEffects(stats)
	if err != nil {
		return nil
	}
	b := readBuild(stats)
	_, wears := formWears(b)
	merged := GearAway(b, now) && !wears
	return slices.DeleteFunc(effects, func(e PotionEffect) bool {
		return e.Item == "" || e.ExpiresAt <= now || !merged && e.WornStill(stats)
	})
}

// WornPowerReason names why the item's Magic action isn't open at campaign second
// now, or "".
func WornPowerReason(sheet *CharacterSheet, stats []byte, item ItemRecord, now int) string {
	power, ok := WornPowerOf(item.ID)
	live := LiveWornPower(stats, item.Instance, now)
	switch {
	case !ok || sheet == nil || !item.Owned:
		return "That is not an item with such a use."
	case sheet.HP.Value < 1:
		return "You need at least 1 Hit Point to use the " + item.Name + "."
	case !item.Attuned:
		return "Attune to the " + item.Name + " first."
	case !item.Worn:
		return "Put on the " + item.Name + " first."
	case itemMerged(readBuild(stats), item.Instance, now):
		return "The " + item.Name + " is merged into your form."
	case live != nil && power.End != "":
		return ""
	case item.Charges != nil && *item.Charges < 1:
		return "The " + item.Name + " has no charges left."
	case item.ReadyAt > now:
		return fmt.Sprintf("The %s can't be used again yet: at most %d more hours.", item.Name, (item.ReadyAt-now+3599)/3600)
	}
	return ""
}
