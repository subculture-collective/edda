package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareMageHand binds the next operation to the owner's known point. It
// grants no spell or object access. Preview and confirmation check both.
func (e *Engine) DeclareMageHand(ctx context.Context, campaign, owner uuid.UUID, r game.MageHandRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.Revision != "" {
		return RulingRefusal{Reason: "Mage Hand revisions are server-owned."}
	}
	r.Revision = uuid.NewString()
	if err := r.Validate(); err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != r.Location || pc.HP <= 0 || pc.Status != "active" {
		return ErrRulingNotFound
	}
	if !canRuleCantrip(pc, srd521.MageHandSpell) {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, r.Actor, game.MageHandRulingKey, raw); err != nil {
		return err
	}
	return recordRuling(ctx, tx, campaign, "gm_mage_hand", map[string]string{"receipt_id": r.Revision, "fingerprint": r.Fingerprint()}, "GM confirmed a Mage Hand point.")
}

func canRuleCantrip(pc domain.PlayerCharacter, spell string) bool {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &envelope) != nil {
		return false
	}
	srd521.BindWizardCasting(&envelope.Build, sheet)
	return srd521.CohortEntitledAt(&envelope.Build, pc.Level, spell)
}

// A declared point uses the encounter axis. Approach reduces its signed
// distance. Retreat increases it. A return step cannot bring a vanished
// hand or light back, even if its original duration has not elapsed.
func shiftCantripPoints(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, stats []byte, delta int) error {
	var scene struct {
		Hand        *srd521.MageHandMark     `json:"srd521_mage_hand"`
		Lights      json.RawMessage          `json:"srd521_dancing_lights"`
		Offset      game.DancingLightsOffset `json:"srd521_dancing_lights_offset"`
		HandRuling  json.RawMessage          `json:"srd521_mage_hand_ruling"`
		LightRuling json.RawMessage          `json:"srd521_dancing_lights_ruling"`
	}
	if err := json.Unmarshal(stats, &scene); err != nil {
		return err
	}
	if scene.Hand == nil && scene.Lights == nil && scene.HandRuling == nil && scene.LightRuling == nil {
		return nil
	}
	changes := map[string]any{}
	if h := scene.Hand; h != nil {
		h.Distance += delta
		if h.Distance >= -srd521.MageHandRange && h.Distance <= srd521.MageHandRange {
			changes[srd521.MageHandMarkKey] = h
		}
	}
	if scene.Lights != nil {
		o := scene.Offset
		o.Current += delta
		o.Min = min(o.Min, o.Current)
		o.Max = max(o.Max, o.Current)
		changes["srd521_dancing_lights_offset"] = o
	}
	raw, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=(stats-'srd521_mage_hand'-'srd521_mage_hand_ruling'-'srd521_dancing_lights_ruling') || $3::jsonb,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, raw)
}
