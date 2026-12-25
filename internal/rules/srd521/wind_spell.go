package srd521

import "fmt"

// Gust of Wind (SRD 5.2.1 PDF p. 138; adapted, see Attribution) blows a Line of strong wind
// away from its caster for as long as they concentrate.
const (
	// GustOfWindSpell is a level 2 Action, range Self, Concentration up to 1 minute.
	GustOfWindSpell = "gust-of-wind"
	// GustTurn is the Bonus Action that turns the wind of a live Gust of Wind.
	GustTurn = "turn-gust"
	// GustPushFeet is how far the wind pushes a creature that fails its saving throw, and
	// GustFeet how long the Line is.
	GustPushFeet = 15
	GustFeet     = 60
	// GustFlameChance is the percentage of protected flames that the wind puts out.
	GustFlameChance = 50
	// EffectGust is Gust of Wind's push (AreaSpell.Effect).
	EffectGust = "gust"
)

// windSpells are the spells of this file.
var windSpells = []CohortSpell{
	{ID: GustOfWindSpell, Label: "Gust of Wind", Level: 2, Casting: CastingAction, Concentration: 60, Somatic: true, MaterialText: "a legume seed"},
}

func init() {
	areaSpells[GustOfWindSpell] = AreaSpell{Shape: "line", SizeFeet: GustFeet, FromCaster: true, Ability: "strength", Effect: EffectGust}
	zoneRules[GustOfWindSpell] = ZoneRule{Triggers: []string{ZoneTurnEnd}, Headwind: true}
}

// windChoices are the later use of a live Gust of Wind.
func windChoices(id string) []SpellChoice {
	if id != GustOfWindSpell {
		return nil
	}
	return []SpellChoice{{ID: GustTurn, Label: "Turn the wind in another direction (Bonus Action)", Slotless: true}}
}

// BlowOut rolls for each of a number of protected flames whether the wind puts it out. It
// returns the d100 rolls and how many go out.
func BlowOut(flames int, dice Dice) (rolls []int, out int, err error) {
	for range flames {
		v := dice.Intn(100)
		if v < 0 || v >= 100 {
			return nil, 0, fmt.Errorf("invalid d100")
		}
		rolls = append(rolls, v+1)
		if v+1 <= GustFlameChance {
			out++
		}
	}
	return rolls, out, nil
}
