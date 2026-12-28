package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmStudy commits one session with a manual or tome: its hours, and once
// they are enough, the score they raise and the magic they spend.
func confirmStudy(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.ItemPlan, r *srd521.ItemReceipt) error {
	study := plan.Study
	r.Action, r.Study, r.TimeAfter = "study", study, r.TimeBefore+srd521.BookSessionHours*3600
	r.SourceIDs = []string{"srd-5.2.1:content/items/" + plan.Record.ID}
	r.Reason = fmt.Sprintf("%s studies the %s for %d hours: %d of %d hours within 6 days.", pc.Name, r.Item, srd521.BookSessionHours, study.Hours, study.HoursNeeded)
	keys := map[string]any{srd521.BookStudyKey: study.Sessions}
	if study.Finished() {
		keys[srd521.BookSpentKey] = study.Studied.At
		r.Reason = fmt.Sprintf("%s finishes studying the %s: %s rises from %d to %d. The book loses its magic for a century.", pc.Name, r.Item, srd521.AbilityLabel(study.Ability), study.ScoreBefore, study.ScoreAfter)
		studied, err := srd521.DecodeStudied(pc.Stats)
		if err != nil {
			return err
		}
		if err := saveStatList(ctx, tx, campaignID, pc.ID, srd521.StudiedKey, append(studied, *study.Studied)); err != nil {
			return err
		}
	}
	if err := setItemProperties(ctx, tx, campaignID, pc.ID, plan.ItemID, keys); err != nil {
		return err
	}
	return saveSpellClock(ctx, tx, campaignID, r.TimeAfter)
}

// settleItemMaximums brings the Hit Point maximum of every character in the
// campaign into step with the Constitution its magic items give. It runs once a
// confirmed action has changed what it changes, because nothing else puts an item
// on, ends an Attunement or gains a level. An Antimagic Field that the clock ends gives
// an item's Hit Points back with the next action.
func settleItemMaximums(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) ([]*srd521.ItemMaximum, error) {
	rows, err := tx.Query(ctx, `SELECT id,name,level,hp,max_hp,experience,stats FROM player_characters WHERE campaign_id=$1 AND stats ?| $2::text[] ORDER BY id FOR UPDATE`, campaignID, []string{srd521.WornItemsKey, srd521.StudiedKey, srd521.ItemHitPointsKey})
	if err != nil {
		return nil, err
	}
	type character struct {
		ID                   uuid.UUID
		Name                 string
		Level, HP, MaxHP, XP int
		Stats                []byte
	}
	characters, err := pgx.CollectRows(rows, pgx.RowToStructByPos[character])
	if err != nil || len(characters) == 0 {
		return nil, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	var out []*srd521.ItemMaximum
	for _, c := range characters {
		gives, changed, err := srd521.SettleItemMaximum(c.Stats, c.Level, c.HP, c.MaxHP, c.XP, now)
		if err != nil || changed == nil {
			// Another player's unreadable record holds up nobody's turn: it can
			// take no action of its own either.
			continue
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=CASE WHEN $3::int=0 THEN stats-$4::text ELSE jsonb_set(stats,ARRAY[$4::text],to_jsonb($3::int)) END,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, c.ID, campaignID, gives, srd521.ItemHitPointsKey); err != nil {
			return nil, err
		}
		if err := moveHPMaximum(ctx, tx, campaignID, c.ID, encounter, changed.HPAfter, changed.MaxHPAfter); err != nil {
			return nil, err
		}
		changed.Name = c.Name
		out = append(out, changed)
	}
	return out, nil
}

// settleIounStones lets every Ioun Stone fall whose Attunement has ended, whatever
// ended it: it orbits the head of nobody else.
func settleIounStones(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID) (string, error) {
	rows, err := tx.Query(ctx, `UPDATE items SET equipped=false,updated_at=clock_timestamp() WHERE campaign_id=$1 AND equipped AND split_part(split_part(properties->>'srd521_item','/items/',2),'/',1)=$2 AND NOT COALESCE((properties->$3::text)::boolean,false) RETURNING name`, campaignID, srd521.IounStoneID, srd521.ItemAttunedKey)
	if err != nil {
		return "", err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	text := ""
	for _, name := range names {
		text += fmt.Sprintf(" The %s falls out of its orbit, because the Attunement to it has ended.", name)
	}
	return text, nil
}
