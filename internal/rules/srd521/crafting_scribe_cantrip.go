package srd521

import "encoding/json"

const (
	ProcedureEldritchScribing = "eldritch-blast-scribing"
	EldritchScrollIdentity    = "srd-5.2.1:content/items/spell-scroll/variant/cantrip"
)

// ScribeValues records the scribe's spell statistics, not a scroll casting
// authorization. Reading it requires a separately qualified execution owner.
type ScribeValues struct {
	Spell       string `json:"spell"`
	Class       string `json:"class"`
	Level       int    `json:"character_level"`
	SaveDC      int    `json:"save_dc"`
	AttackBonus int    `json:"attack_bonus"`
}

// fits reports values a scribe of that level could have saved for spell: one
// spellcasting modifier and that level's Proficiency Bonus make both numbers.
func (v ScribeValues) fits(spell string) bool {
	if v.Spell == "" || v.Spell != spell || v.Class == "" || v.Level < 1 || v.Level > 20 {
		return false
	}
	modifier := v.AttackBonus - (2 + (v.Level-1)/4)
	return v.SaveDC == 8+v.AttackBonus && modifier >= -5 && modifier <= 10
}

// decodeScribe reads the values saved with a scroll, or nil when they do not
// belong to it.
func decodeScribe(raw []byte, scroll *ScrollFacts) *ScribeValues {
	var v ScribeValues
	if scroll == nil || json.Unmarshal(raw, &v) != nil || !v.fits(scroll.Spell) {
		return nil
	}
	return &v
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
