package srd521

import "fmt"

// Relentless Rage, Improved Brutal Strike and Persistent Rage (SRD 5.2.1 PDF
// p. 30; adapted, see Attribution) on the isolated level 18 Barbarian, and the
// Druid's Archdruid recovery of Wild Shape (PDF p. 43).
const (
	// FeatureRelentlessRage is the level 11 Barbarian feature.
	FeatureRelentlessRage = "relentless-rage"
	// FeatureImprovedBrutalStrike is the level 13 Barbarian feature.
	FeatureImprovedBrutalStrike = "improved-brutal-strike"
	// FeaturePersistentRage is the level 15 Barbarian feature.
	FeaturePersistentRage = "persistent-rage"
	// FeatureArchdruid is the level 20 Druid feature.
	FeatureArchdruid = "archdruid"
	// PersistentRageEntry is the encounter start entry that regains every
	// spent Rage use as Initiative is rolled.
	PersistentRageEntry = "persistent-rage"

	relentlessRageSource = prefix + "barbarian/relentless-rage"
	persistentRageSource = prefix + "barbarian/persistent-rage"
	archdruidSource      = prefix + "druid/archdruid"
	// ZeroHPRelentlessRage is the 0 HP event a successful Relentless Rage
	// save replaces.
	ZeroHPRelentlessRage = "relentless-rage"
)

// RelentlessRageDC is the DC of the next Relentless Rage save: 10, plus 5 for
// each earlier one since the last Short or Long Rest.
func RelentlessRageDC(uses int) int { return 10 + 5*uses }

// RelentlessRageReceipt is one Relentless Rage saving throw.
type RelentlessRageReceipt struct {
	DC         int          `json:"dc"`
	Check      CheckReceipt `json:"check"`
	Success    bool         `json:"success"`
	UsesBefore int          `json:"uses_before"`
	UsesAfter  int          `json:"uses_after"`
	HPAfter    int          `json:"hp_after"`
}

// ResolveRelentlessRage rolls the Constitution saving throw of a raging
// Barbarian that dropped to 0 HP without dying outright. uses counts earlier
// saves since the last rest. A success sets HP to twice the Barbarian level.
// Edda always makes the save: failing it leaves the drop to 0 HP unchanged.
func ResolveRelentlessRage(sheet *CharacterSheet, uses int, conditions Conditions, saver string, dice Dice) (*RelentlessRageReceipt, error) {
	if !HasFeature(sheet, FeatureRelentlessRage) || uses < 0 {
		return nil, fmt.Errorf("Relentless Rage needs a Barbarian of level 11")
	}
	dc := RelentlessRageDC(uses)
	resolution, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "constitution", Conditions: &conditions, Raging: true, Saver: saver, SaveAgainst: "dropping to 0 Hit Points"}, Difficulty{Value: dc, PlayerKnown: true, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, err
	}
	r := &RelentlessRageReceipt{DC: dc, Check: resolution.PlayerReceipt(), Success: resolution.Success(), UsesBefore: uses, UsesAfter: uses + 1}
	r.Check.SourceIDs = append(r.Check.SourceIDs, relentlessRageSource)
	if r.Success {
		_, level := hitDiceResource(sheet)
		r.HPAfter = 2 * level
	}
	return r, nil
}

// RelentlessDrop is the 0 HP receipt a successful save replaces: the character
// keeps raging with twice its Barbarian level in HP and is not Unconscious.
func RelentlessDrop(zero *ZeroHPReceipt, r *RelentlessRageReceipt) *ZeroHPReceipt {
	out := *zero
	out.Event, out.Outcome, out.HPAfter, out.After = ZeroHPRelentlessRage, "relentless", r.HPAfter, zero.Before
	out.SourceIDs = append(append([]string(nil), zero.SourceIDs...), relentlessRageSource)
	out.Reason = fmt.Sprintf("Relentless Rage: dropped to 0 HP while raging; Constitution save %d against DC %d succeeds, so HP becomes %d instead.", r.Check.Total, r.DC, r.HPAfter)
	return &out
}

// RecoverBarbarian applies a completed rest's event to Relentless Rage and
// Persistent Rage: either rest resets the Relentless Rage DC to 10, and a
// Long Rest makes Persistent Rage's recovery available again. It returns the
// DC change, or nil when none, and whether Persistent Rage was restored.
func RecoverBarbarian(b *Build, event *RechargeEvent) (*UsesChange, bool) {
	if b == nil || b.Features == nil || event == nil || (event.Event != RestCompleted && event.Event != LongRestCompleted) {
		return nil, false
	}
	var dc *UsesChange
	if b.Features.RelentlessUses > 0 {
		dc = &UsesChange{Before: RelentlessRageDC(b.Features.RelentlessUses), After: RelentlessRageDC(0)}
		b.Features.RelentlessUses = 0
	}
	restored := event.Event == LongRestCompleted && b.Features.PersistentRageUsed
	if restored {
		b.Features.PersistentRageUsed = false
	}
	return dc, restored
}

// InitiativeRecovery is what rolling Initiative gave back: Persistent Rage's
// Rage uses, Archdruid's Wild Shape use or Perfect Focus's Focus Points.
type InitiativeRecovery struct {
	RulesVersion string      `json:"rules_version"`
	Kind         string      `json:"kind"`
	Rage         *UsesChange `json:"rage,omitempty"`
	WildShape    *UsesChange `json:"wild_shape,omitempty"`
	Focus        *UsesChange `json:"focus,omitempty"`
	// Fate is Boon of Fate's Improve Fate use regained (boon_fate.go).
	Fate      *UsesChange `json:"improve_fate,omitempty"`
	SourceIDs []string    `json:"source_ids"`
}

// PersistentRageReason names why Persistent Rage can't regain Rage uses as
// Initiative is rolled, or "".
func PersistentRageReason(b *Build, sheet *CharacterSheet) string {
	current, maximum := RageUses(sheet)
	switch {
	case !HasFeature(sheet, FeaturePersistentRage) || b == nil || b.Features == nil:
		return "Persistent Rage needs a Barbarian of level 15."
	case b.Features.PersistentRageUsed:
		return "Persistent Rage already regained Rage uses since your last Long Rest."
	case current == maximum:
		return "No Rage use is spent."
	}
	return ""
}

// ApplyPersistentRage regains every spent Rage use as Initiative is rolled and
// marks the recovery used until the next Long Rest.
func ApplyPersistentRage(b *Build, sheet *CharacterSheet) (*UsesChange, error) {
	if reason := PersistentRageReason(b, sheet); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	current, maximum := RageUses(sheet)
	b.Features.RageSpent, b.Features.PersistentRageUsed = 0, true
	return &UsesChange{Before: current, After: maximum}, nil
}

// ApplyArchdruid regains one Wild Shape use as Initiative is rolled when none
// remains. It returns nil, changing nothing, when a use remains.
func ApplyArchdruid(b *Build, sheet *CharacterSheet) *UsesChange {
	if !HasFeature(sheet, FeatureArchdruid) || b == nil || b.Features == nil || b.Features.WildShapeSpent < WildShapeUses(20) {
		return nil
	}
	b.Features.WildShapeSpent--
	return &UsesChange{Before: 0, After: 1}
}
