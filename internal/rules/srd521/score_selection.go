package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
)

// ScorePolicy is supplied only by trusted creation setup, never a profile.
// Its zero value retains the existing fixed assignment.
type ScorePolicy struct {
	Random    bool `json:"random,omitempty"`
	Standard  bool `json:"standard"`
	PointCost bool `json:"point_cost"`
}

type scoreSelection struct {
	Policy ScorePolicy  `json:"policy"`
	Record OriginRecord `json:"record"`
}

func (s scoreSelection) allows(method string) bool {
	return method == "random" && s.Policy.Random || method == "standard" && s.Policy.Standard || method == "point-cost" && s.Policy.PointCost
}

func scoreOptions(raw json.RawMessage, b *Build) (*scoreSelection, []CreationChoice, error) {
	var c struct {
		Origin     string          `json:"origin"`
		Background string          `json:"background"`
		Pending    *scoreSelection `json:"pending_scores"`
		Final      json.RawMessage `json:"ability_scores"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &c) != nil || c.Pending == nil {
		return nil, nil, nil
	}
	// The provisional abilities can also be a legal final assignment.
	// Never use matching numeric values as permission to reopen a saved method.
	if len(c.Final) != 0 {
		return nil, nil, errors.New("conflicting starting score records")
	}
	s := c.Pending
	o := s.Record
	a, err := fixedAssignment(b.Class)
	invalid := errors.New("unsupported starting score selection")
	if err != nil || c.Origin != "Human" || strings.ToLower(c.Background) != a.Background || o.Background != a.Background || o.Version != "5.2.1" || len(o.Adjustment) > 0 || len(o.History) > 0 || len(o.Languages) > 0 || o.Alignment != "" || o.Method != "" && !s.allows(o.Method) {
		return nil, nil, invalid
	}
	defaults, err := a.Scores()
	if err != nil || !maps.Equal(defaults, b.Abilities) {
		return nil, nil, invalid
	}
	options, err := o.options()
	if err != nil {
		return nil, nil, invalid
	}
	next, err := o.assignments()
	if err != nil {
		return nil, nil, invalid
	}
	var choices []CreationChoice
	for _, option := range options {
		if option.EntryID == "roll-abilities" && s.Policy.Random && o.Method == "" {
			choices = append(choices, option)
			continue
		}
		n, ok := next[option.EntryID]
		if !ok || !s.allows(n.Method) {
			continue
		}
		if n.Method == "point-cost" && strings.HasPrefix(option.EntryID, "assign-") {
			left := 27
			for _, score := range n.Assigned {
				left -= pointCosts[score-8]
			}
			option.Label += fmt.Sprintf(" (%d points left)", left)
		}
		if len(n.Adjustment) > 0 {
			scores, err := n.FinalScores()
			if err != nil {
				return nil, nil, invalid
			}
			option.Label += fmt.Sprintf(" — final STR %d, DEX %d, CON %d, INT %d, WIS %d, CHA %d", scores["strength"], scores["dexterity"], scores["constitution"], scores["intelligence"], scores["wisdom"], scores["charisma"])
		}
		choices = append(choices, option)
	}
	if len(choices) == 0 {
		return nil, nil, invalid
	}
	return s, choices, nil
}

// AdvanceStartingScores replays only a server-offered step. The final step
// replaces the provisional scores and removes the entitlement in one write.
func AdvanceStartingScores(stats []byte, entry string, dice Dice) ([]byte, int, error) {
	var env map[string]json.RawMessage
	var b Build
	var creation map[string]json.RawMessage
	invalid := errors.New("unavailable starting score choice")
	if json.Unmarshal(stats, &env) != nil || json.Unmarshal(env["srd521"], &b) != nil || json.Unmarshal(env["srd521_creation"], &creation) != nil {
		return nil, 0, invalid
	}
	pending, choices, err := scoreOptions(env["srd521_creation"], &b)
	if err != nil || pending == nil {
		return nil, 0, invalid
	}
	for _, option := range choices {
		if option.EntryID != entry {
			continue
		}
		o := pending.Record
		if entry == "roll-abilities" && dice == nil {
			return nil, 0, invalid
		}
		if err := o.Confirm(entry, dice, false); err != nil {
			return nil, 0, err
		}
		delta := 0
		if len(o.Adjustment) == 0 {
			pending.Record = o
			creation["pending_scores"], err = json.Marshal(pending)
		} else {
			scores, e := o.FinalScores()
			if e != nil {
				return nil, 0, e
			}
			delta = abilityModifier(scores["constitution"]) - abilityModifier(b.Abilities["constitution"])
			var mechanics map[string]json.RawMessage
			if json.Unmarshal(env["srd521"], &mechanics) != nil {
				return nil, 0, invalid
			}
			mechanics["abilities"], err = json.Marshal(scores)
			if err != nil {
				return nil, 0, err
			}
			env["srd521"], err = json.Marshal(mechanics)
			if err != nil {
				return nil, 0, err
			}
			base := map[string]int{}
			for i, name := range abilityNames {
				base[name] = o.Assigned[i]
			}
			a := AbilityRecord{Method: o.Method, Background: o.Background, Base: base, Increases: o.Adjustment}
			creation["ability_scores"], err = json.Marshal(startingScores{Method: a.Method, Base: base, Increases: a.Increases, Source: a.adjustmentSource(), Rolls: o.Rolls})
			delete(creation, "pending_scores")
		}
		if err != nil {
			return nil, 0, err
		}
		env["srd521_creation"], err = json.Marshal(creation)
		if err != nil {
			return nil, 0, err
		}
		saved, err := json.Marshal(env)
		return saved, delta, err
	}
	return nil, 0, invalid
}
