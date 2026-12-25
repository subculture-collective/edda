package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// WindWalker is a creature that a live Wind Walk holds, with the spell on it.
type WindWalker struct {
	ID       uuid.UUID
	Name     string
	Party    bool
	Alive    bool
	Location *uuid.UUID
	Walk     srd521.WindWalk
}

// WindWalkPlan is what a creature's own change of form does: who changes, the actor first.
type WindWalkPlan struct {
	Who []WindWalker
	// Cloud says that they become clouds.
	Cloud bool
}

// windWalkRows reads a creature's Wind Walk as srd521.WindWalkOn does.
const windWalkRows = `SELECT id,name,true AS party,hp>0 AS alive,current_location_id AS location,jsonb_build_object('` + srd521.WindWalkKey + `',stats->'` + srd521.WindWalkKey + `') AS walk FROM player_characters WHERE campaign_id=$1 AND stats ? '` + srd521.WindWalkKey + `'
UNION ALL SELECT id,name,false,alive AND COALESCE(hp,1)>0,location_id,jsonb_build_object('` + srd521.WindWalkKey + `',properties->'` + srd521.WindWalkKey + `') FROM npcs WHERE campaign_id=$1 AND properties ? '` + srd521.WindWalkKey + `'`

// windWalkers are the creatures of the campaign that a Wind Walk holds at campaign second
// now, the characters first.
func windWalkers(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int) ([]WindWalker, error) {
	rows, err := database.Query(ctx, `SELECT * FROM (`+windWalkRows+`) w ORDER BY party DESC,name,id`, campaign)
	if err != nil {
		return nil, fmt.Errorf("read who Wind Walk holds: %w", err)
	}
	defer rows.Close()
	var out []WindWalker
	for rows.Next() {
		var w WindWalker
		var stored []byte
		if err := rows.Scan(&w.ID, &w.Name, &w.Party, &w.Alive, &w.Location, &stored); err != nil {
			return nil, err
		}
		if walk := srd521.WindWalkOn(stored, now); walk != nil {
			w.Walk = *walk
			out = append(out, w)
		}
	}
	return out, rows.Err()
}

// ReadWindWalk is the live Wind Walk on one creature of the campaign, or nil.
func ReadWindWalk(ctx context.Context, database statedb.DBTX, campaign, creature uuid.UUID, now int) (*srd521.WindWalk, error) {
	var stored []byte
	err := database.QueryRow(ctx, `SELECT walk FROM (`+windWalkRows+`) w WHERE id=$2`, campaign, creature).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return srd521.WindWalkOn(stored, now), err
}

// SaveWindWalk puts a Wind Walk on a creature, in place of an earlier one.
func SaveWindWalk(ctx context.Context, database statedb.DBTX, campaign, creature uuid.UUID, walk srd521.WindWalk) error {
	raw, err := json.Marshal(walk)
	if err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE player_characters SET stats=jsonb_set(stats,'{` + srd521.WindWalkKey + `}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`,
		`UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{` + srd521.WindWalkKey + `}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`,
	} {
		if _, err := database.Exec(ctx, q, creature, campaign, raw); err != nil {
			return fmt.Errorf("save Wind Walk on a creature: %w", err)
		}
	}
	return nil
}

// EndWindWalk ends one casting of Wind Walk at campaign second now, on one creature or on
// everybody it holds when creature is uuid.Nil. Whoever is in the air as a cloud sinks to
// the ground.
func EndWindWalk(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, cast string, creature uuid.UUID, now int) error {
	for _, q := range []string{
		`UPDATE player_characters SET stats=jsonb_set(stats,'{` + srd521.WindWalkKey + `,until}',to_jsonb($4::int)),updated_at=clock_timestamp() WHERE campaign_id=$1 AND stats#>>'{` + srd521.WindWalkKey + `,cast_id}'=$2 AND ($3='` + noCreature + `'::uuid OR id=$3)`,
		`UPDATE npcs SET properties=jsonb_set(properties,'{` + srd521.WindWalkKey + `,until}',to_jsonb($4::int)),updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties#>>'{` + srd521.WindWalkKey + `,cast_id}'=$2 AND ($3='` + noCreature + `'::uuid OR id=$3)`,
	} {
		if _, err := database.Exec(ctx, q, campaign, cast, creature, now); err != nil {
			return fmt.Errorf("end Wind Walk: %w", err)
		}
	}
	return db.ExpireCastingEffects(ctx, database, campaign)
}

// endWindWalkNow ends one casting of Wind Walk on everybody it holds.
func endWindWalkNow(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, cast string) error {
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return err
	}
	return EndWindWalk(ctx, database, campaign, cast, uuid.Nil, now)
}

const noCreature = "00000000-0000-0000-0000-000000000000"

// LeaveWindWalk ends the Wind Walk a caster cast on one creature, and with the last one the
// caster's record of it.
func LeaveWindWalk(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, cast string, creature uuid.UUID, now int) error {
	live, _, _, err := readStoryMagic(ctx, database, campaign, caster, now, true)
	if err != nil {
		return err
	}
	for i := range live {
		if live[i].Cast.String() == cast {
			live[i].Wind = slices.DeleteFunc(slices.Clone(live[i].Wind), func(one EtherealOne) bool { return one.ID == creature })
		}
	}
	if err := SaveStoryMagic(ctx, database, campaign, caster, live); err != nil {
		return err
	}
	return EndWindWalk(ctx, database, campaign, cast, creature, now)
}

// cloudCosts are the parts of a turn that a cloud spends only to Dash or to change its form.
var cloudCosts = []string{"action", "magic-action", "attack-action", "utilize-action", "bonus-action", "reaction", "attack", "extra-attack", "horse-action"}

// cloudGate names why a character that Wind Walk makes a cloud can't take intent, or "".
func cloudGate(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) (string, error) {
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil || !srd521.WindWalkOn(pc.Stats, now).IsCloud(now) {
		return "", err
	}
	return cloudRefuses(pc.ID, intent, result.Preview.Costs), nil
}

// cloudRefuses is why a cloud can't take intent, or "".
func cloudRefuses(actor uuid.UUID, intent ActionIntent, costs []ActionCost) string {
	switch intent.Kind {
	case srd521.WindWalkTurn, combat.EncounterDash, combat.EncounterBonusDash, combat.EncounterStepDash:
		return ""
	case srd521.TravelHour, srd521.DeepWaterSwimHour:
		return srd521.WindWalkHourReason
	}
	switch reason := mistRefuses(actor, intent); {
	case reason == srd521.GaseousFormMoveReason:
		return srd521.WindWalkMoveReason
	case reason != "", slices.ContainsFunc(costs, func(c ActionCost) bool { return slices.Contains(cloudCosts, c.ResourceID) }):
		return srd521.WindWalkReason
	}
	return ""
}

// prepareWindWalkTurn previews a walker's change into a cloud or back into its own shape.
// In a fight that takes the actor's Magic action, and the rest of the minute passes round
// by round. Outside one the minute passes at once, and the actor's companions can change
// with it.
func prepareWindWalkTurn(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "Wind Walk doesn't hold you."
	all := intent.EntryID == srd521.WindWalkAll
	if intent != (ActionIntent{ActorID: intent.ActorID, Kind: srd521.WindWalkTurn, EntryID: intent.EntryID}) || intent.EntryID != "" && !all {
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	now := result.Clock
	walkers, err := windWalkers(ctx, database, campaign.ID, now)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(walkers, func(w WindWalker) bool { return w.ID == pc.ID })
	if i < 0 {
		return result, nil
	}
	own := walkers[i]
	plan := &WindWalkPlan{Who: []WindWalker{own}, Cloud: !own.Walk.IsCloud(now)}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	fight := encounter != nil && encounter.Status == "active"
	switch {
	case own.Walk.Changing(now):
		p.Reason = "Your change is under way. It is complete in " + srd521.TimeLeft(own.Walk.Turning-now) + "."
	case plan.Cloud && own.Walk.Until-now <= srd521.WindWalkTurnSeconds:
		p.Reason = "Wind Walk ends before you would be a cloud again."
	case fight && all:
		p.Reason = "In a fight each creature changes its own form, with an action of its own."
	default:
		p.Reason = ""
	}
	if p.Reason == "" && fight {
		p.Reason = speciesTurnReason(encounter, pc.ID, srd521.WindWalkTurn)
		result.Encounter = encounter
	}
	if p.Reason != "" {
		return result, nil
	}
	if all {
		for _, w := range walkers {
			if w.ID != pc.ID && w.Alive && w.Walk.Cast == own.Walk.Cast && w.Walk.Cloud == own.Walk.Cloud && w.Location != nil && own.Location != nil && *w.Location == *own.Location {
				plan.Who = append(plan.Who, w)
			}
		}
	}
	result.WindWalk = plan
	encoded, err := json.Marshal([]any{p.ExpectedRevision, now, encounter, plan, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("%s-v1:%x", srd521.WindWalkTurn, sha256.Sum256(encoded))
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.SourceID(srd521.WindWalkSpell)}
	p.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
	p.Options = windWalkOptions(plan, fight, HasFlyLanding(pc.Stats))
	if !fight {
		p.Costs = append(p.Costs, ActionCost{ResourceID: "campaign-minute", Amount: 1})
	}
	p.Available = true
	return result, nil
}

// windWalkOptions say in the preview what a change of form does.
func windWalkOptions(plan *WindWalkPlan, fight, aloft bool) []string {
	form := "take your own shape again"
	if plan.Cloud {
		form = "become a wisp of cloud"
	}
	out := []string{fmt.Sprintf("You %s with a Magic action. It takes 1 minute.", form)}
	names := []string{}
	for _, w := range plan.Who[1:] {
		names = append(names, w.Name)
	}
	if len(names) > 0 {
		out = append(out, "With you: "+joinNames(names)+".")
	}
	if fight && !plan.Cloud {
		out = append(out, "You are Stunned until it is done, ten rounds from now.")
	}
	if aloft && !plan.Cloud {
		out = append(out, "You are in the air: unless something else holds you up, you fall when it is done.")
	}
	return out
}

// windWalkLines tell the storyteller about the Wind Walk on a character, and about the
// other creatures that a Wind Walk of its own holds.
func windWalkLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	walkers, err := windWalkers(ctx, database, campaign, now)
	if err != nil {
		return nil, err
	}
	var out, clouds, own []string
	for _, w := range walkers {
		left := srd521.TimeLeft(w.Walk.Until - now)
		switch {
		case w.ID == actor && w.Walk.IsCloud(now):
			out = append(out, "is a wisp of cloud (Wind Walk, "+left+" left): it flies 300 feet a turn, about 30 miles in an hour, hovers and can still speak, but all it can do is move, Dash or begin to take its own shape again, which takes 1 minute")
		case w.ID == actor:
			out = append(out, "has its own shape and can become a wisp of cloud again with an action and 1 minute (Wind Walk, "+left+" left)")
		case w.Walk.Caster != actor.String():
		case w.Walk.IsCloud(now):
			clouds = append(clouds, w.Name)
		default:
			own = append(own, w.Name)
		}
	}
	if len(clouds) > 0 {
		out = append(out, "holds others with its Wind Walk as wisps of cloud: "+joinNames(clouds))
	}
	if len(own) > 0 {
		out = append(out, "holds others with its Wind Walk that have their own shape now: "+joinNames(own))
	}
	return out, nil
}
