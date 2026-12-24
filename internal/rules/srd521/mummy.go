package srd521

import (
	"maps"
	"slices"
	"strings"
)

const (
	MummyGlareSource          = prefix + "monsters/mummy"
	MummyGlareDC              = 11
	MummyGlareRangeFeet       = 60
	MummyGlareImmunitySeconds = 24 * 60 * 60

	MummyRottingFist = "rotting-fist"
	// RottingFistCursed and RottingFistHeld are what a Rotting Fist that hit
	// did: it placed its curse, or found it already there.
	RottingFistCursed = "rotting-fist-cursed"
	RottingFistHeld   = "rotting-fist-already-cursed"
	// RottingFistDust is a creature it killed.
	RottingFistDust = "rotting-fist-dust"
)

// mummyShape checks the independent p. 309 statistics, Multiattack, Rotting
// Fist and Dreadful Glare. Mummy Lord and earlier variants cannot use it.
func mummyShape(m Monster) bool {
	if m.ID != MummyGlareSource || m.Name != "Mummy" || m.Type != "undead" ||
		!slices.Equal(m.SourcePages, []int{309, 309}) || !slices.Equal(m.Sizes, []string{"medium", "small"}) ||
		m.Alignment != "Lawful Evil" || m.AC != 11 || m.HP != (MonsterHP{Average: 58, Dice: 9, Sides: 8, Modifier: 18}) ||
		m.Initiative != (MonsterInitiative{-1, 9}) || !maps.Equal(m.Speeds, map[string]int{"walk": 20}) ||
		!maps.Equal(m.Abilities, map[string]MonsterAbility{"str": {16, 3, 3}, "dex": {8, -1, -1}, "con": {15, 2, 2}, "int": {6, -2, -2}, "wis": {12, 1, 3}, "cha": {12, 1, 1}}) ||
		m.Senses.PassivePerception != 11 || !maps.Equal(m.Senses.Special, map[string]int{"darkvision": 60}) ||
		!slices.Equal(m.Languages, []string{"Common plus two other languages"}) || m.XP != 700 || m.CR != "3" || m.ProficiencyBonus != 2 ||
		!slices.Equal(m.Vulnerabilities, []string{"fire"}) || len(m.Resistances) != 0 || !slices.Equal(m.Immunities, []string{"necrotic", "poison"}) ||
		!slices.Equal(m.ConditionImmunities, []string{"charmed", "exhaustion", "frightened", "paralyzed", "poisoned"}) ||
		len(m.Traits)+len(m.BonusActions)+len(m.Reactions)+len(m.LegendaryActions) != 0 || m.Legendary != nil ||
		len(m.Actions) != 3 {
		return false
	}
	keys := func(a MonsterAction, want ...string) bool {
		return slices.EqualFunc(a.Effects, want, func(e MonsterMechanic, key string) bool { return e.Key == key })
	}
	multi, fist, g := m.Actions[0], m.Actions[1], m.Actions[2]
	if multi.ID != "multiattack" || multi.Key != "action/multiattack" || !keys(multi, "action/melee-attack", "multiattack/additional-action", "action/saving-throw") ||
		!strings.HasSuffix(multi.Text, "The mummy makes two Rotting Fist attacks and uses Dreadful Glare.") {
		return false
	}
	if fist.ID != MummyRottingFist || fist.Key != "action/melee-attack" || fist.Save != nil || fist.Attack == nil ||
		*fist.Attack != (MonsterAttack{Kind: "melee", Bonus: 5, Reach: 5, Damage: MonsterHP{Average: 8, Dice: 1, Sides: 10, Modifier: 3}, DamageType: "bludgeoning"}) ||
		!keys(fist, "effect/bludgeoning-damage", "effect/necrotic-damage", "requirement/target-creature", "effect/curse", "effect/no-hit-point-recovery",
			"effect/hit-point-maximum-no-reset", "effect/hit-point-maximum-reduction", "effect/die-at-zero-hit-points") ||
		fist.Effects[1].Dice == nil || *fist.Effects[1].Dice != (MonsterHP{Average: 10, Dice: 3, Sides: 6}) ||
		!strings.Contains(fist.Text, "If the target is a creature, it is cursed.") ||
		!strings.HasSuffix(fist.Text, "A creature dies and turns to dust if reduced to 0 Hit Points by this attack.") {
		return false
	}
	return g.ID == "dreadful-glare" && g.Key == "action/saving-throw" && g.Attack == nil &&
		g.Save != nil && *g.Save == (MonsterSave{Ability: "wis", DC: MummyGlareDC}) &&
		g.Target != nil && g.Target.Shape == "creature" && g.Target.Range == MummyGlareRangeFeet &&
		keys(g, "save/wis", "target/creature", "condition/frightened", "save/success-immunity") &&
		strings.Contains(g.Text, "one creature the mummy can see") &&
		strings.Contains(g.Text, "Frightened condition until the end of the mummy’s next turn") &&
		strings.Contains(g.Text, "immune to this mummy’s Dreadful Glare for 24 hours")
}

// TurnsToDust reports a played attack that kills the creature it reduces to 0
// Hit Points and turns it to dust: the Mummy's Rotting Fist.
func (p *FoeStatBlock) TurnsToDust(id string) bool {
	return p != nil && p.Slug == FoeMummy && id == MummyRottingFist
}

// DustDeath is a drop to 0 Hit Points, massive damage included, by an attack
// that turns its target to dust: the character dies outright.
func DustDeath(drop *ZeroHPReceipt) *ZeroHPReceipt {
	r := *drop
	r.Event, r.After = ZeroHPDust, DeathSaves{Dead: true}
	r.SourceIDs = []string{prefix + "damage/dropping-to-0-hit-points", RottingFistSource}
	r.Reason = "Dropped to 0 HP by Rotting Fist: the character dies and turns to dust."
	return &r
}
