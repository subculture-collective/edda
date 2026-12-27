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
//     to an ally's failure or subtracted from a foe's success. A Lore Bard's
//     Cutting Words (p. 35) subtracts one Bardic Inspiration die from a foe's
//     successful attack roll or ability check, or from the damage roll of its
//     attack. It is asked only when a die could change something, and the player
//     reads that the creature succeeded or failed, not its total.

const (
	// FateRange is how far Improve Fate reaches, in feet.
	FateRange = 60
	// FateIgnore leaves this roll and every later one of other creatures in the
	// same action as they are.
	FateIgnore = "accept-all"
	// NearbyCut subtracts Cutting Words' die from the roll that waits, and
	// NearbyCutDamage from the damage roll of the attack that hits with it.
	NearbyCut       = FeatureCuttingWords
	NearbyCutDamage = FeatureCuttingWords + "-damage"

	fateMost = 8
	// nearbyMost is the most that any choice takes off or adds: a d12.
	nearbyMost = 12
)

// Roller is who makes a D20 Test. Target names whom an attack is aimed at.
type Roller struct{ ID, Name, Target string }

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

// NearbyTest is a D20 Test of another creature that the character could change.
type NearbyTest struct {
	Roller
	// Test names the roll, such as "Wisdom saving throw".
	Test    string
	Success bool
	// Needs is how much its total has to change for another outcome, or 0 when no
	// change of the total brings one, as for a natural 20.
	Needs int
	// Save says that it is a saving throw and Damage that a damage roll follows it.
	Save, Damage bool
}

// NearbyOptions are the choices on another creature's roll: Improve Fate when the
// character has it (fate) and Cutting Words when it can subtract a die of cut
// sides now (0 when it can't). It returns nil when none of them could do anything.
func NearbyOptions(t NearbyTest, fate bool, cut int) []string {
	var options []string
	if fate && t.Needs > 0 && t.Needs <= fateMost {
		options = append(options, FailedSaveFate)
	}
	if t.Success && !t.Save && cut > 0 {
		if t.Needs > 0 && t.Needs <= cut {
			options = append(options, NearbyCut)
		}
		if t.Damage {
			options = append(options, NearbyCutDamage)
		}
	}
	if options == nil {
		return nil
	}
	return append(options, FailedSaveAccept, FateIgnore)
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

// answerNearby offers another creature's D20 Test to the dice's window, whose total
// stands against target. fixed says that no total changes its outcome. It returns
// what the choice adds to the total: a negative number for a success, 0 when the
// total stays. cut is a choice to lower the damage roll that follows (cutDamage).
func answerNearby(t NearbyTest, total, target int, fixed bool, dice Dice) (change int, cut *SaveChoice, err error) {
	window, ok := dice.(SaveWindow)
	if !ok || t.ID == "" {
		return 0, nil, nil
	}
	if !fixed {
		t.Needs = target - total
		if t.Success {
			t.Needs = total - target + 1
		}
	}
	if !t.Damage && (t.Needs < 1 || t.Needs > nearbyMost) {
		return 0, nil, nil
	}
	choice, err := window.AnswerNearby(t)
	if err != nil || choice == nil || choice.Option == NearbyCutDamage {
		return 0, choice, err
	}
	a := AnsweredSave{Creature: t.Name, Test: t.Test, Choice: choice.Option, Label: FailedSaveLabel(choice.Option), Lowers: t.Success}
	if change, err = a.rollNearby(choice, dice); err != nil {
		return 0, nil, err
	}
	if t.Success {
		change = -change
	}
	a.Success = total+change >= target
	if choice.Record != nil {
		choice.Record(a)
	}
	return change, nil, nil
}

// rollNearby rolls what the choice adds to or subtracts from another creature's
// roll and returns the sum.
func (a *AnsweredSave) rollNearby(choice *SaveChoice, dice Dice) (int, error) {
	count := 1
	switch choice.Option {
	case FailedSaveFate:
		count, a.Die, a.SourceIDs = 2, 4, []string{fateSource}
	case NearbyCut, NearbyCutDamage:
		a.Die, a.SourceIDs = BardicInspirationDie(LevelIn(choice.Sheet, "bard")), []string{cuttingWordsSource}
	default:
		return 0, fmt.Errorf("that choice is not available for this roll")
	}
	sum := 0
	for range count {
		face := dice.Intn(a.Die)
		if face < 0 || face >= a.Die {
			return 0, fmt.Errorf("invalid added die")
		}
		a.Rolls = append(a.Rolls, face+1)
		sum += face + 1
	}
	return sum, nil
}

// cutDamage is a creature's damage roll after Cutting Words, when choice asks for
// it.
func cutDamage(by Roller, choice *SaveChoice, damage int, dice Dice) (int, error) {
	if choice == nil {
		return damage, nil
	}
	a := AnsweredSave{Creature: by.Name, Test: DamageRollTest, Choice: choice.Option, Label: FailedSaveLabel(choice.Option), Lowers: true, Success: true}
	less, err := a.rollNearby(choice, dice)
	if err != nil {
		return 0, err
	}
	if choice.Record != nil {
		choice.Record(a)
	}
	return max(0, damage-less), nil
}

// fateSaved is answerNearby for the saving throw of the creature that these dice
// name (SavedBy). It returns 0 for any other dice.
func fateSaved(ability string, total, dc int, dice Dice) (int, error) {
	by, ok := dice.(savedBy)
	if !ok {
		return 0, nil
	}
	change, _, err := answerNearby(NearbyTest{Roller: by.by, Test: savedAbility(ability), Success: total >= dc, Save: true}, total, dc, false, by.Dice)
	return change, err
}

// fateTerm shows Improve Fate's change in a creature's roll that its receipt
// spells out, or "".
func fateTerm(change int) string {
	if change == 0 {
		return ""
	}
	return fmt.Sprintf(" %+d from Improve Fate", change)
}

// nearbyNote says what the choice did to another creature's roll. It never states
// the roll's total.
func (a AnsweredSave) nearbyNote() string {
	if a.Test == DamageRollTest {
		return fmt.Sprintf(" %s subtracts %s from %s’s damage roll.", a.Label, rollFaces(a.Rolls, a.Die), a.Creature)
	}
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

// AttackRollTest names an attack roll as a D20 Test, and DamageRollTest the damage
// roll that follows it.
const (
	AttackRollTest = "attack roll"
	DamageRollTest = "damage roll"
)

// nearbyText tells the player about another creature's roll that waits.
func nearbyText(t NearbyTest) string {
	if t.Test == AttackRollTest {
		text := fmt.Sprintf("%s’s attack %s", t.Name, map[bool]string{true: "hits", false: "misses"}[t.Success])
		if t.Target != "" {
			text += " " + t.Target
		}
		return text + "."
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
func HoldNearby(t NearbyTest, options []string) HeldSave {
	return HeldSave{Roll: HeldNearby, Text: nearbyText(t), Lowers: t.Success, Options: options}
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
		NearbyCut:       "Subtract your Bardic Inspiration die from the roll with Cutting Words (Reaction)",
		NearbyCutDamage: "Subtract your Bardic Inspiration die from the damage with Cutting Words (Reaction)",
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
