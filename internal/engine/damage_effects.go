package engine

import (
	"context"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// damageClock is the campaign time of a damage instance, including the rounds a
// resolving encounter has already advanced.
func damageClock(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (int, error) {
	if now, ok := encounter.RollClock(); ok {
		return now, nil
	}
	return game.ReadSpellClock(ctx, tx, campaignID)
}

// reduceByResistanceSpell applies a live Resistance cantrip to one instance of
// damage of its chosen type: 1d4 less, never below 0, once per turn. Outside an
// encounter one turn is one 6-second span of campaign time. It runs before
// halving, like every penalty.
func reduceByResistanceSpell(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, part *srd521.DamagePart, now int, encounter *combat.Encounter, dice srd521.Dice) (*srd521.DamageReduction, error) {
	if part.Amount <= 0 {
		return nil, nil
	}
	effects, err := game.ReadCohortEffects(ctx, tx, campaignID, actorID, srd521.ResistanceSpell, now)
	if err != nil {
		return nil, err
	}
	turn := fmt.Sprintf("clock-%d", now/6)
	if encounter != nil && encounter.Status == "active" {
		turn = fmt.Sprintf("%s-%d-%d", encounter.ID, encounter.Round, encounter.Turn)
	}
	for _, e := range effects {
		if e.Concentration.Choice != part.Type {
			continue
		}
		// Equal casts do not stack: only the latest one counts, used or not.
		if e.Concentration.ReducedTurn == turn {
			return nil, nil
		}
		_, die, err := srd521.RollCohortDice(1, 4, dice)
		if err != nil {
			return nil, err
		}
		r := &srd521.DamageReduction{CastID: e.Concentration.ID, DamageType: part.Type, Die: die, Before: part.Amount, After: max(0, part.Amount-die)}
		part.Amount = r.After
		_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,reduced_turn}',to_jsonb($1::text)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, turn, e.CasterID, campaignID)
		return r, err
	}
	return nil, nil
}

// endWardingBondAtZero ends a caster's Warding Bond: when it drops to 0 HP, or when
// the two creatures have come apart.
func endWardingBondAtZero(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,casting,spell_cohort,warding_bond}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>'{srd521,casting,spell_cohort,warding_bond}' IS NOT NULL`, actorID, campaignID)
	return err
}

// shareBondDamage deals the Warding Bond caster the same damage its target just
// took. Nothing reduces, halves or shares it again. It returns the account.
func shareBondDamage(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, bond *game.WardingBond, damageType string, amount int, source string, dice srd521.Dice) (string, error) {
	var name, status string
	if err := tx.QueryRow(ctx, `SELECT name,status FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, bond.CasterID, campaignID).Scan(&name, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	shared, err := applyPlayerDamage(ctx, tx, campaignID, bond.CasterID, srd521.DamagePart{Type: damageType, Amount: amount}, nil, false, "warding-bond-"+source, nil, dice, true)
	if err != nil {
		return "", err
	}
	note := fmt.Sprintf("Warding Bond: %s takes the same %d damage (HP %d to %d).", name, shared.Taken, shared.HPBefore, shared.HP)
	for _, effect := range shared.Concentration {
		note += " " + name + ": " + effect.Reason
	}
	if shared.ZeroHP != nil {
		note += " " + name + ": " + shared.ZeroHP.Reason
	}
	return note, nil
}

// wardingBondSaveBonus is the bond's saving throw bonus on actor, if any.
func wardingBondSaveBonus(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter) ([]srd521.Term, error) {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	bond, err := game.ReadWardingBond(ctx, tx, campaignID, actorID, now)
	if err != nil || bond == nil {
		return nil, err
	}
	return []srd521.Term{srd521.WardingBondTerm()}, nil
}

// bondResistances returns the stored Resistances with the bond's added.
func bondResistances(stats []byte, bond *game.WardingBond) ([]srd521.ResistanceSource, error) {
	resistances, err := srd521.CharacterResistances(stats)
	if err != nil || bond == nil {
		return resistances, err
	}
	return append(resistances, srd521.WardingBondResistances(bond.Link.CastID)...), nil
}

// applyReducedFall restates a fall receipt with the damage finally taken. A
// fall that deals no damage leaves no new Prone condition.
func applyReducedFall(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, r *srd521.FallReceipt, damage *playerDamage, saved game.Conditions) error {
	r.Damage, r.HPBefore, r.HPAfter, r.Resistance = damage.Taken, damage.HPBefore, damage.HP, damage.Resistance
	if damage.Taken > 0 || r.ProneBefore || damage.HP == 0 || !saved.Prone {
		return nil
	}
	r.ProneAfter, saved.Prone = false, false
	return saveConditions(ctx, tx, campaignID, actorID, saved)
}
