package srd521

const BurningHazardSource = prefix + "rules-glossary/burning"
const BurningHazardSides = 4

type BurningTickReceipt struct {
	RulesVersion   string             `json:"rules_version"`
	Kind           string             `json:"kind"`
	ID             string             `json:"id"`
	Turn           TurnIdentity       `json:"turn"`
	Die            int                `json:"die"`
	Damage         int                `json:"damage"`
	HPBefore       int                `json:"hp_before"`
	HPAfter        int                `json:"hp_after"`
	TempHPAbsorbed int                `json:"temp_hp_absorbed,omitempty"`
	Resistance     *ResistanceReceipt `json:"resistance,omitempty"`
	ZeroHP         *ZeroHPReceipt     `json:"zero_hp,omitempty"`
	SourceIDs      []string           `json:"source_ids"`
	Reason         string             `json:"reason"`
}
