package srd521

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const ChoosePaladinStyle = "paladin-style-choice"
const paladinStyleSource = prefix + "mechanic/paladin/fighting-style/choose-feat-or-blessed-warrior"
const blessedWarriorStyle = "blessed-warrior"

// playerError is a refusal the preview shows to the player as written.
func playerError(sentence string) error { return errors.New(sentence) }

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

// blessedWarriorCantrip reports a Cleric-list cantrip that has an effect owner
// here: a cohort contract, or Light's own cast.
func blessedWarriorCantrip(id string) bool {
	listed, ok := ClericListSpell(id)
	_, cohort := CohortSpellByID(id)
	return ok && listed.Level == 0 && (cohort || id == LightSpell)
}

// blessedCantripName is a Cleric cantrip's printed name.
func blessedCantripName(id string) string {
	listed, _ := ClericListSpell(id)
	return listed.Name
}

func validateBlessedCantrips(f *FeatureFixture, level int) error {
	held := f.BlessedCantrips
	if len(held) == 0 {
		if f.BlessedCantripReplacedAt != 0 {
			return fmt.Errorf("invalid saved Blessed Warrior cantrips")
		}
		return nil
	}
	if f.PaladinStyle != blessedWarriorStyle || len(held) != 2 || held[0] == held[1] || !blessedWarriorCantrip(held[0]) || !blessedWarriorCantrip(held[1]) || f.BlessedCantripReplacedAt < 2 || f.BlessedCantripReplacedAt > level {
		return fmt.Errorf("invalid saved Blessed Warrior cantrips")
	}
	return nil
}

// ResolvePaladinStyle previews one Fighting Style feature choice without
// writing it:
//
//	paladin-style/<feat or blessed-warrior>
//	paladin-style/blessed-cantrips/<cantrip>/<cantrip>
//	paladin-style/swap-cantrip/<old>/<new>   once for each Paladin level
//
// It returns the feature fixture the choice would save.
func ResolvePaladinStyle(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *FeatureFixture, error) {
	level := PaladinLevel(sheet)
	if b == nil || b.Class != "paladin" || b.Features == nil || !b.Features.Entitled || !IsPaladinFixture(sheet) || level < 2 || level > 20 {
		return nil, nil, playerError("No open isolated Paladin level 2 Fighting Style choice.")
	}
	rest, ok := strings.CutPrefix(entry, "paladin-style/")
	if !ok || rest == "" {
		return nil, nil, playerError("Choose one Fighting Style feat or Blessed Warrior.")
	}
	next := b.Features.clone()
	parts := strings.Split(rest, "/")
	name := "Blessed Warrior"
	source := prefix + "mechanic/paladin/fighting-style/blessed-warrior"
	sources := []string{paladinStyleSource, source}
	var reason string
	switch parts[0] {
	case "blessed-cantrips":
		if next.PaladinStyle != blessedWarriorStyle || len(next.BlessedCantrips) != 0 {
			return nil, nil, playerError("No open Blessed Warrior cantrip choice.")
		}
		if len(parts) != 3 || parts[1] == parts[2] || !blessedWarriorCantrip(parts[1]) || !blessedWarriorCantrip(parts[2]) {
			return nil, nil, playerError("Choose exactly two different Cleric cantrips.")
		}
		next.BlessedCantrips, next.BlessedCantripReplacedAt = []string{parts[1], parts[2]}, level
		reason = "Blessed Warrior: learn " + blessedCantripName(parts[1]) + " and " + blessedCantripName(parts[2]) + " as Paladin spells that use Charisma."
	case "swap-cantrip":
		if len(next.BlessedCantrips) != 2 || len(parts) != 3 {
			return nil, nil, playerError("No Blessed Warrior cantrip to replace.")
		}
		if next.BlessedCantripReplacedAt >= level {
			return nil, nil, playerError("You replace one cantrip only once for each Paladin level.")
		}
		i := slices.Index(next.BlessedCantrips, parts[1])
		if i < 0 || slices.Contains(next.BlessedCantrips, parts[2]) || !blessedWarriorCantrip(parts[2]) {
			return nil, nil, playerError("Replace one known Blessed Warrior cantrip with a different Cleric cantrip.")
		}
		next.BlessedCantrips = slices.Clone(next.BlessedCantrips)
		next.BlessedCantrips[i], next.BlessedCantripReplacedAt = parts[2], level
		reason = "Blessed Warrior: replace " + blessedCantripName(parts[1]) + " with " + blessedCantripName(parts[2]) + "."
	default:
		if next.PaladinStyle != "" || len(parts) != 1 {
			return nil, nil, playerError("No open isolated Paladin level 2 Fighting Style choice.")
		}
		if err := validatePaladinStyle(b.Class, level, parts[0]); err != nil {
			return nil, nil, err
		}
		if feat, ok := fighterStyle(parts[0]); ok {
			name, sources = feat.name, []string{paladinStyleSource, featCatalogue + parts[0]}
		}
		next.PaladinStyle = parts[0]
		reason = "Choose " + name + " for the Paladin Fighting Style feature."
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChoosePaladinStyle, Class: "paladin", ClassLevel: level, Choice: entry, Name: name, SourceIDs: sources, Reason: reason}, &next, nil
}

func projectPaladinStyle(sheet *CharacterSheet, level int, f *FeatureFixture) {
	style := f.PaladinStyle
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
	} else if style == blessedWarriorStyle {
		label := "Blessed Warrior: choose two Cleric cantrips"
		if len(f.BlessedCantrips) == 2 {
			label = "Blessed Warrior: " + blessedCantripName(f.BlessedCantrips[0]) + " and " + blessedCantripName(f.BlessedCantrips[1]) + " (Charisma; replace one with each Paladin level)"
		} else {
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: ChoosePaladinStyle, EntryID: "paladin-style/blessed-cantrips/guidance/sacred-flame", Label: "Blessed Warrior cantrips: Guidance and Sacred Flame (recommended; or name two other Cleric cantrips)"})
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{blessedWarriorStyle, label, prefix + "mechanic/paladin/fighting-style/blessed-warrior", false})
	} else if feat, ok := fighterStyle(style); ok {
		sheet.Capabilities = append(sheet.Capabilities, Capability{featCapabilityID(style), feat.name, featCatalogue + style, true})
	}
}
