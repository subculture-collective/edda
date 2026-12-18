package srd521

const (
	SuffocationSource = prefix + "rules-glossary/suffocation"
	AirlessMode       = "airless-nonwater"
	ChokingMode       = "choking"
	BreathingMode     = "breathing"
)

func BreathLimitSeconds(constitutionModifier int) int { return max(30, (1+constitutionModifier)*60) }
func SuffocationDue(mode string, started, limit, now int) bool {
	return mode == ChokingMode || mode == AirlessMode && now-started >= limit
}

type SuffocationReceipt struct {
	RulesVersion  string             `json:"rules_version"`
	Kind          string             `json:"kind"`
	Mode          string             `json:"mode"`
	ID            string             `json:"id"`
	Turn          *TurnIdentity      `json:"turn,omitempty"`
	At            int                `json:"at"`
	BreathSeconds int                `json:"breath_seconds"`
	Remaining     int                `json:"remaining_seconds"`
	Exhaustion    *ExhaustionReceipt `json:"exhaustion,omitempty"`
	SourceIDs     []string           `json:"source_ids"`
	Reason        string             `json:"reason"`
}
