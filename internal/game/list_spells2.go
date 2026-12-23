package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The casting rules of the class-list spells of this wave, as the preview words
// them.
func init() {
	cohortRules[srd521.LightSpell] = "Touch one object you carry or that is unattended. It sheds Bright Light in a 20-foot radius and Dim Light 20 feet further for 1 hour, in the color you choose. Covering it with something opaque blocks the light. The spell ends if you cast it again."
}
