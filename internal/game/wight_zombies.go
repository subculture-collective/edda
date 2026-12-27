package game

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The bodies that a Wight's Life Drain killed, and the Zombies that they become
// (docs/wight.md).

// lifeDrain is what the storyteller calls end_magic with to say that such a body is
// destroyed.
const lifeDrain = "Life Drain"

// drainedBody is one at a character's place that will rise.
type drainedBody struct {
	ID        uuid.UUID
	Name      string
	Character bool
	Data      []byte
}

// readDrained reads the bodies at a character's place that will rise as a Wight's
// Zombies.
func readDrained(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) ([]drainedBody, error) {
	rows, err := database.Query(ctx, `SELECT b.id,b.name,b.pc,b.facts FROM player_characters c JOIN (
			SELECT id,name,true AS pc,campaign_id,current_location_id AS place,stats AS facts FROM player_characters
			UNION ALL SELECT id,name,false,campaign_id,location_id,properties FROM npcs WHERE NOT alive
		) b ON b.campaign_id=c.campaign_id AND b.place=c.current_location_id
		WHERE c.id=$1 AND c.campaign_id=$2 AND COALESCE(b.facts#>>'{`+srd521.RisesKey+`,wight}','')<>'' ORDER BY b.name,b.id`, actor, campaign)
	if err != nil {
		return nil, fmt.Errorf("read the bodies that will rise: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[drainedBody])
	if err != nil {
		return nil, fmt.Errorf("read the bodies that will rise: %w", err)
	}
	return slices.DeleteFunc(found, func(b drainedBody) bool { return srd521.ReadRises(b.Data) == nil || srd521.LeftNoBody(b.Data) }), nil
}

// wightLines tell the storyteller of the bodies beside a character that will rise as
// Zombies, and of the Zombies there that don't obey a character.
func wightLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	bodies, err := readDrained(ctx, database, campaign, actor)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, b := range bodies {
		out = append(out, fmt.Sprintf("the body of %s, whom a Wight's Life Drain killed, lies here and rises as a Zombie in %s. Bringing %s back to life prevents it, and so does destroying the body. If the body is burned or destroyed in the story, call end_magic with the spell “%s” and which “%s”", b.Name, srd521.TimeLeft(srd521.ReadRises(b.Data).At-now), b.Name, lifeDrain, b.Name))
	}
	rows, err := database.Query(ctx, `SELECT z.name,COALESCE(w.name,'') FROM npcs z JOIN player_characters c ON c.id=$2 AND c.campaign_id=z.campaign_id AND c.current_location_id=z.location_id
		LEFT JOIN npcs w ON w.campaign_id=z.campaign_id AND w.id::text=z.properties->>'`+srd521.WightZombieKey+`' AND w.alive
		WHERE z.campaign_id=$1 AND z.alive AND z.properties ? '`+srd521.WightZombieKey+`' AND NOT z.properties ? '`+srd521.SummonKey+`' ORDER BY 2,1`, campaign, actor)
	if err != nil {
		return nil, fmt.Errorf("read a Wight's Zombies: %w", err)
	}
	type zombie struct{ Name, Wight string }
	zombies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[zombie])
	if err != nil {
		return nil, fmt.Errorf("read a Wight's Zombies: %w", err)
	}
	for _, z := range zombies {
		whose := "that nobody controls"
		if z.Wight != "" {
			whose = "under the control of " + z.Wight
		}
		out = append(out, fmt.Sprintf("%s is here: a Zombie %s, which can be a foe in a fight", z.Name, whose))
	}
	return out, nil
}

// destroyBody ends, for the storyteller, a body beside the character that would rise as a
// Wight's Zombie: nothing is left of it. It returns nothing for another spell.
func (s *StoryService) destroyBody(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd) (map[string]any, error) {
	if !strings.EqualFold(strings.TrimSpace(end.Spell), lifeDrain) {
		return nil, nil
	}
	if err := s.noFight(ctx, campaign, lifeDrain); err != nil {
		return nil, err
	}
	bodies, err := readDrained(ctx, s.db, campaign, actor)
	if err != nil {
		return nil, err
	}
	if len(bodies) == 0 {
		return nil, errors.New("no body here will rise as a Zombie")
	}
	names := make([]string, len(bodies))
	for i, b := range bodies {
		names[i] = b.Name
	}
	found := slices.IndexFunc(names, func(name string) bool { return strings.EqualFold(name, strings.TrimSpace(end.Which)) })
	if found < 0 && len(bodies) == 1 && strings.TrimSpace(end.Which) == "" {
		found = 0
	}
	if found < 0 {
		return nil, fmt.Errorf("say in which whose body is destroyed: %s", strings.Join(names, ", "))
	}
	sql := `UPDATE npcs SET properties=jsonb_set(properties-'` + srd521.RisesKey + `','{` + srd521.DeathRecordKey + `,cause}',to_jsonb($3::text)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
	if bodies[found].Character {
		sql = `UPDATE player_characters SET stats=jsonb_set(stats-'` + srd521.RisesKey + `','{` + srd521.DeathRecordKey + `,cause}',to_jsonb($3::text)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
	}
	_, err = s.db.Exec(ctx, sql, bodies[found].ID, campaign, srd521.DeathByDust)
	return map[string]any{"name": lifeDrain, "reason": end.Reason, "body": names[found]}, err
}
