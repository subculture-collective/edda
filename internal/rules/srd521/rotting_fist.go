package srd521

import (
	"fmt"
	"slices"
)

// The curse of a Mummy's Rotting Fist (SRD 5.2.1 PDF p. 309; adapted, see
// Attribution; docs/curses.md). While it lasts, its holder can't regain Hit
// Points, its Hit Point maximum doesn't return to normal when it finishes a Long
// Rest, and that maximum decreases by 3d6 every 24 hours that elapse.
const (
	rottingDay  = 86400
	rottingDice = 3
	rottingDie  = 6

	// RottingFistNoHealing is why a character under the curse regains nothing.
	RottingFistNoHealing = "The curse of a Mummy's Rotting Fist keeps you from regaining Hit Points."
	// RottingFistHolders matches the stats or properties of whoever has the curse.
	RottingFistHolders = `{"` + CursesKey + `":[{"source":"` + RottingFistSource + `"}]}`

	// RottingFistUnhealed is the same of another creature, after its name.
	RottingFistUnhealed = "can't regain Hit Points while a Mummy's curse lasts"
)

// curseEffects says what a curse does to a character, for its sheet.
var curseEffects = map[string]string{
	RottingFistSource: "you can't regain Hit Points, a Long Rest doesn't restore your Hit Point maximum, and the maximum decreases by 3d6 every 24 hours. Remove Curse or Greater Restoration ends it.",
}

// SheetCurse is one curse on the character, for its sheet.
type SheetCurse struct {
	Name     string `json:"name"`
	Effect   string `json:"effect"`
	SourceID string `json:"source_id"`
}

// sheetCurses lists the curses with what each does.
func sheetCurses(curses []Curse) []SheetCurse {
	var out []SheetCurse
	for _, c := range curses {
		effect := curseEffects[c.Source]
		if effect == "" {
			effect = "a curse lasts until something ends it, such as Remove Curse or Greater Restoration."
		}
		out = append(out, SheetCurse{Name: c.Name(), Effect: effect, SourceID: c.Source})
	}
	return out
}

// Rotting reports the curse of a Rotting Fist among curses.
func Rotting(curses []Curse) bool {
	return slices.ContainsFunc(curses, Curse.rots)
}

// IsRotting reads the same from a character's stats or a creature's properties.
// Curses that can't be read count as none here: Project refuses them.
func IsRotting(raw []byte) bool {
	curses, err := DecodeCurses(raw)
	return err == nil && Rotting(curses)
}

// NoHealing is why the character with these stats can't regain Hit Points, or "".
func NoHealing(stats []byte) string {
	if IsRotting(stats) {
		return RottingFistNoHealing
	}
	return ""
}

func (c Curse) rots() bool { return c.Source == RottingFistSource }

// DaysDue is how many 24-hour periods have elapsed under the curse that it has not
// taken its toll for yet. Only a Rotting Fist's takes one.
func (c Curse) DaysDue(now int) int {
	if !c.rots() {
		return 0
	}
	return max(0, (now-c.StartedAt)/rottingDay-c.Days)
}

// NextToll is the campaign second at which the first period still due ended.
func (c Curse) NextToll() int { return c.StartedAt + (c.Days+1)*rottingDay }

// RollRottingLoss rolls what one period takes from a Hit Point maximum of which spells
// such as Aid lend held. A roll below the whole maximum leaves at least 1 besides what
// they lend.
func RollRottingLoss(maximum, held int, dice Dice) (*RottingLoss, error) {
	rolls, rolled, err := RollCohortDice(rottingDice, rottingDie, dice)
	if err != nil {
		return nil, err
	}
	amount := min(rolled, maximum)
	if held > 0 && rolled < maximum {
		amount = min(rolled, maximum-held-1)
	}
	if amount < 1 {
		return nil, fmt.Errorf("nothing is left for a Rotting Fist's curse to take")
	}
	return &RottingLoss{Rolls: rolls, Amount: amount}, nil
}

// RottingLoss is what one 24-hour period of the curse took.
type RottingLoss struct {
	Rolls  []int `json:"rolls"`
	Amount int   `json:"amount"`
	// Prevented says an Aura of Life kept the maximum.
	Prevented bool `json:"prevented,omitempty"`
}

// RottingToll is what the curse took from one holder since it was last paid. A
// creature's carries no Hit Point figure.
type RottingToll struct {
	RulesVersion string        `json:"rules_version"`
	HolderID     string        `json:"holder_id"`
	Name         string        `json:"name"`
	Character    bool          `json:"character,omitempty"`
	Days         int           `json:"days"`
	Losses       []RottingLoss `json:"losses,omitempty"`
	MaxHPBefore  int           `json:"max_hp_before,omitempty"`
	MaxHPAfter   int           `json:"max_hp_after,omitempty"`
	HPAfter      int           `json:"hp_after,omitempty"`
	Died         bool          `json:"died,omitempty"`
	SourceIDs    []string      `json:"source_ids"`
}

// NewRottingToll is a toll that has taken nothing yet.
func NewRottingToll(id, name string, character bool) *RottingToll {
	return &RottingToll{RulesVersion: "srd-5.2.1", HolderID: id, Name: name, Character: character, SourceIDs: []string{RottingFistSource}}
}

// Keep records a day on which an Aura of Life kept the maximum.
func (t *RottingToll) Keep(hp, maximum int) {
	t.add(RottingLoss{Prevented: true}, maximum, maximum, hp)
}

// Take records what one day took from a character.
func (t *RottingToll) Take(loss RottingLoss, before, after, hp int, died bool) {
	t.add(loss, before, after, hp)
	t.Died = died
}

func (t *RottingToll) add(loss RottingLoss, before, after, hp int) {
	if t.Days == 0 {
		t.MaxHPBefore = before
	}
	t.Days++
	t.Losses, t.MaxHPAfter, t.HPAfter = append(t.Losses, loss), after, hp
}

// Wither records a day that took from a creature's private maximum.
func (t *RottingToll) Wither(died bool) {
	t.Days++
	t.Died = died
}

// Note words the toll for the history. The curse takes nothing from a creature
// without saying so, since its Hit Points are private.
func (t RottingToll) Note() string {
	if !t.Character {
		if t.Died {
			return fmt.Sprintf(" The curse of a Mummy's Rotting Fist kills %s.", t.Name)
		}
		return fmt.Sprintf(" The curse of a Mummy's Rotting Fist withers %s.", t.Name)
	}
	lost := t.MaxHPBefore - t.MaxHPAfter
	switch {
	case t.Died:
		return fmt.Sprintf(" The curse of a Mummy's Rotting Fist lowers %s's Hit Point maximum by %d, to 0, and %s dies.", t.Name, lost, t.Name)
	case lost == 0:
		return fmt.Sprintf(" An Aura of Life keeps the curse of a Mummy's Rotting Fist from lowering %s's Hit Point maximum.", t.Name)
	}
	return fmt.Sprintf(" The curse of a Mummy's Rotting Fist lowers %s's Hit Point maximum by %d (%d to %d).", t.Name, lost, t.MaxHPBefore, t.MaxHPAfter)
}

// NoHealing is why the character can't regain Hit Points, or "".
func (s *CharacterSheet) NoHealing() string {
	if s != nil && s.rotting {
		return RottingFistNoHealing
	}
	return ""
}

// healed is the character's Hit Points once it regains n of them.
func (s *CharacterSheet) healed(n int) int { return s.healedFrom(s.HP.Value, n) }

// healedFrom is hp once the character regains n Hit Points: at most its maximum, and
// no change under a curse that stops healing.
func (s *CharacterSheet) healedFrom(hp, n int) int {
	if s.rotting {
		return hp
	}
	return min(s.MaxHP.Value, hp+n)
}
