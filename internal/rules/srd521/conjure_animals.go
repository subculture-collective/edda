package srd521

const (
	ConjureAnimalsSpell     = "conjure-animals"
	ConjureAnimalsSeconds   = 600
	ConjureAnimalsRange     = 60
	ConjureAnimalsSaveRange = 5
	ConjureAnimalsSource    = prefix + "spells/conjure-animals"
	ConjureAnimalsAdvantage = "Conjure Animals"
)

type ConjureAnimalsReceipt struct {
	Digest string `json:"digest,omitempty"`
	Cast   string `json:"cast_id"`
	End    int    `json:"expires_at,omitempty"`
	Form   string `json:"form,omitempty"`
	// Travel and Distance record a move of the pack.
	Travel   int `json:"travel_feet,omitempty"`
	Distance int `json:"distance_feet,omitempty"`
}
