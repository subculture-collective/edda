package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetProgrammedDiscoveryAudience(ctx context.Context, campaign, owner, actor uuid.UUID, a srd521.ProgrammedAudience) error {
	if owner == uuid.Nil || actor == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	marks, err := game.ReadProgrammedMarks(pc.Stats)
	if err != nil {
		return ErrRulingNotFound
	}
	m, ok := marks[a.Point]
	if !ok || m.Caster != actor || !a.For(m, now) || !game.VerifiedProgrammedDiscovery(ctx, tx, campaign, m, now) || !game.ValidateProgrammedAudience(ctx, tx, campaign, owner, actor, a) {
		return RulingRefusal{Reason: "No exact live Programmed Illusion performance and current independent witness authority."}
	}
	var outer map[string]json.RawMessage
	aud := map[uuid.UUID]srd521.ProgrammedAudience{}
	if json.Unmarshal(pc.Stats, &outer) != nil || (len(outer[srd521.ProgrammedDiscoveryAudienceKey]) > 0 && json.Unmarshal(outer[srd521.ProgrammedDiscoveryAudienceKey], &aud) != nil) || aud == nil {
		return ErrActionRefresh
	}
	for point, x := range aud {
		mark, exists := marks[point]
		if !exists || mark.Cast != x.Cast {
			delete(aud, point)
		}
	}
	if len(aud) >= 64 {
		if _, exists := aud[a.Point]; !exists {
			return ErrActionRefresh
		}
	}
	aud[a.Point] = a
	return func() error {
		if err := saveProgrammed(ctx, tx, campaign, actor, srd521.ProgrammedDiscoveryAudienceKey, aud); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}()
}
func (e *Engine) PreviewProgrammedDiscovery(ctx context.Context, campaign, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: mode}
	if mode != srd521.ProgrammedObserve {
		prefix, raw, ok := strings.Cut(mode, ":")
		id, err := uuid.Parse(raw)
		if !ok || err != nil || id == uuid.Nil {
			return nil, ErrActionRefresh
		}
		if prefix == srd521.ProgrammedStudy {
			intent.Kind = srd521.AbilityCheck
			intent.EntryID = srd521.ProgrammedStudyEntry(id)
		} else if prefix == srd521.ProgrammedTouch {
			intent.Kind = prefix
			intent.EntryID = id.String()
		} else {
			return nil, ErrActionRefresh
		}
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
func saveProgrammedDiscerned(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, m srd521.ProgrammedMark, action uuid.UUID) error {
	var outer map[string]json.RawMessage
	var known []srd521.ProgrammedDiscerned
	if json.Unmarshal(pc.Stats, &outer) != nil || (len(outer[srd521.ProgrammedDiscernedKey]) > 0 && json.Unmarshal(outer[srd521.ProgrammedDiscernedKey], &known) != nil) {
		return ErrActionRefresh
	}
	known = slices.DeleteFunc(known, func(f srd521.ProgrammedDiscerned) bool {
		return f.Cast == m.Cast && f.Point == m.Declaration.Site.Point
	})
	if len(known) >= 64 {
		return ErrActionRefresh
	}
	known = append(known, srd521.ProgrammedDiscerned{Cast: m.Cast, Point: m.Declaration.Site.Point, Action: action})
	return saveProgrammed(ctx, tx, campaign, pc.ID, srd521.ProgrammedDiscernedKey, known)
}
func confirmProgrammedDiscovery(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.StoredAction, req PreparedAction, dice srd521.Dice) (*srd521.ProgrammedDiscoveryReceipt, error) {
	point, recognized, touch := srd521.ProgrammedInspectionTarget(req.Intent.Kind, req.Intent.EntryID)
	d := p.ProgrammedDiscovery
	if d == nil || !recognized || touch != d.Touch || req.Intent.ActorID != pc.ID || req.TargetID != uuid.Nil {
		return nil, ErrActionRefresh
	}
	m, a, now := d.Mark, d.Audience, d.Now
	w, ok := a.Witness(pc.ID)
	if !ok || point != a.Point || !a.For(m, now) || !game.VerifiedProgrammedDiscovery(ctx, tx, campaign, m, now) || touch && !*w.Reachable || !touch && !*w.Sees {
		return nil, ErrActionRefresh
	}
	r := &srd521.ProgrammedDiscoveryReceipt{Cast: m.Cast, Point: a.Point, OutcomeText: "You have not discerned this performance."}
	if touch {
		r.Discerned = true
		r.OutcomeText = "Your hand passes through the programmed image; it is illusory."
	} else {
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
		check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: pc.ID.String(), Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: m.DiscoveryDC, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		receipt := check.PlayerReceipt()
		r.Check = &receipt
		r.Discerned = check.Success()
		if r.Discerned {
			r.OutcomeText = "You discern this programmed image as an illusion."
		}
	}
	if r.Discerned {
		if err := saveProgrammedDiscerned(ctx, tx, campaign, pc, m, req.ActionID); err != nil {
			return nil, err
		}
	}
	return r, nil
}
