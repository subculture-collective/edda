package srd521

import "fmt"

// Nature's Veil (SRD 5.2.1 PDF p. 59; adapted, see Attribution): a Ranger of
// level 14 or more may, with a Bonus Action, become Invisible until the end of
// its next turn. It has its Wisdom modifier in uses, at least one, and a Long
// Rest restores them all. It is a condition and a count of uses: it hides no
// location and does no Hide action for the Ranger, and a creature that
// perceives it another way still sees it.

// NaturesVeilUses is how many times the Ranger uses Nature's Veil between Long
// Rests: its Wisdom modifier, at least once.
func NaturesVeilUses(wisdom int) int { return max(1, wisdom) }

// NaturesVeilState is the Veil on the player's encounter actor: it began in
// StartRound, on the Ranger's own turn, and ends when the Ranger's turn in
// EndsRound ends.
type NaturesVeilState struct {
	StartRound int `json:"start_round"`
	EndsRound  int `json:"ends_round"`
}

// NaturesVeilLive reports that the Veil still holds at round and turn, for a
// Ranger whose turn is at index: until that turn of round EndsRound ends.
func NaturesVeilLive(v *NaturesVeilState, round, turn, index int) bool {
	return v != nil && (round < v.EndsRound || round == v.EndsRound && turn <= index)
}

// NaturesVeilInstance is the Invisible condition the Veil gives. It is read
// from the encounter's Veil state, so it ends with it.
func NaturesVeilInstance() ConditionInstance {
	return ConditionInstance{ID: "natures-veil", Condition: ConditionInvisible, Source: naturesVeilSource}
}

// NaturesVeilReason names why the sheet can't use Nature's Veil now, or "". The
// caller checks the Bonus Action, the turn and a Veil still active.
func NaturesVeilReason(sheet *CharacterSheet) string {
	switch left, _ := resourceUses(sheet, FeatureNaturesVeil); {
	case !HasFeature(sheet, FeatureNaturesVeil):
		return "Nature's Veil requires the isolated class feature Ranger of level 14 or more."
	case sheet.HP.Value <= 0:
		return "You can't act at 0 Hit Points."
	case left < 1:
		return "No Nature's Veil use remains; a Long Rest restores them."
	}
	return ""
}

// NaturesVeilReceipt is one use of Nature's Veil.
type NaturesVeilReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	UsesBefore   int      `json:"uses_before"`
	UsesAfter    int      `json:"uses_after"`
	StartRound   int      `json:"start_round"`
	EndsRound    int      `json:"ends_round"`
	SourceIDs    []string `json:"source_ids"`
}

// NaturesVeilKind is the receipt kind of a use of Nature's Veil.
const NaturesVeilKind = "ranger-natures-veil"

// UseNaturesVeil spends one use in round, on the Ranger's own turn, and
// returns the Veil that lasts until the end of its next turn. It changes only
// b; the caller saves the spent count and starts the encounter state.
func UseNaturesVeil(b *Build, sheet *CharacterSheet, round int) (*NaturesVeilState, *NaturesVeilReceipt, error) {
	if reason := NaturesVeilReason(sheet); reason != "" || b == nil || b.Features == nil || round < 1 {
		return nil, nil, fmt.Errorf("Nature's Veil unavailable: %s", reason)
	}
	left, _ := resourceUses(sheet, FeatureNaturesVeil)
	b.Features.NaturesVeilSpent++
	state := &NaturesVeilState{StartRound: round, EndsRound: round + 1}
	return state, &NaturesVeilReceipt{RulesVersion: "srd-5.2.1", Kind: NaturesVeilKind, UsesBefore: left, UsesAfter: left - 1, StartRound: round, EndsRound: round + 1, SourceIDs: []string{naturesVeilSource, prefix + "rules-glossary/invisible"}}, nil
}
