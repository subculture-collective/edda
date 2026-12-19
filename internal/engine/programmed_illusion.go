package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func programmedActor(ctx context.Context, tx pgx.Tx, campaign, owner, actor uuid.UUID) (domain.PlayerCharacter, error) {
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return pc, ErrRulingNotFound
	}
	if err != nil {
		return pc, err
	}
	if pc.CurrentLocationID == nil || pc.Status != "active" {
		return pc, ErrRulingNotFound
	}
	var saved struct {
		Build srd521.Build `json:"srd521"`
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &saved) != nil ||
		!srd521.CohortEntitledAt(&saved.Build, srd521.CasterClassLevel(sheet), srd521.ProgrammedIllusionSpell) {
		return pc, ErrRulingNotFound
	}
	return pc, nil
}

func saveProgrammed(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, key string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, key, raw)
}

func (e *Engine) SetProgrammedIllusionDeclaration(ctx context.Context, campaign, owner, actor uuid.UUID, d srd521.ProgrammedDeclaration) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	pc, err := programmedActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return err
	}
	if !d.Valid() {
		return RulingRefusal{Reason: "Invalid Programmed Illusion declaration."}
	}
	if d.Site.Scene != *pc.CurrentLocationID {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if err := saveProgrammed(ctx, tx, campaign, actor, srd521.ProgrammedIllusionDraftKey, game.ProgrammedDraft{Declaration: d, At: now}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *Engine) SetProgrammedIllusionObservation(ctx context.Context, campaign, owner, actor uuid.UUID, o srd521.ProgrammedObservation) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	pc, err := programmedActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return err
	}
	if !o.Valid() {
		return RulingRefusal{Reason: "Invalid Programmed Illusion observation."}
	}
	marks, err := game.ReadProgrammedMarks(pc.Stats)
	if err != nil {
		return ErrRulingNotFound
	}
	m, ok := marks[o.Point]
	if !ok || m.Cast != o.Cast || m.Caster != actor || m.Declaration.Site.Scene != *pc.CurrentLocationID {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	turn, err := game.ProgrammedTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	ev := game.ProgrammedEvent{Observation: o, Scene: *pc.CurrentLocationID, At: now, Turn: turn}
	if err := saveProgrammed(ctx, tx, campaign, actor, srd521.ProgrammedIllusionEventKey, ev); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func confirmProgrammedIllusion(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt, sheet *srd521.CharacterSheet) error {
	p := plan.ProgrammedIllusion
	if p == nil || first.Kind != "programmed-illusion" || first.ID != p.Draft.Declaration.Site.Point || pc.CurrentLocationID == nil || p.Draft.Declaration.Site.Scene != *pc.CurrentLocationID {
		return ErrActionRefresh
	}
	out := ""
	switch plan.Choice {
	case srd521.ProgrammedIllusionTrigger:
		if p.Mark == nil || p.Event == nil || p.Event.At != r.TimeBefore || r.TimeBefore != r.TimeAfter || r.SlotLevel != 0 {
			return ErrActionRefresh
		}
		next, playback, err := p.Mark.Playback(p.Event.Observation, r.TimeAfter)
		if err != nil {
			return ErrActionRefresh
		}
		if next.DiscoveryReady() {
			next.LastAction = &request.ActionID
			playback.PlaybackProof = next.DiscoveryDigest()
		}
		if !next.Valid() {
			return ErrActionRefresh
		}
		p.Marks[first.ID] = next
		if err := saveProgrammed(ctx, tx, campaign, pc.ID, srd521.ProgrammedIllusionMarksKey, p.Marks); err != nil {
			return err
		}
		r.ProgrammedIllusion = &playback
		out = "The observed trigger starts the programmed performance."
		if playback.Appearance != "" {
			out += fmt.Sprintf(" Appearance: %s. Behavior: %s.", playback.Appearance, playback.Behavior)
		}
		if playback.Sound != "" {
			out += " Sounds: " + playback.Sound + "."
		}
	case srd521.ProgrammedIllusionStatus:
		if p.Mark == nil || r.SlotLevel != 0 || r.TimeBefore != r.TimeAfter {
			return ErrActionRefresh
		}
		phase := p.Mark.Phase(r.TimeAfter)
		if phase == "unavailable" {
			return ErrActionRefresh
		}
		r.ProgrammedIllusion = &srd521.ProgrammedPlayback{Cast: p.Mark.Cast, State: phase}
		out = fmt.Sprintf("Your programmed illusion is %s. Review does not show any performance.", phase)
	default:
		if !p.Draft.Declaration.Valid() || p.Draft.At != r.TimeBefore || plan.Material == nil || plan.Material.ValueGP < srd521.ProgrammedIllusionJadeGP {
			return ErrActionRefresh
		}
		mark := srd521.ProgrammedMark{Cast: request.ActionID, Caster: pc.ID, Since: r.TimeAfter, Declaration: p.Draft.Declaration, DiscoveryDC: srd521.SpellSaveDC(sheet), DiscoverySlot: r.SlotLevel}
		if !mark.Valid() {
			return ErrActionRefresh
		}
		p.Marks[first.ID] = mark
		if err := saveProgrammed(ctx, tx, campaign, pc.ID, srd521.ProgrammedIllusionMarksKey, p.Marks); err != nil {
			return err
		}
		r.ProgrammedIllusion = &srd521.ProgrammedPlayback{Cast: mark.Cast, State: "armed", OriginProof: mark.OriginDigest()}
		out = fmt.Sprintf("An imperceptible %d-foot %s illusion is armed until dispelled. It can perform for %d seconds. The valued jade dust is retained.", mark.Declaration.Site.Side, mark.Declaration.Phenomenon, mark.Declaration.Seconds)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Authorized illusion area", Outcome: out})
	return nil
}
