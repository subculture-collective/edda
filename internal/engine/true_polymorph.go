package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// castTruePolymorph turns the target of a True Polymorph that took hold, or brings the
// object to life, and says what became of it (srd521/true_polymorph.go). The caller has
// ended the caster's earlier casting (polymorphTakes) and saves cast.
func castTruePolymorph(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, plan *game.ShapePlan, target game.CohortTarget, cast *game.StoryMagic, encounter *combat.Encounter, now int) (srd521.CohortResult, error) {
	refused := srd521.CohortResult{}
	if plan == nil || len(plan.Ones) != 1 {
		return refused, ErrActionRefresh
	}
	// What the caster said is on the creature from now on.
	cast.What = ""
	shape := &srd521.Polymorphed{Spell: cast.Spell, Cast: cast.Cast.String(), Caster: pc.ID.String(), Until: cast.Until, Level: cast.Slot, Object: plan.Object()}
	result := srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name}
	if cast.Choice == srd521.TrueObject {
		if shape.Object == nil || target.Shape == nil || target.Shape.Own == nil {
			return refused, ErrActionRefresh
		}
		if err := saveCreatureShape(ctx, tx, campaign, target.ID, shape); err != nil {
			return refused, err
		}
		result.Outcome = fmt.Sprintf("becomes %s (%s), with everything it wears and carries", shape.Object.Is(), shape.Object.Facts())
	} else {
		form, err := srd521.ShapeFormRecord(plan.Ones[0].Form)
		if err != nil {
			return refused, ErrActionRefresh
		}
		shape.Form, shape.Revision = form.Slug, form.Revision
		if cast.Choice == srd521.TrueAnimate {
			if result, err = bringToLife(ctx, tx, campaign, pc, form, shape, target, encounter, now); err != nil {
				return refused, err
			}
		} else {
			if target.Shape == nil {
				return refused, ErrActionRefresh
			}
			pool, err := takeShape(ctx, tx, campaign, pc.ID, build, target.ID, target.Shape.Own == nil, shape, true, now)
			if err != nil {
				return refused, err
			}
			result.Outcome = "becomes " + form.WithArticle() + pool
		}
	}
	// The next casting is another choice.
	if err := game.ForgetStoryRuling(ctx, tx, campaign, pc.ID); err != nil || !activeEncounter(encounter) {
		return result, err
	}
	return result, syncShapes(ctx, tx, campaign, encounter, now)
}

// saveCreatureShape writes a shape on a creature that has no character sheet.
func saveCreatureShape(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, shape *srd521.Polymorphed) error {
	raw, err := json.Marshal(shape)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.PolymorphKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, id, campaign, raw)
}

// bringToLife makes a creature of an object: a row with the caster's bond, which obeys
// for an hour at most, and the object it is again when the spell ends (docs/summons.md).
// It joins an active encounter right after the caster.
func bringToLife(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, form srd521.CreatureForm, shape *srd521.Polymorphed, target game.CohortTarget, encounter *combat.Encounter, now int) (srd521.CohortResult, error) {
	if shape.Object == nil || pc.CurrentLocationID == nil || target.Kind != "objects" {
		return srd521.CohortResult{}, ErrActionRefresh
	}
	summon, m, err := srd521.NewTransformedObject(form.Slug, shape.Object.Size, pc.ID.String(), shape.Cast, now)
	if err != nil {
		return srd521.CohortResult{}, ErrActionRefresh
	}
	bond, err := json.Marshal(summon)
	if err != nil {
		return srd521.CohortResult{}, err
	}
	facts, err := game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: target.Distance, Cover: "none"}, summon.Roster())
	if err != nil {
		return srd521.CohortResult{}, err
	}
	marker, err := json.Marshal(shape)
	if err != nil {
		return srd521.CohortResult{}, err
	}
	name, hp, id := fmt.Sprintf("%s (%s)", m.Name, shape.Object.Name), m.HP.Average, uuid.Nil
	if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,$2,$3,$4,jsonb_build_object('`+srd521.SummonKey+`',$5::jsonb,'srd521_target',$6::jsonb,'`+srd521.PolymorphKey+`',$7::jsonb)) RETURNING id`, campaign, name, hp, *pc.CurrentLocationID, bond, facts, marker).Scan(&id); err != nil {
		return srd521.CohortResult{}, err
	}
	// The player saw it come to life: the row is known to the scene.
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'True Polymorph','game_action','An object comes to life.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, campaign, []uuid.UUID{id}); err != nil {
		return srd521.CohortResult{}, err
	}
	if activeEncounter(encounter) {
		feet, sight := target.Distance, true
		start, err := encounterFoe(game.MartialTarget{ID: id, Name: name, HP: hp, Foe: summon.Roster(), Summon: &summon, Space: combat.Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none", Revision: summon.CastID}})
		if err != nil {
			return srd521.CohortResult{}, ErrActionRefresh
		}
		encounter.JoinAlly(companionActor(start))
	}
	return srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: fmt.Sprintf("comes to life %d feet from you with AC %d and %d Hit Points", target.Distance, m.AC, hp), HPAfter: &hp}, nil
}

// breaksOff ends what the caster concentrated on until a new cast took its
// Concentration, in memory only so far. Its own shape is part of build.
func breaksOff(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, build *srd521.Build, before *srd521.Concentration) error {
	if before == nil {
		return nil
	}
	if p := build.Polymorph; p != nil && p.Cast == before.ID {
		build.Polymorph = nil
	}
	_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats #- '{srd521,casting,concentration}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, caster, campaign, before.ID)
	return err
}
