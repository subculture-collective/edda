package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Bardic Inspiration, Font of Inspiration and Superior Inspiration on the
// isolated Bard class feature fixture (SRD 5.2.1 PDF pp. 31-33; adapted, see
// Attribution).
//
//   - Bardic Inspiration (#511): as a Bonus Action the Bard spends one use and
//     gives one other creature within 60 feet that can see or hear the Bard one
//     die, held for one hour. Nothing is rolled: the die is the Bard's current
//     Bardic Inspiration die. A creature holds at most one die.
//   - Font of Inspiration (#521): from Bard level 5, with no action, expend one
//     spell slot of any level to regain one expended use. It is not spellcasting.
//   - Superior Inspiration (#526): at Bard level 18, rolling Initiative regains
//     expended uses until two remain.
//
// A character chooses when to spend its held die (roll_window.go, failed_save.go).
// A creature that holds one spends it on the first attack roll or saving throw it
// fails and the die can still turn (HeldDie).
const (
	// BardicInspirationGive is the action kind that confers a die; the intent's
	// target is the recipient.
	BardicInspirationGive = "bardic-inspiration"
	// FontOfInspirationUse is the action kind that converts one slot into one
	// use; the intent's slot level is the slot expended.
	FontOfInspirationUse = "font-of-inspiration"
	// FeatureSuperiorInspiration is the level 18 Bard feature.
	FeatureSuperiorInspiration = "superior-inspiration"

	// HeldInspirationKey holds a creature's one Bardic Inspiration die in its
	// stats.
	HeldInspirationKey = "srd521_bardic_inspiration"
	// BardicInspirationRangeFeet is how far the recipient may be.
	BardicInspirationRangeFeet = 60
	// BardicInspirationSeconds is how long a given die lasts.
	BardicInspirationSeconds = 3600

	// SuperiorInspirationThreshold is the number of uses Initiative restores
	// to, whatever the ordinary capacity.
	SuperiorInspirationThreshold = 2

	superiorInspirationSource = prefix + "bard/superior-inspiration"
	superiorInspirationLevel  = 18
	fontOfInspirationLevelMin = 5
)

// HeldInspiration is the one die a creature holds from a Bard.
type HeldInspiration struct {
	// Die is the die's sides: 6, 8, 10 or 12.
	Die int `json:"die"`
	// GivenBy is the Bard's character ID.
	GivenBy string `json:"given_by"`
	// GivenAt and ExpiresAt are campaign seconds; the die lasts one hour.
	GivenAt   int `json:"given_at"`
	ExpiresAt int `json:"expires_at"`
}

// Live reports a die that has not yet expired at campaign second now.
func (h *HeldInspiration) Live(now int) bool { return h != nil && now < h.ExpiresAt }

// InspirationRoll is a creature's Bardic Inspiration die, rolled and added to a failed
// d20 Test.
type InspirationRoll struct {
	Die   int `json:"die"`
	Sides int `json:"sides"`
}

// Bonus is what the die added, or 0 without one.
func (r *InspirationRoll) Bonus() int {
	if r == nil {
		return 0
	}
	return r.Die
}

// HeldDie is the Bardic Inspiration die a creature may add to a d20 Test it fails.
// Spend takes the die away from the creature once it is rolled.
type HeldDie struct {
	Sides int
	Spend func(rolled int) error
}

// turn rolls the die when total is short of needed by no more than the die can add. It
// returns nil when there is no die or it stays with the creature.
func (h *HeldDie) turn(total, needed int, dice Dice) (*InspirationRoll, error) {
	if h == nil || total >= needed || needed-total > h.Sides {
		return nil, nil
	}
	face := dice.Intn(h.Sides)
	if face < 0 || face >= h.Sides {
		return nil, fmt.Errorf("invalid Bardic Inspiration die")
	}
	r := &InspirationRoll{Die: face + 1, Sides: h.Sides}
	return r, h.Spend(r.Die)
}

// DecodeHeldInspiration reads stats.srd521_bardic_inspiration strictly. Absence
// and null mean no die; anything unreadable fails closed.
func DecodeHeldInspiration(stats []byte) (*HeldInspiration, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	raw, ok := envelope[HeldInspirationKey]
	if !ok || string(raw) == "null" {
		return nil, nil
	}
	var held HeldInspiration
	if !exactKeys(raw, "die", "given_by", "given_at", "expires_at") || json.Unmarshal(raw, &held) != nil || !slices.Contains([]int{6, 8, 10, 12}, held.Die) || held.GivenBy == "" || held.GivenAt < 0 || held.ExpiresAt != held.GivenAt+BardicInspirationSeconds {
		return nil, fmt.Errorf("unsupported Bardic Inspiration state")
	}
	return &held, nil
}

// exactKeys reports an object with exactly the named keys, none null.
func exactKeys(raw json.RawMessage, keys ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(keys) {
		return false
	}
	for _, key := range keys {
		if value, ok := fields[key]; !ok || string(value) == "null" {
			return false
		}
	}
	return true
}

// bardFeatureReason is the shared gate: the entitled isolated Bard with the
// playable feature and at least 1 Hit Point.
func bardFeatureReason(b *Build, sheet *CharacterSheet, feature, label string) string {
	switch {
	case sheet == nil || b == nil || b.Features == nil || b.Class != "bard" || !HasFeature(sheet, feature):
		return label + " requires a Bard."
	case sheet.HP.Value < 1:
		return label + " needs at least 1 Hit Point."
	}
	return ""
}

// BardicInspirationUsesLeft returns the sheet's remaining and maximum uses.
func BardicInspirationUsesLeft(sheet *CharacterSheet) (current, maximum int) {
	return resourceUses(sheet, FeatureBardicInspiration)
}

// BardicInspirationReason names why the Bard cannot give a die now, or "". The
// caller checks the Bonus Action, the recipient and the conditions.
func BardicInspirationReason(b *Build, sheet *CharacterSheet) string {
	if reason := bardFeatureReason(b, sheet, FeatureBardicInspiration, "Bardic Inspiration"); reason != "" {
		return reason
	}
	if current, _ := BardicInspirationUsesLeft(sheet); current < 1 {
		return "No Bardic Inspiration use remains."
	}
	return ""
}

// InspirationReceipt is the public account of one die given.
type InspirationReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	TargetID     string `json:"target_id"`
	Target       string `json:"target"`
	// Die is the die's sides. It is not rolled.
	Die        int      `json:"die"`
	GivenAt    int      `json:"given_at"`
	ExpiresAt  int      `json:"expires_at"`
	UsesBefore int      `json:"uses_before"`
	UsesAfter  int      `json:"uses_after"`
	SourceIDs  []string `json:"source_ids"`
}

// GiveInspiration spends one use and returns the die the recipient holds. It
// changes only b: the caller saves the spent count and the recipient's die. A
// recipient who already holds a live die is refused, never overwritten.
func GiveInspiration(b *Build, sheet *CharacterSheet, bardID, targetID, targetName string, existing *HeldInspiration, now int) (*InspirationReceipt, *HeldInspiration, error) {
	if reason := BardicInspirationReason(b, sheet); reason != "" {
		return nil, nil, fmt.Errorf("Bardic Inspiration unavailable: %s", reason)
	}
	if existing.Live(now) || targetID == "" || targetID == bardID {
		return nil, nil, fmt.Errorf("Bardic Inspiration unavailable: choose another creature that holds no die")
	}
	_, level := hitDiceResource(sheet)
	held := &HeldInspiration{Die: BardicInspirationDie(level), GivenBy: bardID, GivenAt: now, ExpiresAt: now + BardicInspirationSeconds}
	current, _ := BardicInspirationUsesLeft(sheet)
	b.Features.InspirationSpent++
	return &InspirationReceipt{RulesVersion: "srd-5.2.1", Kind: BardicInspirationGive, TargetID: targetID, Target: targetName, Die: held.Die, GivenAt: now, ExpiresAt: held.ExpiresAt, UsesBefore: current, UsesAfter: current - 1, SourceIDs: []string{bardicInspirationSource}}, held, nil
}

// InspirationFacts is one trusted ruling about what a creature perceives of the
// Bard. Every field is explicit: a missing sense is unknown and fails closed.
type InspirationFacts struct {
	Profile  string   `json:"profile"`
	Bards    []string `json:"actor_ids"`
	Location string   `json:"location_id"`
	Hidden   *bool    `json:"hidden"`
	Distance *int     `json:"distance_feet"`
	CanSee   *bool    `json:"can_see"`
	CanHear  *bool    `json:"can_hear"`
}

// InspirationTargetProfile is the one profile the ruling may state.
const InspirationTargetProfile = "inspiration-target-v1"

// InspirationTargetKey holds the ruling in the recipient's stats.
const InspirationTargetKey = "srd521_inspiration_target"

// ParseInspirationFacts reads one exact ruling for bard at location and reports
// whether the creature may receive a die: not hidden, within 60 feet and able
// to see or hear the Bard.
func ParseInspirationFacts(raw []byte, bard, location string) (InspirationFacts, bool) {
	var f InspirationFacts
	if !exactKeys(raw, "profile", "actor_ids", "location_id", "hidden", "distance_feet", "can_see", "can_hear") || json.Unmarshal(raw, &f) != nil {
		return f, false
	}
	if f.Profile != InspirationTargetProfile || !slices.Contains(f.Bards, bard) || f.Location == "" || f.Location != location || f.Hidden == nil || *f.Hidden || f.Distance == nil || *f.Distance < 0 || *f.Distance > BardicInspirationRangeFeet || f.CanSee == nil || f.CanHear == nil || !(*f.CanSee || *f.CanHear) {
		return f, false
	}
	return f, true
}

// FontReceipt is the public account of one slot converted into one use.
type FontReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	SlotLevel    int      `json:"slot_level"`
	SlotsBefore  int      `json:"slots_before"`
	SlotsAfter   int      `json:"slots_after"`
	UsesBefore   int      `json:"uses_before"`
	UsesAfter    int      `json:"uses_after"`
	SourceIDs    []string `json:"source_ids"`
}

// FontOfInspirationReason names why the Bard cannot convert a slot of
// slotLevel now, or "". It needs level 5, an expended use and an unspent slot
// of that level. It asks for no action and counts no cast.
func FontOfInspirationReason(b *Build, sheet *CharacterSheet, slotLevel int) string {
	if reason := bardFeatureReason(b, sheet, FeatureFontOfInspiration, "Font of Inspiration"); reason != "" {
		return reason
	}
	current, maximum := BardicInspirationUsesLeft(sheet)
	if slotLevel < 1 || slotLevel > 9 {
		return "Choose the level of the spell slot to expend."
	}
	if current >= maximum {
		return "Every Bardic Inspiration use is available; there is nothing to regain."
	}
	if slots, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", slotLevel)); slots < 1 {
		return fmt.Sprintf("No level %d spell slot remains.", slotLevel)
	}
	return ""
}

// UseFontOfInspiration expends one slot and regains one use. It changes only b.
func UseFontOfInspiration(b *Build, sheet *CharacterSheet, slotLevel int) (*FontReceipt, error) {
	if reason := FontOfInspirationReason(b, sheet, slotLevel); reason != "" {
		return nil, fmt.Errorf("Font of Inspiration unavailable: %s", reason)
	}
	current, _ := BardicInspirationUsesLeft(sheet)
	slots, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", slotLevel))
	for len(b.Features.SlotsSpent) < 9 {
		b.Features.SlotsSpent = append(b.Features.SlotsSpent, 0)
	}
	b.Features.SlotsSpent[slotLevel-1]++
	b.Features.InspirationSpent--
	normalizeSlotsSpent(b.Features)
	return &FontReceipt{RulesVersion: "srd-5.2.1", Kind: FontOfInspirationUse, SlotLevel: slotLevel, SlotsBefore: slots, SlotsAfter: slots - 1, UsesBefore: current, UsesAfter: current + 1, SourceIDs: []string{fontOfInspirationSource}}, nil
}

// SuperiorInspirationReceipt is the public account of the Initiative recovery.
type SuperiorInspirationReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Threshold    int      `json:"threshold"`
	UsesBefore   int      `json:"uses_before"`
	UsesAfter    int      `json:"uses_after"`
	Regained     int      `json:"regained"`
	SourceIDs    []string `json:"source_ids"`
}

// SuperiorInspiration applies the level 18 Bard's Initiative recovery: with
// fewer than two uses left, expended uses return until two remain. Only an
// expended use can return, so a Bard whose capacity is 1 still never holds more
// than that. It is bound to the Initiative event the caller names, never to the
// start of a turn or round, and changes only b. It returns nil for any other
// character.
func SuperiorInspiration(b *Build, sheet *CharacterSheet) *SuperiorInspirationReceipt {
	if b == nil || b.Features == nil || b.Class != "bard" || !HasFeature(sheet, FeatureSuperiorInspiration) {
		return nil
	}
	current, _ := BardicInspirationUsesLeft(sheet)
	regained := 0
	if current < SuperiorInspirationThreshold {
		regained = min(b.Features.InspirationSpent, SuperiorInspirationThreshold-current)
	}
	b.Features.InspirationSpent -= regained
	return &SuperiorInspirationReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureSuperiorInspiration, Threshold: SuperiorInspirationThreshold, UsesBefore: current, UsesAfter: current + regained, Regained: regained, SourceIDs: []string{superiorInspirationSource}}
}
