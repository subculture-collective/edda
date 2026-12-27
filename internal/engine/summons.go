package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// summonDamage is the damage a summoned creature takes from attack's hit
// (docs/summons.md): its stat block's Vulnerability or Immunity first, then a
// Zombie's Undead Fortitude when the damage would drop it to 0 Hit Points.
// Each is recorded on the attack. Any other target takes the attack's damage.
func summonDamage(s *srd521.Summon, hp int, attack *srd521.AttackReceipt, dice srd521.Dice) (int, error) {
	if s == nil {
		return attack.Damage, nil
	}
	amount := srd521.SummonDamage(*s, attack.DamageType, attack.Damage)
	switch {
	case amount > attack.Damage:
		attack.Defense = "Vulnerability to " + attack.DamageType + " damage: doubled"
	case amount < attack.Damage && srd521.SummonDamage(*s, attack.DamageType, 100) > 0:
		attack.Defense = "Resistance to " + attack.DamageType + " damage: halved"
	case amount < attack.Damage:
		attack.Defense = "Immunity to " + attack.DamageType + " damage"
	}
	if s.Kind != srd521.SummonZombie || amount < hp {
		return amount, nil
	}
	fortitude, err := srd521.ResolveUndeadFortitude(srd521.ZombieProfile{Version: s.Version, ActionID: "slam"}, hp, amount, attack.DamageType, attack.Outcome == "critical-hit", dice)
	if err != nil {
		return 0, ErrActionRefresh
	}
	attack.UndeadFortitude = fortitude
	return hp - fortitude.HPAfter, nil
}

// summonTraitsKey marks the damage of a blow that summonDamage has already
// settled, so mitigate doesn't count the creature's traits twice.
type summonTraitsKey struct{}

func withSummonTraits(ctx context.Context) context.Context {
	return context.WithValue(ctx, summonTraitsKey{}, true)
}

func summonTraitsApplied(ctx context.Context) bool {
	applied, _ := ctx.Value(summonTraitsKey{}).(bool)
	return applied
}

// confirmRaising raises each chosen remains under the caster's control for 24
// hours: with Animate Dead as a Skeleton (bones) or a Zombie (corpse), with Create
// Undead as the kind its choice names. The reassert choice instead renews that
// control over each chosen creature. The row keeps its identity; the remains'
// ruling becomes the creature's ally ruling.
func confirmRaising(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	create := plan.Spell.ID == srd521.CreateUndeadSpell
	if len(targets) > plan.MaxTargets || !create && len(targets) > srd521.AnimateDeadCount(r.SlotLevel, plan.Choice == srd521.CohortReassert) {
		return ErrActionRefresh
	}
	for _, t := range targets {
		var properties []byte
		if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&properties); err != nil {
			return err
		}
		var stored map[string]json.RawMessage
		if err := json.Unmarshal(properties, &stored); err != nil {
			return ErrActionRefresh
		}
		if plan.Choice == srd521.CohortReassert {
			summon, err := srd521.DecodeSummon(stored[srd521.SummonKey])
			if err != nil || summon == nil {
				return ErrActionRefresh
			}
			renewed, err := summon.Reassert(pc.ID.String(), r.TimeBefore, r.TimeAfter)
			if err != nil {
				return ErrActionRefresh
			}
			encoded, err := json.Marshal(renewed)
			if err != nil {
				return err
			}
			if tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.SummonKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`, encoded, t.ID, campaignID); err != nil || tag.RowsAffected() != 1 {
				return refreshOr(err)
			}
			// A Wight that still obeys keeps its Zombies obeying.
			if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.SummonKey+`,controlled_until}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE campaign_id=$2 AND properties#>>'{`+srd521.SummonKey+`,wight}'=$3::text`, renewed.ControlledUntil, campaignID, t.ID.String()); err != nil {
				return err
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "your control is reasserted for another 24 hours"})
			continue
		}
		remains, err := srd521.DecodeAnimateRemains(stored[srd521.AnimateRemainsKey])
		if err != nil || srd521.UnderGentleRepose(properties, r.TimeAfter) {
			return ErrActionRefresh
		}
		var summon srd521.Summon
		var m srd521.Monster
		if create {
			summon, m, err = srd521.NewCreateUndeadSummon(remains, srd521.UndeadKind(plan.Choice), pc.ID.String(), request.ActionID.String(), r.TimeAfter)
		} else {
			summon, m, err = srd521.NewAnimateDeadSummon(remains, pc.ID.String(), request.ActionID.String(), r.TimeAfter)
		}
		if err != nil {
			return ErrActionRefresh
		}
		bond, err := json.Marshal(summon)
		if err != nil {
			return err
		}
		facts, err := game.SummonTargetFacts(pc.ID, t, summon.Roster())
		if err != nil {
			return err
		}
		name := t.Name + " (" + m.Name + ")"
		hp := m.HP.Average
		// The dead creature's own rulings describe what it was; the creature
		// it becomes has only its stat block and its caster's ruling.
		if tag, err := tx.Exec(ctx, `UPDATE npcs SET alive=true,hp=$1,name=$2,properties=(properties-'srd521_remains'-'`+srd521.DeathRecordKey+`'-'srd521_gentle_repose'-'`+srd521.SpeakDeadTargetKey+`'-'`+srd521.AnimateRemainsKey+`'-'`+srd521.ResistancesKey+`'-'srd521_wisdom_save'-'srd521_physical_saves'-'srd521_spell_target')||jsonb_build_object('`+srd521.SummonKey+`',$3::jsonb,'srd521_target',$4::jsonb),updated_at=clock_timestamp() WHERE id=$5 AND campaign_id=$6 AND NOT alive`, hp, name, bond, facts, t.ID, campaignID); err != nil || tag.RowsAffected() != 1 {
			return refreshOr(err)
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("rises as a %s with %d Hit Points, under your control for 24 hours", m.Name, hp), HPAfter: &hp})
	}
	return nil
}

// refreshOr is err, or ErrActionRefresh when a guarded write changed nothing.
func refreshOr(err error) error {
	if err != nil {
		return err
	}
	return ErrActionRefresh
}
