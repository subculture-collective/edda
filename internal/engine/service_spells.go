package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// castService binds the creature that a Planar Binding targets, or makes the copy of a
// Simulacrum, and says what became of it (srd521/service_spells.go). cast names the servant
// afterwards, unless the target saved. The caller saves cast.
func castService(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, story *game.StoryPlan, target game.CohortTarget, cast *game.StoryMagic, dc int, encounter *combat.Encounter, dice srd521.Dice) (srd521.CohortResult, error) {
	result := srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name}
	plan := story.Servant
	if plan == nil || target.Shape == nil && cast.Spell != srd521.PlanarAllySpell || activeEncounter(encounter) {
		return result, ErrActionRefresh
	}
	// The next casting is another choice.
	if err := game.ForgetStoryRuling(ctx, tx, campaign, pc.ID); err != nil {
		return result, err
	}
	if cast.Spell == srd521.PlanarAllySpell {
		return callAlly(ctx, tx, campaign, pc, plan, cast)
	}
	if cast.Spell == srd521.SimulacrumSpell {
		return copyCreature(ctx, tx, campaign, pc, plan, target, cast)
	}
	if !target.Shape.Willing {
		saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, target.ID, "charisma", target.Cover, dc, encounter)
		if err != nil {
			return result, err
		}
		// The receipt says how it went, not the target's own numbers.
		roll, err := saver.Save.Roll(dice)
		if err != nil {
			return result, err
		}
		if roll.Success {
			result.Outcome = "succeeds on its Charisma saving throw and isn't bound"
			return result, nil
		}
		result.Outcome = "fails its Charisma saving throw. "
	}
	summon, err := srd521.NewBoundCreature(plan.Slug, pc.ID.String(), cast.Cast.String(), cast.Until)
	if err != nil {
		return result, ErrActionRefresh
	}
	summon.Stays = plan.Stays
	bond, facts, err := servantFacts(pc.ID, target.Distance, summon)
	if err != nil {
		return result, err
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET hp=COALESCE(hp,$3),properties=COALESCE(properties,'{}'::jsonb)||jsonb_build_object('`+srd521.SummonKey+`',$4::jsonb,'srd521_target',$5::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, target.ID, campaign, plan.MaxHP, bond, facts); err != nil {
		return result, err
	}
	cast.Servant = &game.ServantRecord{ID: target.ID, Name: target.Name}
	if result.Outcome += "It is bound to serve you"; target.Shape.Willing {
		result.Outcome = "is bound to serve you"
	}
	return result, nil
}

// copyCreature makes the simulacrum of a target: a row of its own with the statistics the
// target has now. Settling melts the caster's earlier one once its record is gone.
func copyCreature(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.ServantPlan, target game.CohortTarget, cast *game.StoryMagic) (srd521.CohortResult, error) {
	refused := srd521.CohortResult{}
	summon, m, err := srd521.NewSimulacrum(plan.Slug, plan.Size, plan.MaxHP, pc.ID.String(), cast.Cast.String())
	if err != nil || pc.CurrentLocationID == nil {
		return refused, ErrActionRefresh
	}
	summon.Stays = plan.Stays
	bond, facts, err := servantFacts(pc.ID, target.Distance, summon)
	if err != nil {
		return refused, err
	}
	hp, id, name := m.HP.Average, uuid.Nil, "Simulacrum of "+target.Name
	if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,description,disposition,hp,location_id,properties)
		SELECT $1,$2,$3,100,$4,$5,jsonb_build_object('`+srd521.SummonKey+`',$6::jsonb,'srd521_target',$7::jsonb)||COALESCE(jsonb_build_object('`+srd521.TrainingKey+`',NULLIF(properties->'`+srd521.TrainingKey+`','null'::jsonb)),'{}') FROM npcs WHERE id=$8 AND campaign_id=$1 RETURNING id`,
		campaign, name, fmt.Sprintf("A copy of %s that %s made of ice and snow.", target.Name, pc.Name), hp, *pc.CurrentLocationID, bond, facts, target.ID).Scan(&id); err != nil {
		return refused, err
	}
	if err := logSummoned(ctx, tx, campaign, "Simulacrum", "A copy takes shape out of the snow.", id); err != nil {
		return refused, err
	}
	cast.Servant = &game.ServantRecord{ID: id, Name: name, Of: target.Name, Friends: plan.Friends}
	return srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: fmt.Sprintf("takes shape out of the snow: a Construct with AC %d and %d Hit Points", m.AC, hp), HPAfter: &hp}, nil
}

// syncServants brings an encounter in line with who still serves: a simulacrum whose spell
// is over has melted, and a bound creature takes no more orders. An ally that goes home is
// settleFleeting's to tell of.
func syncServants(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) error {
	for _, a := range encounter.Allies() {
		if a.HP <= 0 || a.Foe == nil || a.Foe.Summon == nil || !a.Foe.Summon.Serves() || a.Foe.Summon.Hired() || a.Foe.Summon.Released() {
			continue
		}
		var serves bool
		if err := tx.QueryRow(ctx, `SELECT COALESCE(properties->'`+srd521.SummonKey+`'->>'cast_id','')=$3 FROM npcs WHERE id=$1 AND campaign_id=$2`, a.ID, campaign, a.Foe.Summon.CastID).Scan(&serves); err != nil {
			return err
		}
		switch {
		case serves:
		case a.Foe.Summon.Copied():
			encounter.SetHP(a.ID, 0)
		default:
			encounter.ReleaseServant(a.ID)
		}
	}
	return nil
}

// onlyRepaired is what healing does for a simulacrum.
const onlyRepaired = "can't regain Hit Points: only a repair after its maker's Long Rest mends a simulacrum"

// isSimulacrum reports a creature that Simulacrum made.
func isSimulacrum(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, t game.CohortTarget) (bool, error) {
	if t.Kind != "creature" {
		return false, nil
	}
	var made bool
	err := tx.QueryRow(ctx, `SELECT COALESCE(properties->'`+srd521.SummonKey+`'->>'source','')=$3 FROM npcs WHERE id=$1 AND campaign_id=$2`, t.ID, campaign, srd521.SimulacrumSpell).Scan(&made)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrActionRefresh
	}
	return made, err
}

// servantFacts are a servant's bond and its ruling as its caster's ally, for its row.
func servantFacts(caster uuid.UUID, feet int, summon srd521.Summon) (bond, facts []byte, err error) {
	if bond, err = json.Marshal(summon); err != nil {
		return nil, nil, err
	}
	facts, err = game.SummonTargetFacts(caster, game.CohortTarget{Distance: feet, Cover: "none"}, summon.Roster())
	return bond, facts, err
}

// useServant gives the servant of m another order, mends a simulacrum, or takes an ally into
// service at campaign second now.
func useServant(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, story *game.StoryPlan, choice string, m *game.StoryMagic, now int) (srd521.CohortResult, error) {
	s, plan := m.Servant, story.Servant
	if s == nil || plan == nil {
		return srd521.CohortResult{}, ErrActionRefresh
	}
	result := srd521.CohortResult{TargetID: s.ID.String(), Target: s.Name}
	if err := game.ForgetStoryRuling(ctx, tx, campaign, pc.ID); err != nil {
		return result, err
	}
	if choice == srd521.StoryOrder {
		m.What, s.Friends = story.Ruling.What, plan.Friends
		result.Outcome = "follows a new order: “" + m.What + "”"
		return result, guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.SummonKey+`,stays}',to_jsonb($3::boolean)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive AND properties->'`+srd521.SummonKey+`'->>'cast_id'=$4`, s.ID, campaign, plan.Stays, m.Cast.String())
	}
	if choice == srd521.StoryRepair && (plan.Coins == nil || plan.Points < 1) {
		return result, ErrActionRefresh
	}
	if plan.Coins == nil {
		return hireAlly(ctx, tx, campaign, pc, plan, story.Ruling.What, m, now)
	}
	if paid, err := game.WriteCoinHolding(ctx, tx, campaign, pc.ID, plan.Coins, plan.After); err != nil || !paid {
		if err == nil {
			err = ErrActionRefresh
		}
		return result, err
	}
	if choice == srd521.StoryBargain {
		return hireAlly(ctx, tx, campaign, pc, plan, story.Ruling.What, m, now)
	}
	var hp int
	if err := tx.QueryRow(ctx, `UPDATE npcs SET hp=hp+$3,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive AND hp+$3<=$4 RETURNING hp`, s.ID, campaign, plan.Points, plan.MaxHP).Scan(&hp); err != nil {
		return result, ErrActionRefresh
	}
	result.Outcome = fmt.Sprintf("regains %d Hit Points for components worth %d GP, and has %d of %d", plan.Points, plan.Points*srd521.SimulacrumPointGP, hp, plan.MaxHP)
	result.HPAfter = &hp
	return result, nil
}
