package combat

// SetRuledMovement matches one 5-foot climb/swim step to a current
// owner-authorized movement ruling. No matching Speed costs one extra
// foot per foot, independently of Difficult Terrain.
func (e *Encounter) SetRuledMovement(matching bool) {
	e.ruledStepExtra = 0
	if !matching {
		e.ruledStepExtra = 5
	}
}
