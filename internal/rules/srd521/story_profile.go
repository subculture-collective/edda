package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
)

// StoryLines says who a character is and what it visibly suffers, for the
// storyteller. It holds no number but passive Perception, which decides what
// the character notices without a roll. It returns nothing for a record Edda
// can't read.
func StoryLines(stats []byte, level, hp, maxHP, xp int) []string {
	sheet, err := Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return nil
	}
	var saved struct {
		Build Build `json:"srd521"`
	}
	_ = json.Unmarshal(stats, &saved)
	var lines []string
	add := func(label, value string) {
		if value != "" {
			lines = append(lines, label+": "+value)
		}
	}
	add("Species", sheet.Species)
	add("Class", featureClassLabels[saved.Build.Class])
	if background := recordBackground(stats, saved.Build.Class); background != "" {
		add("Background", proficiencyName(background))
	}
	if sheet.PassivePerception.Value.Value > 0 {
		add("Passive Perception", strconv.Itoa(sheet.PassivePerception.Value.Value))
	}
	if c := sheet.Concentration; c != nil {
		add("Concentrating on", ConcentrationLabel(c.Spell))
	}
	conditions, err := DecodeConditions(stats)
	if err != nil {
		return lines
	}
	var suffered []string
	if conditions.Prone {
		suffered = append(suffered, ConditionProne)
	}
	for _, instance := range conditions.Instances {
		if !slices.Contains(suffered, instance.Condition) {
			suffered = append(suffered, instance.Condition)
		}
	}
	for _, condition := range suffered {
		add("Condition", proficiencyName(condition))
	}
	if sheet.Exhaustion > 0 {
		add("Condition", fmt.Sprintf("Exhaustion, level %d", sheet.Exhaustion))
	}
	return lines
}
