package srd521

// Conjure Animals' spectral pack (SRD 5.2.1 PDF p. 117; adapted, see Attribution).
const (
	// ConjureAnimalsSpell is a level 3 Action, range 60 feet, Concentration up to 10
	// minutes. Its Large pack fills a space PackSpace feet across.
	ConjureAnimalsSpell = "conjure-animals"
	PackSpace           = 10
	// PackReach is how near the pack a creature risks its attack, and PackBeside how
	// near it the caster has Advantage on Strength saving throws.
	PackReach  = 10
	PackBeside = 5
	// PackMove moves the live pack up to 30 feet when its caster moves.
	PackMove = "move-pack"

	ConjureAnimalsSource    = prefix + "spells/" + ConjureAnimalsSpell
	ConjureAnimalsAdvantage = "Conjure Animals"
)

func init() {
	areaSpells[ConjureAnimalsSpell] = AreaSpell{Shape: "pack", SizeFeet: PackReach, Ability: "dexterity", Damage: []DamageDice{{"slashing", 3, 10}}, Waits: true}
	zoneRules[ConjureAnimalsSpell] = ZoneRule{Triggers: []string{ZoneEnters, ZoneTurnEnd}, Damage: true}
	areaMoves[ConjureAnimalsSpell] = AreaMove{Choice: PackMove, Label: "Move the pack up to 30 feet after you move (no action)", Does: "move the pack", Catches: true}
}
