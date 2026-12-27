package engine

import (
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// luckDice are one confirmation's dice. They keep every reroll a Halfling's
// Luck made with them, so each roll the action resolved shows in the result.
type luckDice struct {
	srd521.Dice
	// self is the acting character's name: only its own new roll is shown.
	self    string
	rerolls []srd521.LuckReroll
}

// AnswerSave implements srd521.SaveWindow with the action's own window.
func (d *luckDice) AnswerSave(f srd521.FailedSaveFacts) (*srd521.SaveChoice, error) {
	if w, ok := d.Dice.(srd521.SaveWindow); ok {
		return w.AnswerSave(f)
	}
	return nil, nil
}

// AnswerMiss implements srd521.SaveWindow the same way.
func (d *luckDice) AnswerMiss(m srd521.MissedAttack) (*srd521.AttackAnswer, error) {
	if w, ok := d.Dice.(srd521.SaveWindow); ok {
		return w.AnswerMiss(m)
	}
	return nil, nil
}

// AnswerNearby implements srd521.SaveWindow the same way.
func (d *luckDice) AnswerNearby(t srd521.NearbyTest) (*srd521.SaveChoice, error) {
	if w, ok := d.Dice.(srd521.SaveWindow); ok {
		return w.AnswerNearby(t)
	}
	return nil, nil
}

// NoteLuck implements srd521.LuckNoter.
func (d *luckDice) NoteLuck(r srd521.LuckReroll) {
	if r.Creature == d.self {
		r.Creature = ""
	}
	if r.Creature != "" {
		r.New = 0
	}
	d.rerolls = append(d.rerolls, r)
}

func (d *luckDice) note() string {
	var b strings.Builder
	for _, r := range d.rerolls {
		b.WriteString(" " + r.Note())
	}
	return b.String()
}
