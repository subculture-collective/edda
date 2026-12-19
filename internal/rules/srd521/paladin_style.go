package srd521

import (
	"fmt"
	"strings"
)

const ChoosePaladinStyle = "paladin-style-choice"
const paladinStyleSource = prefix + "mechanic/paladin/fighting-style/choose-feat-or-blessed-warrior"
const blessedWarriorStyle = "blessed-warrior"

func validatePaladinStyle(class string, level int, style string) error {
	if style == "" {
		return nil
	}
	if class != "paladin" || level < 2 || level > 20 {
		return fmt.Errorf("Fighting Style requires the isolated Paladin’s own level 2")
	}
	if style == blessedWarriorStyle {
		return nil
	}
	if _, ok := fighterStyle(style); !ok {
		return fmt.Errorf("Choose one source-qualified Fighting Style feat or Blessed Warrior.")
	}
	return nil
}

func ResolvePaladinStyle(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, string, error) {
	level := PaladinLevel(sheet)
	if b == nil || b.Class != "paladin" || b.Features == nil || !b.Features.Entitled || !IsPaladinFixture(sheet) || level < 2 || level > 20 || b.Features.PaladinStyle != "" {
		return nil, "", fmt.Errorf("No open isolated Paladin level 2 Fighting Style choice.")
	}
	style, ok := strings.CutPrefix(entry, "paladin-style/")
	if !ok || style == "" {
		return nil, "", fmt.Errorf("Choose one Fighting Style feat or Blessed Warrior.")
	}
	if err := validatePaladinStyle(b.Class, level, style); err != nil {
		return nil, "", err
	}
	name := "Blessed Warrior"
	source := prefix + "mechanic/paladin/fighting-style/blessed-warrior"
	if feat, ok := fighterStyle(style); ok {
		name, source = feat.name, featCatalogue+style
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChoosePaladinStyle, Class: "paladin", ClassLevel: level, Choice: entry, Name: name, SourceIDs: []string{paladinStyleSource, source}, Reason: "Choose " + name + " for the Paladin Fighting Style feature."}, style, nil
}

func projectPaladinStyle(sheet *CharacterSheet, level int, style string) {
	if level < 2 {
		return
	}
	if style == "" {
		for _, id := range []string{"archery", "defense", "great-weapon-fighting", "two-weapon-fighting", blessedWarriorStyle} {
			name := "Blessed Warrior"
			if feat, ok := fighterStyle(id); ok {
				name = feat.name
			}
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: ChoosePaladinStyle, EntryID: "paladin-style/" + id, Label: name})
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{ChoosePaladinStyle, "Choose a Paladin Fighting Style feat or Blessed Warrior", paladinStyleSource, true})
	} else if style == blessedWarriorStyle {
		sheet.Capabilities = append(sheet.Capabilities, Capability{blessedWarriorStyle, "Blessed Warrior chosen (cantrips not granted here)", prefix + "mechanic/paladin/fighting-style/blessed-warrior", false})
	} else if feat, ok := fighterStyle(style); ok {
		sheet.Capabilities = append(sheet.Capabilities, Capability{featCapabilityID(style), feat.name, featCatalogue + style, true})
	}
}
