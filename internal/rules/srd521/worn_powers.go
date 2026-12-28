package srd521

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Worn items whose Magic action gives the wearer an effect that lasts (SRD 5.2.1
// PDF pp. 215-253; adapted, see Attribution): flight, the Invisible condition,
// Truesight, a doubled Speed or a ring nobody notices. The live effect is kept with the potions the character drank
// (PotionsKey), names the item it comes from and ends once that item is off.
const (
	CloakOfInvisibilityID = "cloak-of-invisibility"
	RingOfInvisibilityID  = "ring-of-invisibility"
	WingedBootsID         = "winged-boots"
	WingsOfFlyingID       = "wings-of-flying"
	GemOfSeeingID         = "gem-of-seeing"
	RingOfMindShieldingID = "ring-of-mind-shielding"

	// ItemLeftKey is the seconds that Boots of Speed still work until their wearer
	// finishes a Long Rest. Without it they have them all.
	ItemLeftKey = "srd521_seconds_left"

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
	// or "", and Feet the Fly Speed.
	Spell string
	Feet  int
	// Truesight is the range of the Truesight it gives.
	Truesight int
	// Seconds is how long the effect lasts, or 0 for one that lasts until it is
	// ended.
	Seconds int
	// Rations says Seconds are all it has until its wearer finishes a Long Rest, in
	// as many parts as they like.
	Rations bool
	// Bonus says a Bonus Action starts it, instead of a Magic action.
	Bonus bool
	// End is the action that ends it early, or "" for one that can't be ended.
	End string
	// RestDie is the die that says how many hours after its end the item can't be
	// used.
	RestDie int

	does, ends string
	// effect is what lasts, for the sheet and the storyteller, or "" for flight or
	// invisibility.
	effect string
}

var wornPowers = map[string]WornPower{
	WingedBootsID:         {Spell: FlySpell, Feet: 30, Seconds: 3600, does: "gain a Fly Speed of 30 feet for 1 hour; if you are flying when it ends, you descend 30 feet each round and land unharmed"},
	WingsOfFlyingID:       {Spell: FlySpell, Feet: FlySpeedFeet, Seconds: 3600, End: ActionMagic, RestDie: 12, does: "turn the cloak into wings that give you a Fly Speed of 60 feet for 1 hour, or until you take a Magic action to end it; if you are aloft when they go, you fall, and they can't be used again for 1d12 hours", ends: "the wings turn back into a cloak"},
	CloakOfInvisibilityID: {Spell: InvisibilitySpell, Seconds: 3600, End: EndsFreely, does: "pull up its hood and have the Invisible condition for 1 hour, or until you pull the hood down or take the cloak off; attacking or casting doesn't end it", ends: "you pull the hood down, and you are visible again"},
	RingOfInvisibilityID:  {Spell: InvisibilitySpell, End: EndsWithBonus, does: "have the Invisible condition until you take the ring off or take a Bonus Action to become visible again; attacking or casting doesn't end it", ends: "you are visible again"},
	GemOfSeeingID:         {Truesight: 120, Seconds: 600, does: "peer through the gem for 10 minutes, with Truesight out to 120 feet", effect: "Truesight out to 120 feet through the gem"},
	RingOfMindShieldingID: {End: ActionMagic, does: "make the ring imperceptible until you take another Magic action to make it perceptible, take it off or die", ends: "the ring can be perceived again", effect: "nobody can perceive the ring"},
	BootsOfSpeedID:        {Seconds: 600, Rations: true, Bonus: true, End: EndsWithBonus, does: "click the heels together, which doubles your Speed and gives Opportunity Attacks against you Disadvantage until you click them again; they work for 10 minutes in all until you finish a Long Rest", ends: "your Speed is no longer doubled", effect: "your Speed is doubled and Opportunity Attacks against you have Disadvantage"},
	GlamouredLeatherID:    {Bonus: true, End: EndsWithBonus, does: "give it the look of ordinary clothing or of another kind of armor, as you describe it, until you end that or take it off; it stays as heavy and as bulky as it is", ends: "it looks like Studded Leather Armor again", effect: "the armor has the look its wearer gave it"},
}

func init() {
	for id, charges := range map[string]recharge{WingedBootsID: {max: 4, die: 4}, WingsOfFlyingID: {}, CloakOfInvisibilityID: {max: 3, die: 3}, RingOfInvisibilityID: {}, GemOfSeeingID: {max: 3, die: 3}, RingOfMindShieldingID: {}, BootsOfSpeedID: {}, GlamouredLeatherID: {}} {
		slot, use := map[string]string{WingedBootsID: slotFeet, WingsOfFlyingID: slotCloak, CloakOfInvisibilityID: slotCloak, BootsOfSpeedID: slotFeet}[id], "you can take a Magic action"
		if wornPowers[id].Bonus {
			use = "you can take a Bonus Action"
		}
		if charges.max > 0 {
			use += fmt.Sprintf(" and spend 1 of its %d charges", charges.max)
		}
		gives := use + " while you wear it to " + wornPowers[id].does
		if charges.max > 0 {
			gives += "; it " + charges.text()
		}
		effect := wornEffect{slot: slot, attune: true, acts: true, charges: charges, gives: gives}
		switch id {
		case GlamouredLeatherID:
			effect = wornEffects[id]
			effect.acts, effect.gives = true, effect.gives+"; "+gives
		case RingOfMindShieldingID:
			effect.gives = mindShield + "; " + gives + "; when you die wearing it, your soul enters the ring unless it already houses one, and can speak telepathically with whoever wears it"
			effect.tells = mindShield + "; if the character dies wearing it, its soul enters the ring, unless the ring already houses one, and can leave for the afterlife whenever it likes"
		}
		wornEffects[id] = effect
		if itemActivations[id] = ActionMagic; wornPowers[id].Bonus {
			itemActivations[id] = "bonus"
		}
	}
}

// mindShield is what a Ring of Mind Shielding does all the time.
const mindShield = "magic can't read its wearer's thoughts, tell whether the wearer is lying, or learn the wearer's alignment or creature type, and creatures can speak to the wearer telepathically only if the wearer allows it"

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
	effect := cmp.Or(p.effect, "Invisible")
	if p.Feet > 0 {
		effect = fmt.Sprintf("a Fly Speed of %d feet", p.Feet)
	}
	switch {
	case p.Seconds == 0 && p.End == ActionMagic:
		return effect + ", until you end it with a Magic action"
	case p.Rations:
		return effect + ", until you end it with a Bonus Action or its time is over"
	case p.ID == GemOfSeeingID:
		return effect + ", until its 10 minutes are over"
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
func (p WornPower) Start(actionID string, item ItemRecord, now int) PotionEffect {
	e := PotionEffect{ID: actionID, Potion: p.ID, Item: item.Instance, Spell: p.Spell, StartedAt: now, ExpiresAt: now + p.Seconds}
	if p.Rations && item.Left != nil {
		e.ExpiresAt = now + min(p.Seconds, *item.Left)
	}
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
	case !item.Attuned && wornEffects[item.ID].attune:
		return "Attune to the " + item.Name + " first."
	case !item.Worn:
		return "Put on the " + item.Name + " first."
	case itemMerged(readBuild(stats), item.Instance, now):
		return "The " + item.Name + " is merged into your form."
	case live != nil && power.End != "":
		return ""
	case item.Charges != nil && *item.Charges < 1:
		return "The " + item.Name + " has no charges left."
	case item.Left != nil && *item.Left < 1:
		return "The " + item.Name + " have worked for 10 minutes: they work again once you finish a Long Rest."
	case item.ReadyAt > now:
		return fmt.Sprintf("The %s can't be used again yet: at most %d more hours.", item.Name, (item.ReadyAt-now+3599)/3600)
	}
	return ""
}
