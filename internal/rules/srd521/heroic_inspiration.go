package srd521

import (
	"encoding/json"
	"fmt"
)

// Heroic Inspiration (SRD 5.2.1 PDF pp. 47-49 and Rules Glossary p. 183;
// adapted, see Attribution): one durable held flag per character, at most one.
// Immediately after rolling a die it owns and knows, the character may spend it
// to reroll that single die and must keep the new face, even a worse one. This
// file holds the pool, the immediate window and the gain rule. Nothing here
// grants it: Champion and Human Resourceful are separate producers.

const (
	// HeroicInspiration is the action kind that uses or declines the window.
	HeroicInspiration = "heroic-inspiration"
	// HeroicUse rerolls the die; HeroicDecline closes the window unchanged.
	HeroicUse     = "use"
	HeroicDecline = "decline"

	heroicInspirationSource = prefix + "rules-glossary/heroic-inspiration"
)

// The registered die roles. A role without an adapter stays unavailable: a
// weapon attack d20, weapon damage, healing dice, Fighter advancement and feat
// dice each need their own resolver to be qualified first.
const (
	HeroicAbilityCheck = "ability-check-d20"
	HeroicSavingThrow  = "saving-throw-d20"
)

// HeroicAdapter reports a die role that has a qualified immediate adapter.
func HeroicAdapter(role string) bool {
	return role == HeroicAbilityCheck || role == HeroicSavingThrow
}

// DecodeHeroicInspiration reads the held flag from stats.srd521_heroic_inspiration,
// strictly: anything but absence, null or a boolean is an error.
func DecodeHeroicInspiration(stats []byte) (bool, error) {
	var envelope struct {
		Held json.RawMessage `json:"srd521_heroic_inspiration"`
	}
	if len(stats) == 0 {
		return false, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return false, fmt.Errorf("character stats are unreadable")
	}
	switch string(envelope.Held) {
	case "", "null", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, fmt.Errorf("unsupported Heroic Inspiration state")
}

// HeroicWindow is the one immediate chance to use Heroic Inspiration on the
// die a confirmed roll just made. It holds only what the player already saw: no
// DC or outcome. Turn is the history turn of that roll; any later action adds a
// turn, so the window can no longer be used.
type HeroicWindow struct {
	CheckID string       `json:"check_id"`
	Role    string       `json:"role"`
	Turn    int          `json:"turn"`
	Receipt CheckReceipt `json:"receipt"`
}

// DecodeHeroicWindow reads stats.srd521_heroic_window strictly; it returns nil
// when there is none.
func DecodeHeroicWindow(stats []byte) (*HeroicWindow, error) {
	var envelope struct {
		Window json.RawMessage `json:"srd521_heroic_window"`
	}
	if len(stats) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	if len(envelope.Window) == 0 || string(envelope.Window) == "null" {
		return nil, nil
	}
	var w HeroicWindow
	if err := json.Unmarshal(envelope.Window, &w); err != nil || !HeroicAdapter(w.Role) || w.CheckID == "" || w.Turn < 1 || len(w.Receipt.Dice) != 1 {
		return nil, fmt.Errorf("unsupported Heroic Inspiration window")
	}
	return &w, nil
}

// OpenHeroicWindow builds the window for an owned, known ordinary roll of one
// d20. It reports false, and opens nothing, when the character holds no
// Heroic Inspiration or the roll has no single replaceable die: a roll with
// Advantage or Disadvantage, one made without a die, or one whose total a
// feature replaced.
func OpenHeroicWindow(held bool, checkID string, turn int, role string, r CheckReceipt) (*HeroicWindow, bool) {
	if !held || checkID == "" || turn < 1 || !HeroicAdapter(role) || r.Mode != "ordinary" || len(r.Dice) != 1 || r.Dice[0].Sides != 20 || r.AutomaticFailure != "" || r.IndomitableMight != nil {
		return nil, false
	}
	w := HeroicWindow{CheckID: checkID, Role: role, Turn: turn, Receipt: r}
	w.Receipt.Dice = append([]CheckDie(nil), r.Dice...)
	return &w, true
}

// HeroicReceipt records one use or decline. The original die and total stay in
// Original; Final is the roll that now counts.
type HeroicReceipt struct {
	RulesVersion string       `json:"rules_version"`
	Kind         string       `json:"kind"`
	CheckID      string       `json:"check_id"`
	Role         string       `json:"role"`
	Choice       string       `json:"choice"`
	HeldBefore   bool         `json:"held_before"`
	HeldAfter    bool         `json:"held_after"`
	Original     CheckReceipt `json:"original"`
	Final        CheckReceipt `json:"final"`
	// OriginalDie and ReplacementDie are the faces; they are equal and the
	// replacement is 0 when the player declined.
	OriginalDie    int      `json:"original_die"`
	ReplacementDie int      `json:"replacement_die,omitempty"`
	SourceIDs      []string `json:"source_ids"`
}

// ResolveHeroicInspiration uses or declines the window. Using it spends the
// held flag, rolls the one d20 again and keeps the new face. The new total is
// the old one with the die swapped, so a modifier or Bless d4 already added
// stays. Declining rolls nothing and spends nothing.
// lucky says the character has a Halfling's Luck, which rerolls a new 1 unless
// this D20 Test already used it.
func ResolveHeroicInspiration(w HeroicWindow, held, lucky bool, choice string, dice Dice) (*HeroicReceipt, error) {
	if !held || !HeroicAdapter(w.Role) || len(w.Receipt.Dice) != 1 {
		return nil, fmt.Errorf("Heroic Inspiration is not available for this roll")
	}
	r := &HeroicReceipt{RulesVersion: "srd-5.2.1", Kind: HeroicInspiration, CheckID: w.CheckID, Role: w.Role, Choice: choice, HeldBefore: true, HeldAfter: true, Original: w.Receipt, Final: w.Receipt, OriginalDie: w.Receipt.Dice[0].Value, SourceIDs: []string{heroicInspirationSource}}
	r.Final.Dice = append([]CheckDie(nil), w.Receipt.Dice...)
	switch choice {
	case HeroicDecline:
		return r, nil
	case HeroicUse:
	default:
		return nil, fmt.Errorf("choose to use or decline Heroic Inspiration")
	}
	faces, luck, err := rollD20s(1, roller{lucky: lucky && w.Receipt.Luck == nil}, dice)
	if err != nil {
		return nil, err
	}
	if luck != nil {
		r.Final.Luck = luck
	}
	r.HeldAfter, r.ReplacementDie = false, faces[0]
	r.Final.Dice[0].Value = r.ReplacementDie
	r.Final.Total = w.Receipt.Total - r.OriginalDie + r.ReplacementDie
	return r, nil
}

// HeroicGain is what a new gain of Heroic Inspiration did.
type HeroicGain struct {
	// Held is the receiving character's flag after the gain.
	Held bool `json:"held"`
	// Transferred reports the gain went to another character who lacked it.
	Transferred bool `json:"transferred,omitempty"`
	// Lost reports the new gain was lost: the character already held one and no
	// eligible character received it.
	Lost bool `json:"lost,omitempty"`
}

// GainHeroicInspiration applies one new gain. A character who lacks it holds
// it. One who already holds it loses the new gain unless it is explicitly given
// to another owned character who lacks it. The held one is never moved, and
// nothing stockpiles. recipientHeld is nil when no transfer is named.
func GainHeroicInspiration(held bool, recipientHeld *bool) HeroicGain {
	switch {
	case !held:
		return HeroicGain{Held: true}
	case recipientHeld != nil && !*recipientHeld:
		return HeroicGain{Held: true, Transferred: true}
	}
	return HeroicGain{Held: true, Lost: true}
}
