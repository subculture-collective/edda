package srd521

import "fmt"

// Storm of Vengeance and Tsunami (SRD 5.2.1 PDF pp. 165 and 171; adapted, see Attribution)
// do something else on each turn of their caster: a cloud rains acid, throws lightning and
// hail and ends as freezing wind, and a wave rolls on and shrinks.
const (
	// StormOfVengeanceSpell is a level 9 Action, range 1 mile, Concentration up to 1
	// minute.
	StormOfVengeanceSpell = "storm-of-vengeance"
	// TsunamiSpell is a level 8 casting of 1 minute, range 1 mile, Concentration up to 6
	// rounds.
	TsunamiSpell = "tsunami"

	// StormSource is the source of the Deafened condition of whoever the thunder deafened.
	StormSource = prefix + "spells/" + StormOfVengeanceSpell

	// NextTurn is what a caster outside a fight chooses to let the spell's next turn come.
	NextTurn = "next-turn"
	// NextTurnSeconds is how long that takes.
	NextTurnSeconds = 6

	// StormBolts is how many creatures or objects the lightning strikes on StormBoltTurn.
	StormBolts    = 6
	StormBoltTurn = 3
	// StormWindTurn is the first turn of the freezing wind, which stays until the spell ends.
	StormWindTurn = 5
	stormLastTurn = 10
	stormRadius   = 300

	// TsunamiHeight is the largest height of the wave, TsunamiShrink what it loses at the
	// end of each turn and TsunamiMoves how far it rolls at the start of one.
	TsunamiHeight    = 300
	TsunamiShrink    = 50
	TsunamiMoves     = 50
	TsunamiThick     = 50
	tsunamiLength    = 300
	tsunamiLaterDice = 5

	// StormBonusDice is what each bolt of a Call Lightning gains when its caster took
	// control of a storm instead of making one.
	StormBonusDice = 1

	mile = 5280
)

// stormSpells are the spells of this file.
var stormSpells = []CohortSpell{
	{ID: StormOfVengeanceSpell, Label: "Storm of Vengeance", Level: 9, Casting: CastingAction, Concentration: 60, RangeFeet: mile, Somatic: true},
	{ID: TsunamiSpell, Label: "Tsunami", Level: 8, Casting: CastingMinute, Concentration: 6 * NextTurnSeconds, RangeFeet: mile, Somatic: true},
}

func init() {
	areaSpells[StormOfVengeanceSpell] = AreaSpell{Shape: "circle", SizeFeet: stormRadius, Ability: "constitution", Damage: []DamageDice{{"thunder", 2, 6}}, Fixed: true}
	areaSpells[TsunamiSpell] = AreaSpell{Shape: "wall", SizeFeet: tsunamiLength, UpTo: true, Ability: "strength", Damage: []DamageDice{{"bludgeoning", 6, 10}}, HalfOnSave: true, Fixed: true}
	// What the storm does to the ground comes later (ZoneRuleAt).
	zoneRules[StormOfVengeanceSpell] = ZoneRule{}
	// Whoever is in the wave swims, which costs as much movement as Difficult Terrain.
	zoneRules[TsunamiSpell] = ZoneRule{Difficult: true, Triggers: []string{ZoneEnters}}
}

// HasTurns reports a spell that does something else on each turn of its caster.
func HasTurns(spell string) bool { return spell == StormOfVengeanceSpell || spell == TsunamiSpell }

// SpellTurn is which turn of the spell it is at now: 1 on the turn it was cast.
func SpellTurn(c *Concentration, now int) int {
	if c == nil {
		return 0
	}
	return 1 + (now-c.StartedAt)/NextTurnSeconds
}

// ZoneRuleAt is a zone spell's rule on a turn of the spell.
func ZoneRuleAt(id string, turn int) (ZoneRule, bool) {
	r, ok := zoneRules[id]
	if id == StormOfVengeanceSpell && turn >= StormWindTurn {
		r.Difficult, r.Obscurement = true, ObscurementHeavy
	}
	return r, ok
}

// StormTurn is what a Storm of Vengeance does on one of its later turns.
type StormTurn struct {
	// Tells is what everyone there sees.
	Tells  string
	Damage DamageDice
	// Bolts says that it strikes only whom the caster chooses, who can halve the damage
	// with a Dexterity saving throw.
	Bolts bool
}

// StormTurnOf is what the storm does on a turn, or false when it does nothing more.
func StormTurnOf(turn int) (StormTurn, bool) {
	switch {
	case turn == 2:
		return StormTurn{Tells: "acidic rain falls", Damage: DamageDice{"acid", 4, 6}}, true
	case turn == StormBoltTurn:
		return StormTurn{Tells: "six bolts of lightning strike from the cloud", Damage: DamageDice{"lightning", 10, 6}, Bolts: true}, true
	case turn == 4:
		return StormTurn{Tells: "hailstones rain down", Damage: DamageDice{"bludgeoning", 2, 6}}, true
	case turn >= StormWindTurn && turn <= stormLastTurn:
		return StormTurn{Tells: "gusts and freezing rain sweep the area", Damage: DamageDice{"cold", 1, 6}}, true
	}
	return StormTurn{}, false
}

// WaveDamage is what the wave deals on one of its later turns. Dice is 0 when it has none.
func WaveDamage(turn int) DamageDice {
	return DamageDice{"bludgeoning", max(0, tsunamiLaterDice-max(0, turn-2)), 10}
}

// WaveHeight is how high a wave that rose height feet still is after a turn.
func WaveHeight(height, turn int) int { return max(0, height-TsunamiShrink*max(0, turn-1)) }

// Thunderstruck is the Deafened condition of a creature that the thunder deafened until
// the storm of cast ends.
func Thunderstruck(cast string, until int) ConditionInstance {
	return ConditionInstance{ID: StormOfVengeanceSpell + ":" + cast, Condition: ConditionDeafened, Source: StormSource, Until: until}
}

// stormChoices are the uses that let the next turn of a spell come.
func stormChoices(id string) []SpellChoice {
	switch id {
	case StormOfVengeanceSpell:
		return []SpellChoice{{NextTurn, "Let 6 seconds pass, to the storm's next turn (outside a fight; no action)", true}}
	case TsunamiSpell:
		return []SpellChoice{{NextTurn, "Let 6 seconds pass while the wave rolls on (outside a fight; no action)", true}}
	}
	if ZoneTurns(id) {
		return []SpellChoice{{NextTurn, "Let 6 seconds pass for whoever is there (outside a fight; no action)", true}}
	}
	return nil
}

// passTurn is the next turn of the spell that the caster concentrates on.
func passTurn(spell CohortSpell, c *Concentration, now int) (int, error) {
	if !HasTurns(spell.ID) && !ZoneTurns(spell.ID) || c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
		return 0, fmt.Errorf("a live %s is required", spell.Label)
	}
	if now+NextTurnSeconds >= c.ExpiresAt {
		return 0, fmt.Errorf("%s has no turn left", spell.Label)
	}
	return now + NextTurnSeconds, nil
}
