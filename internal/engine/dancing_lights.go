package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareDancingLights(ctx context.Context, campaign, owner uuid.UUID, r game.DancingLightsRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.RulingID != uuid.Nil || r.Revision != "" {
		return RulingRefusal{Reason: "Dancing Lights ruling ID is server-owned."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if err := mayRule(ctx, tx, pc, srd521.DancingLightsSpell); err != nil {
		return err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	targets, err := game.DancingLightsFacts(ctx, tx, c, pc, true)
	if err != nil {
		return err
	}
	pose := game.DancingLightsPose(pc, targets, now)
	if c.Status != domain.CampaignStatusActive || c.RulesVersion != domain.RulesVersionSRD521 || pose == "" {
		return RulingRefusal{Reason: "Refresh actual Dancing Lights placement.", Conflict: true}
	}
	r.Targets = slices.Clone(r.Targets)
	for i, declared := range r.Targets {
		if declared.Revision != "" {
			return RulingRefusal{Reason: "Target revisions are server-owned."}
		}
		for _, target := range targets {
			if target.ID == declared.ID {
				r.Targets[i].Revision = target.Space.Revision
				break
			}
		}
	}
	r.RulingID, r.Revision = uuid.New(), game.DancingLightsRevision(pc, pose)
	if _, err := game.MatchDancingLights(r, pc, pose, targets, nil); err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_dancing_lights_ruling}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3", raw, pc.ID, campaign); err != nil {
		return err
	}
	return recordRuling(ctx, tx, campaign, "gm_dancing_lights", map[string]any{"receipt_id": r.RulingID, "fingerprint": r.Fingerprint()}, "GM confirmed known Dancing Lights placement facts.")
}
func confirmDancingLights(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, req PreparedAction, r *srd521.CohortCastReceipt) error {
	p := plan.DancingLights
	if p == nil || pc.CurrentLocationID == nil || p.Ruling.Location != *pc.CurrentLocationID {
		return ErrActionRefresh
	}
	var start, end int
	cast := req.ActionID
	if p.Prior == nil {
		if r.After == nil || r.After.ID != cast.String() || r.After.Spell != srd521.DancingLightsSpell || r.After.ExpiresAt-r.After.StartedAt != srd521.DancingLightsSeconds {
			return ErrActionRefresh
		}
		start, end = r.After.StartedAt, r.After.ExpiresAt
	} else {
		start, end, cast = p.Prior.Start, p.Prior.End, p.Prior.Cast
	}
	m := game.DancingLightsMark{RulingID: p.Ruling.RulingID, Cast: cast, Receipt: req.ActionID, Actor: pc.ID, Location: *pc.CurrentLocationID, Mode: p.Ruling.Mode, Start: start, End: end, Lights: p.Ruling.Lights, Targets: p.Ruling.Targets}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,ARRAY[$3::text],$4::jsonb),'{srd521_dancing_lights_offset}','{\"current\":0,\"min\":0,\"max\":0}'::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.DancingLightsKey, raw); err != nil {
		return err
	}
	r.DancingLights = &srd521.DancingLightsReceipt{Cast: cast, Mode: m.Mode, Points: len(m.Lights), Dim: 10, Expires: end, Digest: m.Digest()}
	if p.Prior == nil {
		r.Results = append(r.Results, srd521.CohortResult{Target: "Known light points", Outcome: "Dancing Lights shed Dim Light 10 feet for up to one minute of Concentration."})
	} else {
		r.Results = append(r.Results, srd521.CohortResult{Target: "Known light points", Outcome: "The Dancing Lights move up to 60 feet and continue shedding Dim Light 10 feet."})
	}
	return nil
}
