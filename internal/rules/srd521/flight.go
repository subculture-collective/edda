package srd521

import "fmt"

// The Flying rule (SRD 5.2.1 Rules Glossary p. 182; adapted, see Attribution):
// a flying creature with the Incapacitated or Prone condition, or a Fly Speed
// of 0, falls unless it can hover. The fall itself is #147's declared fall.

// FlightKey holds the trusted fact that a character is flying. No production
// source writes it yet.
const FlightKey = "srd521_flight"

// UnknownFlightReason tells the player why a grounded flight starts no fall.
const UnknownFlightReason = "No fall starts because the height or the landing is unknown. Ask the GM to rule it."

// Flight is where a flying creature is: its height over what it would land on,
// its Fly Speed before any change, and whether it can hover.
type Flight struct {
	HeightFeet *int   `json:"height_feet,omitempty"`
	Landing    string `json:"landing,omitempty"`
	FlySpeed   int    `json:"fly_speed"`
	Hover      bool   `json:"hover,omitempty"`
}

// DecodeFlight strictly reads the stored flight; missing is not flying.
func DecodeFlight(stats []byte) (*Flight, error) {
	var f Flight
	found, err := strictKey(stats, FlightKey, &f)
	if !found {
		return nil, nil
	}
	if err != nil || f.FlySpeed < 1 || (f.HeightFeet != nil && *f.HeightFeet < 0) {
		return nil, fmt.Errorf("invalid saved flight")
	}
	return &f, nil
}

// Grounds names what makes a creature with these conditions and this current
// Fly Speed unable to stay aloft, or "".
func (f Flight) Grounds(c Conditions, flySpeed int) string {
	switch {
	case f.Hover:
		return ""
	case c.IsIncapacitated():
		return "Incapacitated"
	case c.IsProne():
		return "Prone"
	case flySpeed <= 0 || c.Effects().SpeedZero:
		return "a Fly Speed of 0"
	}
	return ""
}

// Known reports that the height and landing a fall needs are both ruled.
func (f Flight) Known() bool {
	return f.HeightFeet != nil && (f.Landing == FallSolid || f.Landing == FallWater)
}
