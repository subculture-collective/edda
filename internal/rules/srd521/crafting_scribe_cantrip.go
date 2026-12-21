package srd521

const (
	ProcedureEldritchScribing = "eldritch-blast-scribing"
	EldritchScrollIdentity    = "srd-5.2.1:content/items/spell-scroll/variant/cantrip"
)

// ScribedCantrip records the scribe's spell statistics, not a scroll casting
// authorization. Reading it requires a separately qualified execution owner.
type ScribedCantrip struct {
	Spell       string `json:"spell"`
	Class       string `json:"class"`
	Level       int    `json:"character_level"`
	SaveDC      int    `json:"save_dc"`
	AttackBonus int    `json:"attack_bonus"`
}

func EldritchScribingProcedure() CraftProcedure {
	const name = "Spell Scroll (Eldritch Blast)"
	return CraftProcedure{ID: ProcedureEldritchScribing, Products: []CraftOffering{{EldritchScrollIdentity, name}},
		Describe: func(p CraftProposal) (CraftDescriptor, error) {
			if p.Product != EldritchScrollIdentity || len(p.Workers) != 1 || !p.Workers[0].Arcana || p.Workers[0].ScribedCantrip == nil {
				return CraftDescriptor{}, CraftRefusal("Scribing requires one admitted Warlock with Arcana proficiency and their own known Eldritch Blast.")
			}
			return CraftDescriptor{Procedure: ProcedureEldritchScribing, Product: CraftProduct{Identity: EldritchScrollIdentity, Name: name, ItemType: "consumable"}, Participants: []string{p.Workers[0].ID}, Days: 1, CostCP: 1500,
				SourceIDs: []string{EldritchScrollIdentity, SourceID("eldritch-blast")}}, nil
		}}
}
