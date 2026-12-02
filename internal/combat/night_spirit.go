package combat

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// Merge with Shadows (Boon of the Night Spirit, boon_night_spirit.go): the
// Invisible condition it gives is a trusted instance on the player actor.

// MergedWithShadows reports the player's live Merge with Shadows.
func (e *Encounter) MergedWithShadows() bool {
	p := e.player()
	return p != nil && p.Conditions.HasFromSource(srd521.ConditionInvisible, srd521.NightSpiritSource)
}

// MergeWithShadows gives the player the Invisible condition. It changes
// nothing and returns false when the player is already merged.
func (e *Encounter) MergeWithShadows() bool {
	p := e.player()
	if p == nil || e.MergedWithShadows() {
		return false
	}
	after, err := p.Conditions.WithInstance(srd521.NightSpiritInstance())
	if err != nil {
		return false
	}
	p.Conditions = after
	return true
}

// EndMergedShadows ends Merge with Shadows and reports whether it was there.
func (e *Encounter) EndMergedShadows() bool {
	p := e.player()
	if p == nil || !e.MergedWithShadows() {
		return false
	}
	p.Conditions, _ = p.Conditions.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.NightSpiritSource })
	return true
}
