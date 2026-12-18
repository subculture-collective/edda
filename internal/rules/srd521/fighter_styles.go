package srd521

import (
	"fmt"
	"slices"
)

// FighterChoices records an isolated Fighter's selected Fighting Style. A
// replacement is staged while gaining a Fighter level. A Champion gains a
// distinct additional style while gaining level 7. Masteries and NextMastery
// are validated by the Fighter progression.
type FighterChoices struct {
	Style           string   `json:"style,omitempty"`
	Replacement     string   `json:"replacement,omitempty"`
	AdditionalStyle string   `json:"additional_style,omitempty"`
	Champion        bool     `json:"champion,omitempty"`
	Masteries       []string `json:"masteries,omitempty"`
	NextMastery     string   `json:"next_mastery,omitempty"`
}

func cloneFighterChoices(c *FighterChoices) *FighterChoices {
	if c == nil {
		return nil
	}
	clone := *c
	clone.Masteries = slices.Clone(c.Masteries)
	return &clone
}

func fighterStyle(name string) (feat, bool) {
	f, ok := featByID(name)
	return f, ok && f.category == FeatFightingStyle
}

func validateFighterStyle(name string) error {
	if _, ok := fighterStyle(name); !ok {
		return fmt.Errorf("choose one Fighting Style feat")
	}
	return nil
}

// ValidateFighterChoices validates saved Fighter choices. It also accepts a
// replacement or the level-7 additional style while the current sheet still
// shows the level from which that choice is being advanced.
func ValidateFighterChoices(c *FighterChoices, level int, subclass string) error {
	if c == nil || level < 1 || level > 20 {
		return fmt.Errorf("choose a style at a valid Fighter level")
	}
	if err := validateFighterStyle(c.Style); err != nil {
		return err
	}
	if c.Replacement != "" {
		if level == 20 {
			return fmt.Errorf("a level 20 Fighter cannot gain another level to replace a Fighting Style")
		}
		if err := validateFighterStyle(c.Replacement); err != nil {
			return err
		}
		if c.Replacement == c.Style {
			return fmt.Errorf("replacement Fighting Style must differ from the chosen Fighting Style")
		}
	}
	if c.Champion && (level != 2 || subclass != "") {
		return fmt.Errorf("choose Champion only when gaining Fighter level 3")
	}
	champion := subclass == "champion" || level == 2 && c.Champion
	if !champion && c.AdditionalStyle != "" {
		return fmt.Errorf("only a Champion gains an Additional Fighting Style")
	}
	if champion && level >= 7 && c.AdditionalStyle == "" {
		return fmt.Errorf("a level 7 Champion requires an Additional Fighting Style")
	}
	if c.AdditionalStyle != "" {
		if level < 6 {
			return fmt.Errorf("choose an Additional Fighting Style when gaining Champion Fighter level 7")
		}
		if err := validateFighterStyle(c.AdditionalStyle); err != nil {
			return err
		}
		if c.AdditionalStyle == c.Style || c.AdditionalStyle == c.Replacement {
			return fmt.Errorf("choose an Additional Fighting Style distinct from the base style")
		}
	}
	return nil
}

// ValidateFighterStyleAdvance checks choices staged while a Fighter of level
// from gains its next level. Champion may be staged at the level 2 to 3 step.
func ValidateFighterStyleAdvance(c *FighterChoices, from int, subclass string) error {
	if c == nil || from < 1 || from >= 20 {
		return fmt.Errorf("advancing a Fighter requires Fighter choices")
	}
	champion := subclass == "champion" || from == 2 && c.Champion
	if err := ValidateFighterChoices(c, from, subclass); err != nil {
		return err
	}
	if from >= 6 && champion && c.AdditionalStyle == "" {
		return fmt.Errorf("choose an Additional Fighting Style to gain Champion Fighter level 7")
	}
	return nil
}

// ApplyFighterStyleAdvance commits a staged replacement after a successful
// advancement confirmation.
func ApplyFighterStyleAdvance(c *FighterChoices, from int, subclass string) error {
	if err := ValidateFighterStyleAdvance(c, from, subclass); err != nil {
		return err
	}
	if c.Replacement != "" {
		c.Style, c.Replacement = c.Replacement, ""
	}
	return nil
}

// FighterStyles returns the active styles for a projection. Pending choices
// do not change the projection until their advancement is confirmed.
func FighterStyles(c *FighterChoices, level int, subclass string) []string {
	if c == nil || validateFighterStyle(c.Style) != nil {
		return nil
	}
	styles := []string{c.Style}
	if level >= 7 && subclass == "champion" && c.AdditionalStyle != "" {
		if validateFighterStyle(c.AdditionalStyle) != nil || c.AdditionalStyle == c.Style {
			return nil
		}
		styles = append(styles, c.AdditionalStyle)
	}
	return styles
}

// FighterStyleCapabilities uses feat capability IDs so HasFeat recognizes a
// Fighter's active styles for their shared effects, including Defense AC.
func FighterStyleCapabilities(c *FighterChoices, level int, subclass string) []Capability {
	styles := FighterStyles(c, level, subclass)
	capabilities := make([]Capability, 0, len(styles))
	for index, id := range styles {
		f, _ := fighterStyle(id)
		label := "Fighting Style: " + f.name
		if index > 0 {
			label = "Additional Fighting Style: " + f.name
		}
		capabilities = append(capabilities, Capability{ID: featCapabilityID(id), Label: label, SourceID: f.SourceID()})
	}
	return capabilities
}
