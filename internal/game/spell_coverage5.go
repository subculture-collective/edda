package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The fifth spell-coverage wave's casting rules, as the preview words them.
func init() {
	cohortRules[srd521.DetectThoughtsSpell] = "Concentration up to 1 minute, a Copper Piece from your recorded coins (not used up). Sense Thoughts: you sense whether thoughts of creatures that know a language or are telepathic are within 30 feet, never what they think. 1 foot of stone, dirt or wood, 1 inch of metal or any thin sheet of lead blocks the sense. Sense again with a Magic action while you concentrate; no slot. Read Thoughts can privately reveal only a current GM-authored surface thought from a visible creature or one this casting sensed. Probing a mind is not available."
}
