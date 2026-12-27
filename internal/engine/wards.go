package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// confirmWard commits one ward spell on its targets in the cast's transaction.
func confirmWard(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if len(targets) == 0 {
		return ErrActionRefresh
	}
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	switch plan.Spell.ID {
	case srd521.ForesightSpell, srd521.MindBlankSpell:
		if plan.Spell.ID == srd521.ForesightSpell {
			if err := endForesight(ctx, tx, campaignID, pc.ID); err != nil {
				return err
			}
		}
		for _, t := range targets {
			effect := srd521.NewRangerSpellEffect(plan.Spell.ID, request.ActionID.String(), pc.ID.String(), r.TimeAfter, r.Metamagic)
			if err := storeRangerEffect(ctx, tx, campaignID, t.ID, effect, r.TimeAfter); err != nil {
				return err
			}
			if plan.Spell.ID == srd521.ForesightSpell {
				result(t, timedRangerOutcome(effect, "has Advantage on D20 Tests, and other creatures have Disadvantage on attack rolls against it, for 8 hours"))
			} else {
				result(t, "is immune to Psychic damage and the Charmed condition for 24 hours. Magic can't sense its emotions or alignment, read its thoughts or find it")
			}
		}
	case srd521.SanctuarySpell:
		for _, t := range targets {
			effect := srd521.NewRangerSpellEffect(plan.Spell.ID, request.ActionID.String(), pc.ID.String(), r.TimeAfter, r.Metamagic)
			effect.DC = dc
			if err := storeRangerEffect(ctx, tx, campaignID, t.ID, effect, r.TimeAfter); err != nil {
				return err
			}
			result(t, fmt.Sprintf("is warded for 1 minute: a creature that targets it with an attack roll or a damaging spell must succeed on a Wisdom save (DC %d) or lose it. The spell ends when the target makes an attack roll, casts a spell or deals damage", dc))
		}
	case srd521.HeroesFeastSpell:
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return err
		}
		for _, t := range targets {
			entry, err := feastGuest(ctx, tx, campaignID, pc.ID, t, request, r.TimeAfter, dice)
			if err != nil {
				return err
			}
			r.Results = append(r.Results, *entry)
		}
	case srd521.HolyAuraSpell:
		for _, t := range targets {
			result(t, "has Advantage on all saving throws, and attack rolls against it have Disadvantage, while it is within 30 feet of you, for up to 1 minute of Concentration. A Fiend or an Undead that hits it with a melee attack roll must succeed on a Constitution save or be Blinded until the end of its next turn")
		}
	default:
		return ErrActionRefresh
	}
	return nil
}

// endForesight ends caster's earlier Foresight wherever it is: the spell ends
// early when it is cast again.
func endForesight(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT id,stats FROM player_characters WHERE campaign_id=$1 AND stats ? '`+srd521.RangerEffectsKey+`' ORDER BY id FOR UPDATE`, campaignID)
	if err != nil {
		return err
	}
	type holder struct {
		ID    uuid.UUID
		Stats []byte
	}
	holders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[holder])
	if err != nil {
		return err
	}
	for _, h := range holders {
		effects, err := srd521.DecodeRangerEffects(h.Stats)
		if err != nil {
			return ErrActionRefresh
		}
		kept, ended := srd521.EndForesight(effects, caster.String())
		if !ended {
			continue
		}
		encoded, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.RangerEffectsKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, h.ID, campaignID, encoded); err != nil {
			return err
		}
	}
	return nil
}

// feastGuest rolls one guest's 2d10 and saves what the feast gives it. A
// better feast it already had keeps governing.
func feastGuest(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID, t game.CohortTarget, request PreparedAction, now int, dice srd521.Dice) (*srd521.CohortResult, error) {
	var hp, maxHP int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT hp,max_hp,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&hp, &maxHP, &stats); err != nil {
		return nil, err
	}
	previous, err := srd521.DecodeFeast(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	rolls, bonus, err := srd521.RollCohortDice(2, 10, dice)
	if err != nil {
		return nil, err
	}
	next, gain := srd521.StackFeast(previous, srd521.AidEffect{CastID: request.ActionID.String(), CasterID: caster.String(), Bonus: bonus, StartedAt: now, ExpiresAt: now + srd521.HeroesFeastSeconds}, t.ID.String(), now)
	if gain < 0 {
		return nil, ErrActionRefresh
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET hp=hp+$3,max_hp=max_hp+$3,stats=jsonb_set(stats,'{`+srd521.FeastKey+`}',$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, t.ID, campaignID, gain, encoded); err != nil {
		return nil, err
	}
	after := hp + gain
	outcome := fmt.Sprintf("Resistance to Poison damage and Immunity to the Frightened and Poisoned conditions for 24 hours; 2d10 (%d + %d) = %d: Hit Point maximum %d to %d, current %d to %d", rolls[0], rolls[1], bonus, maxHP, maxHP+gain, hp, after)
	if next.CastID != request.ActionID.String() {
		outcome = fmt.Sprintf("2d10 (%d + %d) = %d: an earlier feast that gave more still applies, so this one adds no Hit Points now (%d of %d); for its 24 hours it applies if that one ends first", rolls[0], rolls[1], bonus, hp, maxHP)
	}
	return &srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome, HPBefore: &hp, HPAfter: &after}, nil
}

// wardSave gives s the Advantage of id's live wards on a saving throw of
// ability: Beacon of Hope's on Wisdom, Gaseous Form's on Strength, Dexterity and
// Constitution, Foresight's and Holy Aura's on every one.
func wardSave(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, ability string, encounter *combat.Encounter, s *areaSaver) error {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return err
	}
	if ability == "wisdom" {
		cast, err := game.BeaconOfHopeCastID(ctx, tx, campaignID, id, now)
		if err != nil {
			return err
		}
		if cast != "" {
			s.Save.Advantage = true
			s.Notes = append(s.Notes, srd521.BeaconOfHopeAdvantage)
		}
	}
	wards, err := game.ReadWards(ctx, tx, campaignID, id, now, encounter)
	if err != nil {
		return err
	}
	if labels, _ := wards.Advantage(srd521.SavingThrow, ability); len(labels) > 0 {
		s.Save.Advantage = true
		s.Notes = append(s.Notes, labels...)
	}
	return nil
}

// holyAuraRebuke Blinds a Fiend or an Undead that hit a creature under a live
// Holy Aura with a melee attack roll, until the end of the attacker's next
// turn, unless it succeeds on a Constitution save against the caster's DC. It
// costs no Reaction.
func holyAuraRebuke(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, attacker, target *combat.EncounterActor, attack *srd521.AttackReceipt, melee bool) error {
	if !melee || attack == nil || attacker == nil || target == nil || attacker.HP <= 0 || (attack.Outcome != "hit" && attack.Outcome != "critical-hit") {
		return nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return err
	}
	wards, err := game.ReadWards(ctx, tx, campaignID, target.ID, now, encounter)
	if err != nil || wards.HolyAura == "" {
		return err
	}
	caster, err := (&emanationRun{tx: tx, campaignID: campaignID}).readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	facts, err := game.FightFacts(ctx, tx, campaignID, attacker.ID, caster.ID, caster.Location, true, encounter)
	if err != nil {
		return err
	}
	kind := npcType(encounter, attacker.ID)
	if facts != nil && facts.Defense != nil {
		kind = cmp.Or(facts.Defense.Type, kind)
	}
	if !srd521.HolyAuraRebukes(kind) {
		return nil
	}
	dc, err := caster.saveDC(srd521.HolyAuraSpell)
	if err != nil {
		return err
	}
	if casting := caster.Build.Casting; casting != nil {
		dc = casting.Concentration.SaveDCFor(srd521.HolyAuraSpell, dc)
	}
	rebuke := &srd521.FoeSaveRider{Ability: "constitution", DC: dc, Condition: srd521.ConditionBlinded}
	attack.HolyAura = rebuke
	var saver *areaSaver
	if facts != nil && facts.Defense != nil {
		saver, err = saverForFacts(ctx, tx, campaignID, caster.ID, attacker.ID, rebuke.Ability, "none", dc, encounter, facts)
	} else {
		saver, err = statBlockSaver(ctx, tx, campaignID, caster.ID, attacker, rebuke.Ability, dc, encounter)
	}
	if err != nil {
		return err
	}
	if saver == nil {
		rebuke.Outcome = "unresolved"
		return nil
	}
	roll, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	rebuke.Roll, rebuke.AdvantageFrom = &roll, saver.Notes
	if roll.Success {
		rebuke.Outcome = "success"
		return nil
	}
	instance := srd521.ConditionInstance{ID: "holy-aura:" + uuid.NewString(), Condition: rebuke.Condition, Source: srd521.SourceID(srd521.HolyAuraSpell)}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, attacker.ID, encounter, instance, dice)
	if err != nil {
		return err
	}
	if !applied.Applied {
		rebuke.Outcome = "immune"
		return nil
	}
	rebuke.Outcome = "failure"
	encounter.AddTimed(combat.TimedCondition{HolderID: attacker.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: attacker.ID, SkipApplied: true})
	return nil
}

// holyAuraNote words the aura's answer to a hit for the turn's narrative.
func holyAuraNote(attack *srd521.AttackReceipt) string {
	if note := saveRiderNote(attack.HolyAura, "the attacker"); note != "" {
		return " Holy Aura:" + note
	}
	return ""
}

// sanctuaryHolds has a creature that is about to attack a character under a Sanctuary
// make its Wisdom save. It says how the save went, or "" when there is none, and
// whether the creature loses the attack.
func sanctuaryHolds(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, attacker, target *combat.EncounterActor) (string, bool, error) {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return "", false, err
	}
	wards, err := game.StoredWards(ctx, tx, campaignID, target.ID, now)
	if err != nil || wards.Sanctuary == "" {
		return "", false, err
	}
	caster, err := (&emanationRun{tx: tx, campaignID: campaignID}).readAreaCaster(ctx, encounter)
	if err != nil {
		return "", false, err
	}
	saver, err := saverFor(ctx, tx, campaignID, caster.ID, caster.Location, attacker.ID, "wisdom", "none", wards.SanctuaryDC, encounter)
	if err != nil || saver == nil {
		return "", false, err
	}
	roll, err := saver.Save.Roll(dice)
	if err != nil {
		return "", false, err
	}
	note := fmt.Sprintf("Sanctuary: Wisdom saving throw %d against DC %d%s. %s ", roll.Total, wards.SanctuaryDC, saver.from(), attacker.Name)
	if roll.Success {
		return note + "can attack you.", false, nil
	}
	return note + "loses its attack.", true, nil
}

// endSanctuary ends the Sanctuary on a character that attacked, cast a spell or dealt
// damage. One that the action itself cast on the character stays.
func endSanctuary(ctx context.Context, tx pgx.Tx, campaignID, actorID, action uuid.UUID) (bool, error) {
	return dropTimedSpells(ctx, tx, campaignID, actorID, func(e srd521.RangerEffect) bool {
		return e.Spell == srd521.SanctuarySpell && e.CastID != action.String()
	})
}
