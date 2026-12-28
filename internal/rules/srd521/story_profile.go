package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// StoryLines says who a character is and what it visibly suffers, for the
// storyteller. Its only numbers are passive Perception, which decides what the
// character notices without a roll, and the XP budget of a fight. It returns
// nothing for a record Edda can't read.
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
	class := featureClassLabels[saved.Build.Class]
	if len(sheet.Classes) > 0 {
		class = ClassesText(sheet)
	}
	add("Class", class)
	if background := recordBackground(stats, saved.Build.Class); background != "" {
		add("Background", proficiencyName(background))
	}
	add("Languages", strings.Join(sheet.Languages, ", "))
	if sheet.PassivePerception.Value.Value > 0 {
		add("Passive Perception", strconv.Itoa(sheet.PassivePerception.Value.Value))
	}
	moves := sheet.SpecialSpeeds()
	if sheet.Speed != nil {
		moves = append([]string{fmt.Sprintf("Speed %d feet", sheet.Speed.Value)}, moves...)
	}
	if sheet.Jumps != nil {
		moves = append(moves, sheet.Jumps.Text())
	}
	add("Moves", strings.Join(moves, "; "))
	if budget, err := CalculateEncounterBudget([]EncounterPartyGroup{{Level: level, Count: 1}}, nil); err == nil {
		b := budget.Budgets
		add("Fight budget in XP", fmt.Sprintf("low %d, moderate %d, high %d", b.Low, b.Moderate, b.High))
	}
	if c := sheet.Concentration; c != nil {
		add("Concentrating on", ConcentrationLabel(c.Spell))
	}
	add("Components their spells need, by the names offer_goods and give_item know", componentLine(sheet.Spellcasting))
	conditions, err := DecodeConditions(stats)
	if err != nil {
		return lines
	}
	var suffered []string
	if conditions.Prone {
		suffered = append(suffered, ConditionProne)
	}
	for _, instance := range conditions.Instances {
		if !instance.Quelled && !slices.Contains(suffered, instance.Condition) {
			suffered = append(suffered, instance.Condition)
		}
	}
	for _, condition := range suffered {
		add("Condition", proficiencyName(condition))
	}
	if sheet.Exhaustion > 0 {
		add("Condition", fmt.Sprintf("Exhaustion, level %d", sheet.Exhaustion))
	}
	for _, tells := range sheet.tells {
		add("Magic item", tells)
	}
	for _, c := range sheet.Capabilities {
		if c.ID == PotionOfLongevityID || strings.HasPrefix(c.ID, "potion:") || strings.HasPrefix(c.ID, "worn-power:") {
			add("In effect", c.Label)
		}
	}
	return lines
}

// LevelReady reports whether xp is enough for the level after level.
func LevelReady(level, xp int) bool {
	return level > 0 && level < 20 && xp >= clericLevelXP[level+1]
}
