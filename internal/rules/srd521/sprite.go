package srd521

import (
	"maps"
	"slices"
	"strings"
)

const (
	SpriteNeedleSword   = "needle-sword"
	SpriteEnchantingBow = "enchanting-bow"
)

func spriteShape(m Monster) bool {
	if m.ID != prefix+"monsters/sprite" || m.Name != "Sprite" || !slices.Equal(m.SourcePages, []int{329, 329}) ||
		m.Type != "fey" || m.Alignment != "Neutral Good" || !slices.Equal(m.Sizes, []string{"tiny"}) ||
		m.AC != 15 || m.HP != (MonsterHP{Average: 10, Dice: 4, Sides: 4}) || m.Initiative != (MonsterInitiative{4, 14}) ||
		!maps.Equal(m.Speeds, map[string]int{"walk": 10, "fly": 40}) ||
		!maps.Equal(m.Abilities, map[string]MonsterAbility{"str": {3, -4, -4}, "dex": {18, 4, 4}, "con": {10, 0, 0}, "int": {14, 2, 2}, "wis": {13, 1, 1}, "cha": {11, 0, 0}}) ||
		!maps.Equal(m.Skills, map[string]int{"perception": 3, "stealth": 8}) ||
		m.Senses.PassivePerception != 13 || len(m.Senses.Special) != 0 || !slices.Equal(m.Languages, []string{"Common", "Elvish", "Sylvan"}) ||
		m.CR != "1/4" || m.XP != 50 || m.ProficiencyBonus != 2 ||
		len(m.Vulnerabilities)+len(m.Resistances)+len(m.Immunities)+len(m.ConditionImmunities)+len(m.Traits)+len(m.Gear)+len(m.Reactions)+len(m.BonusActions)+len(m.LegendaryActions) != 0 ||
		len(m.Actions) != 4 || m.Actions[2].ID != "heart-sight" || m.Actions[3].ID != "invisibility" {
		return false
	}
	a, b := m.Actions[0], m.Actions[1]
	return a.ID == SpriteNeedleSword && a.Key == "action/melee-attack" && a.Save == nil && a.Attack != nil &&
		*a.Attack == (MonsterAttack{Kind: "melee", Bonus: 6, Reach: 5, Damage: MonsterHP{Average: 6, Dice: 1, Sides: 4, Modifier: 4}, DamageType: "piercing"}) &&
		len(a.Effects) == 1 && a.Effects[0].Key == "effect/piercing-damage" &&
		b.ID == SpriteEnchantingBow && b.Key == "action/ranged-attack" && b.Save == nil && b.Attack != nil &&
		*b.Attack == (MonsterAttack{Kind: "ranged", Bonus: 6, Range: 40, LongRange: 160, Damage: MonsterHP{Average: 1}, DamageType: "piercing"}) &&
		len(b.Effects) == 2 && b.Effects[0].Key == "effect/piercing-damage" && slices.Equal(b.Effects[0].Requires, []string{"damage/fixed"}) &&
		b.Effects[1].Key == "condition/charmed" && strings.Contains(b.Effects[1].Text, "Charmed condition until the start of the sprite’s next turn")
}
