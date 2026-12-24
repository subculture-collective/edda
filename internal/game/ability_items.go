package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareStudy fills the preview of one session with a manual or tome that
// raises an ability score, and names why it can't be studied now, or "".
func prepareStudy(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, book srd521.AbilityBook, plan *ItemPlan, result *StoredAction) string {
	p := result.Preview
	p.SourceIDs = []string{"srd-5.2.1:content/items/" + book.Family}
	if plan.Quantity != 1 {
		return "Edda can't tell the copies in one stack apart, so it can't keep track of the study."
	}
	study, err := book.Study(sheet, pc.Level, pc.ID.String(), result.Clock)
	if err != nil {
		return err.Error()
	}
	plan.Study = study
	p.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: srd521.BookSessionHours * 60}}
	if !study.Finished() {
		p.Options = []string{fmt.Sprintf("Study the %s for %d hours: %d of the %d hours it takes, which have to fit in 6 days. Your %s rises once they are done.", book.Name, srd521.BookSessionHours, study.Hours, study.HoursNeeded, srd521.AbilityLabel(study.Ability))}
		return ""
	}
	p.Options = []string{fmt.Sprintf("Study the %s for its last %d hours: your %s rises from %d to %d for good, and the book loses its magic for a century.", book.Name, srd521.BookSessionHours, srd521.AbilityLabel(study.Ability), study.ScoreBefore, study.ScoreAfter)}
	stats, err := srd521.WithStudied(pc.Stats, *study.Studied)
	if err != nil {
		return "What this character has studied can't be read."
	}
	p.Options = append(p.Options, maximumNote(pc, stats, result.Clock)...)
	return ""
}

// maximumNote says how the character's Hit Point maximum moves once its stats
// are these, or nothing.
func maximumNote(pc domain.PlayerCharacter, stats []byte, now int) []string {
	_, changed, err := srd521.SettleItemMaximum(stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience, now)
	if err != nil || changed == nil {
		return nil
	}
	note := "Your Hit Point maximum " + changed.Change() + "."
	if changed.HPAfter == pc.HP {
		note += " Your current Hit Points stay the same."
	}
	return []string{note}
}
