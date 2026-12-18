package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func openHeroicWarrior(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, actor uuid.UUID, turn srd521.TurnIdentity, history int) (bool, error) {
	var stats []byte
	var status string
	if err := tx.QueryRow(ctx, `SELECT stats,status FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actor, campaign).Scan(&stats, &status); err != nil {
		return false, err
	}
	saves, err := srd521.DecodeDeathSaves(stats)
	if err != nil {
		return false, err
	}
	if status != "active" || saves.Dead {
		return false, nil
	}
	held, err := srd521.DecodeHeroicInspiration(stats)
	if err != nil || held {
		return false, err
	}
	w := srd521.HeroicWarriorWindow{Turn: turn, HistoryTurn: history}
	raw, err := json.Marshal(w)
	if err != nil {
		return false, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_heroic_warrior_window}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND status='active' AND COALESCE(stats->>'srd521_heroic_inspiration','false')='false'`, raw, actor, campaign); err != nil {
		return false, err
	}
	return true, nil
}

func confirmHeroicWarrior(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, w *srd521.HeroicWarriorWindow, intent game.ActionIntent, enc *combat.Encounter) (*srd521.HeroicWarriorReceipt, error) {
	if w == nil || enc == nil || enc.TurnIdentity() != w.Turn || enc.Active().ID != actor {
		return nil, ErrActionRefresh
	}
	r := srd521.ResolveHeroicWarrior(*w, intent.EntryID)
	if r == nil {
		return nil, ErrActionRefresh
	}
	raw, err := json.Marshal(w)
	if err != nil {
		return nil, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats-'srd521_heroic_warrior_window','{srd521_heroic_inspiration}',to_jsonb($1::boolean)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND stats->'srd521_heroic_warrior_window'=$4::jsonb AND COALESCE(stats->>'srd521_heroic_inspiration','false')='false'`, r.HeldAfter, actor, campaign, raw); err != nil {
		return nil, err
	}
	return r, nil
}

func (e *Engine) PreviewHeroicWarrior(ctx context.Context, campaign uuid.UUID, choice string) (*game.ActionPreview, error) {
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.HeroicWarrior, EntryID: choice})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
