package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmMajorImage(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt) error {
	spell := p.Spell.ID
	if p.Choice == srd521.DepictionMoveChoice(spell) {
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
		setDepictionReceipt(r, spell, &srd521.MajorImageCastReceipt{Cast: m.Cast, End: m.End(), UntilDispelled: m.Permanent(), Digest: m.Digest(), Latest: m.Latest, OriginDigest: m.OriginDigest})
		outcome := "The existing image moves to the newly authorized point and naturally changes its appearance. Your original concentration and slot remain unchanged."
		if spell == srd521.MajorImageSpell {
			outcome = "The existing image moves to the newly authorized point and naturally changes its appearance and sound. Your original concentration and slot remain unchanged."
		}
		if m.Permanent() {
			outcome = "This existing image moves to the newly authorized point, changing its appearance and sound. It persists until dispelled. No slot or Concentration changes."
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Depiction", Outcome: outcome})
		return nil
	}
	if p.MajorImage == nil || (p.Choice != "" && p.Choice != srd521.CohortMistyVisions) || !srd521.DepictionInitialSlot(spell, r.SlotLevel) || p.MajorImage.SpellID() != spell || req.TargetID != pc.ID || pc.CurrentLocationID == nil || p.MajorImage.Scene != *pc.CurrentLocationID || !game.ValidateMajorImageObservers(ctx, tx, campaign, pc.UserID, pc.ID, *p.MajorImage) {
		return ErrActionRefresh
	}
	m := srd521.MajorImageMark{Cast: req.ActionID, Caster: pc.ID, Start: r.TimeAfter, DC: srd521.SpellSaveDC(sheet), Ruling: *p.MajorImage}
	if spell == srd521.SilentImageSpell || r.SlotLevel >= 4 {
		m.Slot = r.SlotLevel
		m.Choice = p.Choice
	}
	if !m.Live(r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	if err := saveMajorMark(ctx, tx, campaign, pc.ID, m); err != nil {
		return err
	}
	setDepictionReceipt(r, spell, &srd521.MajorImageCastReceipt{Cast: m.Cast, End: m.End(), UntilDispelled: m.Permanent(), Digest: m.Digest()})
	outcome := "The fixed-point sensory image appears for up to 10 minutes while you concentrate. It creates no physical creature, object, damage, condition or obstacle."
	if spell == srd521.SilentImageSpell {
		outcome = "The visual-only image appears at the chosen point for up to 10 minutes while you concentrate. No sound, smell, temperature, physical obstacle or damage is created."
	}
	if m.Permanent() {
		outcome = "The fixed-point sensory image appears until dispelled, without Concentration. It creates no physical creature, object, damage, condition or obstacle."
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Depiction", Outcome: outcome})
	return nil
}
func (e *Engine) PreviewMajorImageObservation(ctx context.Context, campaign, actor uuid.UUID) (*game.ActionPreview, error) {
	return e.PreviewMajorObservation(ctx, campaign, actor, srd521.MajorImageObserve)
}
func (e *Engine) PreviewMajorObservation(ctx context.Context, campaign, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: mode}
	if _, ok := srd521.ParseSeemingStudy(mode); ok {
		intent.Kind = srd521.AbilityCheck
		intent.EntryID = mode
	} else if prefix, raw, ok := strings.Cut(mode, ":"); ok && (prefix == srd521.SeemingTouch || prefix == srd521.SeemingDismiss) {
		if id, e := uuid.Parse(raw); e != nil || id == uuid.Nil {
			return nil, ErrActionRefresh
		}
		intent.Kind = prefix
		intent.EntryID = raw
	} else if mode == srd521.TerrainStudy || mode == srd521.MajorImageStudy || mode == srd521.SilentImageStudy || mode == srd521.DisguiseStudy {
		intent.Kind = srd521.AbilityCheck
		intent.EntryID = mode
	} else if mode != srd521.TerrainObserve && mode != srd521.TerrainTouch && mode != srd521.MajorImageObserve && mode != srd521.MajorImageTouch && mode != srd521.SilentImageObserve && mode != srd521.SilentImageTouch && mode != srd521.DisguiseObserve && mode != srd521.DisguiseTouch && mode != srd521.SeemingObserve {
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
	if m.Permanent() {
		return guarded(ctx, tx, `UPDATE player_characters
           SET stats=jsonb_set(stats,ARRAY[$3::text], COALESCE(stats->$3::text,'{}'::jsonb) || jsonb_build_object($4::text,$5::jsonb)),updated_at=clock_timestamp()
           WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.MajorImagePermanentKey, m.Cast.String(), raw)
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, actor, srd521.DepictionMarkKey(m.Ruling.SpellID()), raw)
}
func saveMajorDiscerned(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, m srd521.MajorImageMark, action uuid.UUID, now int) error {
	var outer map[string]json.RawMessage
	var found []srd521.MajorImageDiscerned
	key := srd521.DepictionDiscernedKey(m.Ruling.SpellID())
	if json.Unmarshal(pc.Stats, &outer) != nil || (len(outer[key]) > 0 && json.Unmarshal(outer[key], &found) != nil) {
		return ErrActionRefresh
	}
	found = slices.DeleteFunc(found, func(f srd521.MajorImageDiscerned) bool { return f.End > 0 && f.End <= now || f.Cast == m.Cast })
	if len(found) >= 16 {
		return ErrActionRefresh
	}
	found = append(found, srd521.MajorImageDiscerned{Cast: m.Cast, Action: action, End: m.End()})
	raw, err := json.Marshal(found)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, key, raw)
}
func confirmMajorImageStudy(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.StoredAction, req PreparedAction, dice srd521.Dice) (*srd521.MajorImageStudyReceipt, error) {
	if p.MajorObservation == nil || p.MajorObservation.Touch || req.Intent.Kind != srd521.AbilityCheck || req.Intent.EntryID != srd521.DepictionStudyEntry(p.MajorObservation.Mark.Ruling.SpellID()) || req.TargetID != uuid.Nil || req.Intent.ActorID != pc.ID {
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
	check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: pc.ID.String(), Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: m.DC, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, err
	}
	r := &srd521.MajorImageStudyReceipt{CheckReceipt: check.PlayerReceipt(), Cast: m.Cast, Discerned: check.Success(), OutcomeText: "You have not discerned the depiction."}
	if r.Discerned {
		if err := saveMajorDiscerned(ctx, tx, campaign, pc, m, req.ActionID, now); err != nil {
			return nil, err
		}
		r.OutcomeText = "You discern the illusion. You see through it and its other sensory qualities are faint to you alone."
		if m.Ruling.SpellID() == srd521.SilentImageSpell {
			r.OutcomeText = "You discern the visual illusion. You see through it; other observers do not."
		}
	}
	return r, nil
}
func confirmMajorImageTouch(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.StoredAction, req PreparedAction) (*srd521.MajorImageTouchReceipt, error) {
	if p.MajorObservation == nil || !p.MajorObservation.Touch || req.Intent.Kind != srd521.DepictionTouchKind(p.MajorObservation.Mark.Ruling.SpellID()) || req.Intent.ActorID != pc.ID || req.TargetID != uuid.Nil {
		return nil, ErrActionRefresh
	}
	m, now := p.MajorObservation.Mark, p.MajorObservation.Now
	if !m.Touchable(pc.ID) {
		return nil, ErrActionRefresh
	}
	if err := saveMajorDiscerned(ctx, tx, campaign, pc, m, req.ActionID, now); err != nil {
		return nil, err
	}
	outcome := "Your hand passes through the depiction; you see through it and its other sensory qualities are faint to you alone."
	if m.Ruling.SpellID() == srd521.SilentImageSpell {
		outcome = "Your hand passes through the image; you see through it, while other observers do not."
	}
	return &srd521.MajorImageTouchReceipt{Cast: m.Cast, Discerned: true, OutcomeText: outcome}, nil
}

func setDepictionReceipt(r *srd521.CohortCastReceipt, spell string, receipt *srd521.MajorImageCastReceipt) {
	if spell == srd521.SilentImageSpell {
		r.SilentImage = receipt
	} else {
		r.MajorImage = receipt
	}
}
