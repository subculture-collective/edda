package srd521

const AmmoStoreAction = "ammo-store"
const AmmoRecoverAction = "ammo-recover"
const AmmoStoreKey = "srd521_ammo_store"
const AmmoEncounterKey = "srd521_ammo_encounter"
const AmmoLocationKey = "srd521_ammo_location"
const AmmoRecoverySeconds = 60

type AmmoStoreReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	AmmoID       string `json:"ammo_id"`
	StoreID      string `json:"store_id,omitempty"`
	Quantity     int    `json:"quantity"`
	Stored       bool   `json:"stored"`
}
type AmmoRecoveryLine struct {
	Slug      string `json:"slug"`
	Spent     int    `json:"spent"`
	Recovered int    `json:"recovered"`
}
type AmmoRecoveryReceipt struct {
	Recharges    []ItemRecharge     `json:"recharges,omitempty"`
	RulesVersion string             `json:"rules_version"`
	Kind         string             `json:"kind"`
	EncounterID  string             `json:"encounter_id"`
	TimeBefore   int                `json:"time_before"`
	TimeAfter    int                `json:"time_after"`
	Lines        []AmmoRecoveryLine `json:"lines"`
}
