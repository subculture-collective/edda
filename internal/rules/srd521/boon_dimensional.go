package srd521

// Boon of Dimensional Travel (SRD 5.2.1 PDF p. 88; adapted, see Attribution).
// The ability score increase is the feat's (feats.go). Blink Steps: right
// after the character takes the Attack action or the Magic action, it may
// teleport up to 30 feet to an unoccupied space it can see.
//
// Edda reads the destination from the same trusted ruling as Misty Step
// (`srd521_teleport`: location, not hidden, at most 30 feet, seen, unoccupied,
// and its distance from the foe); a missing, unseen, occupied or farther
// destination is refused with one message, so a refusal reveals nothing about
// what stands there. The window opens on the attack of an Attack action or a
// spell cast with the Magic action and closes on anything else the player
// does, a move included: the teleport is never a substitute for walking away
// from an Opportunity Attack. It costs no action, and the ruling is spent.
const (
	// FeatBoonOfDimensionalTravel is the boon's ID.
	FeatBoonOfDimensionalTravel = "boon-of-dimensional-travel"

	// BlinkStepsFeet is the teleport's greatest distance.
	BlinkStepsFeet = 30

	dimensionalSource = prefix + "feats/boon-of-dimensional-travel"
)

// BlinkReceipt is what a confirmed Blink Steps records.
type BlinkReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Feet         int      `json:"feet"`
	FoeFeet      int      `json:"foe_feet"`
	SourceIDs    []string `json:"source_ids"`
}

// BlinkStepsReceipt is the receipt of a Blink Steps teleport.
func BlinkStepsReceipt(feet, foe int) *BlinkReceipt {
	return &BlinkReceipt{RulesVersion: "srd-5.2.1", Kind: "blink-steps", Feet: feet, FoeFeet: foe, SourceIDs: []string{dimensionalSource}}
}
