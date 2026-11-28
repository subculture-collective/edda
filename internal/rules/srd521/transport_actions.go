package srd521

// The transport action kinds change what an owned animal carries or what is
// hitched to an owned drawn vehicle. Neither costs coins, an action or time.
const (
	AnimalLoad   = "animal-load"
	VehicleHitch = "vehicle-hitch"
)

// IsTransport reports whether kind commits a load or hitch arrangement.
func IsTransport(kind string) bool { return kind == AnimalLoad || kind == VehicleHitch }

// LoadCostStatus marks a preview of a load or hitch, which charges nothing.
const LoadCostStatus = "none"

// MaxLoadEntries bounds one arrangement's items and animals.
const MaxLoadEntries = 100

// TransportReceipt is the public history of one committed load or hitch. It
// names table rows only: no item, weight or instance name.
type TransportReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Reason       string `json:"reason"`
	// Row is the changed animal's or vehicle's table row, and Animals the rows
	// of a hitched team.
	Row       string   `json:"row"`
	Animals   []string `json:"animals,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// VesselRepair is the public history of one paid berthed repair.
type VesselRepair struct {
	Row       string `json:"row"`
	Repaired  int    `json:"repaired"`
	Before    int    `json:"hit_points_before"`
	After     int    `json:"hit_points_after"`
	Maximum   int    `json:"hit_points_maximum"`
	Abundant  bool   `json:"abundant"`
	PriceCP   int64  `json:"price_cp"`
	Seconds   int    `json:"seconds"`
	TimeAfter int    `json:"time_after"`
	TimeFrom  int    `json:"time_before"`
	// Expired is the actor's concentration that ended during the repair.
	Expired string `json:"expired,omitempty"`
}

// SheetCargo is one loaded record as it was committed.
type SheetCargo struct {
	ItemID   string `json:"item_id"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Weight   string `json:"weight"`
}

// SheetCarrier is one owned animal or drawn vehicle on the owner's sheet.
type SheetCarrier struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Row  string `json:"row"`
	// Capacity is an animal's table carrying capacity; Weight a vehicle's own.
	Capacity string `json:"capacity,omitempty"`
	Weight   string `json:"weight,omitempty"`
	// Cargo is the committed load, Total its committed weight (with a drawn
	// vehicle's own), and Limit what that total may not exceed.
	Cargo []SheetCargo `json:"cargo"`
	Total string       `json:"total,omitempty"`
	Limit string       `json:"limit,omitempty"`
	// Animals are the IDs of a vehicle's hitched team; HitchedTo names the
	// vehicle an animal pulls.
	Animals   []string `json:"animals"`
	HitchedTo string   `json:"hitched_to,omitempty"`
	// OutOfDate says why the committed arrangement no longer matches what the
	// character owns. It has to be committed again.
	OutOfDate string `json:"out_of_date,omitempty"`
}

// SheetGear is one owned record and whether it can be loaded.
type SheetGear struct {
	ItemID   string `json:"item_id"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Weight   string `json:"weight,omitempty"`
	// LoadedOn is the ID of the animal or vehicle carrying it.
	LoadedOn    string `json:"loaded_on,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
}

// SheetVessel is one vessel of the character or the party.
type SheetVessel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Row     string `json:"row"`
	Party   bool   `json:"party,omitempty"`
	HP      int    `json:"hit_points"`
	Maximum int    `json:"hit_points_maximum"`
	// DamageThreshold is absent where the table prints a dash.
	DamageThreshold int `json:"damage_threshold,omitempty"`
	// Berth is "unknown", "at-sea", "berthed" or "berthed-abundant".
	Berth string `json:"berth"`
}

// SheetTransports is the owner-only state of the character's animals, drawn
// vehicles and vessels.
type SheetTransports struct {
	Animals  []SheetCarrier `json:"animals"`
	Vehicles []SheetCarrier `json:"vehicles"`
	Vessels  []SheetVessel  `json:"vessels"`
	// Gear is listed when the character has an animal or drawn vehicle.
	Gear []SheetGear `json:"gear"`
}
