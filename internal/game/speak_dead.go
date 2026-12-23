package game

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"slices"
)

// deadRulingLimit is how many corpse rulings one character keeps.
const deadRulingLimit = 50

func ReadDeadRulings(stats []byte) []srd521.DeadRuling {
	var rs []srd521.DeadRuling
	if !readContact(stats, srd521.SpeakDeadRulingsKey, &rs) || len(rs) > deadRulingLimit {
		return nil
	}
	seen := map[uuid.UUID]bool{}
	questions := map[uuid.UUID]bool{}
	for _, r := range rs {
		if r.Validate() != nil || seen[r.CorpseID] {
			return nil
		}
		seen[r.CorpseID] = true
		for _, q := range r.Questions {
			if questions[q.ID] {
				return nil
			}
			questions[q.ID] = true
		}
	}
	return rs
}
func ReadDeadWindows(stats []byte) []srd521.DeadWindow {
	var ws []srd521.DeadWindow
	if !readContact(stats, srd521.SpeakDeadWindowsKey, &ws) || len(ws) > 50 {
		return nil
	}
	for i, w := range ws {
		if !w.Active(w.StartedAt) || slices.ContainsFunc(ws[:i], func(other srd521.DeadWindow) bool { return other.CorpseID == w.CorpseID }) {
			return nil
		}
	}
	return ws
}
func DeadChoices(stats []byte, now int) []srd521.SpellChoice {
	rs, ws := ReadDeadRulings(stats), ReadDeadWindows(stats)
	var out []srd521.SpellChoice
	for _, w := range ws {
		if !w.Active(now) {
			continue
		}
		if !slices.ContainsFunc(out, func(c srd521.SpellChoice) bool { return c.ID == srd521.SpeakDeadDismiss }) {
			out = append(out, srd521.SpellChoice{ID: srd521.SpeakDeadDismiss, Label: "Dismiss a live corpse question session (no action)", Slotless: true})
		}
		if !w.Live(now) {
			continue
		}
		for _, r := range rs {
			if r.CorpseID != w.CorpseID || r.DiedAt != w.DiedAt {
				continue
			}
			for _, q := range r.Questions {
				out = append(out, srd521.SpellChoice{ID: "dead-ask-" + q.ID.String(), Label: fmt.Sprintf("Ask: %s (%d questions remain)", q.Question, srd521.ContactMaxQuestions-w.Asked), Slotless: true})
			}
		}
	}
	return out
}
func projectDeadChoices(stats []byte, now int, sheet *srd521.CharacterSheet) {
	if sheet.Spellcasting == nil {
		return
	}
	for i := range sheet.Spellcasting.Spells {
		if s := &sheet.Spellcasting.Spells[i]; s.ID == srd521.SpeakDeadSpell {
			s.Choices = append(s.Choices, DeadChoices(stats, now)...)
		}
	}
}

type DeadPlan struct {
	Rulings []srd521.DeadRuling
	Windows []srd521.DeadWindow
}

// Actual corpses only: known NPC remains and same-owner dead characters.
func SpeakDeadTargets(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now, rangeFeet int, lock bool) ([]CohortTarget, error) {
	cs, err := readCohortCharacters(ctx, db, campaign, pc, cohortNeeds{rangeFeet: rangeFeet}, lock)
	if err != nil {
		return nil, err
	}
	cs = slices.DeleteFunc(cs, func(t CohortTarget) bool {
		s, e := srd521.DecodeDeathSaves(t.Raw)
		return e != nil || !s.Dead || t.HP != 0
	})
	rs, err := readCohortRemains(ctx, db, campaign, pc, rangeFeet, lock)
	if err != nil {
		return nil, err
	}
	ts := append(cs, rs...)
	ts = slices.DeleteFunc(ts, func(t CohortTarget) bool {
		_, ok := srd521.SpeakDeadDeath(t.Raw, now)
		if !ok {
			return true
		}
		if t.Kind == "remains" {
			var raw map[string]json.RawMessage
			if json.Unmarshal(t.Raw, &raw) != nil {
				return true
			}
			kind, e := srd521.DecodeAnimateRemains(raw[srd521.AnimateRemainsKey])
			return e != nil || kind.Remains != "corpse"
		}
		return false
	})
	return ts, nil
}
func prepareSpeakDead(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	rs, ws := ReadDeadRulings(pc.Stats), ReadDeadWindows(pc.Stats)
	plan.Dead = &DeadPlan{Rulings: rs, Windows: ws}
	plan.Targets = nil
	if plan.Choice == srd521.SpeakDeadDismiss {
		for _, w := range ws {
			if w.Active(now) {
				plan.Targets = append(plan.Targets, CohortTarget{ID: w.CorpseID, Kind: "session", Name: fmt.Sprintf("Live corpse contact begun at campaign second %d", w.StartedAt)})
			}
		}
		if len(plan.Targets) == 0 {
			return "No corpse is answering your questions now.", nil
		}
		return "", nil
	}
	rangeFeet := srd521.SpeakDeadRangeFeet
	if srd521.DeadFollowUp(plan.Choice) {
		rangeFeet = 2147483647
	}
	ts, err := SpeakDeadTargets(ctx, db, campaign, pc, now, rangeFeet, lock)
	if err != nil {
		return "", err
	}
	plan.Targets = nil
	for _, t := range ts {
		d, _ := srd521.SpeakDeadDeath(t.Raw, now)
		i := slices.IndexFunc(rs, func(r srd521.DeadRuling) bool { return r.CorpseID == t.ID && r.DiedAt == d.DiedAt })
		if i < 0 {
			continue
		}
		r := rs[i]
		if t.Kind == "remains" {
			var raw map[string]json.RawMessage
			_ = json.Unmarshal(t.Raw, &raw)
			kind, e := srd521.DecodeAnimateRemains(raw[srd521.AnimateRemainsKey])
			if e != nil || r.UndeadAtDeath == nil || *r.UndeadAtDeath != (kind.Type == "undead") {
				continue
			}
		}
		if srd521.DeadFollowUp(plan.Choice) {
			wi := slices.IndexFunc(ws, func(w srd521.DeadWindow) bool { return w.CorpseID == t.ID && w.DiedAt == d.DiedAt && w.Active(now) })
			if wi < 0 {
				continue
			}
			stamp, e := srd521.ReadDeadTargetStamp(t.Raw)
			if e != nil || stamp == nil || stamp.WindowCastID == nil || *stamp.WindowCastID != ws[wi].CastID {
				continue
			}
			if id, ask := srd521.DeadQuestionChoice(plan.Choice); ask {
				if _, ok := r.Select(id); !ok || !ws[wi].Live(now) {
					continue
				}
			}
		} else if stamp, e := srd521.ReadDeadTargetStamp(t.Raw); e != nil || stamp != nil && stamp.At > now {
			continue
		}
		t.Detail = " (corpse)"
		plan.Targets = append(plan.Targets, t)
	}
	if len(plan.Targets) == 0 {
		return "No corpse is ready to answer you. The GM must rule on one first.", nil
	}
	return "", nil
}
func deadFollowUpTarget(s *StoredAction) bool {
	return s != nil && s.Cohort != nil && s.Cohort.Spell.ID == srd521.SpeakDeadSpell && s.Cohort.Dead != nil && srd521.DeadFollowUp(s.Cohort.Choice)
}
