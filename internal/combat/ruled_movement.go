package combat

// SetRuledMovement matches one 5-foot climb/swim step to a current
// owner-authorized movement ruling. No matching Speed costs one extra
// foot per foot, independently of Difficult Terrain.
func (e *Encounter) SetRuledMovement(matching bool) {
	e.ruledStepExtra = 0
	e.ruledStepFeet = 0
	if !matching {
		e.ruledStepExtra = 5
	}
}

// SetAcrobaticMovement prepares the one 10-foot wall or liquid transit that
// Acrobatic Movement permits on the active creature's own turn. It grants no
// special Speed: Difficult Terrain and ordinary climbing costs still apply to
// the whole wall transit.
func (e *Encounter) SetAcrobaticMovement(climbing bool) {
	e.ruledStepExtra = 0
	if climbing {
		e.ruledStepExtra = 10
	}
	e.ruledStepFeet = 10
}
