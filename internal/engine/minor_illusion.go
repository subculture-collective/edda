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

func confirmMinorIllusion(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt) error {
	if p.Illusion == nil || p.Choice != srd521.MinorIllusionSound || r.SlotLevel != 0 || req.TargetID != pc.ID || pc.CurrentLocationID == nil || p.Illusion.Scene != *pc.CurrentLocationID || !game.ValidateIllusionObservers(ctx, tx, campaign, pc.UserID, pc.ID, *p.Illusion) {
		return ErrActionRefresh
	}
	m := srd521.MinorIllusionMark{Cast: req.ActionID, Caster: pc.ID, Start: r.TimeAfter, DC: srd521.SpellSaveDC(sheet), Ruling: *p.Illusion}
	if !m.Live(r.TimeAfter) {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.MinorIllusionMarkKey, raw); err != nil {
		return err
	}
	r.MinorIllusion = &srd521.MinorIllusionCastReceipt{Cast: m.Cast, End: m.Start + srd521.MinorIllusionSeconds, Digest: m.Digest()}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Illusory sound", Outcome: "The ruled sound is created for up to one minute. Any earlier Minor Illusion of yours ends. No image or physical damage."})
	return nil
}
func confirmIllusionStudy(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.StoredAction, req PreparedAction, dice srd521.Dice) (*srd521.MinorIllusionStudyReceipt, error) {
	if p.IllusionStudy == nil || req.TargetID != uuid.Nil || req.Intent.ActorID != pc.ID {
		return nil, ErrActionRefresh
	}
	m := p.IllusionStudy.Mark
	now := p.IllusionStudy.Now
	if !m.Audible(pc.ID, now) {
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
	checked, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: m.DC, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, err
	}
	receipt := &srd521.MinorIllusionStudyReceipt{CheckReceipt: checked.PlayerReceipt(), Cast: m.Cast, Discerned: checked.Success(), OutcomeText: "You have not discerned the sound."}
	if receipt.Discerned {
		var saved struct {
			Faint []srd521.MinorIllusionFaint `json:"srd521_minor_illusion_faint"`
		}
		if json.Unmarshal(pc.Stats, &saved) != nil {
			return nil, ErrActionRefresh
		}
		saved.Faint = slices.DeleteFunc(saved.Faint, func(f srd521.MinorIllusionFaint) bool { return f.End <= now || f.Cast == m.Cast })
		if len(saved.Faint) >= 16 {
			return nil, ErrActionRefresh
		}
		saved.Faint = append(saved.Faint, srd521.MinorIllusionFaint{Action: req.ActionID, Cast: m.Cast, End: m.Start + srd521.MinorIllusionSeconds})
		raw, err := json.Marshal(saved.Faint)
		if err != nil {
			return nil, err
		}
		if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.MinorIllusionFaintKey, raw); err != nil {
			return nil, err
		}
		receipt.OutcomeText = "You discern the illusion. Its sound becomes faint for you alone."
	}
	return receipt, nil
}

// PreviewMinorIllusionStudy uses the explicitly selected owned observer. The
// trusted terminal still checks campaign ownership and the actual Study facts.
func (e *Engine) PreviewMinorIllusionStudy(ctx context.Context, campaign, actor uuid.UUID) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: srd521.AbilityCheck, EntryID: srd521.MinorIllusionStudy}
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
	action, err := game.PrepareStoredAction(ctx, e.baseDB, c, p, intent, false)
	if err != nil {
		return nil, err
	}
	return action.Preview, nil
}
