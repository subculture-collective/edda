package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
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

func confirmArcaneSword(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.CohortPlan, t game.CohortTarget, enc *combat.Encounter, req PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if p.ArcaneSword == nil || !p.ArcaneSword.Point.Reachable() || p.ArcaneSword.Clock != r.TimeBefore ||
		t.ID != p.ArcaneSword.Point.Target || t.Kind != "creature" || !t.SwordOrigin || pc.CurrentLocationID == nil || *pc.CurrentLocationID != p.ArcaneSword.Point.Scene {
		return ErrActionRefresh
	}
	x := p.ArcaneSword.Point
	m := srd521.ArcaneSwordMark{Cast: req.ActionID, Caster: pc.ID, Scene: x.Scene, Point: x.Point, Slot: r.SlotLevel}
	prefix := "A spectral sword hovers at the authorized point for up to 1 minute. Its immediate attack "
	if p.Choice == srd521.ArcaneSwordRepeat {
		old := p.ArcaneSwordMark
		if !activeEncounter(enc) || old == nil || x.Motion == nil || !old.Live(pc.ID, r.Before, r.TimeBefore) || old.Encounter != enc.ID ||
			old.Round >= enc.Round || enc.Active().ID != pc.ID || old.Cast != x.Motion.Cast || old.Point != x.Motion.From ||
			old.Slot != p.RepeatSlot || r.SlotLevel != 0 || r.TimeAfter != r.TimeBefore {
			return ErrActionRefresh
		}
		m = *old
		m.Point = x.Point
		r.Reason = "Arcane Sword repeat: Bonus Action; no slot or Material component."
		prefix = fmt.Sprintf("Your sword moves %d feet. Its repeated attack ", *x.Motion.Distance)
	} else {
		if x.Motion != nil || p.Material == nil || p.Material.ValueGP < srd521.ArcaneSwordFocusGP || r.SlotLevel < 7 {
			return ErrActionRefresh
		}
		if activeEncounter(enc) {
			m.Encounter, m.Round = enc.ID, enc.Round
			endConcentrationEffects(enc)
		}
	}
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
	if _, err := confirmSpellAttack(ctx, tx, campaign, pc, &castSheet, p, t, enc, req, r, dice); err != nil {
		return err
	}
	if len(r.Results) != 1 {
		return ErrActionRefresh
	}
	r.Results[0].Outcome = prefix + r.Results[0].Outcome
	return nil
}
