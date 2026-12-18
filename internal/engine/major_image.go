package engine

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmMajorImage(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt) error {
	if p.MajorImage == nil || p.Choice != "" || r.SlotLevel != 3 || req.TargetID != pc.ID || pc.CurrentLocationID == nil || p.MajorImage.Scene != *pc.CurrentLocationID || !game.ValidateMajorImageObservers(ctx, tx, campaign, pc.UserID, pc.ID, *p.MajorImage) {
		return ErrActionRefresh
	}
	m := srd521.MajorImageMark{Cast: req.ActionID, Caster: pc.ID, Start: r.TimeAfter, DC: srd521.SpellSaveDC(sheet), Ruling: *p.MajorImage}
	if !m.Live(r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.MajorImageMarkKey, raw); err != nil {
		return err
	}
	r.MajorImage = &srd521.MajorImageCastReceipt{Cast: m.Cast, End: m.Start + srd521.MajorImageSeconds, Digest: m.Digest()}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Depiction", Outcome: "The fixed-point sensory image appears for up to 10 minutes while you concentrate. It creates no physical creature, object, damage, condition or obstacle."})
	return nil
}
func (e *Engine) PreviewMajorImageObservation(ctx context.Context, campaign, actor uuid.UUID) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: srd521.MajorImageObserve}
	if actor == uuid.Nil {
		p, err := e.previewActorAction(ctx, campaign, intent)
		if err != nil {
			return nil, err
		}
		return p.Preview, nil
	}
	c, p, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, uuid.Nil, false)
	if err != nil {
		return nil, err
	}
	if c.CreatedBy == uuid.Nil || p.UserID != c.CreatedBy {
		return nil, ErrActionRefresh
	}
	a, err := game.PrepareStoredAction(ctx, e.baseDB, c, p, intent, false)
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}
