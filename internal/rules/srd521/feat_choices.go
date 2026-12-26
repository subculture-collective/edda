package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Multi-part feat choices (SRD 5.2.1 PDF p. 87; adapted, see Attribution).
// Skilled and Magic Initiate need several linked choices that a one-option
// menu can't show, so their entry carries the whole choice as its third part
// and the server validates every part:
//
//	<grant>/skilled/athletics+stealth+thieves-tools
//	<grant>/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,light+spell=bless
//
// The terminal's /choose takes the entry as typed. The web sheet composes it
// from pickers on a class record.

const (
	skilledFeat       = "skilled"
	magicInitiateFeat = "magic-initiate"

	// Feat entry parts for Magic Initiate.
	miList, miAbility, miCantrips, miSpell = "list", "ability", "cantrips", "spell"
)

// SkilledChoices is how many skills or tools one Skilled selection grants, and
// MagicInitiateCantrips how many cantrips one Magic Initiate selection does.
const (
	SkilledChoices        = 3
	MagicInitiateCantrips = 2
)

// MagicInitiateChoice is what one Magic Initiate selection records: its
// spell list, the ability its spells use, two cantrips and one level 1 spell
// from that list. All three spells are always prepared.
type MagicInitiateChoice struct {
	List     string   `json:"list"`
	Ability  string   `json:"ability"`
	Cantrips []string `json:"cantrips"`
	Spell    string   `json:"spell"`
	// Used says the level 1 spell's free cast is spent until a Long Rest;
	// ReplacedAt is the character level at which a spell was last replaced.
	// Both belong to a saved selection and are never part of an entry.
	Used       bool `json:"used,omitempty"`
	ReplacedAt int  `json:"replaced_at,omitempty"`
}

// MagicInitiateAbilities are the abilities a selection may use for its spells.
var MagicInitiateAbilities = []string{"intelligence", "wisdom", "charisma"}

// magicInitiateLists are the lists the feat offers, in menu order.
var magicInitiateLists = []string{"cleric", "druid", "wizard"}

//go:embed testdata/magic_initiate_lists.json
var magicInitiateListsJSON []byte

type initiateSpell struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// magicInitiateSpells maps a list to its cantrips ("0") and level 1 spells
// ("1"), from the pinned spell records.
var magicInitiateSpells = sync.OnceValues(func() (map[string]map[string][]initiateSpell, error) {
	var lists map[string]map[string][]initiateSpell
	if err := json.Unmarshal(magicInitiateListsJSON, &lists); err != nil {
		return nil, fmt.Errorf("decode Magic Initiate lists: %w", err)
	}
	return lists, nil
})

// magicInitiateSpell reports the listed spell id of level on list.
func magicInitiateSpell(list string, level int, id string) (initiateSpell, bool) {
	lists, err := magicInitiateSpells()
	if err != nil {
		return initiateSpell{}, false
	}
	i := slices.IndexFunc(lists[list][fmt.Sprint(level)], func(s initiateSpell) bool { return s.ID == id })
	if i < 0 {
		return initiateSpell{}, false
	}
	return lists[list][fmt.Sprint(level)][i], true
}

// skillOrToolNames are every skill and tool a Skilled selection may name.
var skilledTools = []string{
	"alchemists-supplies", "brewers-supplies", "calligraphers-supplies", "carpenters-tools", "cartographers-tools", "cobblers-tools", "cooks-utensils", "disguise-kit", "forgery-kit", "gaming-set", "glassblowers-tools", "herbalism-kit",
	"jewelers-tools", "leatherworkers-tools", "masons-tools", "musical-instrument", "navigators-tools", "painters-supplies", "poisoners-kit", "potters-tools", "smiths-tools", "thieves-tools", "tinkers-tools", "weavers-tools", "woodcarvers-tools",
}

func isSkilledSkill(name string) bool { _, ok := skillAbilities[name]; return ok }

// parseFeatChoice reads a multi-part feat's third entry part into chosen. It
// checks shape only; featState.validateChoice checks the rules.
func parseFeatChoice(f feat, text string, chosen *SelectedFeat) error {
	switch f.multi {
	case skilledFeat:
		chosen.Proficiencies = strings.Split(text, "+")
	case magicInitiateFeat:
		fields := map[string]string{}
		for _, part := range strings.Split(text, "+") {
			key, value, ok := strings.Cut(part, "=")
			if !ok || value == "" || fields[key] != "" || !slices.Contains([]string{miList, miAbility, miCantrips, miSpell}, key) {
				return fmt.Errorf("invalid Magic Initiate choice")
			}
			fields[key] = value
		}
		if len(fields) != 4 {
			return fmt.Errorf("Magic Initiate needs list, ability, cantrips and spell")
		}
		chosen.Spells = &MagicInitiateChoice{List: fields[miList], Ability: fields[miAbility], Cantrips: strings.Split(fields[miCantrips], ","), Spell: fields[miSpell]}
	default:
		return fmt.Errorf("%s takes no further choice", f.name)
	}
	return nil
}

// formatFeatChoice is the entry's third part for a saved or previewed feat.
func formatFeatChoice(f feat, chosen SelectedFeat) string {
	switch f.multi {
	case skilledFeat:
		return strings.Join(chosen.Proficiencies, "+")
	case magicInitiateFeat:
		if m := chosen.Spells; m != nil {
			return fmt.Sprintf("%s=%s+%s=%s+%s=%s+%s=%s", miList, m.List, miAbility, m.Ability, miCantrips, strings.Join(m.Cantrips, ","), miSpell, m.Spell)
		}
	}
	return ""
}

// choiceTemplate is the entry shape a multi-part feat takes, for the sheet.
// Background fixes the list for a new selection only. Independent grants
// and replacements of spells in previously saved lists retain their rules.
func (fixture *FeatSelectionFixture) fixedInitiateList(grant string) string {
	if grant != "background" {
		return ""
	}
	name, list, _ := strings.Cut(originBackgrounds[fixture.Background].feat, "/")
	if name != magicInitiateFeat {
		return ""
	}
	return list
}

func (fixture *FeatSelectionFixture) choiceTemplate(grant string, f feat) string {
	switch f.multi {
	case skilledFeat:
		return "skill-or-tool+skill-or-tool+skill-or-tool"
	case magicInitiateFeat:
		list := fixture.fixedInitiateList(grant)
		if list == "" {
			list = "cleric|druid|wizard"
		}
		return "list=" + list + "+ability=intelligence|wisdom|charisma+cantrips=ID,ID+spell=ID"
	}
	return ""
}

// validateChoice checks a multi-part feat's choice against the state: the
// proficiencies it may add, or the spell list it may take.
func (s featState) validateChoice(f feat, chosen SelectedFeat) error {
	switch f.multi {
	case skilledFeat:
		if len(chosen.Proficiencies) != SkilledChoices || chosen.Spells != nil || len(chosen.Increases) > 0 {
			return fmt.Errorf("Skilled grants exactly %d skills or tools", SkilledChoices)
		}
		picked := map[string]bool{}
		for _, p := range chosen.Proficiencies {
			if !isSkilledSkill(p) && !slices.Contains(skilledTools, p) {
				return fmt.Errorf("%q is not a skill or tool", p)
			}
			if s.proficient[p] || picked[p] {
				return fmt.Errorf("You are already proficient in %s; a Proficiency Bonus is added once.", proficiencyName(p))
			}
			picked[p] = true
		}
	case magicInitiateFeat:
		m := chosen.Spells
		if m == nil || len(chosen.Proficiencies) > 0 || len(chosen.Increases) > 0 {
			return fmt.Errorf("Magic Initiate needs its list, ability, two cantrips and one level 1 spell")
		}
		if !slices.Contains(magicInitiateLists, m.List) {
			return fmt.Errorf("Magic Initiate takes the Cleric, Druid or Wizard list")
		}
		if !slices.Contains(MagicInitiateAbilities, m.Ability) {
			return fmt.Errorf("Magic Initiate uses Intelligence, Wisdom or Charisma")
		}
		if slices.ContainsFunc(s.taken, func(t SelectedFeat) bool { return t.Spells != nil && t.Spells.List == m.List }) {
			return fmt.Errorf("Magic Initiate needs a different spell list each time")
		}
		if len(m.Cantrips) != MagicInitiateCantrips || m.Cantrips[0] == m.Cantrips[1] {
			return fmt.Errorf("Magic Initiate takes two different cantrips")
		}
		for _, id := range m.Cantrips {
			if _, ok := magicInitiateSpell(m.List, 0, id); !ok {
				return fmt.Errorf("%q is not a %s cantrip", id, m.List)
			}
		}
		if _, ok := magicInitiateSpell(m.List, 1, m.Spell); !ok {
			return fmt.Errorf("%q is not a level 1 %s spell", m.Spell, m.List)
		}
	}
	return nil
}

// MagicInitiateSpellName is the printed name of a listed spell.
func magicInitiateName(list string, level int, id string) string {
	if s, ok := magicInitiateSpell(list, level, id); ok {
		return s.Name
	}
	return id
}

// ComposedFeatEntry reports an entry that names a multi-part feat. Such an
// entry is composed by the player, so no menu lists it.
func ComposedFeatEntry(entry string) bool {
	parts := strings.Split(entry, "/")
	if len(parts) < 2 {
		return false
	}
	f, ok := featByID(parts[1])
	return ok && f.multi != ""
}
