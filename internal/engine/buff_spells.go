package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// saveTempHP saves a character's pool of Temporary Hit Points; nil removes it.
func saveTempHP(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, pool *srd521.TempHP) error {
	sql := `UPDATE player_characters SET stats=stats-'` + srd521.TempHPKey + `',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
	args := []any{actorID, campaignID}
	if pool != nil {
		encoded, err := json.Marshal(pool)
		if err != nil {
			return err
		}
		sql = `UPDATE player_characters SET stats=jsonb_set(stats,'{` + srd521.TempHPKey + `}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
		args = append(args, encoded)
	}
	tag, err := tx.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}

// saveTempHPOffer saves the grant waiting for the character's keep-or-replace
// choice; nil removes it. A newer grant replaces an older waiting one.
func saveTempHPOffer(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, offer *srd521.TempHP) error {
	sql := `UPDATE player_characters SET stats=stats-'` + srd521.TempHPOfferKey + `',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
	args := []any{actorID, campaignID}
	if offer != nil {
		encoded, err := json.Marshal(offer)
		if err != nil {
			return err
		}
		sql = `UPDATE player_characters SET stats=jsonb_set(stats,'{` + srd521.TempHPOfferKey + `}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
		args = append(args, encoded)
	}
	tag, err := tx.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}

// grantTempHP gives a character Temporary Hit Points in the caller's
// transaction. Pools never add together: a character that already has a pool
// keeps it, and the grant waits as an offer for its keep-or-replace choice. It
// is not healing, so it leaves HP, the 0 HP state and every healing trigger
// alone.
func grantTempHP(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, amount int, source string, now int) (srd521.TempHPReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return srd521.TempHPReceipt{}, err
	}
	current, err := srd521.DecodeTempHP(stats)
	if err != nil {
		return srd521.TempHPReceipt{}, ErrActionRefresh
	}
	after, offer, r, err := srd521.GrantTempHP(current, amount, source, now)
	if err != nil {
		return r, ErrActionRefresh
	}
	return r, saveGrant(ctx, tx, campaignID, actorID, r, after, offer)
}

// refreshTempHP gives a character an automatic grant that keeps the higher
// pool and asks no choice (srd521.RefreshTempHP), in the caller's transaction.
func refreshTempHP(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, amount int, source string, now int) (srd521.TempHPReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return srd521.TempHPReceipt{}, err
	}
	current, err := srd521.DecodeTempHP(stats)
	if err != nil {
		return srd521.TempHPReceipt{}, ErrActionRefresh
	}
	after, r, err := srd521.RefreshTempHP(current, amount, source, now)
	if err != nil {
		return r, ErrActionRefresh
	}
	if r.Kept == srd521.KeptNew {
		err = saveTempHP(ctx, tx, campaignID, actorID, after)
	}
	return r, err
}

// saveGrant saves a grant's new pool, or the offer that waits for a choice.
func saveGrant(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, r srd521.TempHPReceipt, pool, offer *srd521.TempHP) error {
	if r.Kept == srd521.KeptPending {
		return saveTempHPOffer(ctx, tx, campaignID, actorID, offer)
	}
	return saveTempHP(ctx, tx, campaignID, actorID, pool)
}

// tempHPOutcome describes a grant for a receipt.
func tempHPOutcome(r srd521.TempHPReceipt) string {
	if r.Kept == srd521.KeptPending {
		return fmt.Sprintf("already has %d Temporary Hit Points; pools never add together, so it chooses whether to keep them or take the %d new ones", r.Before, r.Granted)
	}
	if r.Kept == srd521.KeptOld {
		return fmt.Sprintf("keeps its %d Temporary Hit Points, which are not fewer than the %d granted; pools never add together", r.Before, r.Granted)
	}
	return fmt.Sprintf("has %d Temporary Hit Points", r.After)
}

// clearTempHPOnLongRest removes a character's pool when a Long Rest completes
// and returns how many Temporary Hit Points ended. A stopped Long Rest or a
// Short Rest keeps them.
func clearTempHPOnLongRest(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, effect *srd521.EffectReceipt) (int, error) {
	if effect == nil || effect.Recharge == nil || effect.Recharge.Event != srd521.LongRestCompleted {
		return 0, nil
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return 0, err
	}
	pool, err := srd521.DecodeTempHP(stats)
	if err != nil {
		return 0, ErrActionRefresh
	}
	offer, err := srd521.DecodeTempHPOffer(stats)
	if err != nil {
		return 0, ErrActionRefresh
	}
	// A waiting offer ends with the pool: those points would end now too.
	if offer != nil {
		if err := saveTempHPOffer(ctx, tx, campaignID, actorID, nil); err != nil {
			return 0, err
		}
	}
	if pool == nil {
		return 0, nil
	}
	return pool.Amount, saveTempHP(ctx, tx, campaignID, actorID, nil)
}

// confirmBuff commits one buff spell's effect in the cast's transaction. The
// concentration spells live in the caster's saved Concentration, which
// confirmSpellCohort has already saved with its recipients.
func confirmBuff(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	switch plan.Spell.ID {
	case srd521.FalseLifeSpell:
		r.Dice = []int{dice.Intn(4) + 1, dice.Intn(4) + 1}
		// Fiendish Vigor takes the maximum of each die instead of rolling.
		if plan.Choice == srd521.CohortVigor {
			r.Dice = []int{4, 4}
		}
		r.Total = srd521.FalseLifeAmount(r.Dice[0]+r.Dice[1], r.SlotLevel)
		grant, err := grantTempHP(ctx, tx, campaignID, pc.ID, r.Total, srd521.SourceID(srd521.FalseLifeSpell), r.TimeAfter)
		if err != nil {
			return err
		}
		result(targets[0], tempHPOutcome(grant))
	case srd521.MageArmorSpell:
		for _, t := range targets {
			if !srd521.WearsNoArmor(t.Raw) {
				return ErrActionRefresh
			}
			effect := srd521.NewRangerSpellEffect(srd521.MageArmorSpell, request.ActionID.String(), pc.ID.String(), r.TimeAfter, r.Metamagic)
			if err := storeRangerEffect(ctx, tx, campaignID, t.ID, effect, r.TimeAfter); err != nil {
				return err
			}
			result(t, timedRangerOutcome(effect, "has a base Armor Class of 13 plus its Dexterity modifier for 8 hours, until it dons armor"))
		}
	case srd521.InvisibilitySpell, srd521.GreaterInvisibilitySpell:
		for _, t := range targets {
			outcome := "is Invisible for up to 1 minute while you concentrate"
			if plan.Spell.ID == srd521.InvisibilitySpell {
				outcome = "is Invisible for up to 1 hour while you concentrate; it ends on this creature right after it attacks, deals damage or casts a spell"
			}
			result(t, outcome)
		}
	case srd521.ProtectionFromPoisonSpell:
		t := targets[0]
		ended, err := EndConditionsByEffect(ctx, tx, campaignID, t.ID, encounter, srd521.ConditionEndEvent{Source: srd521.SourceID(srd521.ProtectionFromPoisonSpell), Conditions: []string{srd521.ConditionPoisoned}})
		if err != nil {
			return err
		}
		effect := srd521.RangerEffect{Spell: srd521.ProtectionFromPoisonSpell, CastID: request.ActionID.String(), CasterID: pc.ID.String(), Potency: srd521.RangerEffectPotency(srd521.ProtectionFromPoisonSpell), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.ProtectionFromPoisonSeconds}
		if err := storeRangerEffect(ctx, tx, campaignID, t.ID, effect, r.TimeAfter); err != nil {
			return err
		}
		outcome := "has no Poisoned condition to end"
		if len(ended.Ended) > 0 {
			outcome = "is no longer Poisoned; other conditions remain"
		}
		result(t, outcome+". For 1 hour it has Advantage on saving throws to avoid or end the Poisoned condition and Resistance to Poison damage")
	case srd521.FlySpell:
		for _, t := range targets {
			result(t, "has a Fly Speed of 60 feet and can hover for up to 10 minutes while you concentrate")
		}
	case srd521.GaseousFormSpell:
		for _, t := range targets {
			if err := enterMist(ctx, tx, campaignID, t.ID, encounter); err != nil {
				return err
			}
			result(t, "is a cloud of mist, with everything it wears and carries, for up to 1 hour while you concentrate: it drifts at a Fly Speed of 10 feet, and it can't talk, handle objects, attack or cast spells until it takes its own shape again")
		}
	case srd521.SpiderClimbSpell:
		for _, t := range targets {
			result(t, "climbs walls and ceilings with its hands free and has a Climb Speed equal to its Speed for up to 1 hour while you concentrate")
		}
	case srd521.EnlargeReduceSpell:
		for _, t := range targets {
			does, grown := "grows", "one size larger"
			if plan.Choice == srd521.ReduceChoice {
				does, grown = "shrinks", "one size smaller"
			}
			if size, ok := srd521.ResizedCreature(t.Size, plan.Choice); ok {
				grown = capitalWord(size)
			} else if t.Size != "" {
				return ErrActionRefresh
			}
			if t.ResizeUnwilling {
				does = saveWord(false, "constitution") + " and " + does
			}
			gets := "Advantage on Strength checks and Strength saving throws, and its weapons and Unarmed Strikes deal an extra 1d4 damage on a hit"
			if plan.Choice == srd521.ReduceChoice {
				gets = "Disadvantage on Strength checks and Strength saving throws, and 1d4 less weapon and Unarmed Strike damage on a hit, minimum 1"
			}
			result(t, fmt.Sprintf("%s to %s, with everything it wears and carries, for up to 1 minute while you concentrate: %s", does, grown, gets))
			if t.Kind == "self" || t.Kind == "character" {
				if err := game.ResizeGear(ctx, tx, campaignID, t.ID, request.ActionID.String()); err != nil {
					return err
				}
			}
		}
	case srd521.AlterSelfSpell:
		choice := plan.Choice
		if replacement, changing := srd521.AlterSelfChange(choice); changing {
			choice = replacement
		}
		if !srd521.AlterSelfChoice(choice) || len(targets) != 1 || targets[0].ID != pc.ID {
			return ErrActionRefresh
		}
		var outcome string
		if choice == srd521.AlterSelfAquatic {
			outcome = "grows gills and webbing, can breathe underwater, and has a Swim Speed equal to its Speed"
		} else if choice == srd521.AlterSelfAppearance {
			if plan.AlterSelfAppearance == nil || !plan.AlterSelfAppearance.Valid() || r.After == nil {
				return ErrActionRefresh
			}
			castID, err := uuid.Parse(r.After.ID)
			if err != nil {
				return ErrActionRefresh
			}
			appearance := srd521.AlterSelfAppearanceState{Cast: castID, Description: plan.AlterSelfAppearance.Description}
			raw, err := json.Marshal(appearance)
			if err != nil {
				return err
			}
			if err = guarded(ctx, tx, `UPDATE player_characters SET stats=(jsonb_set(stats,ARRAY[$3::text],$4::jsonb)-$5::text),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaignID, pc.ID, srd521.AlterSelfAppearanceStateKey, raw, srd521.AlterSelfAppearanceRulingKey); err != nil {
				return err
			}
			r.AlterSelfAppearance = &appearance
			outcome = "now looks like this: \u201c" + appearance.Description + "\u201d. Size, basic shape and game statistics stay the same"
		} else if kind := srd521.AlterSelfDamageType(choice); kind != "" {
			outcome = fmt.Sprintf("grows %s: its Unarmed Strike damage uses its spellcasting ability, 1d6, and %s damage", choice, kind)
		}
		result(targets[0], outcome+" while this concentration lasts")
	default:
		return ErrActionRefresh
	}
	return nil
}

// endsInvisibility reports a confirmed action that ends Invisibility on the
// actor: an attack roll, damage it deals or a spell it casts. A follow-up
// option that casts nothing (sense again, dismiss, move a mark) does not.
func endsInvisibility(intent game.ActionIntent) bool {
	switch intent.Kind {
	case srd521.MartialAttack, combat.EncounterUnarmed, combat.EncounterBonusUnarmed, combat.EncounterReact, combat.EncounterDetonatePalm, combat.EncounterHellishRebuke:
		return true
	case srd521.SpellCast:
		spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID)
		if ok && spell.ID == srd521.DragonsBreathSpell && choice == srd521.CohortRepeat {
			return false // the recipient exhales an existing grant; it does not cast
		}
		if srd521.IsItemPower(spell.ID) {
			return false
		}
		return !ok || !srd521.FollowUp(choice) || choice == srd521.FlameAttack || choice == srd521.HandAgain+srd521.HandFist
	}
	return false
}

// dealtDamageWithoutRoll reports a confirmed action that is neither an attack
// roll nor a cast but dealt damage, which also ends Invisibility on its actor:
// a Deflect Attacks redirect whose target took damage, or a Channel Divinity
// use that damaged a creature (Divine Spark, Sear Undead), damaging Land’s
// Aid or Breath Weapon, or an exhalation that dealt damage from an existing Dragon’s Breath grant.
func dealtDamageWithoutRoll(receipt any) bool {
	switch r := receipt.(type) {
	case *srd521.DeflectReceipt:
		return r.Redirect != nil && r.Redirect.Taken > 0
	case *srd521.ChannelReceipt:
		return slices.ContainsFunc(r.Results, func(x srd521.ChannelResult) bool { return x.Damage > 0 })
	case *srd521.LandsAidReceipt:
		return r != nil && slices.ContainsFunc(r.Results, func(x srd521.ChannelResult) bool { return x.Damage > 0 })
	case *srd521.GearReceipt:
		return r != nil && r.Damage > 0
	case *srd521.BreathWeaponReceipt:
		return slices.ContainsFunc(r.Results, func(x srd521.ChannelResult) bool { return x.Damage > 0 })
	case *srd521.CohortCastReceipt:
		return r != nil && r.Spell == srd521.DragonsBreathSpell && r.Choice == srd521.CohortRepeat && r.BreathDamageDealt
	}
	return false
}

// endInvisibilityOn ends every live Invisibility on actor, except one cast by
// this very action: the spell ends on that target only. A cast left with no
// target ends its caster's Concentration.
func endInvisibilityOn(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, actionID uuid.UUID, spells []string) error {
	if slices.Contains(spells, srd521.InvisibilitySpell) {
		if err := endPotionSpell(ctx, tx, campaignID, actorID, srd521.InvisibilitySpell); err != nil {
			return err
		}
	}
	return endSpellsOn(ctx, tx, campaignID, actorID, actionID, spells)
}

// endSpellsOn ends every live cast of spells on actor, except one cast by the
// action itself. A cast left with no target ends its caster's Concentration.
func endSpellsOn(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, actionID uuid.UUID, spells []string) error {
	rows, err := tx.Query(ctx, `SELECT id,stats#>'{srd521,casting,concentration}' FROM player_characters WHERE campaign_id=$1 AND stats#>>'{srd521,casting,concentration,spell}' =ANY($2) AND stats#>'{srd521,casting,concentration,recipient_ids}' ? $3 AND stats#>>'{srd521,casting,concentration,id}'<>$4 FOR UPDATE`, campaignID, spells, actorID.String(), actionID.String())
	if err != nil {
		return err
	}
	type cast struct {
		caster uuid.UUID
		c      srd521.Concentration
	}
	var casts []cast
	for rows.Next() {
		var x cast
		var raw []byte
		if err := rows.Scan(&x.caster, &raw); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(raw, &x.c); err != nil {
			rows.Close()
			return err
		}
		casts = append(casts, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range casts {
		x.c.RecipientIDs = slices.DeleteFunc(x.c.RecipientIDs, func(id string) bool { return id == actorID.String() })
		var tag interface{ RowsAffected() int64 }
		if len(x.c.RecipientIDs) == 0 && x.c.Spell != srd521.MisleadSpell {
			tag, err = tx.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, x.caster, campaignID)
		} else {
			encoded, encodeErr := json.Marshal(x.c.RecipientIDs)
			if encodeErr != nil {
				return encodeErr
			}
			tag, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,recipient_ids}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, x.caster, campaignID, encoded)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
	}
	return nil
}

// endMageArmor removes every Mage Armor on a character that dons armor.
func endMageArmor(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) error {
	_, err := dropTimedSpells(ctx, tx, campaignID, actorID, func(e srd521.RangerEffect) bool { return e.Spell == srd521.MageArmorSpell })
	return err
}

// dropTimedSpells ends the timed spells on a character that ends picks, and reports
// whether there were any.
func dropTimedSpells(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, ends func(srd521.RangerEffect) bool) (bool, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return false, err
	}
	stored, err := srd521.DecodeRangerEffects(stats)
	if err != nil {
		return false, ErrActionRefresh
	}
	kept := slices.DeleteFunc(slices.Clone(stored), ends)
	if len(kept) == len(stored) {
		return false, nil
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.RangerEffectsKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, actorID, campaignID)
	return err == nil, err
}

// confirmTireless spends one Tireless use as a Magic action and gives the
// Ranger its Temporary Hit Points, in the caller's transaction.
func confirmTireless(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int, dice srd521.Dice) (*srd521.TirelessReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, pc.ID, campaignID).Scan(&stats); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	pool, err := srd521.DecodeTempHP(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	after, offer, r, err := srd521.UseTireless(&envelope.Build, sheet, pool, now, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	features, err := json.Marshal(envelope.Build.Features)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, features, pc.ID, campaignID); err != nil {
		return nil, err
	}
	if err := saveGrant(ctx, tx, campaignID, pc.ID, r.TempHP, after, offer); err != nil {
		return nil, err
	}
	return r, nil
}

// confirmTempHPChoice settles the waiting grant: the character keeps its pool
// or takes the offer, and the offer ends.
func confirmTempHPChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, choice string) (*srd521.TempHPChoiceReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, pc.ID, campaignID).Scan(&stats); err != nil {
		return nil, err
	}
	current, err := srd521.DecodeTempHP(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	offer, err := srd521.DecodeTempHPOffer(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	after, r, err := srd521.ChooseTempHP(current, offer, choice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if err := saveTempHPOffer(ctx, tx, campaignID, pc.ID, nil); err != nil {
		return nil, err
	}
	if r.Kept == srd521.KeptNew {
		if err := saveTempHP(ctx, tx, campaignID, pc.ID, after); err != nil {
			return nil, err
		}
	}
	return r, nil
}
