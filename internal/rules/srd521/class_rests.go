package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Rests with levels in more than one class (SRD 5.2.1 PDF pp. 24-26): every
// class recovers its own uses, the shared spell slots come back once, and Hit
// Point Dice are counted by their size.

// recoverClasses is RecoverClassResources for every class of the character.
func (b *Build) recoverClasses(sheet *CharacterSheet, event *RechargeEvent) []ResourceChange {
	long := event.Event == LongRestCompleted
	var changes []ResourceChange
	for _, s := range b.Classes {
		part, _ := b.Part(s.Class, CharacterLevel(sheet))
		if part == nil || part.Features == nil {
			continue // RecoverMonk recovers a Monk's
		}
		for _, c := range RecoverClassResources(part, sheet.As(s.Class), event) {
			slot := strings.HasPrefix(c.ID, "spell-slot-") || strings.HasPrefix(c.ID, "created-slot-")
			switch {
			case slot && s.Class == "warlock" && !strings.HasPrefix(c.ID, "created-"):
				c.ID = "pact-slot-" + strings.TrimPrefix(c.ID, "spell-slot-")
			case slot:
				continue
			case slices.ContainsFunc(changes, func(h ResourceChange) bool { return h.ID == c.ID }):
				c.ID, c.Label = classResourceID(s.Class, c.ID), c.Label+" ("+featureClassLabels[s.Class]+")"
			}
			changes = append(changes, c)
		}
		slots, created, pact := slices.Clone(b.Features.SlotsSpent), b.Features.CreatedSlots, b.Features.PactSlotsSpent
		if s.Class == "warlock" {
			pact = part.Features.PactSlotsSpent
		}
		part.Features.SlotsSpent, part.Features.CreatedSlots, part.Features.PactSlotsSpent = slots, created, pact
		if b.Merge(part) != nil {
			return changes
		}
	}
	if !long {
		return changes
	}
	for _, r := range sheet.Resources {
		switch {
		case strings.HasPrefix(r.ID, "spell-slot-") && r.Current < r.Maximum:
			changes = append(changes, ResourceChange{r.ID, r.Label, r.Current, r.Maximum})
		case strings.HasPrefix(r.ID, "created-slot-") && r.Current > 0:
			changes = append(changes, ResourceChange{r.ID, strings.TrimSuffix(r.Label, " (gone after a Long Rest)"), r.Current, 0})
		}
	}
	b.Features.SlotsSpent, b.Features.CreatedSlots = nil, nil
	return changes
}

// HitDicePool is a number of Hit Point Dice of one size. Sides is 0 in a rest's
// entry for the size of the character's first class.
type HitDicePool struct {
	Sides int `json:"sides"`
	Dice  int `json:"dice"`
}

// HitDicePools are the character's unspent Hit Point Dice by size, the first
// class's first.
func (b *Build) HitDicePools() []HitDicePool {
	if !b.Multi() || b.Host != nil {
		return []HitDicePool{{b.HitDieSides(), b.HitDice}}
	}
	var out []HitDicePool
	for _, s := range b.Classes {
		sides := classTraitTable[s.Class].hitDie
		if i := slices.IndexFunc(out, func(p HitDicePool) bool { return p.Sides == sides }); i >= 0 {
			out[i].Dice += s.HitDice
			continue
		}
		out = append(out, HitDicePool{sides, s.HitDice})
	}
	return out
}

// largestHitDice are n of the character's unspent Hit Point Dice, the largest
// first.
func (b *Build) largestHitDice(n int) []HitDicePool {
	pools := b.HitDicePools()
	slices.SortStableFunc(pools, func(a, c HitDicePool) int { return c.Sides - a.Sides })
	var out []HitDicePool
	for _, p := range pools {
		p.Dice = min(p.Dice, n)
		if n -= p.Dice; p.Dice > 0 {
			out = append(out, p)
		}
	}
	return out
}

// spendHitDie takes one unspent Hit Point Die of a size away.
func (b *Build) spendHitDie(sides int) {
	b.HitDice--
	if !b.Multi() || b.Host != nil {
		return
	}
	if i := slices.IndexFunc(b.Classes, func(s ClassShare) bool { return s.HitDice > 0 && classTraitTable[s.Class].hitDie == sides }); i >= 0 {
		b.Classes = slices.Clone(b.Classes)
		b.Classes[i].HitDice--
	}
}

// SpendLargestHitDie takes away one of the character's largest unspent Hit
// Point Dice and returns its size, or 0 when none is left.
func SpendLargestHitDie(b *Build) int {
	pools := b.largestHitDice(1)
	if len(pools) == 0 {
		return 0
	}
	b.spendHitDie(pools[0].Sides)
	return pools[0].Sides
}

// restoreHitDice gives every Hit Point Die back as a Long Rest finishes.
func (b *Build) restoreHitDice(sheet *CharacterSheet) {
	if !b.Multi() || b.Host != nil {
		b.HitDice = mostHitDice(sheet)
		return
	}
	b.Classes, b.HitDice = slices.Clone(b.Classes), 0
	for i := range b.Classes {
		b.Classes[i].HitDice = b.Classes[i].Level
		b.HitDice += b.Classes[i].Level
	}
}

// restHitDice checks the Hit Point Dice a Short Rest spends and gives their
// sizes.
func (b *Build) restHitDice(pools []HitDicePool) ([]HitDicePool, error) {
	left := b.HitDicePools()
	out := slices.Clone(pools)
	for i, p := range out {
		if p.Sides == 0 {
			out[i].Sides = left[0].Sides
		}
		at := slices.IndexFunc(left, func(h HitDicePool) bool { return h.Sides == out[i].Sides })
		switch {
		case at < 0 || p.Sides == left[0].Sides:
			return nil, fmt.Errorf("the character has no d%d Hit Dice of that kind", p.Sides)
		case p.Dice > left[at].Dice && len(left) == 1:
			return nil, fmt.Errorf("only %d Hit Dice remain", left[at].Dice)
		case p.Dice > left[at].Dice:
			return nil, fmt.Errorf("only %d d%d Hit Dice remain", left[at].Dice, out[i].Sides)
		}
	}
	return out, nil
}

// RestDice are the Hit Point Dice that a Short Rest's entry spends, or why the
// character can't spend them.
func RestDice(b *Build, entry string) (dice []HitDicePool, reason string) {
	dice, err := b.restHitDice(RestHitDice(entry))
	if err != nil {
		return nil, playerSentence(err).Error()
	}
	return dice, ""
}

// HitDiceResource is the sheet's resource for the character's Hit Point Dice of
// a size.
func HitDiceResource(b *Build, sides int) string {
	if sides == b.HitDieSides() {
		return "hit-dice"
	}
	return fmt.Sprintf("hit-dice-d%d", sides)
}

// HitDiceText names dice of one or more sizes: "2 d10 and 1 d6".
func HitDiceText(pools []HitDicePool) string {
	var out []string
	for _, p := range pools {
		out = append(out, fmt.Sprintf("%d d%d", p.Dice, p.Sides))
	}
	return strings.Join(out, " and ")
}

// entry is how a Short Rest's entry names the dice.
func (p HitDicePool) entry() string {
	if p.Sides == 0 {
		return HitDiceEntry(p.Dice)
	}
	return fmt.Sprintf("hit-dice-d%d-%d", p.Sides, p.Dice)
}

// hitDiceSpent says how many of the chosen dice were rolled: "2 of 3 chosen d8".
func hitDiceSpent(b *Build, spent int, pools []HitDicePool) string {
	if len(pools) > 1 {
		return fmt.Sprintf("%d of the chosen %s", spent, HitDiceText(pools))
	}
	chosen := HitDicePool{Sides: b.HitDieSides()}
	if len(pools) == 1 {
		chosen = pools[0]
	}
	return fmt.Sprintf("%d of %d chosen d%d", spent, chosen.Dice, chosen.Sides)
}
