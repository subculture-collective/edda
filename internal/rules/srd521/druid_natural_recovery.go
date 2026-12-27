package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Natural Recovery's slot recovery (SRD 5.2.1 PDF p. 46; adapted, see
// Attribution). A Circle of the Land Druid of level 6 or higher who finishes a
// Short Rest chooses expended spell slots to recover. Their combined level is
// at most half the Druid level, rounded up, and none is level 6 or higher.
// Once it recovers slots so, it can't do so again until it finishes a Long
// Rest. The use is its own counter: the free cast of druid_circle.go shares
// nothing with it. Only a completed Short Rest recovers anything, and only
// slots that are expended: the rest creates no slot and recovers part of none
// when it is interrupted.
//
// The Short Rest entry carries the choice as "+natural-recovery=1,1,2" after
// the usual entry: the slot levels to recover, in ascending order. No such
// part means no recovery.
const (
	// ResourceNaturalRecoverySlots is the saved once-until-a-Long-Rest use.
	ResourceNaturalRecoverySlots = "natural-recovery-slots"

	// NaturalRecoveryMaxSlotLevel is the highest slot level it recovers.
	NaturalRecoveryMaxSlotLevel = 5

	shortRestNaturalRecovery = "+natural-recovery="
	// FeatureNaturalRecovery is the feature's capability on the sheet.
	FeatureNaturalRecovery = "natural-recovery"
)

// NaturalRecoveryBudget is the combined slot level a Druid of this level
// recovers: half its level, rounded up.
func NaturalRecoveryBudget(level int) int { return (level + 1) / 2 }

// ShortRestNaturalRecoveryEntry writes the one canonical spelling of a Short
// Rest entry that recovers these slot levels.
func ShortRestNaturalRecoveryEntry(base string, levels []int) string {
	if len(levels) == 0 {
		return base
	}
	sorted := slices.Clone(levels)
	slices.Sort(sorted)
	parts := make([]string, len(sorted))
	for i, l := range sorted {
		parts[i] = strconv.Itoa(l)
	}
	return base + shortRestNaturalRecovery + strings.Join(parts, ",")
}

// ParseShortRestNaturalRecovery splits the slot levels off a Short Rest entry
// and returns the entry without them. Only the canonical spelling is read:
// ascending levels from 1 to 5, no empty or repeated separators.
func ParseShortRestNaturalRecovery(entry string) (rest string, levels []int, ok bool) {
	rest, list, found := strings.Cut(entry, shortRestNaturalRecovery)
	if !found {
		return entry, nil, true
	}
	for _, part := range strings.Split(list, ",") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > NaturalRecoveryMaxSlotLevel {
			return "", nil, false
		}
		levels = append(levels, n)
	}
	if len(levels) > 2*NaturalRecoveryBudget(20) || entry != ShortRestNaturalRecoveryEntry(rest, levels) {
		return "", nil, false
	}
	return rest, levels, true
}

// NaturalRecoveryRecoverReason names why the Druid can't recover these slot
// levels as a Short Rest finishes, or "". It changes nothing.
func NaturalRecoveryRecoverReason(b *Build, sheet *CharacterSheet, levels []int) string {
	if len(levels) == 0 {
		return ""
	}
	level := hitDiceLevel(sheet)
	if b == nil || b.Features == nil || b.Class != "druid" || b.Features.Subclass != CircleOfTheLand || level < NaturalRecoveryLevel {
		return "Natural Recovery needs a Circle of the Land Druid of level 6 or higher."
	}
	if b.Features.NaturalRecoverySlotsSpent > 0 {
		return "You already recovered spell slots with Natural Recovery since your last Long Rest."
	}
	total := 0
	want := map[int]int{}
	for _, l := range levels {
		if l < 1 || l > NaturalRecoveryMaxSlotLevel {
			return "Natural Recovery recovers slots of level 5 or lower."
		}
		total += l
		want[l]++
	}
	if budget := NaturalRecoveryBudget(level); total > budget {
		return fmt.Sprintf("The slots you recover can have a combined level of at most %d (half your Druid level, rounded up); you chose %d.", budget, total)
	}
	for l, n := range want {
		spent := 0
		if l <= len(b.Features.SlotsSpent) {
			spent = b.Features.SlotsSpent[l-1]
		}
		if n > spent {
			return fmt.Sprintf("Only %d of your level %d spell slots are expended; you chose %d.", spent, l, n)
		}
	}
	return ""
}

// applyNaturalRecovery recovers the chosen slots and marks the use spent until
// the next Long Rest. The caller validated the choice.
func applyNaturalRecovery(b *Build, sheet *CharacterSheet, levels []int, r *EffectReceipt) {
	maximum := FullCasterSlots(hitDiceLevel(sheet))
	for _, l := range slices.Compact(slices.Sorted(slices.Values(levels))) {
		n := 0
		for _, got := range levels {
			if got == l {
				n++
			}
		}
		spent := b.Features.SlotsSpent[l-1]
		b.Features.SlotsSpent[l-1] -= n
		r.Recovered = append(r.Recovered, ResourceChange{fmt.Sprintf("spell-slot-%d", l), fmt.Sprintf("Level %d spell slots", l), maximum[l-1] - spent, maximum[l-1] - spent + n})
	}
	b.Features.NaturalRecoverySlotsSpent = 1
	normalizeSlotsSpent(b.Features)
	r.SourceIDs = append(r.SourceIDs, naturalRecoverySource)
}
