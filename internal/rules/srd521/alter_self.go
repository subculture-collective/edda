package srd521

import (
	"fmt"
	"strings"
)

const AlterSelfSpell = "alter-self"

const (
	AlterSelfAppearance = "appearance"
	AlterSelfAquatic    = "aquatic"
	AlterSelfClaws      = "claws"
	AlterSelfFangs      = "fangs"
	AlterSelfHorns      = "horns"
	AlterSelfHooves     = "hooves"
)

var alterSelfChoices = []SpellChoice{
	{ID: AlterSelfAppearance, Label: "Change Appearance"},
	{ID: AlterSelfAquatic, Label: "Aquatic Adaptation"},
	{ID: AlterSelfClaws, Label: "Natural Weapons: claws (Slashing)"},
	{ID: AlterSelfFangs, Label: "Natural Weapons: fangs (Piercing)"},
	{ID: AlterSelfHorns, Label: "Natural Weapons: horns (Piercing)"},
	{ID: AlterSelfHooves, Label: "Natural Weapons: hooves (Bludgeoning)"},
}

func AlterSelfChange(choice string) (string, bool) {
	form, ok := strings.CutPrefix(choice, "change-")
	if !ok || !AlterSelfChoice(form) {
		return "", false
	}
	return form, true
}

// AlterSelfLooks reports a choice that changes the caster's appearance.
func AlterSelfLooks(choice string) bool {
	next, changing := AlterSelfChange(choice)
	return choice == AlterSelfAppearance || changing && next == AlterSelfAppearance
}

func AlterSelfSpellChoices() []SpellChoice {
	out := make([]SpellChoice, 0, 2*len(alterSelfChoices))
	out = append(out, alterSelfChoices...)
	for _, form := range alterSelfChoices {
		label := "Switch to " + form.Label
		if form.ID == AlterSelfAppearance {
			label = "Change appearance again"
		}
		out = append(out, SpellChoice{ID: "change-" + form.ID, Label: label + " (Magic action; no slot)", Slotless: true})
	}
	return out
}

func AlterSelfChoice(choice string) bool {
	for _, c := range alterSelfChoices {
		if c.ID == choice {
			return true
		}
	}
	return false
}

func AlterSelfDamageType(choice string) string {
	switch choice {
	case AlterSelfClaws:
		return "slashing"
	case AlterSelfFangs, AlterSelfHorns:
		return "piercing"
	case AlterSelfHooves:
		return "bludgeoning"
	}
	return ""
}

func ResolveAlterSelfUnarmed(sheet *CharacterSheet, armorClass int, facts IncomingAttack, choice string, dice Dice) (*AttackReceipt, error) {
	if sheet == nil || sheet.RulesVersion != "srd-5.2.1" || sheet.Spellcasting == nil || armorClass < 1 || dice == nil || AlterSelfDamageType(choice) == "" {
		return nil, fmt.Errorf("natural weapons from Alter Self need a casting sheet, target and selected growth")
	}
	modifier := sheet.Caster(AlterSelfSpell).Spellcasting.Modifier.Value
	facts.lucky = HasLuck(sheet)
	r, err := resolveAttackRoll(sheet.RulesVersion, "Unarmed Strike", withExhaustion(sheet, Value{Value: modifier + sheet.Proficiency.Value}), modifier, 6, AlterSelfDamageType(choice), armorClass, facts, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = []string{prefix + "d20-tests/attack-rolls", UnarmedSource, SourceID(AlterSelfSpell), prefix + "damage/critical-hits"}
	return r, nil
}

// MyriadFormsCast identifies only new spellcasting, not a live mode change.
func MyriadFormsCast(b *Build, level int, spell CohortSpell, choice string) bool {
	return b != nil && isWarlockCaster(b) && level >= MyriadFormsLevel && hasInvocation(b, FeatureMyriadForms) && spell.ID == AlterSelfSpell && AlterSelfChoice(choice)
}
