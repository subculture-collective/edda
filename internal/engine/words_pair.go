package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetWordsPair(ctx context.Context, campaign, owner, actor uuid.UUID, r game.WordsPairRuling) error {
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
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || pc.CurrentLocationID == nil || pc.Status != "active" || srd521.BardLevel(sheet) != srd521.WordsOfCreationLevel || !srd521.HasFeature(sheet, srd521.FeatureWordsOfCreation) {
		return ErrRulingNotFound
	}
	if !r.Valid() {
		return RulingRefusal{Reason: "Invalid Words of Creation pair."}
	}
	for _, id := range []uuid.UUID{r.First, r.Second} {
		var known bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE id=$1 AND campaign_id=$2 AND current_location_id=$3 AND status='active' AND user_id=$4) OR EXISTS(SELECT 1 FROM npcs n WHERE n.id=$1 AND n.campaign_id=$2 AND n.location_id=$3 AND n.alive AND n.hp>0 AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)))`, id, campaign, *pc.CurrentLocationID, owner).Scan(&known); err != nil {
			return err
		}
		if !known {
			return ErrRulingNotFound
		}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(game.WordsPair{WordsPairRuling: r, Scene: *pc.CurrentLocationID, At: now, Encounter: game.WordsPairSnapshot(encounter)})
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, game.WordsPairKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
