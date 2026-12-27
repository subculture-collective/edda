package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Arcane Recovery (SRD 5.2.1 PDF p. 78; adapted, see Attribution)
// is an explicit choice to study the Wizard's own spellbook at the end
// of a Short Rest and regain expended spell slots within its class budget.
const (
	// ResourceArcaneRecovery is the saved once-until-a-Long-Rest use.
	ResourceArcaneRecovery = "arcane-recovery"

	// ArcaneRecoveryMaxSlotLevel is the highest slot level it recovers.
	ArcaneRecoveryMaxSlotLevel = 5

	shortRestArcaneRecovery = "+arcane-recovery="
	arcaneRecoverySource    = prefix + "wizard/arcane-recovery"
)

// ArcaneRecoveryBudget is the combined slot level a Wizard of this level
// recovers: half its level, rounded up.
func ArcaneRecoveryBudget(level int) int { return (level + 1) / 2 }

// ShortRestArcaneRecoveryEntry writes the one canonical spelling of a Short
// Rest entry that recovers these slot levels.
func ShortRestArcaneRecoveryEntry(base string, levels []int) string {
	if len(levels) == 0 {
		return base
	}
	sorted := slices.Clone(levels)
	slices.Sort(sorted)
	parts := make([]string, len(sorted))
	for i, l := range sorted {
		parts[i] = strconv.Itoa(l)
	}
	return base + shortRestArcaneRecovery + strings.Join(parts, ",")
}

// ParseShortRestArcaneRecovery splits the slot levels off a Short Rest entry
// and returns the entry without them. Only the canonical spelling is read:
// ascending levels from 1 to 5, no empty or repeated separators.
func ParseShortRestArcaneRecovery(entry string) (rest string, levels []int, ok bool) {
	rest, list, found := strings.Cut(entry, shortRestArcaneRecovery)
	if !found {
		return entry, nil, true
	}
	for _, part := range strings.Split(list, ",") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > ArcaneRecoveryMaxSlotLevel {
			return "", nil, false
		}
		levels = append(levels, n)
	}
	if len(levels) > 2*ArcaneRecoveryBudget(20) || entry != ShortRestArcaneRecoveryEntry(rest, levels) {
		return "", nil, false
	}
	return rest, levels, true
}

// ArcaneRecoveryRecoverReason names why the Wizard can't recover these slot
// levels as a Short Rest finishes, or "". It changes nothing.
func ArcaneRecoveryRecoverReason(b *Build, sheet *CharacterSheet, levels []int) string {
	if len(levels) == 0 {
		return ""
	}
	level := levelIn(sheet, "wizard")
	if b == nil || b.Features == nil || !b.Is("wizard") || b.Features.Spellbook == nil || !HasFeature(sheet, ResourceArcaneRecovery) || level < 1 {
		return "Arcane Recovery needs a Wizard studying its own spellbook."
	}
	if b.Features.Spellbook.Away {
		return "Arcane Recovery needs you to study your spellbook, and it isn't with you."
	}
	if b.Features.ArcaneRecoverySpent > 0 {
		return "You already recovered spell slots with Arcane Recovery since your last Long Rest."
	}
	total := 0
	want := map[int]int{}
	for _, l := range levels {
		if l < 1 || l > ArcaneRecoveryMaxSlotLevel {
			return "Arcane Recovery recovers slots of level 5 or lower."
		}
		total += l
		want[l]++
	}
	if budget := ArcaneRecoveryBudget(level); total > budget {
		return fmt.Sprintf("The slots you recover can have a combined level of at most %d (half your Wizard level, rounded up); you chose %d.", budget, total)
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

// regainSlots takes n expended slots of a level back during a Short Rest.
func regainSlots(b *Build, sheet *CharacterSheet, level, n int) ResourceChange {
	id := fmt.Sprintf("spell-slot-%d", level)
	_, maximum := resourceUses(sheet, id)
	before := maximum - b.Features.SlotsSpent[level-1]
	b.Features.SlotsSpent[level-1] -= n
	return ResourceChange{id, fmt.Sprintf("Level %d spell slots", level), before, before + n}
}

// applyArcaneRecovery recovers the chosen slots and marks the use spent until
// the next Long Rest. The caller validated the choice.
func applyArcaneRecovery(b *Build, sheet *CharacterSheet, levels []int, r *EffectReceipt) {
	for _, l := range slices.Compact(slices.Sorted(slices.Values(levels))) {
		n := 0
		for _, got := range levels {
			if got == l {
				n++
			}
		}
		r.Recovered = append(r.Recovered, regainSlots(b, sheet, l, n))
	}
	b.Features.ArcaneRecoverySpent = 1
	normalizeSlotsSpent(b.Features)
	r.SourceIDs = append(r.SourceIDs, arcaneRecoverySource)
}
