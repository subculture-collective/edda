package srd521

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The Thief's item rules (SRD 5.2.1 PDF pp. 64, 94, 99, 102-103, 238 and 251;
// adapted, see Attribution): a Signal Whistle used with Utilize, the Wand of
// Magic Detection, attunement and the Ring of Jumping. Each function takes the
// trusted ItemFacts a caller read from durable server state, and an item no
// fact vouches for is unavailable, never assumed. What an item gives while it
// is worn is in magic_items.go.
const (
	ThievesToolsID         = "thieves-tools"
	SignalWhistleID        = "signal-whistle"
	WandOfMagicDetectionID = "wand-of-magic-detection"
	CloakOfProtectionID    = "cloak-of-protection"
	GauntletsOfOgrePowerID = "gauntlets-of-ogre-power"
	RingOfJumpingID        = "ring-of-jumping"
	RingOfProtectionID     = "ring-of-protection"

	// SignalWhistleFeet is how far a Signal Whistle can be heard.
	SignalWhistleFeet = 600
	// WandMaxCharges and WandChargeCost are the Wand of Magic Detection's.
	WandMaxCharges = 3
	WandChargeCost = 1
	// GauntletsStrength is the Strength score Gauntlets of Ogre Power give.
	GauntletsStrength = 19
	// AttunementCap is how many items a creature can be attuned to; the Thief's
	// Use Magic Device raises it by one.
	AttunementCap      = 3
	ThiefAttunementCap = 4
	// AttunementRangeFeet and AttunementRangeHours: attunement ends when the
	// item is farther than that for that long.
	AttunementRangeFeet  = 100
	AttunementRangeHours = 24

	// Recharge event kinds for a Wand of Magic Detection.
	RechargeDawn = "dawn"
	RechargeGM   = "gm-recharge"

	// Attunement end events.
	AttunementPrerequisiteLost = "prerequisite-lost"
	AttunementDistance         = "distance"
	AttunementDeath            = "death"
	AttunementOtherAttunes     = "other-attunes"
	AttunementShortRest        = "short-rest"
)

var (
	signalWhistleSource = prefix + "items/signal-whistle"
	wandMagicDetection  = prefix + "items/wand-of-magic-detection"
	attunementSource    = prefix + "magic-items/attunement"
)

// ItemFacts are the trusted facts about one item record. A field the caller
// does not know is its zero value, which never grants anything.
type ItemFacts struct {
	// Instance is the item record's identity and ID its srd521_id.
	Instance, ID string
	// Owned says the item is the actor's, in the actor's campaign.
	Owned bool
	// Held and Worn say how the actor has it equipped.
	Held, Worn bool
	// Attuned says the actor is attuned to it.
	Attuned bool
	// Charges is the item's current charges; nil says they are unknown.
	Charges *int
	// Recharged lists the authoritative recharge events already applied.
	Recharged []string
	// Spent are the spells the item can't cast again until the next dawn.
	Spent []string
}

// ---- Signal Whistle (Utilize; PDF p. 99) ----

// SignalWhistleResult is one blast: whether a listener at the trusted distance
// hears it. The whistle is not consumed.
type SignalWhistleResult struct {
	Heard        bool     `json:"heard"`
	DistanceFeet int      `json:"distance_feet"`
	Consumed     bool     `json:"consumed"`
	SourceIDs    []string `json:"source_ids"`
}

// SignalWhistleReason names why the whistle can't be used, or "": it must be
// the actor's own, used with the Utilize action, and the listener's distance
// must be a trusted fact.
func SignalWhistleReason(item ItemFacts, action string, distanceFeet *int) string {
	switch {
	case !item.Owned || item.ID != SignalWhistleID:
		return "That is not your Signal Whistle."
	case action != ActionUtilize:
		return "A Signal Whistle is used with the Utilize action."
	case distanceFeet == nil || *distanceFeet < 0:
		return "How far away the listener is is not known."
	}
	return ""
}

// UseSignalWhistle blows the whistle: a listener within 600 feet hears it, one
// at 601 does not. It consumes nothing and spends no charge.
func UseSignalWhistle(item ItemFacts, action string, distanceFeet *int) (*SignalWhistleResult, error) {
	if reason := SignalWhistleReason(item, action, distanceFeet); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return &SignalWhistleResult{Heard: *distanceFeet <= SignalWhistleFeet, DistanceFeet: *distanceFeet, SourceIDs: []string{signalWhistleSource}}, nil
}

// ---- Wand of Magic Detection (PDF p. 251) ----

// WandCast is one use of the wand: Detect Magic from the wand's charge, with
// its normal casting time, no components, no spell slot, no attunement and no
// destruction on the last charge.
type WandCast struct {
	Spell         string      `json:"spell"`
	ChargesBefore int         `json:"charges_before"`
	ChargesAfter  int         `json:"charges_after"`
	Charge        ChargeSpend `json:"charge"`
	SlotSpent     int         `json:"slot_spent"`
	Destroyed     bool        `json:"destroyed"`
	SourceIDs     []string    `json:"source_ids"`
}

// WandReason names why the wand can't be used, or "": it must be the actor's
// own wand, held, used with the Magic action, with a known charge to spend.
func WandReason(item ItemFacts, action string) string {
	switch {
	case !item.Owned || item.ID != WandOfMagicDetectionID:
		return "That is not your Wand of Magic Detection."
	case !item.Held:
		return "You must hold the wand."
	case action != ActionMagic:
		return "The wand is used with the Magic action."
	case item.Charges == nil || *item.Charges < 0 || *item.Charges > WandMaxCharges:
		return "The wand's charges are not known."
	case *item.Charges < WandChargeCost:
		return "The wand has no charges."
	}
	return ""
}

// UseWand expends one charge to cast Detect Magic. A Thief with Use Magic
// Device rolls 1d6 first: on a 6 the charge is not spent. The wand needs a
// charge either way; a 6 never waives that.
func UseWand(sheet *CharacterSheet, item ItemFacts, action string, dice Dice) (*WandCast, error) {
	if reason := WandReason(item, action); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	spend, err := SpendCharges(sheet, WandChargeCost, dice)
	if err != nil {
		return nil, err
	}
	cast := &WandCast{Spell: DetectMagicID, ChargesBefore: *item.Charges, ChargesAfter: *item.Charges - spend.Spent, Charge: spend, SourceIDs: append([]string{wandMagicDetection, prefix + "spells/detect-magic"}, spend.SourceIDs...)}
	return cast, nil
}

// WandRechargeEvent is one event that may recharge a wand. Only the server's own
// events count: a client's clock never does.
type WandRechargeEvent struct {
	ID   string
	Kind string
	// Authoritative says the server, not a client, recorded the event.
	Authoritative bool
	// PlaneHasDawn says the plane has a dawn. Without one only a GM recharge
	// event recharges the wand.
	PlaneHasDawn bool
}

// WandRecharge is one recharge: the d3, and the charges before and after.
type WandRecharge struct {
	EventID   string   `json:"event_id"`
	Die       int      `json:"die"`
	Before    int      `json:"before"`
	After     int      `json:"after"`
	SourceIDs []string `json:"source_ids"`
}

// RechargeWand regains 1d3 expended charges at an authoritative dawn, never
// above 3. A rest, a client clock, an event already applied, another item and
// a dawn on a plane without one are refused; a plane without a dawn takes only
// a GM's recharge event. The caller records the event, die and charges in one
// write, so a replay never rolls again.
func RechargeWand(item ItemFacts, event WandRechargeEvent, dice Dice) (*WandRecharge, error) {
	switch {
	case !item.Owned || item.ID != WandOfMagicDetectionID:
		return nil, fmt.Errorf("That is not your Wand of Magic Detection.")
	case item.Charges == nil || *item.Charges < 0 || *item.Charges > WandMaxCharges:
		return nil, fmt.Errorf("The wand's charges are not known.")
	case event.ID == "" || !event.Authoritative:
		return nil, fmt.Errorf("Only an event the server recorded recharges the wand.")
	case slices.Contains(item.Recharged, event.ID):
		return nil, fmt.Errorf("That recharge event was already applied.")
	case event.Kind == RechargeDawn && !event.PlaneHasDawn:
		return nil, fmt.Errorf("This plane has no dawn; only a GM's recharge event recharges the wand.")
	case event.Kind == RechargeGM && event.PlaneHasDawn:
		return nil, fmt.Errorf("A GM recharge event is for a plane without a dawn.")
	case event.Kind != RechargeDawn && event.Kind != RechargeGM:
		return nil, fmt.Errorf("The wand recharges at dawn, not by a rest.")
	case dice == nil:
		return nil, fmt.Errorf("dice source required")
	}
	roll := dice.Intn(3)
	if roll < 0 || roll >= 3 {
		return nil, fmt.Errorf("dice source returned an invalid d3 value")
	}
	return &WandRecharge{EventID: event.ID, Die: roll + 1, Before: *item.Charges, After: min(WandMaxCharges, *item.Charges+roll+1), SourceIDs: []string{wandMagicDetection}}, nil
}

// ---- Attunement (PDF p. 102) ----

// Attunement is one item a creature is attuned to.
type Attunement struct {
	Instance string `json:"instance"`
	Item     string `json:"item"`
}

// AttuneRequest is a request to attune to one item. The attunement is a Short
// Rest spent focusing on the item.
type AttuneRequest struct {
	ItemFacts
	// FocusedShortRest says a Short Rest finished with the actor focusing on
	// this item; RestInterrupted says it was interrupted. IdentifyRest says
	// the same rest was the one used to identify the item, which cannot also
	// be the attunement rest.
	FocusedShortRest, RestInterrupted, IdentifyRest bool
}

// attunableItems are the families of the items Edda plays that need
// attunement.
var attunableItems = sync.OnceValue(func() map[string]bool {
	families := map[string]bool{}
	for key, effect := range wornEffects {
		if family, _, _ := strings.Cut(key, "/"); effect.attune {
			families[family] = true
		}
	}
	families[WandOfTheWarMageID] = true
	for family, item := range spellItems {
		if !item.open {
			families[family] = true
		}
	}
	for family, item := range weaponItems {
		if item.attune {
			families[family] = true
		}
	}
	return families
})

// AttunementLimit is how many items the sheet's holder can be attuned to: 3,
// or 4 with the Thief's Use Magic Device.
func AttunementLimit(sheet *CharacterSheet) int {
	if thiefHas(sheet, FeatureUseMagicDevice) {
		return ThiefAttunementCap
	}
	return AttunementCap
}

// AttuneReason names why the request can't attune now, or "".
func AttuneReason(sheet *CharacterSheet, current []Attunement, req AttuneRequest) string {
	switch {
	case !req.Owned || req.Instance == "":
		return "You can attune only to an item you own."
	case spellItems[req.ID].open:
		return "The " + itemLabel(req.ID) + " needs no attunement."
	case !Attunable(req.ID):
		return "Edda does not attune to that item."
	case CanAttuneTo(sheet, req.ID) != "":
		return CanAttuneTo(sheet, req.ID)
	case slices.ContainsFunc(current, func(a Attunement) bool { return a.Instance == req.Instance }):
		return "You are already attuned to that item."
	case slices.ContainsFunc(current, func(a Attunement) bool { return a.Item == req.ID }):
		return "You are already attuned to an item of that kind."
	case req.RestInterrupted:
		return "The Short Rest was interrupted."
	case !req.FocusedShortRest:
		return "Attunement takes a Short Rest spent focusing on the item."
	case req.IdentifyRest:
		return "The Short Rest that identified the item can't also attune to it."
	case len(current) >= AttunementLimit(sheet):
		return fmt.Sprintf("You can be attuned to at most %d items.", AttunementLimit(sheet))
	}
	return ""
}

// Attune adds the item to the attunements. It changes nothing on a refusal.
func Attune(sheet *CharacterSheet, current []Attunement, req AttuneRequest) ([]Attunement, error) {
	if reason := AttuneReason(sheet, current, req); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return append(slices.Clone(current), Attunement{req.Instance, req.ID}), nil
}

// AttunementEvent is something that may end an attunement.
type AttunementEvent struct {
	Kind         string
	DistanceFeet int
	Hours        int
	// Cursed says the item is cursed, which a Short Rest cannot end.
	Cursed bool
}

// AttunementEnds says whether the event ends the attunement: the item's
// prerequisites ceasing, its being farther than 100 feet for 24 hours, the
// creature's death, another creature attuning to it, or the creature's own
// Short Rest spent ending it (unless the item is cursed).
func AttunementEnds(e AttunementEvent) bool {
	switch e.Kind {
	case AttunementPrerequisiteLost, AttunementDeath, AttunementOtherAttunes:
		return true
	case AttunementDistance:
		return e.DistanceFeet > AttunementRangeFeet && e.Hours >= AttunementRangeHours
	case AttunementShortRest:
		return !e.Cursed
	}
	return false
}

// ---- Ring of Jumping (PDF p. 238) ----

// RingOfJumpingReason names why the ring can't cast Jump now, or "": the
// actor's own ring, attuned and worn, the Bonus Action unspent, and the actor
// itself as the only target.
func RingOfJumpingReason(item ItemFacts, bonusAction bool, targetID, casterID string) string {
	switch {
	case !item.Owned || item.ID != RingOfJumpingID:
		return "That is not your Ring of Jumping."
	case !item.worn():
		return "You must wear the ring and be attuned to it."
	case !bonusAction:
		return "Your Bonus Action is already spent this turn."
	case targetID == "" || targetID != casterID:
		return "The ring casts Jump on you only."
	}
	return ""
}

// CastRingOfJumping casts Jump from the ring on its wearer: the Jump spell's own
// 1-minute effect (stored like any cast of it), with no slot, no charge and no
// component, and with no Ranger or Spellcasting grant. Taking the ring off
// prevents new casts but never ends a cast already made: the effect ends only
// by its own expiry.
func CastRingOfJumping(item ItemFacts, bonusAction bool, targetID, casterID, castID string, now int) (RangerEffect, error) {
	if reason := RingOfJumpingReason(item, bonusAction, targetID, casterID); reason != "" {
		return RangerEffect{}, fmt.Errorf("%s", reason)
	}
	if castID == "" || now < 0 {
		return RangerEffect{}, fmt.Errorf("a cast identity and a time are required")
	}
	return RangerEffect{Spell: JumpSpell, CastID: castID, CasterID: casterID, Potency: RangerEffectPotency(JumpSpell), StartedAt: now, ExpiresAt: now + RangerEffectSeconds(JumpSpell)}, nil
}

// JumpMovementFeet is the movement one Jump spends.
const JumpMovementFeet = 10

// SpellJumpCost is the movement a Jump spends: once on each of the creature's
// turns, up to 30 feet, for 10 feet of movement however far it goes (a 20-foot
// jump costs 10). A second jump the same turn, a farther jump and a jump with
// less than 10 feet of movement left are refused; it is not free movement.
func SpellJumpCost(distanceFeet int, usedThisTurn bool, movementLeft int) (int, error) {
	switch {
	case distanceFeet < 1 || distanceFeet > JumpMaxFeet:
		return 0, fmt.Errorf("Jump covers 1 to %d feet", JumpMaxFeet)
	case usedThisTurn:
		return 0, fmt.Errorf("Jump was already used on this turn")
	case movementLeft < JumpMovementFeet:
		return 0, fmt.Errorf("a Jump spends %d feet of movement", JumpMovementFeet)
	}
	return JumpMovementFeet, nil
}

// worn says the item gives its bonus: the actor's own, attuned and worn.
func (i ItemFacts) worn() bool { return i.Owned && i.Attuned && i.Worn }

func itemLabel(id string) string {
	if m, err := MagicListingFor(EquipmentIdentityForSlug(id)); err == nil {
		return m.Name
	}
	return ""
}
