package srd521

// The conjured areas: Conjure Animals' spectral pack and Conjure Woodland
// Beings' Emanation (SRD 5.2.1 PDF pp. 117-118; adapted, see Attribution).
const (
	ConjureWoodlandBeingsSpell   = "conjure-woodland-beings"
	ConjureWoodlandBeingsSeconds = 600

	// ConjuredSpare withholds a conjured area's save from one creature and
	// ConjuredForce restores it: the source lets the caster choose.
	ConjuredSpare = "spare-creature"
	ConjuredForce = "force-save"
	// ConjurePackMove moves the spectral pack as the caster moves.
	ConjurePackMove     = "move-pack"
	ConjurePackMoveFeet = 30
)

// ConjuredSpell reports a spell whose area the caster may withhold.
func ConjuredSpell(id string) bool {
	return id == ConjureAnimalsSpell || id == ConjureWoodlandBeingsSpell || id == ConjureElementalSpell
}

// ConjuredChoice reports a follow-up of a live conjured area.
func ConjuredChoice(choice string) bool {
	return choice == ConjuredSpare || choice == ConjuredForce || choice == ConjurePackMove
}

// conjuredChoices are the follow-ups of a conjured area.
func conjuredChoices(id string) []SpellChoice {
	out := []SpellChoice{
		{ID: ConjuredSpare, Label: "Don't force a save from one creature (no action)", Slotless: true},
		{ID: ConjuredForce, Label: "Force saves from a spared creature again (no action)", Slotless: true},
	}
	if id == ConjureAnimalsSpell {
		out = append(out, SpellChoice{ID: ConjurePackMove, Label: "Move the pack up to 30 feet after you move (no action)", Slotless: true})
	}
	return out
}
