package srd521

// Deep Water (SRD 5.2.1 p.195). This fixture resolves one actual continuous
// swim hour; water depth and movement are owned by the caller.
const (
	DeepWaterSwimHour = "deep-water-swim-hour"
	DeepWaterSource   = prefix + "gameplay-toolbox/deep-water"
	DeepWaterDC       = 10
	SwimHourSeconds   = 3600
)

func DeepWaterNeedsSave(depth, fullIntervalSwimSpeed int) bool {
	return depth > 100 && fullIntervalSwimSpeed == 0
}

type DeepWaterReceipt struct {
	RulesVersion       string             `json:"rules_version"`
	Kind               string             `json:"kind"`
	RulingID           string             `json:"ruling_id"`
	DepthFeet          int                `json:"depth_feet"`
	TimeBefore         int                `json:"time_before"`
	TimeAfter          int                `json:"time_after"`
	SwimSpeed          int                `json:"swim_speed"`
	SwimSource         string             `json:"swim_source,omitempty"`
	SwimSourceInstance string             `json:"swim_source_instance,omitempty"`
	Save               *CheckReceipt      `json:"save,omitempty"`
	Exhaustion         *ExhaustionReceipt `json:"exhaustion,omitempty"`
	Reason             string             `json:"reason"`
	SourceIDs          []string           `json:"source_ids"`
}
