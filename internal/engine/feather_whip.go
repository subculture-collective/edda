package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// settleWorkingItems takes away each item that a power of its own used up and that has worked
// as what it became until now: a thrown Feather Token whose whip is gone. The whip vanishes
// too when its user is Incapacitated or dies.
func settleWorkingItems(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) (string, error) {
	rows, err := tx.Query(ctx, `SELECT i.id,i.name,i.properties->>'`+srd521.ItemWorksKey+`',p.id,p.name,p.stats,COALESCE(p.stats#>>'{srd521_death_saves,dead}'='true',false) FROM items i JOIN player_characters p ON p.id=i.player_character_id
		WHERE i.campaign_id=$1 AND i.properties ? '`+srd521.ItemWorksKey+`' ORDER BY i.id FOR UPDATE OF i,p`, campaign)
	if err != nil {
		return "", err
	}
	type working struct {
		Item  uuid.UUID
		Name  string
		Cast  string
		Owner uuid.UUID
		User  string
		Stats []byte
		Dead  bool
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[working])
	if err != nil || len(items) == 0 {
		return "", err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return "", err
	}
	note := ""
	for _, w := range items {
		var stats struct {
			Magic []game.StoryMagic `json:"srd521_story_here"`
		}
		if err := json.Unmarshal(w.Stats, &stats); err != nil {
			return "", err
		}
		works := func(m game.StoryMagic) bool { return m.Cast.String() == w.Cast }
		i := slices.IndexFunc(stats.Magic, works)
		conditions, err := conditionsNow(domain.PlayerCharacter{ID: w.Owner, Stats: w.Stats}, encounter)
		if err != nil {
			return "", err
		}
		switch {
		case i >= 0 && (w.Dead || conditions.IsIncapacitated()):
			note += fmt.Sprintf(" %s can't command the %s any more, and its magic ends.", w.User, w.Name)
			if err := saveSpellEnvelope(ctx, tx, campaign, w.Owner, game.StoryHereKey, slices.DeleteFunc(stats.Magic, works)); err != nil {
				return "", err
			}
		case i >= 0 && stats.Magic[i].Until > now:
			continue
		}
		if err := destroyItem(ctx, tx, campaign, w.Owner, w.Item); err != nil {
			return "", err
		}
	}
	return note, nil
}
