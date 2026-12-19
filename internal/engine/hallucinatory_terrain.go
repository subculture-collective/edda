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

func (e *Engine) SetHallucinatoryTerrain(ctx context.Context, campaign, owner, actor uuid.UUID, d *srd521.HallucinatoryPlacement, w *srd521.TerrainWitness) error {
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
	if pc.CurrentLocationID == nil || pc.HP <= 0 || pc.Status != "active" {
		return ErrRulingNotFound
	}
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	s, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpellCohortFixture(s) || json.Unmarshal(pc.Stats, &env) != nil ||
		!srd521.CohortEntitledAt(&env.Build, srd521.CasterClassLevel(s), srd521.HallucinatoryTerrainSpell) {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	turn, err := game.HallucinatoryTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	switch {
	case d != nil && w == nil && d.Valid() && d.Location == *pc.CurrentLocationID:
		actual, err := game.HallucinatoryActualTerrain(ctx, tx, campaign, *d, true)
		if err != nil {
			return err
		}
		if !actual {
			return RulingRefusal{Reason: "The site's real natural terrain does not match."}
		}
		if err := saveHallucinatory(ctx, tx, campaign, actor, srd521.HallucinatoryPlacementKey, game.HallucinatoryDraft{Placement: *d, At: now, Turn: turn}); err != nil {
			return err
		}
	case d == nil && w != nil && w.Valid() && w.Scene == *pc.CurrentLocationID:
		marks, err := game.ReadHallucinatoryMarks(pc.Stats)
		_, ok := game.SelectHallucinatoryWitness(marks, pc.ID, *w, now)
		if err != nil || !ok {
			return RulingRefusal{Reason: "That witness is outside the live authorized terrain."}
		}
		if err := saveHallucinatory(ctx, tx, campaign, actor, srd521.HallucinatoryWitnessKey, game.HallucinatoryObservation{Witness: *w, At: now, Turn: turn}); err != nil {
			return err
		}
	default:
		return RulingRefusal{Reason: "Hallucinatory Terrain needs a valid natural cube or witness ruling."}
	}
	return tx.Commit(ctx)
}

func saveHallucinatory(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actor, campaign, key, raw)
}

func confirmHallucinatoryTerrain(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, t game.CohortTarget, req PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt) error {
	a := p.Hallucinatory
	if a == nil || pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	if p.Choice == srd521.HallucinatoryWitness {
		w, m := a.Observation, a.Mark
		if w == nil || m == nil || w.At != r.TimeBefore || r.TimeAfter != r.TimeBefore || r.SlotLevel != 0 ||
			t.Kind != "creature" || t.ID != w.Witness.Creature || w.Witness.Scene != *pc.CurrentLocationID || !w.Witness.Observes(*m, r.TimeAfter) {
			return ErrActionRefresh
		}
		seen := w.Witness.Presentation(m.Placement)
		r.TerrainPresentation = &seen
		note := "No altered sensory impressions reached the authorized witness."
		if seen.Look != "" || seen.Sound != "" || seen.Smell != "" {
			note = "Authorized witness perceives the terrain:"
			for _, v := range []struct{ label, content string }{{"looks like", seen.Look}, {"sounds like", seen.Sound}, {"smells like", seen.Smell}} {
				if v.content != "" {
					note += fmt.Sprintf(" %s %s.", v.label, v.content)
				}
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: t.Name, Outcome: note})
		return nil
	}
	d := a.Draft
	if d == nil || !d.Placement.Valid() || d.At != r.TimeBefore || r.TimeAfter-r.TimeBefore != 600 || r.SlotLevel < 4 ||
		t.Kind != "hallucinatory-terrain" || t.ID != d.Placement.Point || d.Placement.Location != *pc.CurrentLocationID {
		return ErrActionRefresh
	}
	m := srd521.HallucinatoryMark{Cast: req.ActionID, Caster: pc.ID, Placement: d.Placement, StartedAt: r.TimeAfter, DC: srd521.SpellSaveDC(sheet)}
	if !m.Live(r.TimeAfter) {
		return ErrActionRefresh
	}
	for id, prior := range a.Marks {
		if !prior.Live(r.TimeAfter) {
			delete(a.Marks, id)
		}
	}
	a.Marks[t.ID] = m
	if err := saveHallucinatory(ctx, tx, campaign, pc.ID, srd521.HallucinatoryMarksKey, a.Marks); err != nil {
		return err
	}
	r.HallucinatoryTerrain = &m
	r.Results = append(r.Results, srd521.CohortResult{Target: "Authorized natural area", Outcome: "The natural terrain in the 150-foot cube has changed appearance, sound, and smell for 24 hours. Touch, travel, structures, equipment, and creatures are unchanged."})
	return nil
}
