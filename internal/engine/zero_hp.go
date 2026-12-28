package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrPlayerCannotAct matches PlayerCannotActError.
var ErrPlayerCannotAct = errors.New("the player character cannot act")

// PlayerCannotActError refuses a free-text turn for a player character that
// cannot act (dead, at 0 HP or Unconscious), or while a casting attempt waits
// for its Counterspell decision. Reason is safe to show players.
type PlayerCannotActError struct{ Reason string }

func (e PlayerCannotActError) Error() string { return e.Reason }

// Is makes errors.Is(err, ErrPlayerCannotAct) report this error.
func (e PlayerCannotActError) Is(target error) bool { return target == ErrPlayerCannotAct }

// repairUnconscious applies the Unconscious condition that an older build
// left off a character at 0 HP, through ApplyConditionChange so held objects
// drop and Concentration ends. While encounter is active its player actor
// holds the conditions. It returns nil when no repair is due.
func repairUnconscious(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (*srd521.ZeroHPReceipt, error) {
	var hp, maxHP int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT hp,max_hp,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&hp, &maxHP, &stats); err != nil {
		return nil, err
	}
	saves, err := srd521.DecodeDeathSaves(stats)
	if err != nil {
		return nil, err
	}
	conditions, err := srd521.DecodeConditions(stats)
	if encounter != nil && encounter.Status == "active" {
		for _, a := range encounter.Actors {
			if a.Player && a.ID == actorID {
				conditions, err = a.Conditions, a.Validate()
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if hp != 0 || saves.Dead || conditions.Unconscious {
		return nil, nil
	}
	r := &srd521.ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: srd521.ZeroHPUnconsciousRepair, MaxHP: maxHP, Before: saves, After: saves,
		SourceIDs: []string{"srd-5.2.1:content/damage/falling-unconscious", "srd-5.2.1:content/rules-glossary/unconscious"},
		Reason:    "At 0 HP without the Unconscious condition, which earlier versions of Edda did not apply: now Unconscious and Prone. Death Saving Throws follow."}
	if r.Condition, err = ApplyConditionChange(ctx, tx, campaignID, actorID, encounter, srd521.ConditionChange{Condition: srd521.ConditionUnconscious, Apply: true}, dice); err != nil {
		return nil, err
	}
	if r.Condition.Note != "" {
		r.Reason += " " + r.Condition.Note
	}
	return r, nil
}

// playerDamage is what one damage source did to the player character.
type playerDamage struct {
	HPBefore int
	HP       int
	// Taken is the damage after the character's Resistances, and Resistance is
	// the halving that applied, if any.
	Taken int
	// TempHPAbsorbed is the part of Taken the Temporary Hit Points took.
	TempHPAbsorbed int
	Resistance     *srd521.ResistanceReceipt
	Concentration  []*srd521.EffectReceipt
	ZeroHP         *srd521.ZeroHPReceipt
	// Woke says the damage ended a Sting's Unconscious condition.
	Woke bool
}

// damagePlayer applies one resolved instance of damage to the player character
// in the caller's transaction. It is the one place the character's Resistance
// halves it: part is the damage before Resistance. It saves HP and the 0-HP
// state, applies the damage's Concentration event, and on dropping to 0 HP without dying applies
// Unconscious through ApplyConditionChange. In an active encounter the player
// actor follows, and the player's death completes the encounter. Nothing here
// reads client input: source and damage come from a server-side roll.
func damagePlayer(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, part srd521.DamagePart, critical bool, source string, encounter *combat.Encounter, dice srd521.Dice) (*playerDamage, error) {
	return applyPlayerDamage(ctx, tx, campaignID, actorID, part, nil, critical, source, encounter, dice, false)
}

// damagePlayerHit is damagePlayer for one hit that deals more than one type
// of damage (a Ghoul's Bite: Piercing and Necrotic). The parts are one damage
// instance: each type meets the character's Resistances, and the Concentration
// save and the 0 Hit Points event come once.
func damagePlayerHit(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, part srd521.DamagePart, extra []srd521.DamagePart, critical bool, source string, encounter *combat.Encounter, dice srd521.Dice) (*playerDamage, error) {
	return applyPlayerDamage(ctx, tx, campaignID, actorID, part, extra, critical, source, encounter, dice, false)
}

// damagePlayerDrain is damagePlayerHit for damage that lowers the Hit Point
// maximum by the amount taken, as Life Drain does. When that takes the maximum
// to 0 the character dies at once, without the 0 Hit Point flow. The caller
// commits the reduction with ReduceHitPointMaximum.
func damagePlayerDrain(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, part srd521.DamagePart, source string, encounter *combat.Encounter, dice srd521.Dice) (*playerDamage, error) {
	return applyPlayerDamageWithMitigation(ctx, tx, campaignID, actorID, part, nil, false, source, encounter, dice, false, false, true, false)
}

// wakeStung ends the Unconscious condition of a Sting or a Symbol on a character
// that took damage, and whatever else a ward holds it with that damage ends.
func wakeStung(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter) (bool, error) {
	if actor := encounterActor(encounter, actorID); actor != nil {
		after, woke := srd521.WakeStung(actor.Conditions)
		actor.Conditions, _ = after.Without(srd521.WardWakes)
		encounter.DropLooseWards()
		return woke, nil
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return false, err
	}
	conditions, err := srd521.DecodeConditions(stats)
	if err != nil {
		return false, err
	}
	after, woke := srd521.WakeStung(conditions)
	after, freed := after.Without(srd521.WardWakes)
	if !woke && len(freed) == 0 {
		return false, nil
	}
	return woke, saveConditions(ctx, tx, campaignID, actorID, after)
}

// encounterResistances are the Resistances the encounter itself gives the
// player: Rage, Superior Defense, a Fire Shield, Superior Hunter's Defense, a Hallow and
// water.
func encounterResistances(encounter *combat.Encounter, actorID uuid.UUID) []srd521.ResistanceSource {
	var out []srd521.ResistanceSource
	if rage := encounter.RageOf(actorID); rage != nil {
		out = append(out, srd521.RageResistances(rage.ID)...)
	}
	if cast, choice := encounter.FireShieldOf(actorID); cast != "" {
		out = append(out, srd521.FireShieldResistances(cast, choice)...)
	}
	if superior := encounter.SuperiorOf(actorID); superior != nil {
		out = append(out, srd521.SuperiorResistances(superior.StartRound)...)
	}
	if defense := encounter.DefenseOf(actorID); defense != nil {
		out = append(out, srd521.HuntersDefenseResistance(defense))
	}
	return append(out, placeResistances(encounter, actorID)...)
}

// applyPlayerDamage is damagePlayer. shared marks the damage a Warding Bond
// caster takes: it is already the amount to apply.
func applyPlayerDamage(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, part srd521.DamagePart, extra []srd521.DamagePart, critical bool, source string, encounter *combat.Encounter, dice srd521.Dice, shared bool) (*playerDamage, error) {
	return applyPlayerDamageWithMitigation(ctx, tx, campaignID, actorID, part, extra, critical, source, encounter, dice, shared, false, false, false)
}

// damageFoeAttack applies one settled foe attack, id in the roster foe's own
// record, to the player: every damage part is one hit.
func damageFoeAttack(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, id string, attack *srd521.AttackReceipt, source string, encounter *combat.Encounter, dice srd521.Dice) (*playerDamage, error) {
	part := srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}
	return applyPlayerDamageWithMitigation(ctx, tx, campaignID, actorID, part, extraParts(attack), attack.Outcome == "critical-hit", source, encounter, dice, false, false, false, encounter.Foe.TurnsToDust(id))
}

// damagePlayerGroupedArea groups the damage parts of Ice Storm or Flame Strike as one instance.
func damagePlayerGroupedArea(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, part srd521.DamagePart, extra []srd521.DamagePart, source string, encounter *combat.Encounter, dice srd521.Dice) (*playerDamage, error) {
	return applyPlayerDamageWithMitigation(ctx, tx, campaignID, actorID, part, extra, false, source, encounter, dice, false, true, false, false)
}

// applyPlayerDamageWithMitigation is every damage helper above. drainsMaximum marks
// damage that also lowers the Hit Point maximum, and dust an attack that turns
// the character to dust if it reduces it to 0 Hit Points.
func applyPlayerDamageWithMitigation(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, part srd521.DamagePart, extra []srd521.DamagePart, critical bool, source string, encounter *combat.Encounter, dice srd521.Dice, shared, mitigateAllParts, drainsMaximum, dust bool) (*playerDamage, error) {
	var bond *game.WardingBond
	var reduction *srd521.DamageReduction
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	wards, err := game.StoredWards(ctx, tx, campaignID, actorID, now)
	if err != nil {
		return nil, err
	}
	// Immunity to Thunder in a Silence, and Mind Blank's to Psychic. A Warding
	// Bond's shared damage is the same damage again, not new damage of a type.
	var immune []*srd521.ResistanceReceipt
	dropType := func(kind string) int {
		removed := 0
		if part.Type == kind {
			removed, part.Amount = part.Amount, 0
		}
		extra = slices.Clone(extra)
		for i := range extra {
			if extra[i].Type == kind {
				removed, extra[i].Amount = removed+extra[i].Amount, 0
			}
		}
		return removed
	}
	hasType := func(kind string) bool {
		return !shared && (part.Type == kind || slices.ContainsFunc(extra, func(p srd521.DamagePart) bool { return p.Type == kind }))
	}
	if wards.MindBlank != "" && hasType("psychic") {
		immune = append(immune, srd521.PsychicImmunity(dropType("psychic")))
	}
	for _, p := range append([]srd521.DamagePart{part}, extra...) {
		if p.Amount == 0 || !hasType(p.Type) {
			continue
		}
		name, source, err := wornImmunity(ctx, tx, campaignID, actorID, p.Type)
		if err != nil {
			return nil, err
		}
		if name == "" {
			continue
		}
		if lost := dropType(p.Type); lost > 0 {
			immune = append(immune, srd521.ItemImmunity(name, source, p.Type, lost))
		}
	}
	if hasType("thunder") {
		silent, err := game.InSilence(ctx, tx, campaignID, actorID)
		if err != nil {
			return nil, err
		}
		if silent {
			immune = append(immune, srd521.SilenceImmunity(dropType("thunder")))
		}
	}
	if !shared {
		// A bond whose two creatures have come apart ends for good here: it does
		// not resume when they are within 60 feet again.
		separated, err := game.SeparatedWardingBonds(ctx, tx, campaignID, actorID)
		if err != nil {
			return nil, err
		}
		for _, caster := range separated {
			if err := endWardingBondAtZero(ctx, tx, campaignID, caster); err != nil {
				return nil, err
			}
		}
		if bond, err = game.ReadWardingBond(ctx, tx, campaignID, actorID, now); err != nil {
			return nil, err
		}
		if reduction, err = reduceByResistanceSpell(ctx, tx, campaignID, actorID, &part, now, encounter, dice); err != nil {
			return nil, err
		}
		if mitigateAllParts && reduction == nil {
			extra = append([]srd521.DamagePart(nil), extra...)
			for i := range extra {
				reduction, err = reduceByResistanceSpell(ctx, tx, campaignID, actorID, &extra[i], now, encounter, dice)
				if err != nil {
					return nil, err
				}
				if reduction != nil {
					break
				}
			}
		}
	}
	var hp, maxHP, level, xp int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT hp,max_hp,level,experience,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&hp, &maxHP, &level, &xp, &stats); err != nil {
		return nil, err
	}
	saves, err := srd521.DecodeDeathSaves(stats)
	if err != nil {
		return nil, err
	}
	parts := append([]srd521.DamagePart{part}, extra...)
	var warmed *srd521.RingReduction
	if !shared {
		_, ring := srd521.WornRing(stats, srd521.RingOfWarmthID, now)
		if warmed, err = srd521.WarmCold(ring, parts, dice); err != nil {
			return nil, err
		}
	}
	var resistances []srd521.ResistanceSource
	// An Aura of Life keeps the maximum, so a drain cannot take it to 0.
	auraKeepsMaximum := false
	if !shared {
		if resistances, err = srd521.CharacterResistances(stats); err != nil {
			return nil, err
		}
		// The sheet has these and the ones the class and the species give.
		if sheet, err := srd521.Project(stats, level, hp, maxHP, xp); err == nil {
			resistances = sheet.Resistances
		}
		if bond != nil {
			resistances = append(resistances, srd521.WardingBondResistances(bond.Link.CastID)...)
		}
		aura, err := game.ReadAuraOfLife(ctx, tx, campaignID, actorID, now, false)
		if err != nil {
			return nil, err
		}
		if aura != nil {
			resistances = append(resistances, srd521.AuraOfLifeResistance(aura.CastID))
			auraKeepsMaximum = true
		}
		stone, err := game.ReadCohortEffects(ctx, tx, campaignID, actorID, srd521.StoneskinSpell, now)
		if err != nil {
			return nil, err
		}
		if len(stone) > 0 {
			resistances = append(resistances, srd521.StoneskinResistances(stone[0].Concentration.ID)...)
		}
		protection, err := game.ProtectionResistances(ctx, tx, campaignID, actorID, now)
		if err != nil {
			return nil, err
		}
		resistances = append(resistances, protection...)
		resistances = append(resistances, wards.Resistances()...)
		poison, err := srd521.StoredPoisonResistance(stats, actorID.String(), now)
		if err != nil {
			return nil, err
		}
		resistances = append(resistances, poison...)
		dragons, err := srd521.DragonResistances(stats, now)
		if err != nil {
			return nil, err
		}
		resistances = append(resistances, dragons...)
		resistances = append(resistances, encounterResistances(encounter, actorID)...)
		// A Petrified character has Resistance to all damage.
		held, err := srd521.DecodeConditions(stats)
		if actor := encounterActor(encounter, actorID); actor != nil {
			held, err = actor.Conditions, nil
		}
		if err != nil {
			return nil, err
		}
		resistances = append(resistances, srd521.PetrifiedResistances(held)...)
		// The Boon of the Night Spirit's Shadowy Form needs a ruled Dim Light
		// or Darkness at the character's own space.
		if srd521.HasNightSpirit(stats) && !game.InBeastShape(stats) {
			var location *uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&location); err != nil {
				return nil, err
			}
			light, ruled, err := game.PlayerLight(ctx, tx, campaignID, actorID, stats, location, now)
			if err != nil {
				return nil, err
			}
			if ruled && srd521.InShadow(light) {
				resistances = append(resistances, srd521.ShadowyFormResistances()...)
			}
		}
	}
	if srd521.IgnoresResistance(source) {
		resistances = nil
	}
	damage, resisted, err := srd521.ApplyResistance(resistances, parts...)
	if err != nil {
		return nil, err
	}
	if !shared {
		damage, resisted = srd521.ShapeVulnerability(game.WornShape(stats, now), damage, resisted, parts)
		damage, resisted = hallowed(encounter, actorID, damage, resisted, parts)
	}
	resisted = srd521.WithReduction(srd521.WithWarmth(resisted, warmed, damage), reduction, damage)
	for _, i := range immune {
		if resisted == nil {
			resisted = i
		} else {
			resisted.Reason = i.Reason + " " + resisted.Reason
		}
	}
	// Temporary Hit Points take the damage first; only the rest reaches HP.
	pool, err := srd521.DecodeTempHP(stats)
	if err != nil {
		return nil, err
	}
	pool, absorbed := srd521.AbsorbTempHP(pool, damage)
	if absorbed > 0 {
		if err := saveTempHP(ctx, tx, campaignID, actorID, pool); err != nil {
			return nil, err
		}
		// With the last of them a Polymorph ends, before the rest of the damage.
		if (pool == nil || pool.Amount == 0) && game.InBeastShape(stats) {
			if err := settleShapes(ctx, tx, campaignID, encounter); err != nil {
				return nil, err
			}
		}
	}
	after, zero, err := srd521.ResolvePlayerDamage(hp, maxHP, damage-absorbed, critical, saves)
	if err != nil {
		return nil, err
	}
	// A Death Ward replaces the first drop to 0 HP. The row lock above lets
	// only one damage instance trigger it.
	ward, err := srd521.DecodeDeathWard(stats)
	if err != nil {
		return nil, err
	}
	if drainsMaximum && !auraKeepsMaximum && damage > 0 && damage >= maxHP {
		// Death, not damage, ends this: nothing that answers a drop to 0 HP
		// applies.
		after, zero = 0, srd521.MaximumZeroDeath(hp, damage, saves)
	} else if zero != nil && hp > 0 && ward.Live(now) {
		after, zero = 1, srd521.DeathWardDrop(hp, maxHP, damage-absorbed, critical, saves)
		if err := endDeathWard(ctx, tx, campaignID, actorID); err != nil {
			return nil, err
		}
	}
	// Death outright leaves nothing for the features below to answer.
	if dust && zero != nil && hp > 0 && after == 0 {
		zero = srd521.DustDeath(zero)
	}
	if zero != nil && zero.Event == srd521.ZeroHPDropped && encounter.RageOf(actorID) != nil {
		if after, zero, err = relentlessRage(ctx, tx, campaignID, actorID, stats, encounter, zero, dice); err != nil {
			return nil, err
		}
	}
	if zero != nil && zero.Event == srd521.ZeroHPDropped && hp > 0 {
		if after, zero, err = giftOfTheProtectors(ctx, tx, campaignID, actorID, after, zero); err != nil {
			return nil, err
		}
	}
	// The Orc's once-a-day trait answers only what nothing above did.
	if zero != nil && zero.Event == srd521.ZeroHPDropped && hp > 0 {
		if after, zero, err = relentlessEndurance(ctx, tx, campaignID, actorID, now, zero); err != nil {
			return nil, err
		}
	}
	// The body of a host dies at 0 Hit Points, and an astral form is gone. What becomes of
	// the character is settled when the action is over (settleHosts, settleAstral).
	if zero != nil && after == 0 {
		zero = srd521.SpareDrop(stats, zero)
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, after, actorID, campaignID); err != nil {
		return nil, err
	}
	if damage > 0 && encounter != nil {
		encounter.StopDisplacement(actorID)
	}
	result := &playerDamage{HPBefore: hp, HP: after, Taken: damage, TempHPAbsorbed: absorbed, Resistance: resisted, ZeroHP: zero}
	// Relentless Rage can leave more HP than the damage started from; the
	// damage event still never raises HP.
	if result.Concentration, err = applyConcentrationEvents(ctx, tx, campaignID, actorID, hp, []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationDamageSource, SourceID: source, Damage: damage, HPAfter: min(after, hp)}}, encounter, dice); err != nil {
		return nil, err
	}
	if zero != nil {
		zero.HPAfter = after
		if err := saveDeathSaves(ctx, tx, campaignID, actorID, zero.After); err != nil {
			return nil, err
		}
		if zero.After.Dead {
			cause := srd521.DeathByDamage
			switch zero.Event {
			case srd521.ZeroHPMassiveDamage:
				cause = srd521.DeathByMassiveDamage
			case srd521.ZeroHPMaximum:
				cause = srd521.DeathByHPMaximum
			case srd521.ZeroHPDust:
				cause = srd521.DeathByDust
			}
			if err := recordDeath(ctx, tx, campaignID, actorID, now, cause); err != nil {
				return nil, err
			}
		}
		if zero.Event == srd521.ZeroHPDropped {
			if zero.Condition, err = ApplyConditionChange(ctx, tx, campaignID, actorID, encounter, srd521.ConditionChange{Condition: srd521.ConditionUnconscious, Apply: true}, dice); err != nil {
				return nil, err
			}
			if zero.Condition.Note != "" {
				zero.Reason += " " + zero.Condition.Note
			}
		}
	}
	if after == 0 {
		if err := endWardingBondAtZero(ctx, tx, campaignID, actorID); err != nil {
			return nil, err
		}
		mist, err := endMist(ctx, tx, campaignID, actorID, now, encounter)
		if err != nil {
			return nil, err
		}
		if mist && zero != nil {
			zero.Reason += " Gaseous Form ends on it."
		}
	}
	if damage > 0 {
		if result.Woke, err = wakeStung(ctx, tx, campaignID, actorID, encounter); err != nil {
			return nil, err
		}
		encounter.Witnessed(actorID)
	}
	if encounter != nil && encounter.Status == "active" {
		encounter.SetHP(actorID, after)
		if zero != nil && (zero.After.Dead || zero.Spared()) {
			encounter.Status = "completed"
		}
	}
	// Without its caster's Concentration a Polymorph ends at once.
	if len(result.Concentration) > 0 || after == 0 {
		if err := settleShapes(ctx, tx, campaignID, encounter); err != nil {
			return nil, err
		}
	}
	if bond != nil && damage > 0 {
		note, err := shareBondDamage(ctx, tx, campaignID, bond, part.Type, damage, source, dice)
		if err != nil {
			return nil, err
		}
		result.Resistance = srd521.WithShared(result.Resistance, note, damage)
	}
	return result, nil
}

// giftOfTheProtectors replaces a drop to 0 HP without dying outright with 1 HP
// when the character's name is on the page of a Warlock's Book of Shadows in
// this campaign and the page has not rescued anyone since that Warlock's last
// Long Rest. The use is spent in the same transaction, so concurrent drops
// rescue one creature at most. It returns the HP and 0 HP receipt to apply.
// Only a drop of Hit Points counts: Temporary Hit Points are spent before it.
func giftOfTheProtectors(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, after int, zero *srd521.ZeroHPReceipt) (int, *srd521.ZeroHPReceipt, error) {
	saved, err := spendProtectors(ctx, tx, campaignID, actorID)
	if err != nil {
		return 0, nil, err
	}
	if !saved {
		return after, zero, nil
	}
	return 1, srd521.ProtectorsDrop(zero), nil
}

// spendProtectors spends the page that holds the name of a character or a creature and
// reports whether there was one to spend.
func spendProtectors(ctx context.Context, tx pgx.Tx, campaignID, named uuid.UUID) (bool, error) {
	rows, err := tx.Query(ctx, `SELECT id,stats->'srd521' FROM player_characters WHERE campaign_id=$1 AND stats#>'{srd521,features,book_names}' ? $2 ORDER BY id FOR UPDATE`, campaignID, named.String())
	if err != nil {
		return false, err
	}
	var warlock uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return false, err
		}
		var build srd521.Build
		if json.Unmarshal(raw, &build) == nil && warlock == uuid.Nil && srd521.ProtectorsReason(&build, named.String()) == "" {
			warlock = id
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || warlock == uuid.Nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,protectors_spent}','1'),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND COALESCE((stats#>>'{srd521,features,protectors_spent}')::int,0)=0`, warlock, campaignID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// relentlessRage offers a raging Barbarian of level 11 that dropped to 0 HP
// without dying outright its Constitution save. Edda always makes it. The save
// is counted whatever its outcome; a success replaces the drop with twice the
// Barbarian level in HP, and a failure leaves the drop as it was. It returns
// the HP and 0 HP receipt to apply.
func relentlessRage(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, stats []byte, encounter *combat.Encounter, zero *srd521.ZeroHPReceipt, dice srd521.Dice) (int, *srd521.ZeroHPReceipt, error) {
	sheet, err := playerSheet(ctx, tx, campaignID, actorID)
	if err != nil {
		return 0, nil, err
	}
	if !srd521.HasFeature(sheet, srd521.FeatureRelentlessRage) {
		return 0, zero, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return 0, nil, err
	}
	var conditions srd521.Conditions
	for _, a := range encounter.Actors {
		if a.ID == actorID {
			conditions = a.Conditions
		}
	}
	r, err := srd521.ResolveRelentlessRage(sheet, envelope.Build.Features.RelentlessUses, conditions, actorID.String(), dice)
	if err != nil {
		return 0, nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,relentless_uses}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, r.UsesAfter, actorID, campaignID); err != nil {
		return 0, nil, err
	}
	if r.Success {
		out := srd521.RelentlessDrop(zero, r)
		out.Relentless = r
		return r.HPAfter, out, nil
	}
	out := *zero
	out.Relentless = r
	out.Reason = fmt.Sprintf("Relentless Rage: Constitution save %d against DC %d fails. ", r.Check.Total, r.DC) + zero.Reason
	return 0, &out, nil
}

// rollDeathSave rolls the player's Death Saving Throw, or outside an active
// encounter a Stable character's 1d4-hour recovery. It returns nil when none
// is due: the character has HP, is dead, or is Stable inside an encounter.
// Regaining 1 HP ends Unconscious and clears the counts; in an encounter the
// player's turn budget restarts with its Speed. Death completes the encounter.
func rollDeathSave(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (*srd521.ZeroHPReceipt, error) {
	var hp, maxHP, level, xp int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT hp,max_hp,stats,level,experience FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&hp, &maxHP, &stats, &level, &xp); err != nil {
		return nil, err
	}
	saves, err := srd521.DecodeDeathSaves(stats)
	if err != nil {
		return nil, err
	}
	active := encounter != nil && encounter.Status == "active"
	if hp != 0 || saves.Dead {
		return nil, nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	// This is the start of the character's turn: an ally's Aura of Life heals
	// it first, so no save or recovery time is rolled. It then has Hit Points,
	// so the same turn can't heal it again.
	aura, err := game.ReadAuraOfLife(ctx, tx, campaignID, actorID, now, true)
	cursed := srd521.IsRotting(stats)
	if cursed { // It regains no Hit Points.
		aura = nil
	}
	if err != nil || (aura == nil && saves.Stable && active) {
		return nil, err
	}
	var r *srd521.ZeroHPReceipt
	if aura != nil {
		r = srd521.AuraOfLifeRecovery(saves, maxHP)
	} else if saves.Stable {
		r, err = srd521.ResolveStableRecovery(saves, maxHP, cursed, dice)
	} else {
		var bless string
		if bless, err = rollBlessCast(ctx, tx, campaignID, actorID, encounter); err != nil {
			return nil, err
		}
		var bonus []srd521.Term
		if bonus, err = wardingBondSaveBonus(ctx, tx, campaignID, actorID, encounter); err != nil {
			return nil, err
		}
		// Legacy unsupported builds can still roll the existing Death Save;
		// only an exact source projection can add Champion's feature.
		sheet, _ := srd521.Project(stats, level, hp, maxHP, xp)
		beacon, err := game.BeaconOfHopeCastID(ctx, tx, campaignID, actorID, now)
		if err != nil {
			return nil, err
		}
		wards, err := game.ReadWards(ctx, tx, campaignID, actorID, now, encounter)
		if err != nil {
			return nil, err
		}
		if sheet == nil && (beacon != "" || wards != (srd521.Wards{})) {
			sheet = &srd521.CharacterSheet{}
		}
		if sheet != nil {
			sheet.BeaconOfHope, sheet.Wards = beacon != "", wards
		}
		if r, err = srd521.ResolveChampionDeathSave(sheet, saves, maxHP, bless, actorID.String(), dice, bonus...); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}
	if err := saveDeathSaves(ctx, tx, campaignID, actorID, r.After); err != nil {
		return nil, err
	}
	if r.After.Dead {
		if err := recordDeath(ctx, tx, campaignID, actorID, now, srd521.DeathBySaves); err != nil {
			return nil, err
		}
	}
	if r.Regained() {
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, r.HPAfter, actorID, campaignID); err != nil {
			return nil, err
		}
		if r.Condition, err = ApplyConditionChange(ctx, tx, campaignID, actorID, encounter, srd521.ConditionChange{Condition: srd521.ConditionUnconscious, Apply: false}, dice); err != nil {
			return nil, err
		}
	}
	if active {
		encounter.SetHP(actorID, r.HPAfter)
		if r.Regained() {
			encounter.ResetBudget()
		}
		if r.After.Dead {
			encounter.Status = "completed"
		}
	}
	return r, nil
}

// saveDeathSaves replaces stats.srd521_death_saves; the zero state removes it,
// with any record of an earlier death.
func saveDeathSaves(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, saves srd521.DeathSaves) error {
	if saves == (srd521.DeathSaves{}) {
		_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_death_saves'-'srd521_death',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID)
		return err
	}
	if saves.Dead {
		if err := game.SteedVanishes(ctx, tx, campaignID, actorID); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(saves)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_death_saves}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, actorID, campaignID)
	return err
}

// PreviewDeathSave prepares the acting character's explicit Death Saving Throw
// (or Stable recovery) outside encounters for the TUI. It takes no choices.
func (e *Engine) PreviewDeathSave(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, game.ActionIntent{ActorID: pc.ID, Kind: srd521.DeathSave}, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
