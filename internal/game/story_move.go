package game

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// SettleStoryMove finishes a move the storyteller made in an SRD 5.2.1
// campaign, in the tool's own transaction. The tool moved only the acting
// character, so this brings along everyone who travels with them: an enrolled
// travel party when they belong to one, otherwise all of the owner's active
// characters at the place they left, with their summoned creatures and bound
// mounts. It ends what a place holds, as travel on the sheet does.
//
// A story move doesn't count toward the eight-hour travel day, because the
// story gives no pace or distance.
func SettleStoryMove(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, from *uuid.UUID, to uuid.UUID) error {
	if from != nil && *from == to {
		return nil
	}
	party, err := ReadTravelParty(ctx, database, campaign, true)
	if err != nil {
		return fmt.Errorf("read travel party: %w", err)
	}
	var members []uuid.UUID
	if party != nil && from != nil && party.Location == *from && slices.Contains(party.Members, actor) {
		members = party.Members
	}
	travellers, err := storyTravellers(ctx, database, campaign, actor, from, members)
	if err != nil {
		return err
	}
	if err := moveCharacters(ctx, database, campaign, to, travellers); err != nil {
		return err
	}
	if from != nil {
		if err := MoveSummons(ctx, database, campaign, *from, to, travellers); err != nil {
			return err
		}
		if _, err := database.Exec(ctx, `UPDATE npcs n SET location_id=$1,updated_at=clock_timestamp()
 WHERE n.campaign_id=$2 AND n.location_id=$3 AND n.alive AND n.hp>0
  AND EXISTS(SELECT 1 FROM srd521_travel_mount_bindings b WHERE b.campaign_id=n.campaign_id AND b.horse_id=n.id AND b.actor_id=ANY($4))`,
			to, db.ToPgUUID(campaign), *from, travellers); err != nil {
			return fmt.Errorf("move mounts: %w", err)
		}
	}
	return nil
}

// followsCaster is the condition on an NPC row n that it is a summoned creature that goes
// where its caster goes. A servant can be told to stay.
const followsCaster = `n.properties->'` + srd521.SummonKey + `'->>'caster_id'=ANY($4::uuid[]::text[]) AND NOT COALESCE((n.properties->'` + srd521.SummonKey + `'->>'stays')::boolean,false)`

// MoveSummons takes the summoned creatures of characters along from one place to
// another. Those whose control has ended stay behind.
func MoveSummons(ctx context.Context, database statedb.DBTX, campaign, from, to uuid.UUID, characters []uuid.UUID) error {
	if err := releaseUndead(ctx, database, campaign, from); err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE npcs n SET location_id=$1,updated_at=clock_timestamp()
 WHERE n.campaign_id=$2 AND n.location_id=$3 AND n.alive AND n.hp>0 AND `+followsCaster, to, db.ToPgUUID(campaign), from, characters); err != nil {
		return fmt.Errorf("move summoned creatures: %w", err)
	}
	return nil
}

// moveCharacters puts characters at a place and marks it visited. It ends what
// the place they leave holds, and takes an enrolled travel party along once every
// member of it is there.
func moveCharacters(ctx context.Context, database statedb.DBTX, campaign, to uuid.UUID, characters []uuid.UUID) error {
	if _, err := database.Exec(ctx, `UPDATE player_characters SET current_location_id=$1,
 stats=jsonb_set(stats - ARRAY['srd521_story_here','srd521_mage_hand','srd521_mage_hand_ruling','srd521_dancing_lights','srd521_dancing_lights_offset','srd521_dancing_lights_ruling'],
  '{srd521_travel_visits}',COALESCE(stats->'srd521_travel_visits','{}'::jsonb) || jsonb_build_object($1::uuid::text,true)),
 updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=ANY($3)`, to, db.ToPgUUID(campaign), characters); err != nil {
		return fmt.Errorf("move travellers: %w", err)
	}
	if _, err := database.Exec(ctx, `UPDATE srd521_travel_parties p SET location_id=$1,revision=$2 WHERE campaign_id=$3 AND location_id<>$1
 AND NOT EXISTS(SELECT 1 FROM player_characters c WHERE c.campaign_id=$3 AND c.id=ANY(p.member_ids) AND c.current_location_id IS DISTINCT FROM $1)`, to, uuid.New(), db.ToPgUUID(campaign)); err != nil {
		return fmt.Errorf("move travel party: %w", err)
	}
	if _, err := database.Exec(ctx, `UPDATE locations SET player_visited=true,player_known=true,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, to, db.ToPgUUID(campaign)); err != nil {
		return fmt.Errorf("mark location visited: %w", err)
	}
	return LeaveWalls(ctx, database, campaign, characters...)
}

// storyTravellers locks the characters that move together. It refuses the
// move for the same reasons as travel on the sheet.
func storyTravellers(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, from *uuid.UUID, members []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := database.Query(ctx, `SELECT p.id,p.stats FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id
 WHERE p.campaign_id=$1 AND (p.id=$2 OR p.current_location_id=$3 AND p.user_id=c.created_by AND p.status='active' AND ($4::uuid[] IS NULL OR p.id=ANY($4)))
 ORDER BY p.id FOR UPDATE OF p`, db.ToPgUUID(campaign), actor, from, members)
	if err != nil {
		return nil, fmt.Errorf("read travellers: %w", err)
	}
	defer rows.Close()
	var travellers []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var stats []byte
		if err := rows.Scan(&id, &stats); err != nil {
			return nil, fmt.Errorf("read travellers: %w", err)
		}
		if _, pending, _ := readDeclaredFall(stats); pending {
			return nil, errors.New("Resolve the declared fall before travelling.")
		}
		if id == actor && ReadConditions(stats).IsProne() {
			return nil, errors.New("Stand up from Prone before travelling.")
		}
		travellers = append(travellers, id)
	}
	return travellers, rows.Err()
}
