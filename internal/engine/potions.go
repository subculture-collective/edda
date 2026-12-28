package engine

import (
	"bytes"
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
	if err := consumeSome(ctx, tx, campaignID, pc.ID, plan.ItemID, plan.Quantity, max(1, plan.Vials)); err != nil {
		return err
	}
	actionID := request.ActionID.String()
	r.SourceIDs = potion.SourceIDs()
	if potion.Apply > 0 {
		r.TimeAfter = now + potion.Apply
		if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
			return err
		}
		now = r.TimeAfter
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
		r.Reason = fmt.Sprintf("%s spends a minute with the %s. %s.", pc.Name, r.Item, weapon)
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
	case srd521.PotionOfLongevityID:
		var stats []byte
		if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, pc.ID, campaignID).Scan(&stats); err != nil {
			return err
		}
		var age srd521.Longevity
		if age, outcome, err = srd521.ReadLongevity(stats).Drink(dice); err != nil {
			return err
		}
		saved, err := json.Marshal(age)
		if err != nil {
			return err
		}
		if err := setStat(ctx, tx, campaignID, pc.ID, srd521.LongevityKey, saved); err != nil {
			return err
		}
	case srd521.PhilterOfLoveID:
		outcome = "will be Charmed for 1 hour by the next creature they see within 10 minutes"
	case srd521.PotionOfVitalityID, srd521.ElixirOfHealthID:
		if outcome, err = potionCures(ctx, tx, campaignID, pc.ID, sheet, encounter, potion); err != nil {
			return err
		}
	}
	r.Reason = fmt.Sprintf("%s drinks the %s and %s.", pc.Name, r.Item, outcome)
	return nil
}

// settlePhilter lets a character that drank a Philter of Love less than 10 minutes ago fall
// for the creature nearest to it that it sees, in a fight or among its company. Until it sees
// one, the philter waits.
func settlePhilter(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, scene *combat.Encounter, dice srd521.Dice) (string, error) {
	drunk := prepared.Item != nil && prepared.Item.Potion != nil && prepared.Item.Potion.ID == srd521.PhilterOfLoveID
	if scene == nil || !drunk && !bytes.Contains(pc.Stats, []byte(`"`+srd521.PhilterOfLoveID+`"`)) {
		return "", nil
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return "", err
	}
	live, err := lockedPotions(ctx, tx, campaignID, pc.ID)
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(live, func(e srd521.PotionEffect) bool { return e.Potion == srd521.PhilterOfLoveID && now < e.ExpiresAt })
	sees := scene.PlayerSees
	if scene.Gathered() {
		// Everybody in the company can be seen.
		sees = func(uuid.UUID) bool { return true }
	}
	beloved := scene.Nearest(sees)
	if at < 0 || beloved == nil {
		return "", nil
	}
	left, err := json.Marshal(slices.Delete(live, at, at+1))
	if err != nil {
		return "", err
	}
	if err := setStat(ctx, tx, campaignID, pc.ID, srd521.PotionsKey, left); err != nil {
		return "", err
	}
	instance := srd521.ConditionInstance{ID: srd521.PhilterOfLoveID + ":" + uuid.NewString(), Condition: srd521.ConditionCharmed, Source: srd521.PhilterOfLoveSource, Creator: beloved.ID.String(), Until: now + 3600}
	fight := scene
	if scene.Gathered() || !activeEncounter(scene) {
		fight = nil
	}
	receipt, err := ApplyConditionInstance(ctx, tx, campaignID, pc.ID, fight, instance, dice)
	if err != nil {
		return "", err
	}
	if !receipt.Applied {
		return fmt.Sprintf(" The Philter of Love turns to %s, but %s can't be Charmed.", beloved.Name, pc.Name), nil
	}
	return fmt.Sprintf(" The Philter of Love turns to the first creature %s sees: %s. %s is Charmed by %s for 1 hour.", pc.Name, beloved.Name, pc.Name, beloved.Name), nil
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

// sharpenWeapon turns the chosen weapon's record into a +3 weapon's, or up to 20 pieces of the
// chosen ammunition into +3 ammunition, and returns what they are now.
func sharpenWeapon(ctx context.Context, tx pgx.Tx, campaignID, actorID, target uuid.UUID) (string, error) {
	var name string
	var quantity int
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT name,quantity,properties FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>0 FOR UPDATE`, target, campaignID, actorID).Scan(&name, &quantity, &properties); err != nil {
		return "", err
	}
	weapon, _ := srd521.HandWeapon(properties)
	keys, ok := srd521.SharpenedKeys(properties)
	coated, plain, now := 1, weapon.Name, "it is now a +3 weapon"
	if !ok {
		slug := game.AmmunitionKind(properties)
		if keys, ok = srd521.CoatedAmmunition(slug); !ok {
			return "", ErrActionRefresh
		}
		coated, plain = min(quantity, srd521.CoatedPieces), srd521.OrdinaryAmmunitionName(slug)
		now = fmt.Sprintf("%d pieces are now +3 ammunition", coated)
	}
	target, err := splitStack(ctx, tx, campaignID, actorID, target, quantity, coated)
	if err != nil {
		return "", err
	}
	if err := setItemProperties(ctx, tx, campaignID, actorID, target, keys); err != nil {
		return "", err
	}
	// A weapon with a name of its own keeps it.
	if strings.EqualFold(name, plain) {
		if _, err := tx.Exec(ctx, `UPDATE items SET name=$1 WHERE id=$2 AND campaign_id=$3`, "+3 "+name, target, campaignID); err != nil {
			return "", err
		}
	}
	return name + ": " + now, nil
}

// splitStack takes some of a stack out as a row of its own and returns it, or the row itself
// when that is all of it.
func splitStack(ctx context.Context, tx pgx.Tx, campaignID, actorID, item uuid.UUID, quantity, taken int) (uuid.UUID, error) {
	if taken == quantity {
		return item, nil
	}
	if err := guarded(ctx, tx, `UPDATE items SET quantity=quantity-$5,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4`, item, campaignID, actorID, quantity, taken); err != nil {
		return uuid.Nil, err
	}
	var split uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,description,item_type,rarity,properties,equipped,quantity) SELECT campaign_id,player_character_id,name,description,item_type,rarity,properties,false,$2 FROM items WHERE id=$1 RETURNING id`, item, taken).Scan(&split)
	return split, err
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
