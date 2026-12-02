package srd521

import "fmt"

// Intimidating Presence (SRD 5.2.1 PDF p. 30; adapted, see Attribution): from
// Berserker level 14, a Bonus Action makes each creature of the Barbarian's
// choice in a 30-foot Emanation from itself make a Wisdom saving throw against
// 8 + Strength modifier + Proficiency Bonus. A failure gives the Frightened
// condition for 1 minute, and the creature repeats the save at the end of each
// of its turns, a success ending it. One use comes back on a Long Rest, or by
// expending a Rage use with no action. Edda tracks the Emanation as the
// creatures the encounter rules within 30 feet: the player chooses among the
// ones offered, friend or foe, and nothing is filtered for it.
const (
	FeatureIntimidatingPresence = "intimidating-presence"
	// ResourceIntimidatingPresence is the sheet resource of the one use.
	ResourceIntimidatingPresence = "intimidating-presence"

	IntimidatingPresenceLevel  = 14
	IntimidatingPresenceFeet   = 30
	IntimidatingPresenceDCBase = 8
	// PresenceRestoreEntry spends a Rage use, with no action, to regain the use.
	PresenceRestoreEntry = "restore"

	// IntimidatingPresenceSource is the feature's source key and the source of
	// the Frightened instances it gives.
	IntimidatingPresenceSource = subclassCatalogue + "feature/barbarian/berserker/intimidating-presence"
)

// IntimidatingPresenceDC is the save DC: 8 + Strength modifier + Proficiency
// Bonus.
func IntimidatingPresenceDC(sheet *CharacterSheet) int {
	return IntimidatingPresenceDCBase + sheet.Abilities["strength"].Modifier.Value + sheet.Proficiency.Value
}

// PresenceUses are the remaining and maximum uses of Intimidating Presence.
func PresenceUses(sheet *CharacterSheet) (current, maximum int) {
	return resourceUses(sheet, ResourceIntimidatingPresence)
}

// PresenceReason names why the sheet can't use Intimidating Presence with this
// entry, or "". The caller checks the turn and the Bonus Action.
func PresenceReason(sheet *CharacterSheet, entry string) string {
	current, maximum := PresenceUses(sheet)
	rage, _ := RageUses(sheet)
	switch {
	case !HasFeature(sheet, FeatureIntimidatingPresence) || maximum == 0:
		return "Intimidating Presence needs a Berserker of Barbarian level 14."
	case entry == "" && current < 1:
		return "No Intimidating Presence use remains: a Long Rest or an expended Rage use restores it."
	case entry == PresenceRestoreEntry && current >= maximum:
		return "Intimidating Presence has its use already."
	case entry == PresenceRestoreEntry && rage < 1:
		return "Restoring Intimidating Presence expends a Rage use, and none is left."
	case entry != "" && entry != PresenceRestoreEntry:
		return "Choose Intimidating Presence or its restore entry."
	}
	return ""
}

// PresenceReceipt is the public account of one use or restoration. It lists no
// creature's Hit Points.
type PresenceReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// Mode is "use" or "restore".
	Mode       string `json:"mode"`
	DC         int    `json:"dc,omitempty"`
	UsesBefore int    `json:"uses_before"`
	UsesAfter  int    `json:"uses_after"`
	// RageBefore and RageAfter are the Rage uses a restoration expended.
	RageBefore int             `json:"rage_before,omitempty"`
	RageAfter  int             `json:"rage_after,omitempty"`
	Results    []ChannelResult `json:"results"`
	SourceIDs  []string        `json:"source_ids"`
}

// RestorePresence expends one Rage use to regain the Intimidating Presence use.
// It changes only b.
func RestorePresence(b *Build, sheet *CharacterSheet) (*PresenceReceipt, error) {
	if reason := PresenceReason(sheet, PresenceRestoreEntry); reason != "" || b == nil || b.Features == nil {
		return nil, fmt.Errorf("Intimidating Presence unavailable: %s", reason)
	}
	rage, _ := RageUses(sheet)
	b.Features.RageSpent++
	b.Features.IntimidatingPresenceSpent = 0
	return &PresenceReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureIntimidatingPresence, Mode: "restore", UsesBefore: 0, UsesAfter: 1, RageBefore: rage, RageAfter: rage - 1, Results: []ChannelResult{}, SourceIDs: []string{IntimidatingPresenceSource, rageSource}}, nil
}

// SpendPresence spends the one use. It changes only b.
func SpendPresence(b *Build, sheet *CharacterSheet) error {
	if reason := PresenceReason(sheet, ""); reason != "" || b == nil || b.Features == nil {
		return fmt.Errorf("Intimidating Presence unavailable: %s", reason)
	}
	b.Features.IntimidatingPresenceSpent = 1
	return nil
}
