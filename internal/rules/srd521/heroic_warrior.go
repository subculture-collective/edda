package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const (
	HeroicWarrior          = "heroic-warrior"
	HeroicWarriorGain      = "gain"
	HeroicWarriorDecline   = "decline"
	HeroicWarriorWindowKey = "srd521_heroic_warrior_window"
	HeroicWarriorSource    = "srd-5.2.1:character/feature/fighter/champion/heroic-warrior"
)

type HeroicWarriorWindow struct {
	Turn        TurnIdentity `json:"turn"`
	HistoryTurn int          `json:"history_turn"`
}

type HeroicWarriorReceipt struct {
	RulesVersion string              `json:"rules_version"`
	Kind         string              `json:"kind"`
	Choice       string              `json:"choice"`
	Window       HeroicWarriorWindow `json:"window"`
	HeldBefore   bool                `json:"held_before"`
	HeldAfter    bool                `json:"held_after"`
	Reason       string              `json:"reason"`
	SourceIDs    []string            `json:"source_ids"`
}

func HasHeroicWarrior(sheet *CharacterSheet) bool {
	return IsCreationChoiceFixture(sheet) && strings.HasPrefix(sheet.Scope, "fighter-") &&
		slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.ID == HeroicWarrior && c.Playable && c.SourceID == HeroicWarriorSource
		})
}

func DecodeHeroicWarriorWindow(stats []byte) (*HeroicWarriorWindow, error) {
	var state struct {
		Window json.RawMessage `json:"srd521_heroic_warrior_window"`
	}
	if err := json.Unmarshal(stats, &state); err != nil {
		return nil, err
	}
	if len(state.Window) == 0 || string(state.Window) == "null" {
		return nil, nil
	}
	var w HeroicWarriorWindow
	d := json.NewDecoder(bytes.NewReader(state.Window))
	d.DisallowUnknownFields()
	if d.Decode(&w) != nil || !w.Turn.Valid() || w.HistoryTurn < 1 {
		return nil, fmt.Errorf("unsupported Heroic Warrior window")
	}
	return &w, nil
}

func ResolveHeroicWarrior(w HeroicWarriorWindow, choice string) *HeroicWarriorReceipt {
	r := &HeroicWarriorReceipt{RulesVersion: "srd-5.2.1", Kind: HeroicWarrior, Choice: choice, Window: w, SourceIDs: []string{HeroicWarriorSource, heroicInspirationSource}}
	switch choice {
	case HeroicWarriorGain:
		r.HeldAfter = GainHeroicInspiration(false, nil).Held
		r.Reason = "Heroic Warrior: you give yourself Heroic Inspiration."
	case HeroicWarriorDecline:
		r.Reason = "You decline Heroic Warrior for this turn."
	default:
		return nil
	}
	return r
}
