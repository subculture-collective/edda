package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// A character's failed saving throw may be answered once it is known (SRD
// 5.2.1 PDF pp. 31-32, 48 and 52; adapted, see Attribution). The declared
// saving throw against damage keeps its own window (failed_save.go). Any other
// failed save of the acting character, such as one a foe's turn forces in a
// fight, holds the whole action: nothing of it applies, the dice it rolled are
// kept on the server, and the same action goes on with them after the choice.

// HeldSaveKey holds the action that waits in the character's stats.
const HeldSaveKey = "srd521_held_save"

// HeldFace is one face the held action rolled: Face is from 0 to Sides-1.
type HeldFace struct {
	Sides int `json:"sides"`
	Face  int `json:"face"`
}

// HeldSave is a failed save that holds the action it belongs to.
type HeldSave struct {
	// Roll says what waits when it isn't a save of the character's own: its
	// failed check (RollCheck), its missed attack (RollAttack) or another
	// creature's roll (HeldNearby), which
	// Text describes. Lowers says that creature succeeded.
	Roll    string `json:"roll,omitempty"`
	Text    string `json:"text,omitempty"`
	Lowers  bool   `json:"lowers,omitempty"`
	Ability string `json:"ability,omitempty"`
	Total   int    `json:"total,omitempty"`
	// DC is set only when the player knows it, as for Concentration.
	DC *int `json:"dc,omitempty"`
	// Against says what the save is for, or "".
	Against string   `json:"against,omitempty"`
	Options []string `json:"options"`
	Ring    string   `json:"ring,omitempty"`
	// Request is the action, Rolls every face it rolled up to this save, and
	// Answers the choices already made on its earlier failed saves. They never
	// leave the server.
	Request json.RawMessage `json:"request"`
	Rolls   []HeldFace      `json:"rolls"`
	Answers []string        `json:"answers,omitempty"`
}

// DecodeHeldSave strictly reads the held action; missing is none.
func DecodeHeldSave(stats []byte) (*HeldSave, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[HeldSaveKey]) == 0 || string(envelope[HeldSaveKey]) == "null" {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[HeldSaveKey]))
	d.DisallowUnknownFields()
	var h HeldSave
	if d.Decode(&h) != nil || (h.Ability == "") != (h.Roll != "" && h.Text != "") || len(h.Options) == 0 || len(h.Request) == 0 {
		return nil, fmt.Errorf("unsupported failed saving throw state")
	}
	return &h, nil
}

// Failed describes the roll that waits for the player.
func (h *HeldSave) Failed() string {
	if h.Roll != "" {
		return h.Text
	}
	return failedSaveText(h.Ability, h.Against, h.Total, h.DC)
}

// Waiting is what the player sees of the held save.
func (h *HeldSave) Waiting() *WaitingFailedSave {
	return &WaitingFailedSave{Ability: h.Ability, Total: h.Total, DC: h.DC, Text: h.Failed(), Choices: h.answers()}
}

func failedSaveText(ability, against string, total int, dc *int) string {
	text := "Your " + savedAbility(ability)
	if against != "" {
		text += " against " + against
	}
	text += fmt.Sprintf(" failed: total %d", total)
	if dc != nil {
		text += fmt.Sprintf(" against DC %d", *dc)
	}
	return text + "."
}

// savedAbility names the saving throw of an ability, or the Death Saving Throw.
func savedAbility(ability string) string {
	if ability == DeathSavingThrow {
		return "Death Saving Throw"
	}
	return strings.ToUpper(ability[:1]) + ability[1:] + " saving throw"
}

// FailedSaveFacts is a failed save as its roller sees it.
type FailedSaveFacts struct {
	// Saver is the character's ID.
	Saver, Ability string
	// Die is the kept d20 and Total what it came to. Single says the save
	// rolled one d20, not two for Advantage or Disadvantage.
	Die, Total int
	Single     bool
	// DC is set only when the player knows it.
	DC      *int
	Against string
	// Deathly says the save is against a Necromancy spell or a harmful effect of an
	// Undead, which a Scarab of Protection answers.
	Deathly bool
	// Fixed says a natural 1 counts whatever is added to it, as on a Death
	// Saving Throw.
	Fixed bool
}

// SaveWindow is offered each failed saving throw of the acting character. It is
// implemented by the dice of a confirmed action, which know what the character
// can do about it.
type SaveWindow interface {
	// AnswerSave returns the choice to apply; nil leaves the failure as it is.
	AnswerSave(FailedSaveFacts) (*SaveChoice, error)
	// AnswerTest does the same for a failed ability check or missed attack roll
	// of the character, and
	// AnswerNearby for another creature's roll (held_rolls.go).
	AnswerTest(FailedTest) (*TestAnswer, error)
	AnswerNearby(NearbyTest) (*SaveChoice, error)
}

// SaveChoice is a feature the character uses on its failed save.
type SaveChoice struct {
	Option string
	Sheet  *CharacterSheet
	Held   *HeldInspiration
	Ring   *RingSave
	// Record keeps what the choice did, for the action's receipt.
	Record func(AnsweredSave)
}

// saveChange is what a choice does to the failed roll.
type saveChange struct {
	// Bonus is added to the total. Natural is the d20's new number; 0 rolls the
	// save again.
	Bonus, Natural int
	// Succeeds turns the save into a success whatever its total.
	Succeeds bool
}

// AnsweredSave is the account of one failed save the character acted on.
type AnsweredSave struct {
	Ability string `json:"ability,omitempty"`
	// Creature and Test name another creature's roll that the choice changed,
	// whose totals stay private; Lowers says that it had succeeded.
	Creature string `json:"creature,omitempty"`
	Test     string `json:"test,omitempty"`
	Lowers   bool   `json:"lowers,omitempty"`
	Against  string `json:"against,omitempty"`
	Choice   string `json:"choice"`
	Label    string `json:"label"`
	// Before is the failed total and After the total that counts.
	Before int `json:"before,omitempty"`
	After  int `json:"after,omitempty"`
	// Die is the sides of an added die and Rolls its faces.
	Die   int   `json:"die,omitempty"`
	Rolls []int `json:"rolls,omitempty"`
	// Ring is what a Ring of Evasion or a Scarab of Protection spent.
	Ring      *RingSave `json:"ring,omitempty"`
	Success   bool      `json:"success"`
	SourceIDs []string  `json:"source_ids"`
}

// Note says what the feature did.
func (a AnsweredSave) Note() string {
	if a.Creature != "" {
		return a.nearbyNote()
	}
	outcome := "still fails"
	if a.Success {
		outcome = "succeeds"
	}
	save := savedAbility(a.Ability)
	switch a.Choice {
	case FailedSaveRing, FailedSaveScarab:
		return a.Ring.Note(a.Before)
	case FailedSaveIndomitable, FailedSaveSurvivor:
		return fmt.Sprintf(" %s: the failed %s (total %d) is rolled again; the new roll (total %d) %s.", a.Label, save, a.Before, a.After, outcome)
	case FailedSaveLuck:
		return fmt.Sprintf(" %s: the d20 of the failed %s (total %d) becomes a 20; the total of %d %s.", a.Label, save, a.Before, a.After, outcome)
	case FailedSaveHeroic:
		return fmt.Sprintf(" %s: the d20 of the failed %s (total %d) is rolled again as %d; the total of %d %s.", a.Label, save, a.Before, a.Rolls[0], a.After, outcome)
	}
	faces := make([]string, len(a.Rolls))
	for i, face := range a.Rolls {
		faces[i] = fmt.Sprint(face)
	}
	return fmt.Sprintf(" %s: %dd%d rolls %s; the failed %s (total %d) becomes %d and %s.", a.Label, len(a.Rolls), a.Die, strings.Join(faces, " and "), save, a.Before, a.After, outcome)
}

// answerFailedSave offers a failed save to the dice's window and applies the
// choice: change resolves the save again as the choice says and returns the
// new total and outcome. It returns nil when the failure stands.
func answerFailedSave(facts FailedSaveFacts, dice Dice, change func(saveChange) (total int, success bool, err error)) (*AnsweredSave, error) {
	window, ok := dice.(SaveWindow)
	if !ok || facts.Saver == "" {
		return nil, nil
	}
	choice, err := window.AnswerSave(facts)
	if err != nil || choice == nil {
		return nil, err
	}
	a := AnsweredSave{Ability: facts.Ability, Against: facts.Against, Choice: choice.Option, Label: FailedSaveLabel(choice.Option), Before: facts.Total}
	next := saveChange{Natural: facts.Die}
	add := func(count, sides int) error {
		a.Die = sides
		for range count {
			face := dice.Intn(sides)
			if face < 0 || face >= sides {
				return fmt.Errorf("invalid added die")
			}
			a.Rolls = append(a.Rolls, face+1)
			next.Bonus += face + 1
		}
		return nil
	}
	switch choice.Option {
	case FailedSaveIndomitable:
		next, a.SourceIDs = saveChange{Bonus: LevelIn(choice.Sheet, "fighter")}, []string{indomitableSource}
	case FailedSaveSurvivor:
		next, a.SourceIDs = saveChange{}, []string{survivorSource}
	case FailedSaveLuck:
		next.Natural, a.SourceIDs = 20, []string{strokeOfLuckSource}
	case FailedSaveHeroic:
		faces, _, rolled := rollD20s(1, roller{lucky: HasLuck(choice.Sheet)}, dice)
		if rolled != nil {
			return nil, rolled
		}
		next.Natural, a.Rolls, a.Die, a.SourceIDs = faces[0], faces, 20, []string{heroicInspirationSource}
	case FailedSaveInspiration:
		a.SourceIDs, err = []string{bardicInspirationUseSource}, add(1, choice.Held.Die)
	case FailedSaveOwnLuck:
		a.SourceIDs, err = []string{darkOnesOwnLuckSource}, add(1, 10)
	case FailedSaveFate:
		a.SourceIDs, err = []string{fateSource}, add(2, 4)
	case FailedSaveRing, FailedSaveScarab:
		next.Succeeds, a.Ring, a.SourceIDs = true, choice.Ring, append([]string{itemIdentityPrefix + choice.Option}, choice.Ring.Charge.SourceIDs...)
	default:
		return nil, fmt.Errorf("that choice is not available for this failed saving throw")
	}
	if err != nil {
		return nil, err
	}
	if a.After, a.Success, err = change(next); err != nil {
		return nil, err
	}
	if choice.Record != nil {
		choice.Record(a)
	}
	return &a, nil
}

// FailedSaveCost is the resource one choice spends, or "".
func FailedSaveCost(choice string) string {
	switch choice {
	case FailedSaveIndomitable:
		return FeatureIndomitable
	case FailedSaveSurvivor:
		return FeatureMonksFocus
	case FailedSaveLuck:
		return FeatureStrokeOfLuck
	case FailedSaveInspiration:
		return "bardic-inspiration-die"
	case FailedSaveOwnLuck:
		return FeatureDarkOnesOwnLuck
	case FailedSaveFate:
		return FateResource
	case FailedSaveHeroic:
		return "heroic-inspiration"
	case RollPeerless, NearbyCut, NearbyCutDamage:
		return FeatureBardicInspiration
	case RollTactical:
		return FeatureSecondWind
	case RollProwess:
		return RollProwess
	}
	return ""
}

// FailedSaveAnswers says what each choice does, for the clients' menus.
func FailedSaveAnswers(options []string, ring string) []ClassAction {
	var out []ClassAction
	for _, option := range options {
		label := map[string]string{
			FailedSaveIndomitable: "Reroll it with Indomitable",
			FailedSaveSurvivor:    "Reroll it with Disciplined Survivor (1 Focus Point)",
			FailedSaveLuck:        "Turn its d20 into a 20 with Stroke of Luck",
			FailedSaveInspiration: "Add your Bardic Inspiration die",
			FailedSaveOwnLuck:     "Add 1d10 with Dark One’s Own Luck",
			FailedSaveFate:        "Add 2d4 with Improve Fate",
			FailedSaveHeroic:      "Reroll its d20 with Heroic Inspiration",
			FailedSaveRing:        "Succeed with your " + ring + " (Reaction, 1 charge)",
			FailedSaveScarab:      "Succeed with your Scarab of Protection (Reaction, 1 charge)",
			FailedSaveAccept:      "Accept the failure",
		}[option]
		out = append(out, ClassAction{Kind: FailedSaveChoice, EntryID: option, Label: label})
	}
	return out
}

// WithoutAddedDice drops the choices that only add to a roll, for one a natural
// 1 decides.
func WithoutAddedDice(options []string) []string {
	return slices.DeleteFunc(slices.Clone(options), func(o string) bool {
		return o == FailedSaveInspiration || o == FailedSaveOwnLuck || o == FailedSaveFate
	})
}
