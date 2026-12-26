package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// wishImmunity makes the chosen creatures immune to what the caster named, for 8 hours.
func wishImmunity(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, action uuid.UUID, r *srd521.CohortCastReceipt) error {
	if plan.Immunity == nil || !plan.Immunity.Valid() || !game.WishReaches(pc.ID, plan.Choice, targets) {
		return ErrActionRefresh
	}
	granted := srd521.SpellImmunity{WishedImmunity: *plan.Immunity, CastID: action.String(), CasterID: pc.ID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.WishImmunitySeconds}
	for _, t := range targets {
		if err := grantImmunity(ctx, tx, campaign, t.ID, granted); err != nil {
			return err
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "is immune to " + granted.Text() + " for 8 hours"})
	}
	return nil
}

// grantImmunity stores one more immunity on a creature, without the ones that are over.
func grantImmunity(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, granted srd521.SpellImmunity) error {
	for _, holder := range []struct{ table, column string }{{"player_characters", "stats"}, {"npcs", "properties"}} {
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT COALESCE(`+holder.column+`,'{}'::jsonb) FROM `+holder.table+` WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, creature, campaign).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		all, err := srd521.DecodeSpellImmunities(raw, granted.StartedAt)
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(append(all, granted))
		if err != nil {
			return err
		}
		return guarded(ctx, tx, `UPDATE `+holder.table+` SET `+holder.column+`=jsonb_set(COALESCE(`+holder.column+`,'{}'::jsonb),ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creature, campaign, srd521.SpellImmunitiesKey, encoded)
	}
	return ErrActionRefresh
}

// spellShut reports a creature, in the fight or outside one, that is immune to a spell
// whose magic comes at it some time after the casting.
func spellShut(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, id uuid.UUID, spell string) (bool, error) {
	if !srd521.CanShut(spell) {
		return false, nil
	}
	if activeEncounter(encounter) && encounterActor(encounter, id) != nil {
		return encounter.Shuts(id, spell), nil
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return false, err
	}
	shut, err := game.SpellShut(ctx, tx, campaign, spell, now, id)
	return shut[id], err
}

// shutOut leaves the creatures that are immune to a spell out of its casting, and says so.
// The rays, darts and leaps that go to one are spent, so those targets stay, marked. It
// reports whether the spell reaches nobody because of that.
func shutOut(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, plan *game.CohortPlan, targets []game.CohortTarget, now int, r *srd521.CohortCastReceipt) ([]game.CohortTarget, bool, error) {
	if !srd521.CanShut(plan.Spell.ID) {
		return targets, false, nil
	}
	chosen := targets
	if plan.Area != nil {
		chosen = slices.Concat(targets, plan.Area.Creatures)
	}
	ids := make([]uuid.UUID, len(chosen))
	for i, t := range chosen {
		ids[i] = t.ID
	}
	shut, err := game.SpellShut(ctx, tx, campaign, plan.Spell.ID, now, ids...)
	if err != nil || len(shut) == 0 {
		return targets, false, err
	}
	var told []uuid.UUID
	tell := func(t game.CohortTarget) {
		if !slices.Contains(told, t.ID) {
			told = append(told, t.ID)
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: srd521.ShutOut(plan.Spell.ID)})
		}
	}
	left := make([]game.CohortTarget, 0, len(targets))
	reached := false
	for _, t := range targets {
		// A caster among the targets of a spell that harms stands for the spell itself.
		if t.Shut = shut[t.ID] && t.ID != caster; t.Shut {
			tell(t)
		}
		reached = reached || !t.Shut
		if !t.Shut || srd521.AimsEach(plan.Spell.ID) {
			left = append(left, t)
		}
	}
	if plan.Area != nil {
		area := *plan.Area
		area.Creatures = nil
		for _, t := range plan.Area.Creatures {
			if shut[t.ID] {
				tell(t)
			} else {
				area.Creatures = append(area.Creatures, t)
			}
		}
		plan.Area = &area
	}
	// The knife bursts beside its target all the same.
	return left, !reached && plan.Spell.ID != srd521.IceKnifeSpell, nil
}
