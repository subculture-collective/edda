package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"io"
)

func readContact(stats []byte, key string, dst any) bool {
	var outer map[string]json.RawMessage
	if json.Unmarshal(stats, &outer) != nil {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(outer[key]))
	d.DisallowUnknownFields()
	return d.Decode(dst) == nil && d.Decode(new(any)) == io.EOF
}
func ReadContactRuling(stats []byte) *srd521.ContactRuling {
	var r srd521.ContactRuling
	if !readContact(stats, srd521.ContactRulingKey, &r) || r.Validate() != nil {
		return nil
	}
	return &r
}
func ReadContactWindow(stats []byte) *srd521.ContactWindow {
	var w srd521.ContactWindow
	if !readContact(stats, srd521.ContactWindowKey, &w) || !w.Valid() {
		return nil
	}
	return &w
}

type ContactPlan struct {
	Ruling   *srd521.ContactRuling
	Window   *srd521.ContactWindow
	Question *srd521.ContactQuestionRuling
	Dismiss  bool
}

func ContactChoices(stats []byte, now int) []srd521.SpellChoice {
	w, r := ReadContactWindow(stats), ReadContactRuling(stats)
	if w == nil || !w.Active(now) {
		return nil
	}
	out := []srd521.SpellChoice{{ID: srd521.ContactDismiss, Label: "Dismiss the contact (no action)", Slotless: true}}
	if r == nil || !w.Live(now) || w.EntityID != r.EntityID {
		return out
	}
	for _, q := range r.Questions {
		out = append(out, srd521.SpellChoice{ID: "ask-" + q.ID.String(), Label: fmt.Sprintf("Ask: %s (%d questions remain)", q.Question, srd521.ContactMaxQuestions-w.Asked), Slotless: true})
	}
	return out
}
func projectContactChoices(stats []byte, now int, sheet *srd521.CharacterSheet) {
	if sheet.Spellcasting == nil {
		return
	}
	for i := range sheet.Spellcasting.Spells {
		if s := &sheet.Spellcasting.Spells[i]; s.ID == srd521.ContactOtherPlaneSpell {
			s.Choices = append(s.Choices, ContactChoices(stats, now)...)
		}
	}
}
func prepareContact(pc domain.PlayerCharacter, plan *CohortPlan, now int) (string, error) {
	if plan.Choice == srd521.ContactDismiss {
		w := ReadContactWindow(pc.Stats)
		if w == nil || !w.Active(now) {
			return "No live Contact Other Plane window remains.", nil
		}
		plan.Contact = &ContactPlan{Window: w, Dismiss: true}
		return "", nil
	}
	ruling := ReadContactRuling(pc.Stats)
	if ruling == nil {
		return "Contact Other Plane needs a GM-authorized other-planar entity.", nil
	}
	plan.Contact = &ContactPlan{Ruling: ruling}
	if plan.Choice == srd521.ContactPatronChoice {
		if !ruling.OwnPatron() {
			return "The GM-authorized contacted entity is not your own patron.", nil
		}
		return "", nil
	}
	if id, question := srd521.ContactQuestion(plan.Choice); question {
		w := ReadContactWindow(pc.Stats)
		if w == nil || !w.Live(now) || w.EntityID != ruling.EntityID {
			return "No live Contact Other Plane question window remains.", nil
		}
		q, ok := ruling.Select(id)
		if !ok {
			return "That question has no authorized answer from the contacted entity.", nil
		}
		plan.Contact.Window = w
		plan.Contact.Question = &q
		return "", nil
	}
	// Standing optional failed-save windows require their own complete resume
	// path for this spell. Do not skip or spend those choices in this fixture.
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return "Contact Other Plane has no caster here.", nil
	}
	held, err := srd521.DecodeHeldInspiration(pc.Stats)
	heroic, heroicErr := srd521.DecodeHeroicInspiration(pc.Stats)
	if err != nil || heroicErr != nil || heroic || len(srd521.FailedSaveOptions(sheet, held, now+contactCastSeconds(plan.Choice), nil)) > 0 {
		return "Contact Other Plane is unavailable with unresolved optional failed-save features.", nil
	}
	return "", nil
}
func contactQuestionTarget(p *StoredAction, actor uuid.UUID) bool {
	return p != nil && p.Cohort != nil && p.Cohort.Spell.ID == srd521.ContactOtherPlaneSpell && p.Cohort.Contact != nil && (p.Cohort.Contact.Question != nil || p.Cohort.Contact.Dismiss) && len(p.Cohort.Targets) == 1 && p.Cohort.Targets[0].ID == actor
}

func contactCastSeconds(choice string) int {
	if srd521.IsRitualChoice(choice) {
		return 660
	}
	return 60
}
