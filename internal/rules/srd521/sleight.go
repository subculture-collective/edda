package srd521

import (
	"slices"
	"strings"
)

// Dexterity (Sleight of Hand) on a thing in a fight (SRD 5.2.1; adapted, see Attribution):
// a lock or a trap with Thieves' Tools (Equipment, "Tools"), or a pocket. It takes the
// Utilize action, or a Thief's Bonus Action with Fast Hands (PDF p. 64).
const (
	PickLock   = "pick-lock"
	DisarmTrap = "disarm-trap"
	PickPocket = "pick-pocket"

	// SleightDC is the DC that Thieves' Tools have for a lock or a trap that states none.
	SleightDC = 15
	// SleightDCMax is the highest DC that the storyteller can give a task.
	SleightDCMax = 30

	// FastHandsSource is the Thief's feature.
	FastHandsSource = prefix + "content/rogue/thief/fast-hands"
)

// SleightTask is one thing that Sleight of Hand does.
type SleightTask struct {
	ID, Label string
	// Tools says it needs Thieves' Tools.
	Tools bool
}

var sleightTasks = []SleightTask{{PickLock, "Pick a lock", true}, {DisarmTrap, "Disarm a trap", true}, {PickPocket, "Pick a pocket", false}}

// SleightTasks are the tasks in menu order.
func SleightTasks() []SleightTask { return slices.Clone(sleightTasks) }

// ParseSleight reads an entry: a task, with ":fast-hands" for a Thief's Bonus Action.
func ParseSleight(entry string) (task SleightTask, fastHands, ok bool) {
	id, fastHands, ok := ParseItemEntry(entry)
	i := slices.IndexFunc(sleightTasks, func(t SleightTask) bool { return t.ID == id })
	if !ok || i < 0 {
		return SleightTask{}, false, false
	}
	return sleightTasks[i], fastHands, true
}

// Entry is the task's entry, with Fast Hands or without.
func (t SleightTask) Entry(fastHands bool) string {
	if fastHands {
		return t.ID + ":" + FastHandsEntry
	}
	return t.ID
}

// SleightCheck is the check of a task. With tools it adds the Proficiency Bonus of a character
// that is proficient with them or in the skill, and has Advantage when it is both.
func SleightCheck(tools *CheckGear) Check {
	return Circumstances{}.Rule(Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "sleight-of-hand"}, tools, nil)
}

// FastHands reports a Thief with Fast Hands.
func FastHands(sheet *CharacterSheet) bool { return thiefHas(sheet, FeatureFastHands) }

// ThievesToolsName is what the inventory calls the tools.
const ThievesToolsName = "Thieves' Tools"

// Result says what a finished task did to what, for whoever it was taken from.
func (t SleightTask) Result(what, from string, success bool) string {
	what = strings.TrimRight(what, ".")
	switch {
	case t.ID == PickPocket && success:
		return "you take this from " + from + ": " + what + "."
	case t.ID == PickPocket:
		return "you don't get this from " + from + ": " + what + "."
	case t.ID == PickLock && success:
		return "the lock opens (" + what + ")."
	case t.ID == PickLock:
		return "the lock stays shut (" + what + ")."
	case success:
		return "the trap is disarmed (" + what + ")."
	}
	return "the trap stays armed (" + what + ")."
}
