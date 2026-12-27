package engine

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmDisguiseSelf(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt) error {
	if p.DisguiseSelf == nil || (p.Choice != "" && p.Choice != srd521.CohortMaskOfManyFaces) || req.TargetID != pc.ID || pc.CurrentLocationID == nil || p.DisguiseSelf.Scene != *pc.CurrentLocationID || !game.ValidateDisguiseRuling(ctx, tx, campaign, pc.UserID, pc.ID, *p.DisguiseSelf, true) {
		return ErrActionRefresh
	}
	m := srd521.DisguiseMark{Cast: req.ActionID, Caster: pc.ID, Start: r.TimeAfter, DC: srd521.SpellSaveDC(sheet), Slot: r.SlotLevel, Choice: p.Choice, Ruling: *p.DisguiseSelf}
	if !m.Live(r.TimeAfter) {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.DisguiseMarkKey, raw); err != nil {
		return err
	}
	r.DisguiseSelf = &srd521.MajorImageCastReceipt{Cast: m.Cast, End: m.Start + srd521.DisguiseSeconds, Digest: m.Digest()}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Self", Outcome: "Your body and chosen carried gear appear different for one hour. Your actual body, weight, gear and statistics remain unchanged."})
	return nil
}
func saveDisguiseDiscerned(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, m srd521.DisguiseMark, action uuid.UUID, now int) error {
	var outer map[string]json.RawMessage
	var found []srd521.MajorImageDiscerned
	if json.Unmarshal(pc.Stats, &outer) != nil || (len(outer[srd521.DisguiseDiscernedKey]) > 0 && json.Unmarshal(outer[srd521.DisguiseDiscernedKey], &found) != nil) {
		return ErrActionRefresh
	}
	found = slices.DeleteFunc(found, func(f srd521.MajorImageDiscerned) bool { return f.End <= now || f.Cast == m.Cast })
	if len(found) >= 16 {
		return ErrActionRefresh
	}
	found = append(found, srd521.MajorImageDiscerned{Cast: m.Cast, Action: action, End: m.Start + srd521.DisguiseSeconds})
	raw, err := json.Marshal(found)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.DisguiseDiscernedKey, raw)
}
func confirmDisguiseStudy(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.StoredAction, req PreparedAction, dice srd521.Dice) (*srd521.MajorImageStudyReceipt, error) {
	if p.DisguiseObservation == nil || p.DisguiseObservation.Touch || req.Intent.Kind != srd521.AbilityCheck || req.Intent.EntryID != srd521.DisguiseStudy || req.TargetID != uuid.Nil || req.Intent.ActorID != pc.ID {
		return nil, ErrActionRefresh
	}
	m, now := p.DisguiseObservation.Mark, p.DisguiseObservation.Now
	if !slices.Contains(p.DisguiseObservation.Audience.Observers, pc.ID) {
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
	check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: pc.ID.String(), Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: m.DC, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, err
	}
	r := &srd521.MajorImageStudyReceipt{CheckReceipt: check.PlayerReceipt(), Cast: m.Cast, Discerned: check.Success(), OutcomeText: "You have not discerned the disguise."}
	if r.Discerned {
		if err := saveDisguiseDiscerned(ctx, tx, campaign, pc, m, req.ActionID, now); err != nil {
			return nil, err
		}
		r.OutcomeText = "You discern that the appearance is a disguise."
	}
	return r, nil
}
func confirmDisguiseTouch(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.StoredAction, req PreparedAction) (*srd521.MajorImageTouchReceipt, error) {
	if p.DisguiseObservation == nil || !p.DisguiseObservation.Touch || req.Intent.Kind != srd521.DisguiseTouch || req.Intent.ActorID != pc.ID || req.TargetID != uuid.Nil {
		return nil, ErrActionRefresh
	}
	m, now := p.DisguiseObservation.Mark, p.DisguiseObservation.Now
	if !slices.Contains(p.DisguiseObservation.Audience.TouchObservers, pc.ID) {
		return nil, ErrActionRefresh
	}
	if err := saveDisguiseDiscerned(ctx, tx, campaign, pc, m, req.ActionID, now); err != nil {
		return nil, err
	}
	return &srd521.MajorImageTouchReceipt{Cast: m.Cast, Discerned: true, OutcomeText: "Physical inspection contradicts the apparent body or gear; the illusion is not solid."}, nil
}
