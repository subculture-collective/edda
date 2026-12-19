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
)

// mummyShape checks the independent p. 309 statistics and the one played
// Dreadful Glare action. Mummy Lord and earlier variants cannot use it.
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
		len(m.Actions) != 3 || m.Actions[0].ID != "multiattack" || m.Actions[1].ID != "rotting-fist" {
		return false
	}
	g := m.Actions[2]
	return g.ID == "dreadful-glare" && g.Key == "action/saving-throw" && g.Attack == nil &&
		g.Save != nil && *g.Save == (MonsterSave{Ability: "wis", DC: MummyGlareDC}) &&
		g.Target != nil && g.Target.Shape == "creature" && g.Target.Range == MummyGlareRangeFeet &&
		slices.EqualFunc(g.Effects, []string{"save/wis", "target/creature", "condition/frightened", "save/success-immunity"}, func(a MonsterMechanic, b string) bool { return a.Key == b }) &&
		strings.Contains(g.Text, "one creature the mummy can see") &&
		strings.Contains(g.Text, "Frightened condition until the end of the mummy’s next turn") &&
		strings.Contains(g.Text, "immune to this mummy’s Dreadful Glare for 24 hours")
}
