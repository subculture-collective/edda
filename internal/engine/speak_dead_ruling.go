package engine

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"slices"
)

func (e *Engine) SetSpeakDeadRuling(ctx context.Context, campaignID, owner, actor uuid.UUID, r srd521.DeadRuling) error {
	if owner == uuid.Nil || actor == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaignID, owner)
	if err != nil {
		return err
	}
	defer done()
	campaign, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || pc.Status != "active" || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.SpeakDeadSpell) {
		return ErrRulingNotFound
	}
	if r.Validate() != nil {
		return RulingRefusal{Reason: "Invalid lifetime corpse ruling."}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return err
	}
	ts, err := game.SpeakDeadTargets(ctx, tx, campaign, pc, now, srd521.SpeakDeadRangeFeet, true)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(ts, func(t game.CohortTarget) bool {
		d, ok := srd521.SpeakDeadDeath(t.Raw, now)
		if t.ID != r.CorpseID || !ok || d.DiedAt != r.DiedAt {
			return false
		}
		if t.Kind == "remains" {
			var raw map[string]json.RawMessage
			_ = json.Unmarshal(t.Raw, &raw)
			kind, e := srd521.DecodeAnimateRemains(raw[srd521.AnimateRemainsKey])
			return e == nil && r.UndeadAtDeath != nil && *r.UndeadAtDeath == (kind.Type == "undead")
		}
		return true
	}) {
		return ErrRulingNotFound
	}
	rs := game.ReadDeadRulings(pc.Stats)
	// A replacement cannot collide with another corpse's question IDs.
	rs = slices.DeleteFunc(rs, func(old srd521.DeadRuling) bool { return old.CorpseID == r.CorpseID })
	if len(rs) >= 50 {
		return RulingRefusal{Reason: "Too many corpse rulings."}
	}
	for _, old := range rs {
		for _, q := range r.Questions {
			if _, ok := old.Select(q.ID); ok {
				return RulingRefusal{Reason: "Duplicate question identity."}
			}
		}
	}
	rs = append(rs, r)
	raw, err := json.Marshal(rs)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaignID, actor, srd521.SpeakDeadRulingsKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
