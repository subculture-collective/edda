package srd521

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Roll Redo (SRD 5.2.1 PDF p. 175; adapted, see Attribution): a Wish undoes one recent
// event by having a die roll of the last round made again, with Advantage or Disadvantage
// if the caster likes, and the caster uses either roll. The better of the two is the one
// that the caster wants, so nobody is asked to choose between them.
const (
	// WishRedo rolls a foe's hit or a failed saving throw on the caster's side again, both
	// of which Edda keeps for a round.
	WishRedo = "redo"
	// WishRedoOther is any other roll, which the storyteller describes.
	WishRedoOther = "redo-other"

	rollTermsMax = 6
	rollDiceMax  = 60
)

// Kinds of a roll that the storyteller describes: an attack roll, another d20 roll against
// a number, damage, healing, and anything else.
const (
	RedoAttack  = "attack"
	RedoTest    = "test"
	RedoDamage  = "damage"
	RedoHealing = "healing"
	RedoOther   = "other"
)

// DicePool is a roll such as 1d20+7, 8d6 or 2d8+1d6+3.
type DicePool struct {
	Dice     []MonsterHP
	Modifier int
}

var diceTerm = regexp.MustCompile(`^([+-])(?:(\d{0,2})d(4|6|8|10|12|20|100)|(\d{1,3}))$`)

// ParseDicePool reads a roll from words.
func ParseDicePool(text string) (DicePool, error) {
	var p DicePool
	bad := errors.New("Write the dice as in 1d20+7, 8d6 or 2d8+3.")
	s := strings.ToLower(strings.NewReplacer(" ", "", "−", "-", "–", "-").Replace(text))
	if s == "" {
		return p, bad
	}
	if s[0] != '-' && s[0] != '+' {
		s = "+" + s
	}
	terms := regexp.MustCompile(`[+-][^+-]*`).FindAllString(s, -1)
	if strings.Join(terms, "") != s || len(terms) > rollTermsMax {
		return p, bad
	}
	count := 0
	for _, term := range terms {
		m := diceTerm.FindStringSubmatch(term)
		if m == nil {
			return DicePool{}, bad
		}
		if m[4] != "" {
			n, _ := strconv.Atoi(m[1] + m[4])
			p.Modifier += n
			continue
		}
		dice, sides := 1, 0
		if m[2] != "" {
			dice, _ = strconv.Atoi(m[2])
		}
		sides, _ = strconv.Atoi(m[3])
		if m[1] == "-" || dice < 1 {
			return DicePool{}, bad
		}
		count += dice
		p.Dice = append(p.Dice, MonsterHP{Dice: dice, Sides: sides})
	}
	if count > rollDiceMax {
		return DicePool{}, fmt.Errorf("Use at most %d dice.", rollDiceMax)
	}
	return p, nil
}

// String is the roll in words.
func (p DicePool) String() string {
	var out []string
	for _, d := range p.Dice {
		out = append(out, fmt.Sprintf("%dd%d", d.Dice, d.Sides))
	}
	s := strings.Join(out, "+")
	if s == "" {
		return strconv.Itoa(p.Modifier)
	}
	if p.Modifier != 0 {
		s += fmt.Sprintf("%+d", p.Modifier)
	}
	return s
}

// Range is the least and the most that the roll can come to.
func (p DicePool) Range() (least, most int) {
	least, most = p.Modifier, p.Modifier
	for _, d := range p.Dice {
		least, most = least+d.Dice, most+d.Dice*d.Sides
	}
	return least, most
}

// D20 reports a roll of a single d20, with whatever is added to it.
func (p DicePool) D20() bool {
	return len(p.Dice) == 1 && p.Dice[0].Dice == 1 && p.Dice[0].Sides == 20
}

// Doubled has every die twice, for a Critical Hit.
func (p DicePool) Doubled() DicePool {
	p.Dice = slices.Clone(p.Dice)
	for i := range p.Dice {
		p.Dice[i].Dice *= 2
	}
	return p
}

// Roll rolls the dice.
func (p DicePool) Roll(dice Dice) (faces []int, total int, err error) {
	total = p.Modifier
	for _, d := range p.Dice {
		rolled, sum, err := RollCohortDice(d.Dice, d.Sides, dice)
		if err != nil {
			return nil, 0, err
		}
		faces, total = append(faces, rolled...), total+sum
	}
	return faces, total, nil
}

// Reroll is a roll that a Wish had made again.
type Reroll struct {
	// Faces are the new dice, both of them for a d20.
	Faces []int `json:"faces"`
	// Die is the d20 that counts now, 0 for other dice, Was what the roll came to, and
	// Total what it comes to now: the better of the two for the caster.
	Die   int `json:"die,omitempty"`
	Was   int `json:"was"`
	Total int `json:"total"`
	// Higher says that the caster wants a higher roll.
	Higher bool `json:"higher,omitempty"`
}

// Again rolls the dice again for a caster who wants a higher roll, or a lower one. was is
// what they came to. Only a d20 can be rolled with Advantage or Disadvantage.
func (p DicePool) Again(was int, higher bool, dice Dice) (*Reroll, error) {
	pick := func(a, b int) int {
		if higher {
			return max(a, b)
		}
		return min(a, b)
	}
	if !p.D20() {
		faces, total, err := p.Roll(dice)
		if err != nil {
			return nil, err
		}
		return &Reroll{Faces: faces, Was: was, Total: pick(was, total), Higher: higher}, nil
	}
	faces, _, err := RollCohortDice(2, 20, dice)
	if err != nil {
		return nil, err
	}
	die := pick(was-p.Modifier, pick(faces[0], faces[1]))
	return &Reroll{Faces: faces, Die: die, Was: was, Total: die + p.Modifier, Higher: higher}, nil
}

// Hits reports whether an attack roll with this d20 and total hits, and whether that is a
// Critical Hit by its own 20.
func Hits(die, total, armorClass int) (hit, critical bool) {
	return die != 1 && (die == 20 || total >= armorClass), die == 20
}

// Text says which dice were rolled and what the roll comes to.
func (r *Reroll) Text() string {
	faces := make([]string, len(r.Faces))
	for i, f := range r.Faces {
		faces[i] = strconv.Itoa(f)
	}
	how := ""
	if r.Die > 0 {
		how = " with Disadvantage"
		if r.Higher {
			how = " with Advantage"
		}
	}
	out := "rolled again" + how + ": " + strings.Join(faces, ", ") + ". "
	if r.Total == r.Was {
		return out + fmt.Sprintf("The original %d stays", r.Was)
	}
	return out + fmt.Sprintf("It is %d now, not %d", r.Total, r.Was)
}

// CriticalDice is how much of a Critical Hit's damage its extra dice rolled.
func CriticalDice(attack *AttackReceipt) int {
	if attack.Outcome != "critical-hit" {
		return 0
	}
	sum := 0
	extra := func(faces []int) {
		for _, f := range faces[len(faces)/2:] {
			sum += f
		}
	}
	extra(attack.DamageDice)
	for _, part := range attack.FoeExtra {
		extra(part.Dice)
	}
	if h := attack.FormHit; h != nil {
		extra(h.ChargeDice)
		extra(h.EdgeDice)
	}
	return sum
}

// What the other outcome of an attack roll, a saving throw or an ability check does to
// somebody's Hit Points.
const (
	RedoHarms     = "harm"
	RedoGivesBack = "back"
)

// RedoneRoll is a roll as the storyteller describes it for a Wish.
type RedoneRoll struct {
	Kind string `json:"kind"`
	// Dice are the dice with what is added to them, and Was what they came to.
	Dice string `json:"dice"`
	Was  int    `json:"was"`
	// Needs is the Armor Class or the DC, 0 for a roll without one.
	Needs int `json:"needs"`
	// Effect is what the other outcome does, or "", and Amount how many Hit Points: dice or
	// a number.
	Effect string `json:"effect"`
	Amount string `json:"amount"`
	// Type is the damage type.
	Type string `json:"type"`
}

// Changes reports a roll that can change somebody's Hit Points.
func (r RedoneRoll) Changes() bool {
	return r.Kind == RedoDamage || r.Kind == RedoHealing || r.Effect != ""
}

// Check says what is wrong with the description, or nothing.
func (r RedoneRoll) Check() error {
	pool, err := ParseDicePool(r.Dice)
	if err != nil {
		return err
	}
	if len(pool.Dice) == 0 {
		return errors.New("Write which dice were rolled, as in 1d20+7 or 8d6.")
	}
	if least, most := pool.Range(); r.Was < least || r.Was > most {
		return fmt.Errorf("%s comes to %d at least and %d at most, not to %d.", pool, least, most, r.Was)
	}
	switch test := r.Kind == RedoAttack || r.Kind == RedoTest; {
	case !test && !slices.Contains([]string{RedoDamage, RedoHealing, RedoOther}, r.Kind):
		return errors.New("Choose what kind of roll it was.")
	case test && !pool.D20():
		return errors.New("An attack roll, a saving throw or an ability check is a single d20 with what is added to it, as in 1d20+7.")
	case test && r.Needs < 1:
		return errors.New("Give the Armor Class or the DC that the roll had to reach.")
	case !test && r.Needs != 0:
		return errors.New("Only an attack roll, a saving throw or an ability check has an Armor Class or a DC.")
	case !test && r.Effect != "":
		return errors.New("Only an attack roll, a saving throw or an ability check has another outcome. Leave that question empty.")
	case r.Effect != "" && r.Effect != RedoHarms && r.Effect != RedoGivesBack:
		return errors.New("Choose what the other outcome does.")
	case (r.Effect != "") != (r.Amount != ""):
		return errors.New("Say both what the other outcome does and how many Hit Points that is, or neither.")
	case (r.Effect == RedoHarms || r.Kind == RedoDamage) != (r.Type != ""):
		return errors.New("Give the type of the damage if there is any, and only then.")
	case r.Type != "" && !slices.Contains(monsterDamageTypes, r.Type):
		return errors.New("Choose a damage type.")
	case r.Amount == "":
		return nil
	}
	amount, err := ParseDicePool(r.Amount)
	if err != nil {
		return err
	}
	if least, _ := amount.Range(); least < 1 {
		return errors.New("The number of Hit Points has to be 1 or more.")
	}
	return nil
}

// Redone is what comes of rolling such a roll again.
type Redone struct {
	Reroll
	// Succeeds says whether an attack roll, a saving throw or an ability check succeeds now,
	// Turned whether that is new, and Critical whether an attack has become a Critical Hit.
	Succeeds, Turned, Critical bool
	// Harm is damage that somebody takes now, Back Hit Points that they never lost, Heal
	// Hit Points that they regain besides, and Lose Hit Points that they never regained.
	Harm, Back, Heal, Lose int
}

// Redo rolls the roll again for a caster who wants a higher roll, or a lower one.
func (r RedoneRoll) Redo(higher bool, dice Dice) (*Redone, error) {
	if err := r.Check(); err != nil {
		return nil, err
	}
	pool, _ := ParseDicePool(r.Dice)
	again, err := pool.Again(r.Was, higher, dice)
	if err != nil {
		return nil, err
	}
	out := &Redone{Reroll: *again}
	more := again.Total - r.Was
	switch r.Kind {
	case RedoDamage:
		out.Harm, out.Back = max(0, more), max(0, -more)
		return out, nil
	case RedoHealing:
		out.Heal, out.Lose = max(0, more), max(0, -more)
		return out, nil
	case RedoOther:
		return out, nil
	}
	die := r.Was - pool.Modifier
	before, now := r.Was >= r.Needs, again.Total >= r.Needs
	if r.Kind == RedoAttack {
		before, _ = Hits(die, r.Was, r.Needs)
		now, out.Critical = Hits(again.Die, again.Total, r.Needs)
		out.Critical = out.Critical && die != 20
	}
	out.Succeeds, out.Turned = now, now != before
	if r.Effect == "" || !out.Turned && !out.Critical {
		return out, nil
	}
	amount, err := ParseDicePool(r.Amount)
	if err != nil {
		return nil, err
	}
	switch {
	case out.Critical && out.Turned:
		amount = amount.Doubled()
	case out.Critical:
		// The hit stood already, and only its extra dice are new.
		amount.Modifier = 0
	}
	_, total, err := amount.Roll(dice)
	if err != nil {
		return nil, err
	}
	if r.Effect == RedoHarms {
		out.Harm = total
	} else if out.Turned {
		out.Back = total
	}
	return out, nil
}
