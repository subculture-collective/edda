package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"slices"
)

func confirmInstantSummons(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	p := plan.InstantSummons
	if p == nil || p.Gem == nil || p.Gem.ID == first.ID || first.Kind != "item" {
		return ErrActionRefresh
	}
	i := slices.IndexFunc(p.Objects, func(o game.SummonsObjectPlan) bool { return o.ID == first.ID })
	if i < 0 {
		return ErrActionRefresh
	}
	o := p.Objects[i]
	mark := srd521.InstantSummonsMark{CastID: request.ActionID, Caster: pc.ID, Object: first.ID, Sapphire: p.Gem.ID, Name: o.Name, Weight: o.Weight, LongestInches: o.LongestInches, SapphireGP: p.Gem.ValueGP, StartedAt: r.TimeAfter}
	if !mark.Valid() {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(mark)
	if err != nil {
		return err
	}
	marks, err := json.Marshal(append(slices.Clone(o.Marks), mark))
	if err != nil {
		return err
	}
	// Both actual rows are locked by the shared preparation. Bind the distinct
	// physical sapphire once, without consuming it, and its invisible inscription.
	if err = guarded(ctx, tx, "UPDATE items SET properties=jsonb_set(properties,ARRAY[$4::text],$5::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND properties->>'srd521_id'='sapphire' AND NOT properties ? $4", p.Gem.ID, campaign, pc.ID, srd521.InstantSummonsGemKey, raw); err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE items SET properties=jsonb_set(properties,ARRAY[$4::text],$5::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1", first.ID, campaign, pc.ID, srd521.InstantSummonsObjectKey, marks); err != nil {
		return err
	}
	r.InstantSummons = &mark
	r.Results = append(r.Results, srd521.CohortResult{Target: o.Name, Outcome: fmt.Sprintf("An invisible mark is placed on this object (%s, longest dimension %d inches), and its name invisibly inscribed on %s (worth %d GP). The distinct sapphire is retained and cannot be used for another mark. The link has no scheduled expiry; recall remains unavailable; a qualified holder can be disclosed by crushing the marked sapphire.", o.Weight.String(), o.LongestInches, p.GemName, p.Gem.ValueGP)})
	return nil
}
