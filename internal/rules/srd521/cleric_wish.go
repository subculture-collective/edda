package srd521

import "fmt"

// Greater Divine Intervention (SRD 5.2.1 PDF p. 38; adapted, see Attribution): a level 20
// Cleric can choose Wish when it uses Divine Intervention, which then comes back only after
// 2d4 Long Rests. Its other uses still come back after one.
const (
	GreaterInterventionLevel = 20

	interventionDice  = 2
	interventionSides = 4

	greaterInterventionSource = subclassCatalogue + "feature/cleric/greater-divine-intervention"
)

// InterventionLock is the 2d4 Long Rests that Divine Intervention takes to come back after
// it cast Wish.
type InterventionLock struct {
	Dice  []int `json:"dice"`
	Rests int   `json:"rests"`
}

// Note says the lock, for a receipt.
func (l *InterventionLock) Note() string {
	if l == nil {
		return ""
	}
	return fmt.Sprintf(" Divine Intervention comes back after 2d4 (%d, %d) = %d Long Rests.", l.Dice[0], l.Dice[1], l.Rests)
}

func hasGreaterIntervention(b *Build, level int) bool {
	return isClericCaster(b) && level >= GreaterInterventionLevel
}

// interventionWish is the Wish on the sheet of a Cleric who casts it with Divine
// Intervention. The caster doesn't have the spell otherwise.
func interventionWish() Spell {
	choices := wishChoices(WishSpell)
	for i := range choices {
		choices[i].Slotless = true
	}
	return Spell{GrantedAction: true, Playable: true, ID: WishSpell, Label: "Wish, with Divine Intervention", Components: []string{"verbal"}, ComponentsAvailable: true, SlotLevels: []int{}, SourceID: greaterInterventionSource, Choices: choices, ChoiceRequired: true}
}

// CastsWish says how the caster can cast Wish without an item: with a level 9 spell slot, or
// with Divine Intervention.
func CastsWish(b *Build, level int) (slot, intervention bool) {
	return CohortEntitledAt(b, level, WishSpell), hasGreaterIntervention(b, level)
}

// GreaterInterventionReason says why the caster can't cast Wish with Divine Intervention
// now, or "".
func GreaterInterventionReason(b *Build, level int) string {
	switch {
	case !hasGreaterIntervention(b, level):
		return "Only a level 20 Cleric casts Wish with Divine Intervention."
	case b.Features.DivineInterventionSpent > 0:
		return interventionSpentReason(b.Features)
	}
	return ""
}

// interventionSpentReason says when a spent Divine Intervention comes back.
func interventionSpentReason(f *FeatureFixture) string {
	if f.InterventionRests > 1 {
		return fmt.Sprintf("You cast Wish with Divine Intervention. It comes back after %d more Long Rests.", f.InterventionRests)
	}
	return "You have used Divine Intervention since your last Long Rest."
}

// InterventionCasting is Divine Intervention casting Wish, or a Wish that duplicates the
// spell.
func InterventionCasting(sheet *CharacterSheet, spell CohortSpell) *ItemCasting {
	c := WishCasting(sheet, spell, 0)
	if c.Label, c.Source, c.Intervention = "Divine Intervention", greaterInterventionSource, true; spell.ID == WishSpell {
		c.Level, c.Wish = WishLevel, false
	}
	return c
}

// LockIntervention spends Divine Intervention for the Wish it casts and rolls how long it
// takes to come back. It does nothing for any other casting.
func LockIntervention(b *Build, casting *ItemCasting, dice Dice) (*InterventionLock, error) {
	if casting == nil || !casting.Intervention {
		return nil, nil
	}
	if !isClericCaster(b) || b.Features.DivineInterventionSpent > 0 {
		return nil, fmt.Errorf("Divine Intervention unavailable")
	}
	rolls, rests, err := RollCohortDice(interventionDice, interventionSides, dice)
	if err != nil {
		return nil, err
	}
	b.Features.DivineInterventionSpent, b.Features.InterventionRests = 1, rests
	return &InterventionLock{Dice: rolls, Rests: rests}, nil
}
