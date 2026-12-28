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
	// WandMaxCharges are the Wand of Magic Detection's.
	WandMaxCharges = 3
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
	attunementSource    = prefix + "magic-items/attunement"
)

// ItemFacts are the trusted facts about one item record. A field the caller
// does not know is its zero value, which never grants anything.
type ItemFacts struct {
	// Instance is the item record's identity and ID its srd521_id.
	Instance, ID string
	// Type tells apart the kinds of an item that are not copies of each other, the Ioun
	// Stones, or "".
	Type string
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
	// Stored are the spells that an item holds which others cast into it.
	Stored []StoredSpell
	// Parts are what is on or in the item, by name: the gems of a helm, or nil for an item
	// without any.
	Parts map[string]int
	// Control is who has the upper hand, a Dragon Orb or whoever is attuned to it.
	Control string
	// Pending is a spell that has come out of the item and waits to be aimed.
	Pending *PendingSpell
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

// WandRechargeEvent is one event that recharges items: a dawn the campaign clock
// passed, or the recharge the campaign's owner set on a plane without a dawn. A
// rest or a client's clock is none.
type WandRechargeEvent struct{ ID, Kind string }

// WandRecharge is one recharge: the die, and the charges before and after.
type WandRecharge struct {
	EventID   string   `json:"event_id"`
	Die       int      `json:"die"`
	Before    int      `json:"before"`
	After     int      `json:"after"`
	SourceIDs []string `json:"source_ids"`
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

// CopyOf is what the item is a copy of. Nobody can attune to two copies of an item.
func (i ItemFacts) CopyOf() string {
	if i.Type == "" {
		return i.ID
	}
	return i.ID + "/" + i.Type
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
	case slices.ContainsFunc(current, func(a Attunement) bool { return a.Item == req.CopyOf() }):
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
	return append(slices.Clone(current), Attunement{req.Instance, req.CopyOf()}), nil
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
	if family, variant, ok := strings.Cut(id, "/"); ok {
		m, _ := MagicListingFor(itemIdentityPrefix + family + "/variant/" + variant)
		return m.Name
	}
	if m, err := MagicListingFor(EquipmentIdentityForSlug(id)); err == nil {
		return m.Name
	}
	return ""
}
