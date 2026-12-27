package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmFamiliar commits a Find Familiar choice (docs/summons.md): the
// casting, which makes the caster's one familiar or has the existing one adopt
// the new form, or a follow-up on the living familiar. Everything is read
// again under lock, so a changed ruling or familiar refreshes the action.
func confirmFamiliar(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, request PreparedAction, r *srd521.CohortCastReceipt) error {
	f, err := game.ReadFamiliar(ctx, tx, campaignID, pc, true)
	if err != nil {
		return ErrActionRefresh
	}
	space, _ := game.ReadFamiliarSpace(pc.Stats, pc.CurrentLocationID)
	result := func(id uuid.UUID, name, outcome string, hp *int) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: outcome, HPAfter: hp})
	}
	bond := func(s srd521.Summon) ([]byte, error) { return json.Marshal(s) }

	switch plan.Choice {
	case srd521.CohortFamiliarSenses:
		if f == nil || !f.Alive || f.Summon.Dismissed {
			return ErrActionRefresh
		}
		senses, err := f.Summon.ShareSenses()
		if err != nil {
			return ErrActionRefresh
		}
		result(f.Target.ID, f.Target.Name, senseOutcome(senses, f.Present, f.Distance), nil)
	case srd521.CohortFamiliarDismiss:
		if f == nil || !f.Present {
			return ErrActionRefresh
		}
		dismissed, err := f.Summon.Dismiss()
		if err != nil {
			return ErrActionRefresh
		}
		encoded, err := bond(dismissed)
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE npcs SET location_id=NULL,properties=jsonb_set(properties,'{`+srd521.SummonKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`, encoded, f.Target.ID, campaignID); err != nil {
			return err
		}
		result(f.Target.ID, f.Target.Name, "disappears into a pocket dimension; anything it was wearing or carrying stays where it was. A Magic action brings it back within 30 feet", nil)
	case srd521.CohortFamiliarDismissForever:
		if f == nil || !f.Present {
			return ErrActionRefresh
		}
		if err := guarded(ctx, tx, `UPDATE npcs SET alive=false,hp=0,location_id=NULL,properties=properties-'`+srd521.SummonKey+`'-'srd521_target',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, f.Target.ID, campaignID); err != nil {
			return err
		}
		result(f.Target.ID, f.Target.Name, "is dismissed forever; anything it was wearing or carrying stays where it was. Find Familiar makes a new one", nil)
	case srd521.CohortFamiliarReappear:
		if f == nil || !f.Summon.Dismissed || space == nil || !space.CanAppear(srd521.FamiliarRecallFeet) || pc.CurrentLocationID == nil {
			return ErrActionRefresh
		}
		back, err := f.Summon.Reappear(*space)
		if err != nil {
			return ErrActionRefresh
		}
		encoded, err := bond(back)
		if err != nil {
			return err
		}
		facts, err := game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: space.DistanceFeet, Cover: "none"}, back.Roster())
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE npcs SET location_id=$1,properties=jsonb_set(properties,'{`+srd521.SummonKey+`}',$2::jsonb)||jsonb_build_object('srd521_target',$3::jsonb),updated_at=clock_timestamp() WHERE id=$4 AND campaign_id=$5 AND alive`, *pc.CurrentLocationID, encoded, facts, f.Target.ID, campaignID); err != nil {
			return err
		}
		result(f.Target.ID, f.Target.Name, fmt.Sprintf("reappears in an unoccupied space %d feet from you", space.DistanceFeet), nil)
	default:
		return castFamiliar(ctx, tx, campaignID, pc, plan, f, space, request, r)
	}
	return nil
}

// castFamiliar makes the familiar of a casting. The incense is consumed. With
// no familiar a new row appears in the ruled space; with one, in whatever
// state, that row adopts the chosen form: the same identity and control, the
// new form's statistics at their printed Hit Points, nothing of the old form.
func castFamiliar(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, f *game.FamiliarRow, space *srd521.FamiliarSpace, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if space == nil || !space.CanAppear(srd521.FamiliarRangeFeet) || pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	if !srd521.WildCompanionCast(plan.Choice) {
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return err
		}
	}
	var summon srd521.Summon
	var m srd521.Monster
	var err error
	id := uuid.Nil
	if f == nil {
		summon, m, err = srd521.NewFamiliar(plan.Choice, pc.ID.String(), request.ActionID.String())
	} else {
		summon, m, err = f.Summon.Adopt(plan.Choice, pc.ID.String(), request.ActionID.String())
		id = f.Target.ID
	}
	if err != nil {
		return ErrActionRefresh
	}
	facts, err := game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: space.DistanceFeet, Cover: "none"}, summon.Roster())
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(summon)
	if err != nil {
		return err
	}
	name := pc.Name + "'s familiar (" + m.Name + ")"
	if summon.Type != "" {
		name = pc.Name + "'s familiar (" + m.Name + ", " + summon.Type + ")"
	}
	hp := m.HP.Average
	outcome := fmt.Sprintf("appears as a %s with %d Hit Points in an unoccupied space %d feet from you; it acts on its own turn, can't attack, and you communicate telepathically within 100 feet", familiarWhat(m, summon), hp, space.DistanceFeet)
	if summon.Investment != "" {
		outcome = fmt.Sprintf("appears as a %s with %d Hit Points in an unoccupied space %d feet from you, with a %s Speed of %d feet from Investment of the Chain Master; it acts on its own turn, attacks only on your Bonus Action command, and you communicate telepathically within 100 feet", familiarWhat(m, summon), hp, space.DistanceFeet, strings.ToUpper(summon.Investment[:1])+summon.Investment[1:], m.Speeds[summon.Investment])
	}
	outcome += "; in a fight it takes the Help action when you tell it to"
	if len(summon.BlockOrders()) > 0 {
		outcome += ", or an action of its stat block"
	}
	if f != nil {
		if err := guarded(ctx, tx, `UPDATE npcs SET name=$1,alive=true,hp=$2,location_id=$3,properties=(properties-'`+srd521.DeathRecordKey+`'-'`+srd521.ResistancesKey+`')||jsonb_build_object('`+srd521.SummonKey+`',$4::jsonb,'srd521_target',$5::jsonb),updated_at=clock_timestamp() WHERE id=$6 AND campaign_id=$7`, name, hp, *pc.CurrentLocationID, encoded, facts, id, campaignID); err != nil {
			return err
		}
		outcome = "adopts the new form: " + outcome
	} else {
		if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,$2,$3,$4,jsonb_build_object('`+srd521.SummonKey+`',$5::jsonb,'srd521_target',$6::jsonb)) RETURNING id`, campaignID, name, hp, *pc.CurrentLocationID, encoded, facts).Scan(&id); err != nil {
			return err
		}
		// The player saw it appear: record the NPC as met, so it is known to
		// the scene and joins the caster's encounters.
		if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Find Familiar','game_action','A familiar appears.',ARRAY[$2]::uuid[] FROM session_logs WHERE campaign_id=$1`, campaignID, id); err != nil {
			return err
		}
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: outcome, HPAfter: &hp})
	return nil
}

// familiarWhat names the form with its chosen type.
func familiarWhat(m srd521.Monster, s srd521.Summon) string {
	if s.Type == "" {
		return m.Name
	}
	return strings.ToUpper(s.Type[:1]) + s.Type[1:] + " " + m.Name
}

// senseOutcome tells what sharing a familiar's senses discloses: only the
// special senses its stat block prints, and whether the two are in telepathic
// range. The scene it perceives is the GM's to describe.
func senseOutcome(s srd521.FamiliarSenses, present bool, distance int) string {
	var special []string
	for sense, feet := range s.Special {
		special = append(special, fmt.Sprintf("%s %d feet", sense, feet))
	}
	slices.Sort(special)
	senses := "no special senses"
	if len(special) > 0 {
		senses = strings.Join(special, ", ")
	}
	contact := "its distance is not ruled, so no telepathic range is known"
	if present {
		contact = "out of telepathic range"
		if srd521.FamiliarTelepathy(distance).Telepathy {
			contact = "within 100 feet: you communicate telepathically"
		}
	}
	return fmt.Sprintf("you see through its eyes and hear what it hears until the start of your next turn, with the benefit of its special senses (%s); %s", senses, contact)
}

// endWildCompanionOnLongRest removes the Druid's Wild Companion familiar,
// dismissed or not, when a Long Rest completes.
func endWildCompanionOnLongRest(ctx context.Context, tx pgx.Tx, campaignID, casterID uuid.UUID, effect *srd521.EffectReceipt) error {
	if effect == nil || effect.Recharge == nil || effect.Recharge.Event != srd521.LongRestCompleted {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET alive=false,hp=0,location_id=NULL,properties=properties-'`+srd521.SummonKey+`'-'srd521_target',updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'caster_id'=$2 AND properties->'`+srd521.SummonKey+`'->>'wild_companion'='true'`, campaignID, casterID.String())
	if err == nil && tag.RowsAffected() > 0 {
		effect.Reason += " The Wild Companion familiar disappears."
	}
	return err
}

// guarded runs an update that must change exactly one row.
func guarded(ctx context.Context, tx pgx.Tx, sql string, args ...any) error {
	tag, err := tx.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return err
}
