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

// raiseTheSlain has whoever Finger of Death killed rise as its caster's Zombie: at
// the start of the caster's next turn, or at once when there is no fight or it is
// over. The Zombie is a creature of its own, which joins a fight right after the
// caster, and the body it rose from is gone. A body that lives again, that a Gentle
// Repose protects or that turned to dust doesn't rise. The note says who rose.
func raiseTheSlain(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (string, error) {
	rows, err := tx.Query(ctx, `SELECT id,name,alive,properties FROM npcs WHERE campaign_id=$1 AND properties ? '`+srd521.RisesKey+`' ORDER BY name,id FOR UPDATE`, campaignID)
	if err != nil {
		return "", fmt.Errorf("read the slain: %w", err)
	}
	type body struct {
		ID         uuid.UUID
		Name       string
		Alive      bool
		Properties []byte
	}
	slain, err := pgx.CollectRows(rows, pgx.RowToStructByPos[body])
	if err != nil || len(slain) == 0 {
		return "", err
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return "", err
	}
	var risen []uuid.UUID
	var notes []string
	var joining []combat.EncounterActor
	for _, b := range slain {
		mark := srd521.ReadRises(b.Properties)
		if mark == nil || b.Alive || srd521.UnderGentleRepose(b.Properties, now) || srd521.LeftNoBody(b.Properties) {
			if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties-'`+srd521.RisesKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, b.ID, campaignID); err != nil {
				return "", err
			}
			continue
		}
		fighting := activeEncounter(encounter)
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
		if err := causeOfDeath(ctx, tx, campaignID, b.ID, srd521.DeathRisen); err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties-'`+srd521.RisesKey+`'-'`+srd521.AnimateRemainsKey+`'-'srd521_remains',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, b.ID, campaignID); err != nil {
			return "", err
		}
		risen, notes = append(risen, id), append(notes, fmt.Sprintf("%s rises as a %s with %d Hit Points and follows your spoken orders.", b.Name, m.Name, hp))
		sight := true
		joining = append(joining, combat.EncounterActor{ID: id, Name: name, Ally: true, HP: hp, MaxHP: hp, Speed: m.Speeds["walk"], Size: "medium",
			Foe: &combat.FoeFacts{Summon: &summon, Space: &combat.Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none", Revision: summon.CastID}}})
	}
	if len(risen) == 0 {
		return "", nil
	}
	// The player saw them rise: the rows are known to the scene.
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Finger of Death','game_action',$3,$2::uuid[] FROM session_logs WHERE campaign_id=$1`, campaignID, risen, strings.Join(notes, " ")); err != nil {
		return "", err
	}
	if activeEncounter(encounter) {
		for _, a := range slices.Backward(joining) {
			encounter.JoinAlly(a)
		}
	}
	return strings.Join(notes, " "), nil
}
