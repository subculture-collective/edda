package srd521

import "slices"

// Beast statistics in a Wild Shape form (SRD 5.2.1 PDF p. 43; adapted, see
// Attribution). The form's Strength, Dexterity and Constitution scores replace
// the Druid's; its Intelligence, Wisdom and Charisma scores stay. The Druid
// keeps its skill and saving throw proficiencies at its own Proficiency Bonus
// and gains the Beast's. Where the Beast's printed modifier for a proficiency
// is higher than the Druid's own, the Beast's is used instead; the two are
// never added together. Hit Points, Hit Dice, class features and the rest of
// the sheet are not touched.
var beastAbilities = []string{"strength", "dexterity", "constitution"}

// applyBeastStatistics projects the form's ability scores, saving throws,
// skills, Initiative and Passive Perception onto sheet. spell names what gives the
// form: Wild Shape, or Shapechange, which works the same way.
func applyBeastStatistics(sheet *CharacterSheet, m Monster, source, spell string) {
	note := " (" + spell + ")"
	old := map[string]int{}
	for _, name := range abilityNames {
		old[name] = sheet.Abilities[name].Modifier.Value
	}
	for _, name := range beastAbilities {
		a := m.Abilities[abilityKey(name)]
		sheet.Abilities[name] = Ability{a.Score, derived(term(m.Name+" "+name+" modifier"+note, a.Modifier, source))}
	}
	// own keeps every term after the ability modifier (proficiency, expertise
	// and other bonuses) on top of the modifier now in force.
	own := func(v Value, ability string) Value {
		shift := sheet.Abilities[ability].Modifier.Value - old[ability]
		if shift == 0 || len(v.Derivation) == 0 {
			return v
		}
		return derived(append([]Term{term(m.Name+" "+ability+" modifier"+note, sheet.Abilities[ability].Modifier.Value, source)}, slices.Clone(v.Derivation[1:])...)...)
	}
	// higher replaces v by the Beast's printed modifier when that is higher.
	higher := func(v Value, printed int, label string) Value {
		if printed <= v.Value {
			return v
		}
		return derived(term(m.Name+" "+label+note, printed, source))
	}
	for _, name := range abilityNames {
		save := own(sheet.Saves[name], name)
		if a, ok := m.Abilities[abilityKey(name)]; ok && a.Save != a.Modifier {
			save = higher(save, a.Save, name+" saving throw modifier")
		}
		sheet.Saves[name] = save
	}
	perception := sheet.Skills["perception"]
	for skill, ability := range skillAbilities {
		v := own(sheet.Skills[skill], ability)
		if printed, ok := m.Skills[skill]; ok {
			v = higher(v, printed, skill+" modifier")
		}
		sheet.Skills[skill] = v
	}
	if shift := sheet.Skills["perception"].Value - perception.Value; shift != 0 {
		pp := sheet.PassivePerception
		pp.Value = derived(append(slices.Clone(pp.Derivation), term(m.Name+" Wisdom (Perception) modifier change"+note, shift, source))...)
		sheet.PassivePerception = pp
	}
	if shift := sheet.Abilities["dexterity"].Modifier.Value - old["dexterity"]; shift != 0 {
		init := sheet.Defenses["initiative"]
		sheet.Defenses["initiative"] = derived(append(slices.Clone(init.Derivation), term(m.Name+" Dexterity modifier change"+note, shift, source))...)
	}
}

// abilityKey is the short key a stat block uses for an ability name.
func abilityKey(name string) string {
	return map[string]string{"strength": "str", "dexterity": "dex", "constitution": "con", "intelligence": "int", "wisdom": "wis", "charisma": "cha"}[name]
}
