package srd521

import (
	"slices"
	"strings"
)

// Ranger Fighting Style (SRD 5.2.1 PDF p. 59; adapted, see Attribution): at
// Ranger level 2 the isolated cohort Ranger takes one Fighting Style feat or
// Druidic Warrior, two Druid cantrips that count as Ranger spells and use
// Wisdom. A Druidic Warrior replaces one of them with each Ranger level.
const (
	ChooseRangerStyle      = "ranger-style-choice"
	druidicWarriorStyle    = "druidic-warrior"
	rangerStyleSource      = prefix + "mechanic/ranger/fighting-style/choose-feat-or-druidic-warrior"
	druidicWarriorSource   = prefix + "mechanic/ranger/fighting-style/druidic-warrior"
	rangerStyleEntryPrefix = "ranger-style/"
)

var rangerFeatStyles = []string{"archery", "defense", "great-weapon-fighting", "two-weapon-fighting"}

func druidicWarriorCantrip(id string) (string, bool) {
	cantrips := DruidicWarriorCantrips()
	i := slices.IndexFunc(cantrips, func(s RangerSpell) bool { return s.ID == id })
	_, cohort := CohortSpellByID(id)
	if i < 0 || !cohort {
		return "", false
	}
	return cantrips[i].Name, true
}

func rangerCantrips(spells []string) []string {
	return slices.DeleteFunc(slices.Clone(spells), func(id string) bool {
		spell, ok := CohortSpellByID(id)
		return !ok || spell.Level != 0
	})
}

func validateRangerStyle(class string, level int, f *SpellCohortFixture) error {
	if f.FightingStyle == "" {
		if f.CantripReplacedAt != 0 {
			return playerError("invalid saved Ranger Fighting Style")
		}
		return nil
	}
	if class != "ranger" || level < 2 {
		return playerError("Fighting Style requires Ranger level 2")
	}
	if f.FightingStyle == druidicWarriorStyle {
		if !f.DruidicWarrior || len(rangerCantrips(f.Spells)) != 2 || f.CantripReplacedAt < 2 || f.CantripReplacedAt > level {
			return playerError("Druidic Warrior has exactly two Druid cantrips")
		}
		return nil
	}
	if !slices.Contains(rangerFeatStyles, f.FightingStyle) || f.DruidicWarrior || f.CantripReplacedAt != 0 {
		return playerError("invalid saved Ranger Fighting Style")
	}
	return nil
}

// ResolveRangerStyle previews one choice without writing it:
//
//	ranger-style/<feat>
//	ranger-style/druidic-warrior/<cantrip>/<cantrip>
//	ranger-style/swap-cantrip/<old>/<new>   once for each Ranger level
//
// It returns the cohort fixture the choice would save.
func ResolveRangerStyle(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *SpellCohortFixture, error) {
	level := RangerCohortLevel(sheet)
	if b == nil || b.Class != "ranger" || b.Casting == nil || b.Casting.SpellCohort == nil || !b.Casting.SpellCohort.Entitled || level < 2 {
		return nil, nil, playerError("No Ranger level 2 Fighting Style choice is open.")
	}
	rest, ok := strings.CutPrefix(entry, rangerStyleEntryPrefix)
	if !ok || rest == "" {
		return nil, nil, playerError("Choose one Fighting Style feat or Druidic Warrior.")
	}
	next := *b.Casting.SpellCohort
	next.Spells = slices.Clone(next.Spells)
	parts := strings.Split(rest, "/")
	name, sources := "Druidic Warrior", []string{rangerStyleSource, druidicWarriorSource}
	open := next.FightingStyle == "" && !next.DruidicWarrior
	var reason string
	switch parts[0] {
	case druidicWarriorStyle:
		if !open {
			return nil, nil, playerError("No Ranger level 2 Fighting Style choice is open.")
		}
		if len(parts) != 3 || parts[1] == parts[2] {
			return nil, nil, playerError("Choose exactly two different Druid cantrips.")
		}
		first, ok1 := druidicWarriorCantrip(parts[1])
		second, ok2 := druidicWarriorCantrip(parts[2])
		if !ok1 || !ok2 {
			return nil, nil, playerError("Choose exactly two different Druid cantrips.")
		}
		next.FightingStyle, next.DruidicWarrior, next.CantripReplacedAt = druidicWarriorStyle, true, level
		next.Spells = append(next.Spells, parts[1], parts[2])
		reason = "Druidic Warrior: learn " + first + " and " + second + " as Ranger spells that use Wisdom."
	case "swap-cantrip":
		if next.FightingStyle != druidicWarriorStyle || len(parts) != 3 {
			return nil, nil, playerError("No Druidic Warrior cantrip to replace.")
		}
		if next.CantripReplacedAt >= level {
			return nil, nil, playerError("You replace one cantrip only once for each Ranger level.")
		}
		i := slices.Index(next.Spells, parts[1])
		old, known := druidicWarriorCantrip(parts[1])
		replacement, ok := druidicWarriorCantrip(parts[2])
		if i < 0 || !known || !ok || slices.Contains(next.Spells, parts[2]) {
			return nil, nil, playerError("Replace one known Druidic Warrior cantrip with a different Druid cantrip.")
		}
		next.Spells[i], next.CantripReplacedAt = parts[2], level
		if parts[1] == ProduceFlameSpell {
			next.Flame = nil
		}
		reason = "Druidic Warrior: replace " + old + " with " + replacement + "."
	default:
		feat, ok := fighterStyle(parts[0])
		if !open || len(parts) != 1 || !ok || !slices.Contains(rangerFeatStyles, parts[0]) {
			return nil, nil, playerError("Choose one Fighting Style feat or Druidic Warrior.")
		}
		next.FightingStyle = parts[0]
		name, sources = feat.name, []string{rangerStyleSource, featCatalogue + parts[0]}
		reason = "Choose " + name + " for the Ranger Fighting Style feature."
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseRangerStyle, Class: "ranger", ClassLevel: level, Choice: entry, Name: name, SourceIDs: sources, Reason: reason}, &next, nil
}

// projectRangerStyle shows the saved style, or offers the open choice.
func projectRangerStyle(sheet *CharacterSheet, level int, f *SpellCohortFixture, replaced bool) {
	if level < 2 || replaced {
		return
	}
	switch f.FightingStyle {
	case "":
		if f.DruidicWarrior {
			return
		}
		for _, id := range rangerFeatStyles {
			feat, _ := fighterStyle(id)
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: ChooseRangerStyle, EntryID: rangerStyleEntryPrefix + id, Label: feat.name})
		}
		sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: ChooseRangerStyle, EntryID: rangerStyleEntryPrefix + druidicWarriorStyle + "/guidance/starry-wisp", Label: "Druidic Warrior: Guidance and Starry Wisp (recommended; or name two other Druid cantrips)"})
	case druidicWarriorStyle:
		sheet.Capabilities = append(sheet.Capabilities, Capability{druidicWarriorStyle, "Druidic Warrior (Wisdom; replace one cantrip with each Ranger level)", druidicWarriorSource, false})
	default:
		feat, _ := fighterStyle(f.FightingStyle)
		sheet.Capabilities = append(sheet.Capabilities, Capability{featCapabilityID(f.FightingStyle), feat.name, featCatalogue + f.FightingStyle, true})
	}
}
