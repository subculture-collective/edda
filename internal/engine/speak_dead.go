package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmSpeakDead(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if plan.Dead == nil {
		return ErrActionRefresh
	}
	ws := slices.DeleteFunc(slices.Clone(plan.Dead.Windows), func(w srd521.DeadWindow) bool { return !w.Active(r.TimeAfter) })
	wi := slices.IndexFunc(ws, func(w srd521.DeadWindow) bool { return w.CorpseID == first.ID })
	r.Dead = &srd521.DeadReceipt{}
	save := func() error {
		if ws == nil {
			ws = []srd521.DeadWindow{}
		}
		raw, err := json.Marshal(ws)
		if err != nil {
			return err
		}
		return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.SpeakDeadWindowsKey, raw)
	}
	if plan.Choice == srd521.SpeakDeadDismiss {
		if request.Intent.SlotLevel != 0 || wi < 0 {
			return ErrActionRefresh
		}
		ws = slices.Delete(ws, wi, wi+1)
		r.Reason = "Speak with Dead: caster dismisses the question session, without an action or slot."
		return save()
	}
	death, ok := srd521.SpeakDeadDeath(first.Raw, r.TimeAfter)
	if !ok {
		return ErrActionRefresh
	}
	i := slices.IndexFunc(plan.Dead.Rulings, func(r srd521.DeadRuling) bool { return r.CorpseID == first.ID && r.DiedAt == death.DiedAt })
	if i < 0 {
		return ErrActionRefresh
	}
	ruled := plan.Dead.Rulings[i]
	if srd521.DeadFollowUp(plan.Choice) {
		if request.Intent.SlotLevel != 0 || wi < 0 || ws[wi].DiedAt != death.DiedAt {
			return ErrActionRefresh
		}
		w := ws[wi]
		stamp, err := srd521.ReadDeadTargetStamp(first.Raw)
		if err != nil || stamp == nil || stamp.WindowCastID == nil || *stamp.WindowCastID != w.CastID {
			return ErrActionRefresh
		}
		id, ask := srd521.DeadQuestionChoice(plan.Choice)
		q, ok := ruled.Select(id)
		if !ask || !ok || !w.Live(r.TimeAfter) {
			return ErrActionRefresh
		}
		w.Asked++
		ws[wi] = w
		r.Dead.Window = &w
		r.Dead.Question = q.Question
		r.Dead.Language = q.Language
		r.Dead.Answer = q.Outcome()
		r.Reason = "Speak with Dead: one question, no action or slot."
		r.Results = append(r.Results, srd521.CohortResult{Target: "Question", Outcome: q.Question}, srd521.CohortResult{Target: "Answer", Outcome: q.Outcome()})
		return save()
	}
	stamp, err := srd521.ReadDeadTargetStamp(first.Raw)
	if err != nil || stamp != nil && stamp.At > r.TimeAfter {
		return ErrActionRefresh
	}
	recent := stamp != nil && stamp.DiedAt == death.DiedAt && r.TimeAfter-stamp.At < srd521.SpeakDeadRepeat
	// The actual corpse owns the ten-day target stamp, independently of the caster.
	nextStamp := srd521.DeadTargetStamp{ActionID: request.ActionID, DiedAt: death.DiedAt, At: r.TimeAfter}
	if stamp != nil && stamp.DiedAt == death.DiedAt {
		nextStamp.WindowCastID = stamp.WindowCastID
	}
	eligible := ruled.Mouth != nil && *ruled.Mouth && ruled.UndeadAtDeath != nil && !*ruled.UndeadAtDeath && !recent
	if eligible {
		nextStamp.WindowCastID = &request.ActionID
	}
	raw, err := json.Marshal(nextStamp)
	if err != nil {
		return err
	}
	switch first.Kind {
	case "remains":
		if err = guarded(ctx, tx, "UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND NOT alive AND properties#>>'{srd521_death,died_at}'=$5", campaign, first.ID, srd521.SpeakDeadTargetKey, raw, fmt.Sprint(death.DiedAt)); err != nil {
			return err
		}
	case "character":
		if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND hp=0 AND stats#>'{srd521_death_saves,dead}'='true'::jsonb AND stats#>>'{srd521_death,died_at}'=$5", campaign, first.ID, srd521.SpeakDeadTargetKey, raw, fmt.Sprint(death.DiedAt)); err != nil {
			return err
		}
	default:
		return ErrActionRefresh
	}
	if !eligible {
		r.Results = append(r.Results, srd521.CohortResult{Target: first.Name, Outcome: "The spell takes no effect."})
		return nil
	}
	w := srd521.DeadWindow{CorpseID: first.ID, CastID: request.ActionID, DiedAt: death.DiedAt, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.SpeakDeadDuration}
	if wi >= 0 {
		ws[wi] = w
	} else {
		ws = append(ws, w)
	}
	r.Dead.Window = &w
	r.Results = append(r.Results, srd521.CohortResult{Target: first.Name, Outcome: "The animating spirit answers up to five questions over ten minutes. No soul returns; the corpse remains dead and cannot learn."})
	for _, q := range ruled.Questions {
		r.Results = append(r.Results, srd521.CohortResult{Target: "Ask", Outcome: "/spell speak-with-dead:dead-ask-" + q.ID.String() + " — " + q.Question})
	}
	return save()
}
