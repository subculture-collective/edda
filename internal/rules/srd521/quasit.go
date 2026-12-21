package srd521

import (
	"maps"
	"slices"
	"strings"
)

const (
	QuasitRend         = "rend"
	QuasitRendSource   = prefix + "monsters/quasit/rend"
	QuasitRendPoisoned = "quasit-rend-poisoned"
	QuasitRendImmune   = "quasit-rend-immune"
)

// quasitShape pins the separately registered statistics and played Rend
// attack of PDF p. 317. creature_actions.go plays the other actions.
func quasitShape(m Monster) bool {
	if m.ID != prefix+"monsters/quasit" || m.Name != "Quasit" || !slices.Equal(m.SourcePages, []int{317, 317}) ||
		m.Type != "fiend" || m.Alignment != "Chaotic Evil" || !slices.Equal(m.Sizes, []string{"tiny"}) ||
		m.HP != (MonsterHP{Average: 25, Dice: 10, Sides: 4}) || m.AC != 13 || m.Initiative != (MonsterInitiative{3, 13}) ||
		!maps.Equal(m.Speeds, map[string]int{"walk": 40}) ||
		!maps.Equal(m.Abilities, map[string]MonsterAbility{"str": {5, -3, -3}, "dex": {17, 3, 3}, "con": {10, 0, 0}, "int": {7, -2, -2}, "wis": {10, 0, 0}, "cha": {10, 0, 0}}) ||
		!maps.Equal(m.Skills, map[string]int{"stealth": 5}) || !slices.Equal(m.Tags, []string{"Demon"}) ||
		m.Senses.PassivePerception != 10 || !maps.Equal(m.Senses.Special, map[string]int{"darkvision": 120}) ||
		!slices.Equal(m.Languages, []string{"Abyssal", "Common"}) || m.CR != "1" || m.ProficiencyBonus != 2 || m.XP != 200 ||
		!slices.Equal(m.Resistances, []string{"cold", "fire", "lightning"}) || !slices.Equal(m.Immunities, []string{"poison"}) ||
		!slices.Equal(m.ConditionImmunities, []string{"poisoned"}) || len(m.Vulnerabilities)+len(m.Gear)+len(m.Reactions)+len(m.BonusActions)+len(m.LegendaryActions) != 0 ||
		len(m.Traits) != 1 || !MagicResistant(m) || !slices.Equal(m.Traits[0].Requires, []string{"save/advantage-against-magic"}) ||
		len(m.Actions) != 4 || m.Actions[1].ID != "invisibility" || m.Actions[2].ID != "scare" || m.Actions[3].ID != "shape-shift" {
		return false
	}
	a := m.Actions[0]
	return a.ID == QuasitRend && a.Key == "action/melee-attack" && a.Save == nil && a.Attack != nil &&
		*a.Attack == (MonsterAttack{Kind: "melee", Bonus: 5, Reach: 5, Damage: MonsterHP{Average: 5, Dice: 1, Sides: 4, Modifier: 3}, DamageType: "slashing"}) &&
		len(a.Effects) == 2 && a.Effects[0].Key == "effect/slashing-damage" &&
		a.Effects[0].Dice != nil && *a.Effects[0].Dice == a.Attack.Damage && a.Effects[1].Key == "condition/poisoned" &&
		strings.Contains(a.Effects[1].Text, "Poisoned condition until the start of the quasit’s next turn")
}
