package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The fifth spell-coverage wave's casting rules, as the preview words them.
func init() {
	cohortRules[srd521.DetectThoughtsSpell] = "Concentration up to 1 minute, a Copper Piece from your recorded coins (not used up). Sense Thoughts: you sense whether thoughts of creatures that know a language or are telepathic are within 30 feet, never what they think. 1 foot of stone, dirt or wood, 1 inch of metal or any thin sheet of lead blocks the sense. Sense again with a Magic action while you concentrate; no slot. Read Thoughts can privately reveal only a current GM-authored surface thought from a visible creature or one this casting sensed. Probe the same known creature on your next turn with a Magic action while concentrating (no slot). A Wisdom save ends the spell on a success; either way the creature knows it was probed. A failed save privately reveals GM-authored reasoning, emotions or a looming matter. An aware creature may spend its own action on an Intelligence (Arcana) check against your spell save DC to end it, until attention shifts."
}
