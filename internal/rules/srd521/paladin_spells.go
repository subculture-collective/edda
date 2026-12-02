package srd521

import "fmt"

// Searing Smite (SRD 5.2.1 PDF p. 160; adapted, see Attribution): a Bonus
// Action cast with Verbal only, immediately after the caster hits a creature
// with a melee weapon or an Unarmed Strike, for 1 minute without
// Concentration. The hit deals an extra 1d6 Fire damage, 1d6 more for each
// slot level above 1. At the start of each of its turns the target takes the
// same dice of Fire damage, then makes a Constitution saving throw: a success
// ends the spell. It reuses the Divine Smite window (combat.SmiteWindow).
//
// Shining Smite (SRD 5.2.1 PDF p. 162; adapted): a level 2 Bonus Action cast
// with Verbal only, immediately after the same kind of hit, with Concentration
// for up to 1 minute. The hit deals an extra 2d6 Radiant damage, 1d6 more for
// each slot level above 2. Until the spell ends the target sheds Bright Light
// in a 5-foot radius, attack rolls against it have Advantage, and it can't
// benefit from the Invisible condition.
//
// Heroism (SRD 5.2.1 PDF p. 140; adapted): a level 1 Action cast, Verbal and
// Somatic, on a willing creature the caster touches, with Concentration for up
// to 1 minute. The creature is immune to the Frightened condition and, at the
// start of each of its turns, gains Temporary Hit Points equal to the caster's
// spellcasting ability modifier; a modifier of 0 or less gives none.
//
// Command (SRD 5.2.1 PDF p. 116; adapted): an Action cast with Verbal only.
// Each creature the caster can see within 60 feet, one for each slot level,
// makes a Wisdom saving throw or follows the one-word command on its next
// turn: Approach, Drop, Flee, Grovel or Halt.
const (
	SearingSmiteSpell = "searing-smite"
	ShiningSmiteSpell = "shining-smite"
	CommandSpell      = "command"
	HeroismSpell      = "heroism"

	SearingSmiteSides   = 6
	SearingSmiteSeconds = 60
	CommandRangeFeet    = 60

	CommandApproach = "approach"
	CommandDrop     = "drop"
	CommandFlee     = "flee"
	CommandGrovel   = "grovel"
	CommandHalt     = "halt"
)

// SearingSmiteDice is the d6 count of the hit and of each turn's burn: one,
// and one more for each slot level above 1.
func SearingSmiteDice(slot int) int { return slot }

// RollSearingSmite rolls Searing Smite's Fire dice for a slot of level 1 to 9.
func RollSearingSmite(slot int, dice Dice) ([]int, int, error) {
	if slot < 1 || slot > 9 {
		return nil, 0, fmt.Errorf("Searing Smite takes a slot of level 1 to 9")
	}
	return RollCohortDice(SearingSmiteDice(slot), SearingSmiteSides, dice)
}

// ShiningSmiteDice is the d6 count of Shining Smite's hit: two, and one more
// for each slot level above 2.
func ShiningSmiteDice(slot int) int { return slot }

// RollShiningSmite rolls Shining Smite's Radiant dice for a slot of level 2 to 9.
func RollShiningSmite(slot int, dice Dice) ([]int, int, error) {
	if slot < 2 || slot > 9 {
		return nil, 0, fmt.Errorf("Shining Smite takes a slot of level 2 to 9")
	}
	return RollCohortDice(ShiningSmiteDice(slot), SearingSmiteSides, dice)
}

// HeroismTempHP is the Temporary Hit Points Heroism gives at the start of each
// of its creature's turns: the caster's spellcasting ability modifier, with no
// minimum.
func HeroismTempHP(modifier int) int { return max(0, modifier) }

// CommandTargets is how many creatures a Command with the slot affects.
func CommandTargets(slot int) int { return max(1, slot) }

// commandChoices are Command's five words. No other word is offered.
var commandChoices = []SpellChoice{
	{ID: CommandApproach, Label: "Approach: it moves toward you by the most direct route and ends its turn if it gets within 5 feet of you"},
	{ID: CommandDrop, Label: "Drop: it drops whatever it is holding and ends its turn"},
	{ID: CommandFlee, Label: "Flee: it spends its turn moving away from you"},
	{ID: CommandGrovel, Label: "Grovel: it has the Prone condition and ends its turn"},
	{ID: CommandHalt, Label: "Halt: it doesn't move and takes no action or Bonus Action"},
}

// CommandLine says what a creature that failed its save does on its next turn.
func CommandLine(choice string) string {
	for _, c := range commandChoices {
		if c.ID == choice {
			return "on its next turn " + c.Label[len(c.ID)+2:]
		}
	}
	return ""
}
