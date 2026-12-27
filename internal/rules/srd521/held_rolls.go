package srd521

import (
	"fmt"
	"strings"
)

// Three more rolls can hold the acting character's action (save_window.go):
//
//   - an ability check of its own that failed and whose outcome the player is
//     told, where the failed roll window (roll_window.go) doesn't reach. The
//     choices are that window's own.
//   - an attack roll of its own that missed, where the failed roll window of a
//     weapon attack (roll_window.go) doesn't reach: an Unarmed Strike, a spell
//     attack, an attack in another shape or one made as a Reaction. The choices
//     are that window's own.
//   - a D20 Test of a creature within 60 feet, which Boon of Fate's Improve Fate
//     may change (SRD 5.2.1 PDF p. 88; adapted, see Attribution): 2d4 are added
//     to an ally's failure or subtracted from a foe's success. It is asked only
//     when 2d4 could change the outcome, and the player reads that the creature
//     succeeded or failed, not its total.

const (
	// FateRange is how far Improve Fate reaches, in feet.
	FateRange = 60
	// FateIgnore leaves this roll and every later one of other creatures in the
	// same action as they are.
	FateIgnore = "accept-all"

	fateMost = 8
)

// Roller is who makes a D20 Test.
type Roller struct{ ID, Name string }

// FailedTest is a failed ability check or a missed attack roll of the acting
// character.
type FailedTest struct {
	// By is the character's ID and What the check, or what it attacked with.
	By, What string
	Roll     FailedRoll
	// DC is a check's DC when the player knows it.
	DC *int
}

// TestAnswer is a feature the character uses on its failed test.
type TestAnswer struct {
	Option string
	Sheet  *CharacterSheet
	Facts  RollFacts
	// Spend saves what the result says was spent.
	Spend func(*RollChoiceReceipt) error
}

// NearbyTest is a D20 Test of another creature that Improve Fate could change.
type NearbyTest struct {
	Roller
	// Test names the roll, such as "Wisdom saving throw".
	Test    string
	Success bool
}

// answerMiss offers a missed attack roll to the dice's window.
func answerMiss(by Roller, r *AttackReceipt, armorClass int, dice Dice) (*RollChoiceReceipt, error) {
	roll, ok := MissedAttackRoll(r)
	if !ok {
		return nil, nil
	}
	return answerTest(FailedTest{By: by.ID, What: r.Weapon, Roll: roll}, armorClass, dice)
}

// answerCheck offers a failed ability check to the dice's window.
func answerCheck(by string, sheet *CharacterSheet, r CheckReceipt, dc int, dice Dice) (*RollChoiceReceipt, error) {
	r.Outcome = "failure"
	roll, ok := FailedCheckRoll(sheet, r)
	if !ok {
		return nil, nil
	}
	return answerTest(FailedTest{By: by, What: CheckLabel(r.Kind, r.Ability, r.Skill), Roll: roll, DC: r.DC}, dc, dice)
}

// answerTest offers a failed test to the dice's window and applies the choice
// against target. It returns nil when the failure stands.
func answerTest(t FailedTest, target int, dice Dice) (*RollChoiceReceipt, error) {
	window, ok := dice.(SaveWindow)
	if !ok || t.By == "" {
		return nil, nil
	}
	answer, err := window.AnswerTest(t)
	if err != nil || answer == nil {
		return nil, err
	}
	did, err := ResolveRollChoice(answer.Sheet, t.Roll, target, answer.Option, answer.Facts, dice)
	if err != nil {
		return nil, err
	}
	return did, answer.Spend(did)
}

// fateNearby offers another creature's D20 Test to the dice's window. It returns
// what 2d4 add to the total: a negative number for a success, 0 when Improve
// Fate isn't used.
func fateNearby(by Roller, test string, total, target int, success bool, dice Dice) (int, error) {
	window, ok := dice.(SaveWindow)
	if !ok || by.ID == "" || success && total-fateMost >= target || !success && total+fateMost < target {
		return 0, nil
	}
	choice, err := window.AnswerNearby(NearbyTest{Roller: by, Test: test, Success: success})
	if err != nil || choice == nil {
		return 0, err
	}
	a := AnsweredSave{Creature: by.Name, Test: test, Choice: choice.Option, Label: FailedSaveLabel(choice.Option), Lowers: success, Die: 4, SourceIDs: []string{fateSource}}
	change := 0
	for range 2 {
		face := dice.Intn(4)
		if face < 0 || face >= 4 {
			return 0, fmt.Errorf("invalid added die")
		}
		a.Rolls = append(a.Rolls, face+1)
		change += face + 1
	}
	if success {
		change = -change
	}
	a.Success = total+change >= target
	if choice.Record != nil {
		choice.Record(a)
	}
	return change, nil
}

// fateSaved is fateNearby for the saving throw of the creature that these dice
// name (SavedBy). It returns 0 for any other dice.
func fateSaved(ability string, total, dc int, dice Dice) (int, error) {
	by, ok := dice.(savedBy)
	if !ok {
		return 0, nil
	}
	return fateNearby(by.by, savedAbility(ability), total, dc, total >= dc, by.Dice)
}

// fateTerm shows Improve Fate's change in a creature's roll that its receipt
// spells out, or "".
func fateTerm(change int) string {
	if change == 0 {
		return ""
	}
	return fmt.Sprintf(" %+d from Improve Fate", change)
}

// nearbyNote says what Improve Fate did to another creature's roll. It never
// states the roll's total.
func (a AnsweredSave) nearbyNote() string {
	does := "adds"
	outcome := map[bool]string{true: "now succeeds", false: "still fails"}[a.Success]
	if a.Lowers {
		does, outcome = "subtracts", map[bool]string{true: "still succeeds", false: "now fails"}[a.Success]
	}
	if a.Test == AttackRollTest {
		outcome = strings.NewReplacer("succeeds", "hits", "fails", "misses").Replace(outcome)
	}
	return fmt.Sprintf(" %s %s %s: %s’s %s %s.", a.Label, does, rollFaces(a.Rolls, a.Die), a.Creature, a.Test, outcome)
}

// AttackRollTest names an attack roll as a D20 Test.
const AttackRollTest = "attack roll"

// nearbyText tells the player about another creature's roll that waits.
func nearbyText(t NearbyTest) string {
	if t.Test == AttackRollTest {
		return fmt.Sprintf("%s’s attack %s.", t.Name, map[bool]string{true: "hits", false: "misses"}[t.Success])
	}
	return fmt.Sprintf("%s %s on its %s.", t.Name, map[bool]string{true: "succeeds", false: "fails"}[t.Success], t.Test)
}

// HoldTest is the failed test as the player sees it while it waits.
func HoldTest(t FailedTest, options []string) HeldSave {
	h := HeldSave{Roll: t.Roll.Kind, Total: t.Roll.Total, DC: t.DC, Options: options}
	h.Text = fmt.Sprintf("Your %s attack missed: total %d.", t.What, h.Total)
	if h.Roll == RollCheck {
		h.Text = fmt.Sprintf("Your %s failed: total %d", t.What, h.Total)
		if h.DC != nil {
			h.Text += fmt.Sprintf(" against DC %d", *h.DC)
		}
		h.Text += "."
	}
	return h
}

// HoldNearby is another creature's roll as the player sees it while it waits.
func HoldNearby(t NearbyTest) HeldSave {
	h := HeldSave{Roll: HeldNearby, Text: nearbyText(t), Options: []string{FailedSaveFate, FailedSaveAccept, FateIgnore}}
	h.Lowers = t.Success
	return h
}

// answers are the choices on the roll that waits.
func (h *HeldSave) answers() []ClassAction {
	if h.Roll == "" {
		return FailedSaveAnswers(h.Options, h.Ring)
	}
	labels := map[string]string{
		RollInspiration: "Add your Bardic Inspiration die",
		RollPeerless:    "Add your Bardic Inspiration die with Peerless Skill",
		RollTactical:    "Add 1d10 with Tactical Mind (Second Wind is spent only on a success)",
		RollOwnLuck:     "Add 1d10 with Dark One’s Own Luck",
		RollFate:        "Add 2d4 with Improve Fate",
		RollLuck:        "Turn its d20 into a 20 with Stroke of Luck",
		RollHeroic:      "Reroll its d20 with Heroic Inspiration",
		RollProwess:     "Hit instead with Peerless Aim",
		RollAccept:      "Accept the miss",
	}
	if h.Roll == RollCheck {
		labels[RollAccept] = "Accept the failure"
	}
	if h.Roll == HeldNearby {
		labels[RollAccept], labels[FateIgnore] = "Leave it as it is", "Leave it and every later roll of others as it is"
		if h.Lowers {
			labels[RollFate] = "Subtract 2d4 with Improve Fate"
		}
	}
	var out []ClassAction
	for _, option := range h.Options {
		out = append(out, ClassAction{Kind: FailedSaveChoice, EntryID: option, Label: labels[option]})
	}
	return out
}

// HeldNearby is the kind of a held roll of another creature.
const HeldNearby = "nearby"

// savedBy are dice that roll the next saving throw or check for a creature.
type savedBy struct {
	Dice
	by Roller
}

// SavedBy makes the creature the one whose saving throw these dice roll, so that
// Improve Fate can reach it (ResolveTargetSave).
func SavedBy(dice Dice, id, name string) Dice {
	if _, ok := dice.(SaveWindow); !ok {
		return dice
	}
	return savedBy{Dice: dice, by: Roller{ID: id, Name: name}}
}
