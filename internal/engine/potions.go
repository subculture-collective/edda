package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmPotion commits one potion drunk or one oil applied: the vial is used
// up, an oil's minutes pass, and the effect is saved where it is read.
func confirmPotion(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, request PreparedAction, r *srd521.ItemReceipt, dice srd521.Dice) error {
	plan, potion, now, encounter := prepared.Item, *prepared.Item.Potion, prepared.Clock, prepared.Encounter
	if potion.Reason(sheet) != "" {
		return ErrActionRefresh
	}
	if err := consumeItem(ctx, tx, campaignID, pc.ID, plan.ItemID, plan.Quantity); err != nil {
		return err
	}
	actionID := request.ActionID.String()
	r.SourceIDs = potion.SourceIDs()
	if potion.Apply > 0 {
		r.TimeAfter = now + potion.Apply
		if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
			return err
		}
		recharges, err := rechargeAtDawn(ctx, tx, campaignID, now, r.TimeAfter, dice)
		if err != nil {
			return err
		}
		r.Recharges, now = recharges, r.TimeAfter
	}
	outcome := "gets " + potion.Gives()
	effect, err := potion.Drink(actionID, now, dice)
	if err != nil {
		return err
	}
	if effect != nil {
		if err := storePotion(ctx, tx, campaignID, pc.ID, *effect); err != nil {
			return err
		}
	}
	switch potion.ID {
	case srd521.OilOfSharpnessID:
		weapon, err := sharpenWeapon(ctx, tx, campaignID, pc.ID, request.TargetID)
		if err != nil {
			return err
		}
		r.Reason = fmt.Sprintf("%s spends a minute coating the %s with the %s: it is now a +3 weapon.", pc.Name, weapon, r.Item)
		return nil
	case srd521.OilOfSlipperinessID:
		freedom, err := json.Marshal(srd521.FreedomOfMovementEffect{CastID: actionID, CasterID: pc.ID.String(), StartedAt: now, ExpiresAt: now + potion.Seconds})
		if err != nil {
			return err
		}
		if err := setStat(ctx, tx, campaignID, pc.ID, srd521.FreedomOfMovementKey, freedom); err != nil {
			return err
		}
		r.Reason = fmt.Sprintf("%s spends 10 minutes applying the %s and gets the effect of Freedom of Movement for 8 hours.", pc.Name, r.Item)
		return nil
	case srd521.PotionOfDiminutionID:
		hours := (effect.ExpiresAt - effect.StartedAt) / 3600
		outcome = fmt.Sprintf("gets the effect of Reduce for %d hours, with no Concentration", hours)
		if hours == 1 {
			outcome = "gets the effect of Reduce for 1 hour, with no Concentration"
		}
	case srd521.PotionOfGaseousFormID:
		if err := enterMist(ctx, tx, campaignID, pc.ID, encounter); err != nil {
			return err
		}
	case srd521.PotionOfResistanceID:
		outcome = "gets Resistance to " + strings.ToUpper(effect.Choice[:1]) + effect.Choice[1:] + " damage for 1 hour"
	case srd521.PotionOfHeroismID:
		grant, err := grantTempHP(ctx, tx, campaignID, pc.ID, srd521.PotionHeroismHP, srd521.PotionOfHeroismSource, now)
		if err != nil {
			return err
		}
		outcome = "is under the effect of Bless for 1 hour, with no Concentration, and " + tempHPOutcome(grant) + ", which end with the potion"
	case srd521.PotionOfSpeedID:
		if !activeEncounter(encounter) {
			return ErrActionRefresh
		}
		encounter.AddSelfSpell(combat.TurnEffect{ID: actionID, Spell: srd521.HasteSpell, CasterID: pc.ID, TargetID: pc.ID, Kind: combat.TurnEffectHaste, Choice: combat.HasteFromPotion}, srd521.EncounterRoundsPerMinute)
		encounter.Hasten(pc.ID)
		outcome = "is hasted for 1 minute, with no Concentration and no lethargy afterwards: Speed doubled, +2 Armor Class, Advantage on Dexterity saving throws and one extra action each turn"
	case srd521.PotionOfWaterBreathingID:
		if err := storeRangerEffect(ctx, tx, campaignID, pc.ID, srd521.NewRangerSpellEffect(srd521.WaterBreathingSpell, actionID, pc.ID.String(), now, nil), now); err != nil {
			return err
		}
		outcome = "can breathe underwater for 24 hours"
	case srd521.PotionOfVitalityID, srd521.ElixirOfHealthID:
		if outcome, err = potionCures(ctx, tx, campaignID, pc.ID, sheet, encounter, potion); err != nil {
			return err
		}
	}
	r.Reason = fmt.Sprintf("%s drinks the %s and %s.", pc.Name, r.Item, outcome)
	return nil
}

// potionCures ends what a Potion of Vitality or an Elixir of Health ends and
// says what it was.
func potionCures(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, sheet *srd521.CharacterSheet, encounter *combat.Encounter, potion srd521.Potion) (string, error) {
	conditions := []string{srd521.ConditionPoisoned}
	var cured []string
	if potion.ID == srd521.PotionOfVitalityID {
		if sheet.Exhaustion > 0 {
			if err := saveExhaustion(ctx, tx, campaignID, actorID, encounter, srd521.Exhaustion{}); err != nil {
				return "", err
			}
			cured = append(cured, fmt.Sprintf("%d Exhaustion", sheet.Exhaustion))
		}
	} else {
		conditions = []string{srd521.ConditionBlinded, srd521.ConditionDeafened, srd521.ConditionParalyzed, srd521.ConditionPoisoned}
		if activeEncounter(encounter) {
			for _, a := range slices.Clone(encounter.Afflictions) {
				if a.TargetID == actorID && a.Spell == srd521.ContagionSpell {
					encounter.EndAffliction(actorID, a.CastID)
					cured = append(cured, "Contagion")
				}
			}
		}
	}
	ended, err := EndConditionsByEffect(ctx, tx, campaignID, actorID, encounter, srd521.ConditionEndEvent{Source: potion.Source(), Conditions: conditions})
	if err != nil {
		return "", err
	}
	for _, c := range ended.Ended {
		if name := strings.ToUpper(c.Condition[:1]) + c.Condition[1:]; !slices.Contains(cured, name) {
			cured = append(cured, name)
		}
	}
	text := "is cured of " + strings.Join(cured, ", ")
	if len(cured) == 0 {
		text = "had nothing for it to cure"
	}
	if potion.ID == srd521.PotionOfVitalityID {
		text += "; for 24 hours each Hit Point Die spent gives its maximum"
	}
	return text, nil
}

// sharpenWeapon turns the chosen weapon's record into a +3 weapon's and returns
// what the weapon was called. The action confirmation checked the choice.
func sharpenWeapon(ctx context.Context, tx pgx.Tx, campaignID, actorID, target uuid.UUID) (string, error) {
	var name string
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT name,properties FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 FOR UPDATE`, target, campaignID, actorID).Scan(&name, &properties); err != nil {
		return "", err
	}
	keys, ok := srd521.SharpenedKeys(properties)
	if !ok {
		return "", ErrActionRefresh
	}
	if err := setItemProperties(ctx, tx, campaignID, actorID, target, keys); err != nil {
		return "", err
	}
	// A weapon with a name of its own keeps it.
	weapon, _ := srd521.HandWeapon(properties)
	if strings.EqualFold(name, weapon.Name) {
		if _, err := tx.Exec(ctx, `UPDATE items SET name=$1 WHERE id=$2 AND campaign_id=$3`, "+3 "+name, target, campaignID); err != nil {
			return "", err
		}
	}
	return name, nil
}

// storePotion adds a potion's effect to the drinker's live ones.
func storePotion(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, effect srd521.PotionEffect) error {
	live, err := lockedPotions(ctx, tx, campaignID, actorID)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(srd521.AddPotionEffect(live, effect))
	if err != nil {
		return err
	}
	if effect.Spell == srd521.EnlargeReduceSpell {
		if err := game.ResizeGear(ctx, tx, campaignID, actorID, effect.ID); err != nil {
			return err
		}
	}
	return setStat(ctx, tx, campaignID, actorID, srd521.PotionsKey, encoded)
}

// endPotionSpell ends the potions that give a character spell's effect, such as a
// Potion of Invisibility after it attacks, deals damage or casts a spell. A worn
// item's effect outlasts that.
func endPotionSpell(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, spell string) error {
	live, err := lockedPotions(ctx, tx, campaignID, actorID)
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(live), func(e srd521.PotionEffect) bool { return e.Item == "" && e.Spell == spell })
	if len(kept) == len(live) {
		return nil
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	return setStat(ctx, tx, campaignID, actorID, srd521.PotionsKey, encoded)
}

func lockedPotions(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) ([]srd521.PotionEffect, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return nil, err
	}
	live, err := srd521.DecodePotionEffects(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	return live, nil
}

// setStat writes one key of a character's stats.
func setStat(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, key string, value []byte) error {
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats||jsonb_build_object($1::text,$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, key, value, actorID, campaignID)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}
