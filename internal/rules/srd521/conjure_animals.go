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
	Digest string `json:"digest"`
	Cast   string `json:"cast_id"`
	End    int    `json:"expires_at"`
	Form   string `json:"form"`
}
