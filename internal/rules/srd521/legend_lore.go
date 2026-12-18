package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
)

const LegendLoreSpell = "legend-lore"
const LegendLoreKey = "srd521_legend_lore"
const LegendLoreProfile = "legend-lore-v1"
const IvoryStripID = "ivory-strip"
const LegendLoreIncenseGP = 250
const IvoryStripGP = 50
const IvoryStripCount = 4

// LegendLoreSubject is an explicitly GM-ruled name or description supplied
// to the caster, with the caster's already-known context and the GM's
// accurate lore appropriate to that context. Fame is independent of knowledge.
type LegendLoreSubject struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	Kind    string `json:"kind"`
	Prior   string `json:"prior"`
	Famous  *bool  `json:"famous"`
	Summary string `json:"summary"`
}
type LegendLoreRuling struct {
	Profile  string              `json:"profile"`
	Location string              `json:"location_id"`
	Subjects []LegendLoreSubject `json:"subjects"`
}

func LegendLoreChoice(choice string) (string, bool) {
	id, ok := strings.CutPrefix(choice, "subject-")
	parsed, err := uuid.Parse(id)
	return id, ok && err == nil && parsed != uuid.Nil && parsed.String() == id
}
func (r LegendLoreRuling) Validate(location string) error {
	if r.Profile != LegendLoreProfile || location == "" || r.Location != location || len(r.Subjects) < 1 || len(r.Subjects) > 20 {
		return fmt.Errorf("invalid lore ruling")
	}
	ids := map[string]bool{}
	for _, s := range r.Subjects {
		if _, ok := LegendLoreChoice("subject-" + s.ID); !ok || ids[s.ID] || !DivinationAnswerValid(s.Subject) || (s.Prior != "" && !DivinationAnswerValid(s.Prior)) || s.Famous == nil {
			return fmt.Errorf("invalid lore subject")
		}
		ids[s.ID] = true
		switch s.Kind {
		case "person", "place", "object":
		default:
			return fmt.Errorf("invalid lore subject")
		}
		if *s.Famous {
			if !DivinationAnswerValid(s.Summary) {
				return fmt.Errorf("missing authorized lore")
			}
		} else if s.Summary != "" {
			return fmt.Errorf("unfamous subject cannot have a lore result")
		}
	}
	return nil
}
func (r LegendLoreRuling) Choices() []SpellChoice {
	out := make([]SpellChoice, 0, len(r.Subjects))
	for _, s := range r.Subjects {
		out = append(out, SpellChoice{ID: "subject-" + s.ID, Label: s.Subject})
	}
	return out
}
func (r LegendLoreRuling) Select(choice string) (*LegendLoreSubject, bool) {
	id, ok := LegendLoreChoice(choice)
	if !ok {
		return nil, false
	}
	for _, s := range r.Subjects {
		if s.ID == id {
			return &s, true
		}
	}
	return nil, false
}
func (s LegendLoreSubject) Outcome() string {
	if s.Famous != nil && *s.Famous {
		return s.Summary
	}
	return "Sad musical trombone notes sound. The spell fails to provide lore."
}
