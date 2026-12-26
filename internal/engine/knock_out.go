package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Knocking Out a Creature (internal/rules/srd521/knock_out.go). The attack arms
// a strike for its own target; the damage commit then leaves the creature at 1
// Hit Point instead of 0. The creature's Unconscious condition and its Short
// Rest are saved in its properties, because NPC conditions otherwise last only
// as long as an encounter.

// knockOutKey holds the armed strike of one melee hit.
type knockOutKey struct{}

// knockOutStrike is one melee hit whose attacker chose to knock its target
// out. done is set once damage of that hit would have reduced it to 0.
type knockOutStrike struct {
	target uuid.UUID
	done   bool
}

// withKnockOut returns a context for the damage of one melee hit on target.
// Damage to any other creature, and any damage outside that context, is
// unaffected.
func withKnockOut(ctx context.Context, target uuid.UUID) (context.Context, *knockOutStrike) {
	strike := &knockOutStrike{target: target}
	return context.WithValue(ctx, knockOutKey{}, strike), strike
}

// knocksOut reports that damage would reduce the creature from at least 1 Hit
// Point to 0 in a hit that knocks it out instead. The rest of such a hit's
// damage is discarded.
func knocksOut(ctx context.Context, creature uuid.UUID, hp, damage int) *knockOutStrike {
	strike := strikeOn(ctx, creature)
	if strike == nil || !strike.done && (hp <= 0 || damage < hp) {
		return nil
	}
	return strike
}

// strikeOn is the armed strike of the context's hit, when it is on creature.
func strikeOn(ctx context.Context, creature uuid.UUID) *knockOutStrike {
	if strike, _ := ctx.Value(knockOutKey{}).(*knockOutStrike); strike != nil && strike.target == creature {
		return strike
	}
	return nil
}

func (s *knockOutStrike) landed() bool { return s != nil && s.done }

// hitPoints is what the encounter records after the hit: 1 for a creature it
// knocked out, which the rest of the attack treats as down.
func (s *knockOutStrike) hitPoints(hp int) int {
	if s.landed() {
		return 1
	}
	return hp
}

// applyKnockOut gives the creature a landed strike reduced to 1 Hit Point the
// Unconscious condition and starts its Short Rest. It returns 0, so the rest of
// the attack treats the creature as down, or 1 for a creature that is immune
// to the condition and stays conscious. A creature knocked out before starts
// over: it holds one condition and one rest.
func applyKnockOut(ctx context.Context, tx pgx.Tx, campaignID, actionID uuid.UUID, target *game.MartialTarget, encounter *combat.Encounter, dice srd521.Dice) (int, *srd521.KnockOutReceipt, error) {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return 0, nil, err
	}
	var saved []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, target.ID, campaignID).Scan(&saved); err != nil {
		return 0, nil, err
	}
	conditions, err := srd521.DecodeConditions(saved)
	if err != nil {
		return 0, nil, err
	}
	record := srd521.NewKnockOut(actionID.String(), now)
	// An Unconscious creature is Prone, and stays so when the condition ends.
	conditions = conditions.WithoutKnockOut()
	conditions.Prone = true
	applied, _, err := srd521.ResolveInstanceApply(conditions, record.Instance(), target.ConditionImmunities())
	if err != nil {
		return 0, nil, err
	}
	r := &srd521.KnockOutReceipt{Applied: applied.Applied, Immune: applied.Immune, SourceIDs: srd521.KnockOutSources()}
	if applied.Immune {
		r.Effect = "Knock out: " + target.Name + " is left at 1 Hit Point, but it can't have the Unconscious condition, so it stays conscious and starts no Short Rest."
		return 1, r, nil
	}
	if actor := encounterActor(encounter, target.ID); activeEncounter(encounter) && actor != nil {
		actor.Conditions = actor.WithoutKnockOut()
		actor.Prone = true
		if _, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, record.Instance(), dice); err != nil {
			return 0, nil, err
		}
		// An Incapacitated creature's Concentration ends.
		encounter.EndFoeCasts(target.ID)
	}
	if err := saveKnockOut(ctx, tx, campaignID, target.ID, applied.After, record); err != nil {
		return 0, nil, err
	}
	r.StartedAt = now
	r.Effect = "Knock out: " + target.Name + " is Unconscious instead of dying, and starts a 1-hour Short Rest."
	return 0, r, nil
}

// spellKnockOutTarget is the creature of a melee spell attack with the stat
// block that says whether it can be Unconscious: the encounter's, or the one
// the cast was prepared with. A creature without one has no immunity.
func spellKnockOutTarget(plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter) *game.MartialTarget {
	if activeEncounter(encounter) {
		facts, _ := encounter.FactsOf(t.ID)
		return &game.MartialTarget{ID: t.ID, Name: t.Name, Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe}
	}
	if i := slices.IndexFunc(plan.KnockOutTargets, func(m game.MartialTarget) bool { return m.ID == t.ID }); i >= 0 {
		return &plan.KnockOutTargets[i]
	}
	return &game.MartialTarget{ID: t.ID, Name: t.Name}
}

func saveKnockOut(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, conditions srd521.Conditions, record srd521.KnockOutRecord) error {
	state, err := json.Marshal(map[string]any{"srd521_conditions": conditions.Quell(false, srd521.Wards{}), srd521.KnockOutKey: record})
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=COALESCE(properties,'{}'::jsonb)||$3::jsonb,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creatureID, campaignID, state)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}

// interruptKnockOut stops a knocked-out creature's running Short Rest: it takes
// damage or Initiative is rolled. The rest gives nothing and can no longer end
// its Unconscious condition.
func interruptKnockOut(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.KnockOutKey+`,rest}',to_jsonb('`+srd521.KnockOutInterrupted+`'::text)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties#>>'{`+srd521.KnockOutKey+`,rest}'='`+srd521.KnockOutResting+`'`, creatureID, campaignID)
	return err
}

// materializeKnockOuts brings knocked-out creatures into the encounter that
// Initiative was just rolled for, which interrupts their Short Rest. One that
// woke outside an encounter is still Prone when it joins.
func materializeKnockOuts(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) error {
	for i := range encounter.Actors {
		actor := &encounter.Actors[i]
		if actor.Player {
			continue
		}
		var saved, raw []byte
		err := tx.QueryRow(ctx, `SELECT properties,properties->'`+srd521.KnockOutKey+`' FROM npcs WHERE id=$1 AND campaign_id=$2 AND properties ? '`+srd521.KnockOutKey+`' FOR UPDATE`, actor.ID, campaignID).Scan(&saved, &raw)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		record, err := srd521.DecodeKnockOut(raw)
		if err != nil {
			return err
		}
		conditions, err := srd521.DecodeConditions(saved)
		if err != nil {
			return err
		}
		if err := interruptKnockOut(ctx, tx, campaignID, actor.ID); err != nil {
			return err
		}
		actor.Prone = actor.Prone || conditions.Prone
		if record.Live() {
			if _, err := ApplyConditionInstance(ctx, tx, campaignID, actor.ID, encounter, record.Instance(), dice); err != nil {
				return err
			}
		} else if err := clearSavedProne(ctx, tx, campaignID, actor.ID); err != nil {
			return err
		}
	}
	if encounter.Defeated() {
		return ErrActionRefresh
	}
	return nil
}

// clearSavedProne drops the saved Prone of a creature that is awake in an
// encounter, whose actor holds it from then on.
func clearSavedProne(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties#-'{srd521_conditions,prone}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creatureID, campaignID)
	return err
}

// SettleKnockOuts ends the knock-outs whose Short Rest the campaign clock has
// finished or whose creature regained Hit Points, whichever action healed it.
// It reads what the transaction has already written, so the caller runs it
// after its own changes, and it returns the names of the visible creatures that
// woke in the encounter. They stay Prone.
func SettleKnockOuts(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) ([]string, error) {
	if err := db.SettleKnockOuts(ctx, tx, campaignID); err != nil || !activeEncounter(encounter) {
		return nil, err
	}
	var woke []string
	for i := range encounter.Actors {
		actor := &encounter.Actors[i]
		if actor.Player || actor.HP <= 0 || !actor.KnockedOut() {
			continue
		}
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT properties->'`+srd521.KnockOutKey+`' FROM npcs WHERE id=$1 AND campaign_id=$2`, actor.ID, campaignID).Scan(&raw); err != nil {
			return nil, err
		}
		record, err := srd521.DecodeKnockOut(raw)
		if err != nil {
			return nil, err
		}
		if record.Live() && slices.Contains(actor.Instances, record.Instance()) {
			continue
		}
		actor.Conditions = actor.WithoutKnockOut()
		if err := clearSavedProne(ctx, tx, campaignID, actor.ID); err != nil {
			return nil, err
		}
		if !encounter.Unseen(actor.ID) {
			woke = append(woke, actor.Name)
		}
	}
	return woke, nil
}
