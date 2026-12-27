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

func confirmScript(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	p := plan.Script
	if p == nil || first.Kind != "item" {
		return ErrActionRefresh
	}
	i := slices.IndexFunc(p.Targets, func(t game.ScriptTarget) bool { return t.ID == first.ID })
	if i < 0 {
		return ErrActionRefresh
	}
	t := p.Targets[i]
	var m srd521.ScriptMark
	if plan.Choice == srd521.ScriptDismiss {
		if t.Mark == nil || t.Mark.Caster != pc.ID || !t.Mark.Live(r.TimeBefore) {
			return ErrActionRefresh
		}
		m = *t.Mark
		m.Dismissed = true
	} else {
		if p.Declaration == nil || p.Ink == nil || p.Declaration.Material != t.ID || p.Ink.ID == t.ID {
			return ErrActionRefresh
		}
		m = srd521.ScriptMark{CastID: request.ActionID, Caster: pc.ID, CasterName: pc.Name, ItemName: t.Name, Started: r.TimeAfter, Expires: r.TimeAfter + srd521.ScriptSeconds, Script: *p.Declaration}
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, p.Ink); err != nil {
			return err
		}
	}
	if !m.Valid() {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE items SET properties=jsonb_set(properties,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND quantity=1", t.ID, campaign, srd521.ScriptItemKey, raw); err != nil {
		return err
	}
	if m.Dismissed {
		r.Reason = "Illusory Script: caster dismissed the illusion without a slot or action; original writing remains."
		r.Results = append(r.Results, srd521.CohortResult{Target: t.Name, Outcome: r.Reason})
	} else {
		r.Results = append(r.Results, srd521.CohortResult{Target: t.Name, Outcome: fmt.Sprintf("Your original script is written for ten days: %s. Your designated readers see the original; others see your chosen illusion. Ink is consumed.", m.Script.Original)})
	}
	return nil
}
