package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Lessons of the First Ones (SRD 5.2.1 PDF p. 73; adapted, see Attribution):
// from Warlock level 2 the invocation gives one Origin feat, and each time it
// is taken again it gives a different one. The choice names the feat,
// "lessons-of-the-first-ones:alert", and Skilled names its three
// proficiencies, "lessons-of-the-first-ones:skilled:arcana,history,insight".
// Magic Initiate is refused: this fixture does not cast its spells.
const (
	FeatureLessons = "lessons-of-the-first-ones"

	lessonsSource = prefix + "warlock/invocations/" + FeatureLessons
)

// skilledLesson is the menus' entry for Skilled. It is an outline: the player
// adds the three proficiencies, and without them it is refused.
const skilledLesson = FeatureLessons + ":" + skilledFeat

// skilledLessonOpen reports that a Warlock of level may still take Skilled.
func skilledLessonOpen(b *Build, level int) bool {
	return level >= InvocationMinimumLevel && !lessonHeld(b.Features.Invocations, skilledLesson)
}

// lessonFeat is the feat a lesson names, or "" for another invocation.
func lessonFeat(invocation string) (feat string, proficiencies []string) {
	id, choice, _ := strings.Cut(invocation, ":")
	if id != FeatureLessons {
		return "", nil
	}
	feat, list, ok := strings.Cut(choice, ":")
	if ok {
		proficiencies = strings.Split(list, ",")
	}
	return feat, proficiencies
}

// lessonHeld reports another lesson that already gives the feat of invocation.
func lessonHeld(invocations []string, invocation string) bool {
	feat, _ := lessonFeat(invocation)
	return feat != "" && slices.ContainsFunc(invocations, func(have string) bool {
		held, _ := lessonFeat(have)
		return held == feat
	})
}

// lessonReason names why a Warlock can't hold a lesson, or "".
func lessonReason(b *Build, level int, invocation string) string {
	id, proficiencies := lessonFeat(invocation)
	f, ok := featByID(id)
	switch {
	case level < InvocationMinimumLevel:
		return fmt.Sprintf("Lessons of the First Ones needs Warlock level %d.", InvocationMinimumLevel)
	case !ok || f.category != FeatOrigin:
		return "Lessons of the First Ones gives an Origin feat."
	case f.id == magicInitiateFeat:
		return "Magic Initiate from Lessons of the First Ones is not played yet."
	case f.id != skilledFeat && slices.ContainsFunc(savedFeats(b), func(t SelectedFeat) bool { return t.Feat == f.id }):
		return "You already have " + f.name + ", which can be taken only once."
	case f.id != skilledFeat && proficiencies != nil:
		return f.name + " takes no further choice"
	case f.id != skilledFeat:
		return ""
	}
	state := featState{proficient: map[string]bool{}}
	for _, skill := range b.Skills {
		state.proficient[skill] = true
	}
	if err := state.validateChoice(f, SelectedFeat{Feat: f.id, Proficiencies: proficiencies}); err != nil {
		return err.Error()
	}
	return ""
}

// projectLesson gives a lesson's feat its effect: Alert's Initiative,
// Skilled's proficiencies and, through HasFeat, Savage Attacker's and Alert's
// play.
func projectLesson(sheet *CharacterSheet, invocation string) {
	id, proficiencies := lessonFeat(invocation)
	f, _ := featByID(id)
	name := "Lessons of the First Ones: " + f.name
	if len(proficiencies) > 0 {
		name += " (" + strings.Join(proficiencies, ", ") + ")"
	}
	sheet.Capabilities = append(sheet.Capabilities,
		Capability{invocation, name, lessonsSource, true},
		Capability{featCapabilityID(f.id), f.name, f.SourceID(), true})
	pb := sheet.Proficiency.Value
	if f.id == FeatAlert {
		initiative := sheet.Defenses["initiative"]
		sheet.Defenses["initiative"] = derived(append(initiative.Derivation, Term{Label: "Alert Initiative Proficiency", Value: pb, SourceID: alertSource})...)
	}
	for _, p := range proficiencies {
		if isSkilledSkill(p) {
			skill := sheet.Skills[p]
			sheet.Skills[p] = derived(append(skill.Derivation, Term{Label: "Skilled proficiency", Value: pb, SourceID: skilledSource})...)
		}
	}
	sheet.PassivePerception = ProjectPassivePerception(sheet.Skills["perception"])
}
