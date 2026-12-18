package engine

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"slices"
)

func confirmMajorImage(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt) error {
	if p.Choice == srd521.MajorImageMove {
		if p.MajorImageMove == nil || req.TargetID != pc.ID || r.SlotLevel != 0 || pc.CurrentLocationID == nil {
			return ErrActionRefresh
		}
		before := p.MajorImageMove.Before
		move := p.MajorImageMove.Move
		if !before.Live(r.After, r.TimeAfter) || *pc.CurrentLocationID != before.Ruling.Scene || !move.ValidFor(before) || !game.ValidateMajorImageMoveObservers(ctx, tx, campaign, pc.UserID, pc.ID, move.Destination) {
			return ErrActionRefresh
		}
		m := before
		if m.Latest == nil {
			m.OriginDigest = m.Digest()
		}
		m.Latest = &req.ActionID
		m.Ruling = move.Destination
		if !m.Live(r.After, r.TimeAfter) {
			return ErrActionRefresh
		}
		if err := saveMajorMark(ctx, tx, campaign, pc.ID, m); err != nil {
			return err
		}
		r.MajorImage = &srd521.MajorImageCastReceipt{Cast: m.Cast, End: m.Start + srd521.MajorImageSeconds, Digest: m.Digest(), Latest: m.Latest, OriginDigest: m.OriginDigest}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Depiction", Outcome: "The existing image moves to the newly authorized point and naturally changes its appearance and sound. Your original concentration and slot remain unchanged."})
		return nil
	}
	if p.MajorImage == nil || p.Choice != "" || r.SlotLevel != 3 || req.TargetID != pc.ID || pc.CurrentLocationID == nil || p.MajorImage.Scene != *pc.CurrentLocationID || !game.ValidateMajorImageObservers(ctx, tx, campaign, pc.UserID, pc.ID, *p.MajorImage) {
		return ErrActionRefresh
	}
	m := srd521.MajorImageMark{Cast: req.ActionID, Caster: pc.ID, Start: r.TimeAfter, DC: srd521.SpellSaveDC(sheet), Ruling: *p.MajorImage}
	if !m.Live(r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	if err := saveMajorMark(ctx, tx, campaign, pc.ID, m); err != nil {
		return err
	}
	r.MajorImage = &srd521.MajorImageCastReceipt{Cast: m.Cast, End: m.Start + srd521.MajorImageSeconds, Digest: m.Digest()}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Depiction", Outcome: "The fixed-point sensory image appears for up to 10 minutes while you concentrate. It creates no physical creature, object, damage, condition or obstacle."})
	return nil
}
func (e *Engine) PreviewMajorImageObservation(ctx context.Context, campaign, actor uuid.UUID) (*game.ActionPreview, error) {
	return e.PreviewMajorObservation(ctx, campaign, actor, srd521.MajorImageObserve)
}
func (e *Engine) PreviewMajorObservation(ctx context.Context, campaign, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: mode}
	if mode == srd521.MajorImageStudy {
		intent.Kind = srd521.AbilityCheck
		intent.EntryID = mode
	} else if mode != srd521.MajorImageObserve && mode != srd521.MajorImageTouch {
		return nil, ErrActionRefresh
	}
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

func saveMajorMark(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, m srd521.MajorImageMark) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, actor, srd521.MajorImageMarkKey, raw)
}
func saveMajorDiscerned(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, m srd521.MajorImageMark, action uuid.UUID, now int) error {
	var saved struct {
		Found []srd521.MajorImageDiscerned `json:"srd521_major_image_discerned"`
	}
	if json.Unmarshal(pc.Stats, &saved) != nil {
		return ErrActionRefresh
	}
	saved.Found = slices.DeleteFunc(saved.Found, func(f srd521.MajorImageDiscerned) bool { return f.End <= now || f.Cast == m.Cast })
	if len(saved.Found) >= 16 {
		return ErrActionRefresh
	}
	saved.Found = append(saved.Found, srd521.MajorImageDiscerned{Cast: m.Cast, Action: action, End: m.Start + srd521.MajorImageSeconds})
	raw, err := json.Marshal(saved.Found)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.MajorImageDiscernedKey, raw)
}
func confirmMajorImageStudy(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.StoredAction, req PreparedAction, dice srd521.Dice) (*srd521.MajorImageStudyReceipt, error) {
	if p.MajorObservation == nil || p.MajorObservation.Touch || req.Intent.Kind != srd521.AbilityCheck || req.Intent.EntryID != srd521.MajorImageStudy || req.TargetID != uuid.Nil || req.Intent.ActorID != pc.ID {
		return nil, ErrActionRefresh
	}
	m, now := p.MajorObservation.Mark, p.MajorObservation.Now
	if !m.PerceivedBy(pc.ID) {
		return nil, ErrActionRefresh
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	guidance, err := game.GuidanceCastID(ctx, tx, campaign, pc.ID, "investigation", now)
	if err != nil {
		return nil, err
	}
	enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaign, pc.ID, "intelligence", now)
	if err != nil {
		return nil, err
	}
	check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: m.DC, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, err
	}
	r := &srd521.MajorImageStudyReceipt{CheckReceipt: check.PlayerReceipt(), Cast: m.Cast, Discerned: check.Success(), OutcomeText: "You have not discerned the depiction."}
	if r.Discerned {
		if err := saveMajorDiscerned(ctx, tx, campaign, pc, m, req.ActionID, now); err != nil {
			return nil, err
		}
		r.OutcomeText = "You discern the illusion. You see through it and its other sensory qualities are faint to you alone."
	}
	return r, nil
}
func confirmMajorImageTouch(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.StoredAction, req PreparedAction) (*srd521.MajorImageTouchReceipt, error) {
	if p.MajorObservation == nil || !p.MajorObservation.Touch || req.Intent.Kind != srd521.MajorImageTouch || req.Intent.ActorID != pc.ID || req.TargetID != uuid.Nil {
		return nil, ErrActionRefresh
	}
	m, now := p.MajorObservation.Mark, p.MajorObservation.Now
	if !m.Touchable(pc.ID) {
		return nil, ErrActionRefresh
	}
	if err := saveMajorDiscerned(ctx, tx, campaign, pc, m, req.ActionID, now); err != nil {
		return nil, err
	}
	return &srd521.MajorImageTouchReceipt{Cast: m.Cast, Discerned: true, OutcomeText: "Your hand passes through the depiction; you see through it and its other sensory qualities are faint to you alone."}, nil
}
