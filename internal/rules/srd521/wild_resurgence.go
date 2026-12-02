package srd521

import "fmt"

// Wild Resurgence (level 5) and Nature Magician (Archdruid, level 20) (SRD
// 5.2.1 PDF p. 43; adapted, see Attribution): the isolated Druid converts
// between its Wild Shape uses and spell slots with no action.
//
//   - A Druid with no Wild Shape use left expends one spell slot of any level
//     it has to regain one use, once on each of its turns.
//   - A Druid expends one Wild Shape use to gain one level 1 spell slot, once
//     until it finishes a Long Rest.
//   - A level 20 Druid converts a chosen number of unexpended Wild Shape uses
//     into one slot, each use contributing 2 spell levels, once until it
//     finishes a Long Rest. Its own lock is apart from Wild Resurgence's.
//
// A gained slot is a created slot, kept in the same ledger Flexible Casting
// uses: it is spent before an ordinary slot and a Long Rest takes it away.
// None of these is casting, so none counts the turn's one slot cast.
const (
	FeatureWildResurgence = "wild-resurgence"
	FeatureNatureMagician = "nature-magician"

	// WildResurgenceUse expends a slot (slot_level) for one Wild Shape use.
	WildResurgenceUse = "wild-resurgence-use"
	// WildResurgenceSlot expends one Wild Shape use for a level 1 slot.
	WildResurgenceSlot = "wild-resurgence-slot"
	// NatureMagicianUse converts Wild Shape uses into one slot of level
	// slot_level, an even level from 2 to 8.
	NatureMagicianUse = "nature-magician"

	WildResurgenceLevel = 5
	NatureMagicianLevel = 20
	// SpellLevelsPerUse is what each Wild Shape use contributes to a
	// Nature Magician slot.
	SpellLevelsPerUse = 2

	// resourceResurgenceSlot and resourceNatureMagician are the once-until-a-
	// Long-Rest locks.
	resourceResurgenceSlot = "wild-resurgence-slot"
	resourceNatureMagician = "nature-magician"

	wildResurgenceSource = prefix + "druid/wild-resurgence"
	// maxDruidCreatedSlots is one slot from each conversion.
	maxDruidCreatedSlots = 2
	druidCreatedSlotMax  = 8
)

// WildResurgenceReceipt is the public account of one conversion.
type WildResurgenceReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// SlotLevel is the slot expended or gained.
	SlotLevel int `json:"slot_level"`
	// UsesConverted is the Wild Shape uses a Nature Magician conversion spent.
	UsesConverted int      `json:"uses_converted,omitempty"`
	SlotsBefore   int      `json:"slots_before"`
	SlotsAfter    int      `json:"slots_after"`
	UsesBefore    int      `json:"uses_before"`
	UsesAfter     int      `json:"uses_after"`
	SourceIDs     []string `json:"source_ids"`
}

func druidConversionReason(b *Build, sheet *CharacterSheet, feature, label string, level int) string {
	if b == nil || b.Features == nil || b.Class != "druid" || !HasFeature(sheet, feature) {
		return fmt.Sprintf("%s needs the isolated Druid of level %d or more.", label, level)
	}
	return ""
}

// WildResurgenceUseReason names why the Druid can't expend a slot of
// slotLevel for a Wild Shape use now, or "". The once-per-turn limit is the
// encounter's to check.
func WildResurgenceUseReason(b *Build, sheet *CharacterSheet, slotLevel int) string {
	if reason := druidConversionReason(b, sheet, FeatureWildResurgence, "Wild Resurgence", WildResurgenceLevel); reason != "" {
		return reason
	}
	if uses, _ := resourceUses(sheet, FeatureWildShape); uses != 0 {
		return "Wild Resurgence gives a Wild Shape use only when you have none left."
	}
	switch {
	case slotLevel < 1 || slotLevel > 9:
		return "Choose the level of the spell slot to expend."
	case CastSlotsLeft(sheet, slotLevel) < 1:
		return fmt.Sprintf("No level %d spell slot remains.", slotLevel)
	}
	return ""
}

// UseWildResurgenceUse expends one slot and regains one Wild Shape use. It
// changes only b.
func UseWildResurgenceUse(b *Build, sheet *CharacterSheet, slotLevel int) (*WildResurgenceReceipt, error) {
	if reason := WildResurgenceUseReason(b, sheet, slotLevel); reason != "" {
		return nil, fmt.Errorf("Wild Resurgence unavailable: %s", reason)
	}
	slots := CastSlotsLeft(sheet, slotLevel)
	spendFeatureSlot(b.Features, slotLevel)
	b.Features.WildShapeSpent--
	return &WildResurgenceReceipt{RulesVersion: "srd-5.2.1", Kind: WildResurgenceUse, SlotLevel: slotLevel, SlotsBefore: slots, SlotsAfter: slots - 1, UsesBefore: 0, UsesAfter: 1, SourceIDs: []string{wildResurgenceSource, wildShapeSource}}, nil
}

// WildResurgenceSlotReason names why the Druid can't expend a Wild Shape use
// for a level 1 slot now, or "". slotLevel is 0 or 1; a higher slot is not
// offered.
func WildResurgenceSlotReason(b *Build, sheet *CharacterSheet, slotLevel int) string {
	if reason := druidConversionReason(b, sheet, FeatureWildResurgence, "Wild Resurgence", WildResurgenceLevel); reason != "" {
		return reason
	}
	uses, _ := resourceUses(sheet, FeatureWildShape)
	switch left, _ := resourceUses(sheet, resourceResurgenceSlot); {
	case slotLevel != 0 && slotLevel != 1:
		return "Wild Resurgence gives a level 1 spell slot only."
	case uses < 1:
		return "No Wild Shape use remains to expend."
	case left < 1:
		return "You already gained a slot this way; finish a Long Rest first."
	}
	return ""
}

// UseWildResurgenceSlot expends one Wild Shape use for one level 1 slot and
// locks the conversion until a Long Rest. It changes only b.
func UseWildResurgenceSlot(b *Build, sheet *CharacterSheet, slotLevel int) (*WildResurgenceReceipt, error) {
	if reason := WildResurgenceSlotReason(b, sheet, slotLevel); reason != "" {
		return nil, fmt.Errorf("Wild Resurgence unavailable: %s", reason)
	}
	uses, _ := resourceUses(sheet, FeatureWildShape)
	slots := CastSlotsLeft(sheet, 1)
	b.Features.WildShapeSpent++
	b.Features.WildResurgenceSpent = 1
	addCreatedSlot(b.Features, 1)
	return &WildResurgenceReceipt{RulesVersion: "srd-5.2.1", Kind: WildResurgenceSlot, SlotLevel: 1, SlotsBefore: slots, SlotsAfter: slots + 1, UsesBefore: uses, UsesAfter: uses - 1, SourceIDs: []string{wildResurgenceSource, wildShapeSource}}, nil
}

// NatureMagicianReason names why the Druid can't convert Wild Shape uses into
// a slot of slotLevel now, or "". Each unexpended use contributes 2 levels, so
// slotLevel is even and needs slotLevel/2 uses.
func NatureMagicianReason(b *Build, sheet *CharacterSheet, slotLevel int) string {
	if reason := druidConversionReason(b, sheet, FeatureNatureMagician, "Nature Magician", NatureMagicianLevel); reason != "" {
		return reason
	}
	uses, _ := resourceUses(sheet, FeatureWildShape)
	switch left, _ := resourceUses(sheet, resourceNatureMagician); {
	case slotLevel < SpellLevelsPerUse || slotLevel > druidCreatedSlotMax || slotLevel%SpellLevelsPerUse != 0:
		return "Each Wild Shape use gives 2 spell levels: choose a slot of level 2, 4, 6 or 8."
	case left < 1:
		return "You already converted Wild Shape uses this way; finish a Long Rest first."
	case uses < slotLevel/SpellLevelsPerUse:
		return fmt.Sprintf("A level %d slot needs %d unexpended Wild Shape uses; %d remain.", slotLevel, slotLevel/SpellLevelsPerUse, uses)
	}
	return ""
}

// UseNatureMagician converts slotLevel/2 unexpended Wild Shape uses into one
// slot of slotLevel and locks the feature until a Long Rest. It changes only
// b.
func UseNatureMagician(b *Build, sheet *CharacterSheet, slotLevel int) (*WildResurgenceReceipt, error) {
	if reason := NatureMagicianReason(b, sheet, slotLevel); reason != "" {
		return nil, fmt.Errorf("Nature Magician unavailable: %s", reason)
	}
	uses, _ := resourceUses(sheet, FeatureWildShape)
	spent := slotLevel / SpellLevelsPerUse
	slots := CastSlotsLeft(sheet, slotLevel)
	b.Features.WildShapeSpent += spent
	b.Features.NatureMagicianSpent = 1
	addCreatedSlot(b.Features, slotLevel)
	return &WildResurgenceReceipt{RulesVersion: "srd-5.2.1", Kind: NatureMagicianUse, SlotLevel: slotLevel, UsesConverted: spent, SlotsBefore: slots, SlotsAfter: slots + 1, UsesBefore: uses, UsesAfter: uses - spent, SourceIDs: []string{archdruidSource, wildShapeSource}}, nil
}

// addCreatedSlot adds one created slot of level to the ledger.
func addCreatedSlot(f *FeatureFixture, level int) {
	for len(f.CreatedSlots) < level {
		f.CreatedSlots = append(f.CreatedSlots, 0)
	}
	f.CreatedSlots[level-1]++
}

// validateDruidConversions checks the Druid's saved conversion locks and
// created slots: each lock needs its feature's level, and each created slot
// came from one conversion.
func validateDruidConversions(level int, f *FeatureFixture) error {
	total := 0
	for _, n := range f.CreatedSlots {
		if n < 0 {
			return fmt.Errorf("invalid created spell slots")
		}
		total += n
	}
	if len(f.CreatedSlots) > druidCreatedSlotMax || total > maxDruidCreatedSlots || (total > 0 && level < WildResurgenceLevel) {
		return fmt.Errorf("invalid created spell slots")
	}
	if (f.WildResurgenceSpent != 0 && level < WildResurgenceLevel) || (f.NatureMagicianSpent != 0 && level < NatureMagicianLevel) {
		return fmt.Errorf("invalid class feature fixture resources")
	}
	return nil
}

// druidConversionResources lists the locks a Druid of level has.
func druidConversionResources(level int, f *FeatureFixture) []classResource {
	var out []classResource
	if level >= WildResurgenceLevel {
		out = append(out, classResource{resourceResurgenceSlot, "Wild Resurgence (a Wild Shape use for a level 1 slot)", wildResurgenceSource, 1, &f.WildResurgenceSpent, recoversNothing, recoversAll})
	}
	if level >= NatureMagicianLevel {
		out = append(out, classResource{resourceNatureMagician, "Nature Magician (Wild Shape uses for one slot)", archdruidSource, 1, &f.NatureMagicianSpent, recoversNothing, recoversAll})
	}
	return out
}
