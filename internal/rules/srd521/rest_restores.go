package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// RestRestoration is what finishing a Long Rest puts back: a lowered Hit Point
// maximum and lowered ability scores return to normal (SRD 5.2.1 PDF p. 185;
// adapted, see Attribution). The curse of a Rotting Fist keeps the maximum down,
// except for the part that a lower Constitution took.
type RestRestoration struct {
	// Maximum is how much the Hit Point maximum rises.
	Maximum int
	// Abilities are the scores that return, by ability.
	Abilities []string
	// Kept are the reductions to the maximum that stay.
	Kept []HPMaxReduction
	// Cursed says that a curse keeps them, and that no Hit Points return.
	Cursed bool
}

// Any reports a rest that puts something back.
func (r RestRestoration) Any() bool { return r.Maximum > 0 || len(r.Abilities) > 0 }

// Note words what returns, for the preview of a Long Rest and its history.
func (r RestRestoration) Note() string {
	var out []string
	if r.Maximum > 0 && !r.Cursed {
		out = append(out, fmt.Sprintf("Your Hit Point maximum returns to normal (%d more).", r.Maximum))
	}
	if len(r.Abilities) > 0 {
		names := make([]string, len(r.Abilities))
		for i, name := range r.Abilities {
			names[i] = AbilityLabel(name)
		}
		note := "Your " + strings.Join(names, ", ")
		if len(names) == 1 {
			note += " score returns to normal"
		} else {
			note += " scores return to normal"
		}
		if r.Cursed && r.Maximum > 0 {
			note += fmt.Sprintf(", which raises your Hit Point maximum by %d", r.Maximum)
		}
		out = append(out, note+".")
	}
	return strings.Join(out, " ")
}

// LongRestRestores reads what a Long Rest would put back from a character's stats.
func LongRestRestores(stats []byte) (RestRestoration, error) {
	reductions, err := DecodeHPMaxReductions(stats)
	if err != nil {
		return RestRestoration{}, err
	}
	weakened, err := DecodeAbilityReductions(stats)
	if err != nil {
		return RestRestoration{}, err
	}
	curses, err := DecodeCurses(stats)
	if err != nil {
		return RestRestoration{}, err
	}
	r := RestRestoration{Cursed: Rotting(curses)}
	if r.Cursed {
		r.Kept = reductions
	} else {
		r.Maximum = totalReduction(reductions)
	}
	for _, one := range weakened {
		r.Maximum += one.HPMaximum
		if !slices.Contains(r.Abilities, one.Ability) {
			r.Abilities = append(r.Abilities, one.Ability)
		}
	}
	return r, nil
}

// RestRestores is what a Long Rest would put back for the character.
func (s *CharacterSheet) RestRestores() RestRestoration { return s.restored }

// FinishedShortRest reports an effect that is a completed Short Rest.
func FinishedShortRest(effect *EffectReceipt) bool {
	switch {
	case effect == nil:
		return false
	case effect.Recharge != nil:
		return effect.Recharge.Event == RestCompleted
	}
	return effect.Kind == ShortRest
}

// FinishedLongRest reports an effect that is a completed Long Rest.
func FinishedLongRest(effect *EffectReceipt) bool {
	switch {
	case effect == nil:
		return false
	case effect.Recharge != nil:
		return effect.Recharge.Event == LongRestCompleted
	}
	return effect.Kind == LongRest
}
