package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// markToRise marks a Humanoid that Finger of Death killed: raiseTheSlain makes a
// Zombie of it.
func markToRise(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, rises srd521.Rises) error {
	mark, err := json.Marshal(rises)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.RisesKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND NOT alive`, campaign, creature, mark)
	return err
}

// humanoidSlain reports that a creature a spell killed was a Humanoid.
func humanoidSlain(encounter *combat.Encounter, t game.CohortTarget, saver *areaSaver) bool {
	if d := saver.Defense; d != nil && d.Humanoid != nil {
		return *d.Humanoid
	}
	return creatureKind(encounter, t) == "humanoid"
}

// slainBody is a body that will rise: a creature's, or a character's.
type slainBody struct {
	ID        uuid.UUID
	Name      string
	Alive     bool
	Location  *uuid.UUID
	Data      []byte
	Character bool
}

// slainBodies locks every body in the campaign that will rise.
func slainBodies(ctx context.Context, tx pgx.Tx, campaign uuid.UUID) ([]slainBody, error) {
	var out []slainBody
	for _, sql := range []string{
		`SELECT id,name,alive,location_id,properties,false FROM npcs WHERE campaign_id=$1 AND properties ? '` + srd521.RisesKey + `' ORDER BY name,id FOR UPDATE`,
		`SELECT id,name,NOT COALESCE((stats#>>'{srd521_death_saves,dead}')::boolean,false),current_location_id,stats,true FROM player_characters WHERE campaign_id=$1 AND stats ? '` + srd521.RisesKey + `' ORDER BY name,id FOR UPDATE`,
	} {
		rows, err := tx.Query(ctx, sql, campaign)
		if err != nil {
			return nil, fmt.Errorf("read the slain: %w", err)
		}
		found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[slainBody])
		if err != nil {
			return nil, fmt.Errorf("read the slain: %w", err)
		}
		out = append(out, found...)
	}
	return out, nil
}

// forget takes the mark off a body that won't rise.
func (b slainBody) forget(ctx context.Context, tx pgx.Tx, campaign uuid.UUID) error {
	if b.Character {
		return guarded(ctx, tx, `UPDATE player_characters SET stats=stats-'`+srd521.RisesKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, b.ID, campaign)
	}
	return guarded(ctx, tx, `UPDATE npcs SET properties=properties-'`+srd521.RisesKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, b.ID, campaign)
}

// risen spends the body that walks as a Zombie: no spell that needs it can use it.
func (b slainBody) risen(ctx context.Context, tx pgx.Tx, campaign uuid.UUID) error {
	if b.Character {
		return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats-'`+srd521.RisesKey+`','{`+srd521.DeathRecordKey+`,cause}',to_jsonb($3::text)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, b.ID, campaign, srd521.DeathRisen)
	}
	if err := causeOfDeath(ctx, tx, campaign, b.ID, srd521.DeathRisen); err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE npcs SET properties=properties-'`+srd521.RisesKey+`'-'`+srd521.AnimateRemainsKey+`'-'srd521_remains',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, b.ID, campaign)
}

// logRisen makes the new creatures known to the scene, whose characters saw them rise.
// A story turn's own log names whoever rose during it (newcomers).
func logRisen(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, why string, risen []uuid.UUID, note string) error {
	if ctx.Value(toolTxKey{}) != nil {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,$4,'game_action',$3,$2::uuid[] FROM session_logs WHERE campaign_id=$1`, campaign, risen, note, why)
	return err
}

// newcomers adds the Zombies that rose beside a character during a story turn, and the
// things that the storyteller put there, to those the turn met.
func newcomers(ctx context.Context, tx pgx.Tx, campaign, attempt uuid.UUID, met []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT n.id FROM npcs n JOIN turn_attempts a ON a.id=$2 AND a.campaign_id=n.campaign_id
		WHERE n.campaign_id=$1 AND n.created_at>=a.created_at AND n.properties ?| ARRAY['`+srd521.SummonKey+`','`+srd521.WightZombieKey+`','`+srd521.ObjectBodyKey+`']
		AND EXISTS(SELECT 1 FROM player_characters p WHERE p.campaign_id=n.campaign_id AND p.current_location_id=n.location_id) ORDER BY n.name,n.id`, campaign, attempt)
	if err != nil {
		return nil, fmt.Errorf("read who is new here: %w", err)
	}
	rose, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("read who is new here: %w", err)
	}
	for _, id := range rose {
		if !slices.Contains(met, id) {
			met = append(met, id)
		}
	}
	return met, nil
}

// raiseTheSlain has whoever Finger of Death killed rise as its caster's Zombie: at
// the start of the caster's next turn, or at once when there is no fight or it is
// over. The Zombie is a creature of its own, which joins a fight right after the
// caster, and the body it rose from is gone. A body that lives again, that a Gentle
// Repose protects or that turned to dust doesn't rise. The bodies that a Wight's Life
// Drain killed rise too (riseForWight), and the Zombies of a destroyed Wight are free of
// it once no fight is on. The note says who rose.
func raiseTheSlain(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (string, error) {
	freed := ""
	if !activeEncounter(encounter) {
		var err error
		if freed, err = freeWightZombies(ctx, tx, campaignID); err != nil {
			return "", err
		}
	}
	slain, err := slainBodies(ctx, tx, campaignID)
	if err != nil || len(slain) == 0 {
		return freed, err
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return "", err
	}
	// The first to die is the first to rise, which counts when a Wight has room for one.
	slices.SortStableFunc(slain, func(a, b slainBody) int { return dueToRise(a) - dueToRise(b) })
	var told []string
	if freed != "" {
		told = append(told, freed)
	}
	var risen []uuid.UUID
	var notes []string
	var joining []combat.EncounterActor
	for _, b := range slain {
		mark, fighting := srd521.ReadRises(b.Data), activeEncounter(encounter)
		if mark != nil && mark.Wight != "" {
			note, err := riseForWight(ctx, tx, campaignID, fighting, b, mark, now)
			if err != nil {
				return "", err
			}
			if note != "" {
				told = append(told, note)
			}
			continue
		}
		if mark == nil || b.Alive || srd521.UnderGentleRepose(b.Data, now) || srd521.LeftNoBody(b.Data) {
			if err := b.forget(ctx, tx, campaignID); err != nil {
				return "", err
			}
			continue
		}
		if fighting && (encounter.Active().ID.String() != mark.CasterID || turnKey(encounter) == mark.Turn) {
			continue
		}
		caster, err := uuid.Parse(mark.CasterID)
		if err != nil {
			return "", ErrActionRefresh
		}
		summon, m, err := mark.Zombie()
		if err != nil {
			return "", err
		}
		bond, err := json.Marshal(summon)
		if err != nil {
			return "", err
		}
		feet := mark.Feet
		if fighting && encounterActor(encounter, b.ID) != nil {
			if d := encounter.DistanceTo(b.ID); d >= 0 {
				feet = d
			}
		}
		facts, err := game.SummonTargetFacts(caster, game.CohortTarget{Distance: feet, Cover: "none"}, nil)
		if err != nil {
			return "", err
		}
		name, hp, id := b.Name+" ("+m.Name+")", m.HP.Average, uuid.Nil
		if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,description,hp,location_id,properties)
 SELECT campaign_id,$3,description,$4,location_id,jsonb_build_object('`+srd521.SummonKey+`',$5::jsonb,'srd521_target',$6::jsonb) FROM npcs WHERE id=$1 AND campaign_id=$2 RETURNING id`, b.ID, campaignID, name, hp, bond, facts).Scan(&id); err != nil {
			return "", fmt.Errorf("raise the slain: %w", err)
		}
		if err := b.risen(ctx, tx, campaignID); err != nil {
			return "", err
		}
		risen, notes = append(risen, id), append(notes, fmt.Sprintf("%s rises as a %s with %d Hit Points and follows your spoken orders.", b.Name, m.Name, hp))
		sight := true
		joining = append(joining, combat.EncounterActor{ID: id, Name: name, Ally: true, HP: hp, MaxHP: hp, Speed: m.Speeds["walk"], Size: "medium",
			Foe: &combat.FoeFacts{Summon: &summon, Space: &combat.Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none", Revision: summon.CastID}}})
	}
	if len(risen) == 0 {
		return strings.Join(told, " "), nil
	}
	if err := logRisen(ctx, tx, campaignID, "Finger of Death", risen, strings.Join(notes, " ")); err != nil {
		return "", err
	}
	if activeEncounter(encounter) {
		for _, a := range slices.Backward(joining) {
			encounter.JoinAlly(a)
		}
	}
	return strings.Join(append(notes, told...), " "), nil
}

// dueToRise is when a Wight's victim rises. Any other body is due at once.
func dueToRise(b slainBody) int {
	if mark := srd521.ReadRises(b.Data); mark != nil {
		return mark.At
	}
	return 0
}
