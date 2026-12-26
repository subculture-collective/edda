package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The Wight's Life Drain (docs/wight.md).

// wightDrains reports that the focus foe is a Wight that replaces one of the
// attacks it picked with Life Drain: it swings its Sword at a player within 5
// feet whose Hit Point maximum can take the loss.
func wightDrains(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attackID string, playerID uuid.UUID) (bool, error) {
	if encounter.Foe == nil || encounter.Foe.Slug != srd521.FoeWight || attackID != srd521.WightSword || encounter.DistanceTo(encounter.Active().ID) > 5 {
		return false, nil
	}
	var maxHP int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT max_hp,stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, playerID, campaignID).Scan(&maxHP, &stats); err != nil {
		return false, err
	}
	return srd521.LifeDrainFits(stats, maxHP)
}

// lifeDrain settles Life Drain on the player: the Constitution save, the
// Necrotic damage and the loss from the Hit Point maximum equal to the damage
// taken. It is not an attack roll and opens no Reaction.
func (r *emanationRun) lifeDrain(ctx context.Context, e *combat.Encounter, wight, player *combat.EncounterActor, source string) error {
	saver, err := saverFor(ctx, r.tx, r.campaignID, wight.ID, nil, player.ID, "constitution", "none", srd521.WightLifeDrainDC, e)
	if err != nil {
		return err
	}
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	receipt, err := srd521.ResolveLifeDrain(*e.Foe, save, r.dice)
	if err != nil {
		return err
	}
	word := "succeeds on"
	if !save.Success {
		word = "fails"
	}
	note := fmt.Sprintf("%s uses Life Drain: %s %s a Constitution saving throw (d20 %d = %d against DC %d).", wight.Name, player.Name, word, save.Die, save.Total, save.DC)
	for _, from := range saver.Notes {
		note += " Advantage from " + from + "."
	}
	watch := watchRoll(e, player.ID)
	if !save.Success {
		damage, err := damagePlayerDrain(ctx, r.tx, r.campaignID, player.ID, srd521.DamagePart{Type: "necrotic", Amount: receipt.Rolled}, source, e, r.dice)
		if err != nil {
			return err
		}
		receipt.Damage, receipt.Resistance, receipt.ZeroHP = damage.Taken, damage.Resistance, damage.ZeroHP
		r.concentration = append(r.concentration, damage.Concentration...)
		note += fmt.Sprintf(" %d necrotic damage.%s", damage.Taken, srd521.ResistanceNote(damage.Resistance))
		if damage.ZeroHP != nil {
			note += " " + damage.ZeroHP.Reason
		}
		for _, effect := range damage.Concentration {
			note += " " + effect.Reason
		}
		if damage.Taken > 0 && (damage.ZeroHP == nil || !damage.ZeroHP.After.Dead || damage.ZeroHP.Event == srd521.ZeroHPMaximum) {
			lowered, err := ReduceHitPointMaximum(ctx, r.tx, r.campaignID, player.ID, e, srd521.HPMaxReduction{ID: uuid.NewString(), Source: srd521.WightSource, Amount: damage.Taken})
			if err != nil {
				return err
			}
			receipt.MaxHPBefore, receipt.MaxHPAfter, receipt.Prevented = lowered.MaxHPBefore, lowered.MaxHPAfter, lowered.Prevented
			if lowered.Prevented {
				note += " Aura of Life keeps the Hit Point maximum."
			} else {
				receipt.Reduction = lowered.Reduction.Amount
				note += fmt.Sprintf(" Hit Point maximum reduced by %d, from %d to %d.", receipt.Reduction, lowered.MaxHPBefore, lowered.MaxHPAfter)
				if lowered.MaxHPAfter == 0 && (damage.ZeroHP == nil || !damage.ZeroHP.After.Dead) {
					note += " The Hit Point maximum reaches 0: " + player.Name + " dies."
				}
			}
		}
	}
	r.lifeDrains = append(r.lifeDrains, receipt)
	r.areaNotes = append(r.areaNotes, note)
	return watch.noteSave(ctx, r.tx, r.campaignID, e, wight.ID, "Life Drain", "constitution", save)
}
