package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// abilityKeys are the stat block keys of the abilities Channel Divinity saves
// use.
var abilityKeys = map[string]string{"wisdom": "wis", "constitution": "con"}

// channelSaver is a creature's saving throw against a Channel Divinity effect:
// a summoned creature's from its pinned stat block, any other creature's from
// its trusted rulings.
func channelSaver(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, id uuid.UUID, ability string, dc int, encounter *combat.Encounter) (*areaSaver, error) {
	if facts, ok := encounter.FactsOf(id); ok && facts.Summon != nil {
		record, err := facts.Summon.Record()
		block, found := record.Abilities[abilityKeys[ability]]
		if err != nil || !found {
			return nil, ErrActionRefresh
		}
		s := &areaSaver{Name: actorName(encounter, id), Save: srd521.AreaSave{DC: dc, Modifier: block.Save}}
		if actor := encounterActor(encounter, id); actor != nil {
			s.Save.AutoFail = actor.Conditions.AutoFailsSave(ability)
			s.Save.Creature, s.Save.Ability = creatureRoller(actor), ability
		}
		return s, wardSave(ctx, tx, campaignID, id, ability, encounter, s)
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, id, ability, "none", dc, encounter)
	if err != nil || saver.Defense == nil {
		return nil, cmpErr(err)
	}
	return saver, nil
}

// resolveChannelDivinity spends one Channel Divinity use and plays the effect
// the confirmed entry names, in the caller's transaction. The action was
// spent by the caller. The ledger, the Hit Points an effect changed and the
// conditions it gave are saved together; the receipt never lists a creature's
// Hit Points.
func resolveChannelDivinity(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.ChannelReceipt, string, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil || envelope.Build.Features == nil {
		return nil, "", ErrActionRefresh
	}
	own := *sheet
	sheet = &own
	srd521.BindChannel(&envelope.Build, sheet, request.Intent.EntryID)
	if !activeEncounter(encounter) || srd521.ChannelUnavailableReason(sheet, request.Intent.EntryID) != "" {
		return nil, "", ErrActionRefresh
	}
	entry := request.Intent.EntryID
	free := srd521.ChannelFree(entry)
	r := &srd521.ChannelReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.ChannelReceiptKind, Effect: srd521.ChannelEntryBase(entry), UsesBefore: srd521.ChannelDivinityLeft(sheet), SourceIDs: prepared.Preview.SourceIDs, Results: []srd521.ChannelResult{}}
	if r.UsesAfter = r.UsesBefore; !free {
		if err := srd521.SpendChannelDivinity(&envelope.Build, sheet); err != nil {
			return nil, "", ErrActionRefresh
		}
		r.UsesAfter--
	}
	selected, ok := game.ChannelSelection(prepared, request.TargetID, request.TargetIDs)
	if !ok {
		return nil, "", ErrActionRefresh
	}
	pcHP := pc.HP
	var narrative string
	var err error
	switch r.Effect {
	case srd521.ChannelDivineSense:
		if len(selected) != 0 {
			return nil, "", ErrActionRefresh
		}
		if !free {
			srd521.OpenDivineSense(&envelope.Build, prepared.Clock)
		}
		narrative, err = channelSense(ctx, tx, campaignID, pc.ID, prepared, encounter, entry, r)
	case srd521.ChannelAbjureFoes:
		narrative, err = channelAbjure(ctx, tx, campaignID, pc, sheet, encounter, selected, request, r, dice)
	case srd521.ChannelDivineSpark:
		narrative, err = channelSpark(ctx, tx, campaignID, pc, sheet, prepared, encounter, selected, entry, request, r, dice)
	case srd521.ChannelTurnUndead:
		narrative, err = channelTurnUndead(ctx, tx, campaignID, pc, sheet, encounter, selected, request, r, dice)
	case srd521.ChannelSacredWeapon:
		if free {
			narrative, err = channelSacredEnd(ctx, tx, campaignID, pc.ID, prepared.Clock, r)
			break
		}
		narrative, err = channelSacredWeapon(ctx, tx, campaignID, pc, sheet, selected, entry, prepared.Clock, r)
	case srd521.ChannelPreserve:
		narrative, pcHP, err = channelPreserve(ctx, tx, campaignID, pc, sheet, prepared, encounter, selected, entry, r, dice)
	default:
		return nil, "", ErrActionRefresh
	}
	if err != nil {
		return nil, "", err
	}
	b, err := envelope.Build.Whole()
	if err != nil {
		return nil, "", err
	}
	fields := map[string]any{"channel_divinity_spent": b.Features.ChannelDivinitySpent, "divine_sense_until": b.Features.DivineSenseUntil}
	if b.Features.OathChannelSpent > 0 {
		fields["oath_channel_spent"] = b.Features.OathChannelSpent
	}
	changed, err := json.Marshal(fields)
	if err != nil {
		return nil, "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats,'{srd521,features}',jsonb_strip_nulls((stats->'srd521'->'features')||$2::jsonb)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, pcHP, changed, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, "", err
	}
	encounter.SetHP(pc.ID, pcHP)
	return r, narrative, nil
}

// channelFear makes one creature save and, on a failure, gives it the
// Frightened condition (and Incapacitated for Turn Undead) until damage, for
// 1 minute. It returns the result.
func channelFear(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, id uuid.UUID, spell, source string, incapacitate bool, dc int, sear *searUndead, request PreparedAction, dice srd521.Dice) (srd521.ChannelResult, error) {
	a := encounterActor(encounter, id)
	if a == nil || a.Player || a.HP <= 0 {
		return srd521.ChannelResult{}, ErrActionRefresh
	}
	result := srd521.ChannelResult{TargetID: id.String(), Target: a.Name}
	saver, err := channelSaver(ctx, tx, campaignID, pc, id, "wisdom", dc, encounter)
	if err != nil {
		return result, err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return result, err
	}
	result.Saved = &saved
	if saved {
		result.Outcome = saveWord(true, "wisdom") + ": no effect"
		return result, nil
	}
	// Sear Undead's one roll damages each Undead that failed, before the
	// conditions: its damage does not end Turn Undead, later damage does.
	var searNote string
	if sear != nil {
		if !sear.rolled {
			rolls, total, err := srd521.RollCohortDice(sear.count, 8, dice)
			if err != nil {
				return result, err
			}
			sear.rolls, sear.total, sear.rolled = rolls, total, true
		}
		hurt, err := damageAreaTarget(ctx, tx, campaignID, id, false, []srd521.DamagePart{{Type: "radiant", Amount: sear.total}}, "sear-undead-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return result, err
		}
		result.Damage = hurt.Taken
		searNote = fmt.Sprintf(" and takes %d radiant damage from Sear Undead%s", hurt.Taken, hurt.Note)
		if after := encounterActor(encounter, id); after == nil || after.HP <= 0 || !activeEncounter(encounter) {
			result.Outcome = saveWord(false, "wisdom") + searNote + " and falls"
			return result, nil
		}
	}
	conditions := []string{srd521.ConditionFrightened}
	if incapacitate {
		conditions = append(conditions, srd521.ConditionIncapacitated)
	}
	var given []string
	for _, condition := range conditions {
		instance := srd521.ConditionInstance{ID: spell + ":" + request.ActionID.String() + ":" + condition, Condition: condition, Source: source}
		if condition == srd521.ConditionFrightened {
			instance.Creator = pc.ID.String()
		}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, id, encounter, instance, dice)
		if err != nil {
			return result, err
		}
		if !applied.Applied {
			continue
		}
		// Each condition has its own record so damage and the minute end only
		// this effect's contribution.
		encounter.StartAffliction(combat.Affliction{CastID: request.ActionID.String() + ":" + condition, Spell: spell, CasterID: pc.ID, TargetID: id, InstanceID: instance.ID, Source: source, DamageEnds: true}, srd521.ChannelFearRounds)
		given = append(given, condition)
	}
	switch {
	case len(given) == 0:
		result.Outcome = saveWord(false, "wisdom") + searNote + ": it is immune to the condition"
	case spell == srd521.AbjureFoesSpell:
		result.Outcome = saveWord(false, "wisdom") + ": it is Frightened for 1 minute or until it takes damage, and on its turns can do only one of moving, taking an action or taking a Bonus Action"
	default:
		result.Outcome = saveWord(false, "wisdom") + searNote + ": it is " + strings.Join(given, " and ") + " for 1 minute, until it takes damage"
	}
	return result, nil
}

// channelAbjure plays Abjure Foes on up to Charisma-modifier creatures.
func channelAbjure(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, ids []uuid.UUID, request PreparedAction, r *srd521.ChannelReceipt, dice srd521.Dice) (string, error) {
	if len(ids) < 1 || len(ids) > srd521.ChannelTargetCount(sheet.Abilities["charisma"].Modifier.Value) {
		return "", ErrActionRefresh
	}
	dc := srd521.ChannelSaveDC(sheet, "charisma")
	var lines []string
	for _, id := range ids {
		if !encounter.IsFoe(id) {
			return "", ErrActionRefresh
		}
		result, err := channelFear(ctx, tx, campaignID, pc, encounter, id, srd521.AbjureFoesSpell, srd521.AbjureFoesConditionSource, false, dc, nil, request, dice)
		if err != nil {
			return "", err
		}
		r.Results = append(r.Results, result)
		lines = append(lines, result.Target+" "+result.Outcome)
	}
	return "Abjure Foes with a Magic action: " + strings.Join(lines, "; ") + ".", nil
}

// searUndead is Sear Undead's one shared roll: rolled with the first Undead that
// fails its save, and dealt to each one that fails.
type searUndead struct {
	count  int
	rolled bool
	rolls  []int
	total  int
}

// channelTurnUndead plays Turn Undead on each chosen creature: one that is not
// Undead is not affected and rolls nothing.
func channelTurnUndead(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, ids []uuid.UUID, request PreparedAction, r *srd521.ChannelReceipt, dice srd521.Dice) (string, error) {
	if len(ids) < 1 {
		return "", ErrActionRefresh
	}
	dc := srd521.ChannelSaveDC(sheet, "wisdom")
	var sear *searUndead
	if srd521.TurnUndeadSear(request.Intent.EntryID) {
		sear = &searUndead{count: srd521.SearUndeadDice(sheet.Abilities["wisdom"].Modifier.Value)}
	}
	var lines []string
	for _, id := range ids {
		a := encounterActor(encounter, id)
		if a == nil || a.Player || a.HP <= 0 {
			// An earlier Sear Undead may have ended the encounter.
			if sear != nil && sear.rolled && !activeEncounter(encounter) {
				break
			}
			return "", ErrActionRefresh
		}
		kind, err := game.MagicCreatureType(ctx, tx, campaignID, id, game.ChannelCreatureType(encounter, id))
		if err != nil {
			return "", err
		}
		if !srd521.IsUndead(kind) {
			result := srd521.ChannelResult{TargetID: id.String(), Target: a.Name, Outcome: "is not Undead: Turn Undead does not affect it"}
			r.Results = append(r.Results, result)
			lines = append(lines, result.Target+" "+result.Outcome)
			continue
		}
		result, err := channelFear(ctx, tx, campaignID, pc, encounter, id, srd521.TurnUndeadSpell, srd521.TurnUndeadConditionSource, true, dc, sear, request, dice)
		if err != nil {
			return "", err
		}
		r.Results = append(r.Results, result)
		lines = append(lines, result.Target+" "+result.Outcome)
	}
	if sear != nil && sear.rolled {
		r.Dice, r.Total = sear.rolls, sear.total
	}
	return "Turn Undead with a Magic action: " + strings.Join(lines, "; ") + ".", nil
}

// channelSpark plays Divine Spark on the one creature chosen: healing an ally
// or a Constitution save for Necrotic or Radiant damage on a foe.
func channelSpark(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, ids []uuid.UUID, entry string, request PreparedAction, r *srd521.ChannelReceipt, dice srd521.Dice) (string, error) {
	mode, ok := srd521.SparkMode(entry)
	if !ok || len(ids) != 1 {
		return "", ErrActionRefresh
	}
	// Supreme Healing maximizes the healing dice, never the damage dice.
	sparkDice := dice
	if mode == srd521.SparkHeal {
		now, err := damageClock(ctx, tx, campaignID, encounter)
		if err != nil {
			return "", err
		}
		if sparkDice, err = beaconDice(ctx, tx, campaignID, ids[0], now, srd521.HealingDice(sheet, dice)); err != nil {
			return "", err
		}
	}
	rolls, total, err := srd521.ResolveDivineSpark(srd521.ClericLevel(sheet), sheet.Abilities["wisdom"].Modifier.Value, sparkDice)
	if err != nil {
		return "", err
	}
	r.Mode, r.Dice, r.Total = mode, rolls, total
	id := ids[0]
	a := encounterActor(encounter, id)
	if a == nil || a.Player || a.HP <= 0 && !encounter.CanHeal(*a) {
		return "", ErrActionRefresh
	}
	result := srd521.ChannelResult{TargetID: id.String(), Target: a.Name}
	if mode == srd521.SparkHeal {
		result.Healing = total
		if result.Outcome, err = mendAlly(ctx, tx, campaignID, prepared, encounter, id, total, dice); err != nil {
			return "", err
		}
		r.Results = append(r.Results, result)
		return fmt.Sprintf("Divine Spark with a Magic action: %dd8 %+d, %s %s.", len(rolls), sheet.Abilities["wisdom"].Modifier.Value, a.Name, result.Outcome), nil
	}
	if !encounter.IsFoe(id) {
		return "", ErrActionRefresh
	}
	saver, err := channelSaver(ctx, tx, campaignID, pc, id, "constitution", srd521.ChannelSaveDC(sheet, "wisdom"), encounter)
	if err != nil {
		return "", err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return "", err
	}
	result.Saved = &saved
	amount := srd521.SparkDamage(total, saved)
	hurt, err := damageAreaTarget(ctx, tx, campaignID, id, false, []srd521.DamagePart{{Type: mode, Amount: amount}}, "divine-spark-"+request.ActionID.String(), encounter, dice)
	if err != nil {
		return "", err
	}
	result.Damage = hurt.Taken
	result.Outcome = fmt.Sprintf("%s and takes %d %s damage%s", saveWord(saved, "constitution"), hurt.Taken, mode, hurt.Note)
	r.Results = append(r.Results, result)
	return fmt.Sprintf("Divine Spark with a Magic action: %dd8 %+d, %s %s.", len(rolls), sheet.Abilities["wisdom"].Modifier.Value, a.Name, result.Outcome), nil
}

// regainsNow words what healing does to a creature in the encounter.
func regainsNow(encounter *combat.Encounter, id uuid.UUID, amount int) string {
	if encounter.HealingBlocked(id) {
		return "can't regain Hit Points right now"
	}
	return fmt.Sprintf("regains %d Hit Points", amount)
}

// channelPreserve shares the Preserve Life pool among the Bloodied creatures
// the entry names. It returns the Cleric's Hit Points after its own share.
func channelPreserve(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, ids []uuid.UUID, entry string, r *srd521.ChannelReceipt, dice srd521.Dice) (string, int, error) {
	allocations, err := srd521.ParsePreserveEntry(entry)
	if err != nil || !srd521.ChannelPreserveWithin(srd521.ClericLevel(sheet), allocations) || len(ids) != 0 {
		return "", 0, ErrActionRefresh
	}
	pcHP := pc.HP
	var lines []string
	for _, share := range allocations {
		id, err := uuid.Parse(share.ID)
		if err != nil {
			return "", 0, ErrActionRefresh
		}
		// Every named creature was offered by the preview as Bloodied and in reach.
		if !offersShare(prepared, id) {
			return "", 0, ErrActionRefresh
		}
		result := srd521.ChannelResult{TargetID: id.String(), Healing: share.Amount}
		if id == pc.ID {
			result.Target = pc.Name
			healed, err := srd521.PreserveHealing(sheet.HP.Value, sheet.MaxHP.Value, share.Amount)
			if err != nil {
				return "", 0, ErrActionRefresh
			}
			if encounter.HealingBlocked(id) {
				healed = 0
			}
			pcHP += healed
			result.Outcome = regainsNow(encounter, id, share.Amount)
		} else {
			a := encounterActor(encounter, id)
			if a == nil {
				return "", 0, ErrActionRefresh
			}
			result.Target = a.Name
			healed, err := srd521.PreserveHealing(a.HP, a.MaxHP, share.Amount)
			if err != nil {
				return "", 0, ErrActionRefresh
			}
			if result.Outcome, err = mendAlly(ctx, tx, campaignID, prepared, encounter, id, healed, dice); err != nil {
				return "", 0, err
			}
		}
		r.Results = append(r.Results, result)
		lines = append(lines, result.Target+" "+result.Outcome)
	}
	r.Total = 0
	for _, share := range allocations {
		r.Total += share.Amount
	}
	return fmt.Sprintf("Preserve Life with a Magic action: %s.", strings.Join(lines, "; ")), pcHP, nil
}

// turnUndeadTurn ends Turn Undead on every creature whose Cleric is
// Incapacitated or dead, each condition instance of this effect only, and marks
// an Undead that is still turned: on its turn it moves as far from the Cleric
// as it can.
func (r *emanationRun) turnUndeadTurn(encounter *combat.Encounter, creature uuid.UUID) {
	for _, a := range slices.Clone(encounter.Afflictions) {
		if a.Spell != srd521.TurnUndeadSpell {
			continue
		}
		if caster := encounterActor(encounter, a.CasterID); caster == nil || caster.HP <= 0 || caster.IsIncapacitated() {
			if gone := encounter.EndAffliction(a.TargetID, a.CastID); gone != nil {
				r.areaNotes = append(r.areaNotes, fmt.Sprintf("Turn Undead ends on %s: the Cleric is Incapacitated or dead.", actorName(encounter, a.TargetID)))
			}
		}
	}
	if slices.ContainsFunc(encounter.Afflictions, func(a combat.Affliction) bool { return a.Spell == srd521.TurnUndeadSpell && a.TargetID == creature }) && encounter.IsFoe(creature) {
		encounter.Budget.Turned = true
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s is turned: on this turn it moves as far from the Cleric as it can.", actorName(encounter, creature)))
	}
}

// channelSacredWeapon imbues the one held Melee weapon the entry names. The
// weapon item carries the imbuement; a new one ends the Paladin's earlier
// imbuement on any item, so only one weapon is imbued at a time.
func channelSacredWeapon(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, selected []uuid.UUID, entry string, now int, r *srd521.ChannelReceipt) (string, error) {
	if len(selected) != 0 {
		return "", ErrActionRefresh
	}
	item, err := game.ReadSacredWeaponItem(ctx, tx, campaignID, pc.ID, entry, true)
	if err != nil {
		return "", err
	}
	if item == nil {
		return "", ErrActionRefresh
	}
	if err := endSacredWeapon(ctx, tx, campaignID, pc.ID); err != nil {
		return "", err
	}
	effect, err := json.Marshal(srd521.SacredWeaponEffect{CastID: item.ID.String(), CasterID: pc.ID.String(), StartedAt: now, ExpiresAt: now + srd521.SacredWeaponSeconds})
	if err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{`+srd521.SacredWeaponKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND equipped`, effect, item.ID, campaignID, pc.ID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrActionRefresh
	}
	bonus := srd521.SacredWeaponAttackBonus(sheet)
	outcome := fmt.Sprintf("is imbued for 10 minutes or until you use Sacred Weapon again: +%d to its attack rolls, each hit deals its normal damage type or Radiant as you choose, and %s", bonus, srd521.SacredWeaponLightText())
	r.Results = append(r.Results, srd521.ChannelResult{TargetID: item.ID.String(), Target: item.Name, Outcome: outcome})
	return fmt.Sprintf("Your %s %s.", item.Name, outcome), nil
}
