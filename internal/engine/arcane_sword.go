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

func (e *Engine) SetArcaneSwordRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ArcaneSwordPoint) error {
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
	if !r.Valid() {
		return RulingRefusal{Reason: "Invalid Arcane Sword site or target ruling."}
	}
	if pc.CurrentLocationID == nil || *pc.CurrentLocationID != r.Scene || pc.HP <= 0 || pc.Status != "active" {
		return ErrRulingNotFound
	}
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	s, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpellCohortFixture(s) || json.Unmarshal(pc.Stats, &env) != nil ||
		!srd521.CohortEntitledAt(&env.Build, srd521.CasterClassLevel(s), srd521.ArcaneSwordSpell) {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	turn, err := game.ArcaneSwordTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if err := storeArcaneSword(ctx, tx, campaign, actor, srd521.ArcaneSwordDraftKey, game.ArcaneSwordRuling{Point: r, Clock: now, Turn: turn}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func storeArcaneSword(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, key, raw)
}

func confirmArcaneSword(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.CohortPlan, t game.CohortTarget, req PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if p.ArcaneSword == nil || !p.ArcaneSword.Point.Reachable() || p.ArcaneSword.Clock != r.TimeBefore || t.ID != p.ArcaneSword.Point.Target ||
		t.Kind != "creature" || p.Material == nil || p.Material.ValueGP < srd521.ArcaneSwordFocusGP || pc.CurrentLocationID == nil ||
		*pc.CurrentLocationID != p.ArcaneSword.Point.Scene || r.SlotLevel < 7 {
		return ErrActionRefresh
	}
	m := srd521.ArcaneSwordMark{Cast: req.ActionID, Caster: pc.ID, Scene: p.ArcaneSword.Point.Scene, Point: p.ArcaneSword.Point.Point}
	if !m.Live(pc.ID, r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	if err := storeArcaneSword(ctx, tx, campaign, pc.ID, srd521.ArcaneSwordStateKey, m); err != nil {
		return err
	}
	r.ArcaneSword = &m
	// The new cast has replaced old concentration before the attack.
	castSheet := *sheet
	castSheet.Concentration = r.After
	if _, err := confirmSpellAttack(ctx, tx, campaign, pc, &castSheet, p, t, nil, req, r, dice); err != nil {
		return err
	}
	if len(r.Results) != 1 {
		return ErrActionRefresh
	}
	r.Results[0].Outcome = fmt.Sprintf("A spectral sword hovers at the authorized point for up to 1 minute. Its immediate attack %s", r.Results[0].Outcome)
	return nil
}
