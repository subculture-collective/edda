package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const CommuneNatureSpell = "commune-with-nature"
const CommuneNatureKey = "srd521_commune_nature"
const CommuneNatureProfile = "commune-nature-v1"

var natureCategories = []string{"settlements", "portals", "creature", "plant", "mineral", "beast", "water"}

func naturePrevalence(id string) bool { return id == "plant" || id == "mineral" || id == "beast" }
func NatureChoice(choice string) ([]string, bool) {
	choice, _ = strings.CutPrefix(choice, CohortRitualPrefix)
	picks := strings.Split(choice, ",")
	if len(picks) != 3 {
		return nil, false
	}
	prevalence := 0
	for i, p := range picks {
		if !slices.Contains(natureCategories, p) || slices.Contains(picks[:i], p) {
			return nil, false
		}
		if naturePrevalence(p) {
			prevalence++
		}
	}
	return picks, prevalence <= 1
}
func NatureChoices() []SpellChoice {
	var out []SpellChoice
	for i, a := range natureCategories {
		for j := i + 1; j < len(natureCategories); j++ {
			for k := j + 1; k < len(natureCategories); k++ {
				id := strings.Join([]string{a, natureCategories[j], natureCategories[k]}, ",")
				if _, ok := NatureChoice(id); !ok {
					continue
				}
				label := strings.ReplaceAll(id, ",", ", ")
				out = append(out, SpellChoice{ID: id, Label: label}, SpellChoice{ID: CohortRitualPrefix + id, Label: label + " (Ritual)", Slotless: true})
			}
		}
	}
	return out
}

// NatureFact is a GM-authorized statement. Distances are measured from the caster's
// ruled location, never inferred from descriptions. A nil distance is only valid
// for prevailing kinds; an explicitly empty array represents absence.
type NatureFact struct {
	Text         string `json:"text"`
	Distance     *int   `json:"distance_feet,omitempty"`
	CreatureType string `json:"creature_type,omitempty"`
	CR           *int   `json:"cr,omitempty"`
}
type NatureRuling struct {
	Profile  string                  `json:"profile"`
	Location string                  `json:"location_id"`
	Terrain  string                  `json:"terrain"`
	Facts    map[string][]NatureFact `json:"facts"`
}

func (r NatureRuling) radius() int {
	switch r.Terrain {
	case "outdoors":
		return 15840
	case "natural-underground":
		return 300
	case "constructed":
		return 0
	}
	return -1
}
func (r NatureRuling) Validate(location string) error {
	radius := r.radius()
	if r.Profile != CommuneNatureProfile || location == "" || r.Location != location || radius < 0 || r.Facts == nil || (radius == 0 && len(r.Facts) != 0) {
		return fmt.Errorf("invalid nature ruling")
	}
	for kind, facts := range r.Facts {
		if !slices.Contains(natureCategories, kind) || facts == nil || len(facts) > 20 || ((kind == "creature" || naturePrevalence(kind)) && len(facts) > 1) {
			return fmt.Errorf("invalid nature ruling")
		}
		for _, f := range facts {
			if !DivinationAnswerValid(f.Text) {
				return fmt.Errorf("invalid nature ruling")
			}
			if naturePrevalence(kind) {
				if f.Distance != nil || f.CR != nil || f.CreatureType != "" {
					return fmt.Errorf("invalid nature ruling")
				}
			} else {
				if f.Distance == nil || *f.Distance < 0 || *f.Distance > radius {
					return fmt.Errorf("invalid nature ruling")
				}
				if kind == "creature" {
					if f.CR == nil || *f.CR < 10 || *f.CR > 30 || !slices.Contains([]string{"celestial", "elemental", "fey", "fiend", "undead"}, f.CreatureType) {
						return fmt.Errorf("invalid nature ruling")
					}
				} else if f.CR != nil || f.CreatureType != "" {
					return fmt.Errorf("invalid nature ruling")
				}
			}
		}
	}
	return nil
}
func (r NatureRuling) Answers(location, choice string) ([]string, error) {
	picks, ok := NatureChoice(choice)
	if !ok || r.Validate(location) != nil {
		return nil, fmt.Errorf("invalid nature ruling or choice")
	}
	if r.radius() == 0 {
		return []string{"Nature has been replaced by construction; the spell gives no facts."}, nil
	}
	out := make([]string, 0, 3)
	for _, p := range picks {
		facts, known := r.Facts[p]
		if !known {
			return nil, fmt.Errorf("nature facts are not ruled")
		}
		parts := []string{}
		for _, f := range facts {
			text := f.Text
			if f.Distance != nil {
				text += fmt.Sprintf(" (%d feet away)", *f.Distance)
			}
			parts = append(parts, text)
		}
		if len(parts) == 0 {
			parts = append(parts, "None in the ruled area.")
		}
		out = append(out, p+": "+strings.Join(parts, "; "))
	}
	return out, nil
}
