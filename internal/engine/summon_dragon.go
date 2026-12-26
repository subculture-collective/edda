package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmSummonDragon calls the Draconic Spirit (docs/summons.md): an NPC row with the
// caster's bond, which joins an active encounter right after the caster. The space it appears
// in was read again under lock.
func confirmSummonDragon(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt) error {
	space := game.ReadDragonSpace(pc.Stats, pc.CurrentLocationID)
	cast, ok := srd521.ParseDragonCast(plan.Choice)
	if sheet.Spellcasting == nil || !ok || space == nil || !space.CanAppear(plan.Spell.RangeFeet) {
		return ErrActionRefresh
	}
	until := r.TimeAfter + srd521.DragonCompanionSeconds
	if !cast.Brief {
		if r.After == nil || r.After.ID != request.ActionID.String() {
			return ErrActionRefresh
		}
		until = r.After.ExpiresAt
	}
	by := srd521.SpiritCaster{ID: pc.ID.String(), Cast: request.ActionID.String(), Slot: r.SlotLevel,
		AttackBonus: srd521.SpellAttackModifier(sheet).Value, SaveDC: srd521.SpellSaveDC(sheet), ProficiencyBonus: sheet.Proficiency.Value}
	summon, m, err := srd521.NewDraconicSpirit(cast, by, until)
	if err != nil {
		return ErrActionRefresh
	}
	if cast.Brief {
		if err := keepDragonCompanion(ctx, tx, campaignID, pc.ID, by.Cast, srd521.DragonCompanion{Choice: plan.Choice, ExpiresAt: until}); err != nil {
			return err
		}
	}
	name, hp := fmt.Sprintf("%s's Draconic Spirit", pc.Name), m.HP.Average
	id, err := placeSummon(ctx, tx, campaignID, pc, name, hp, space.DistanceFeet, summon)
	if err != nil {
		return err
	}
	if err := logSummoned(ctx, tx, campaignID, "Summon Dragon", "A Draconic Spirit appears.", id); err != nil {
		return err
	}
	if activeEncounter(encounter) {
		encounter.JoinAlly(summonedActor(id, name, hp, m.Speeds["fly"], m.Sizes[0], space.DistanceFeet, summon))
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, HPAfter: &hp,
		Outcome: fmt.Sprintf("appears %d feet from you with AC %d and %d Hit Points; it fights on your side, takes its turn right after yours and follows your spoken orders. You have Resistance to %s damage until the spell ends", space.DistanceFeet, m.AC, hp, cast.Resistance)})
	return nil
}

// keepDragonCompanion records a casting without Concentration in its caster's stats, where
// its end and the caster's own Resistance are read.
func keepDragonCompanion(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID, cast string, companion srd521.DragonCompanion) error {
	raw, err := json.Marshal(companion)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],COALESCE(stats->$3,'{}'::jsonb)||jsonb_build_object($4::text,$5::jsonb)),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`,
		campaignID, caster, srd521.DragonCompanionsKey, cast, raw)
}

// dragonOf is a Draconic Spirit's bond, or nil for any other creature.
func dragonOf(a *combat.EncounterActor) *srd521.Summon {
	if a == nil || a.Foe == nil || a.Foe.Summon == nil || !a.Foe.Summon.Draconic() {
		return nil
	}
	return a.Foe.Summon
}

// dragonBreath is the Breath Weapon that a Draconic Spirit uses with its Multiattack, also
// when no foe is in reach of a Rend. One damage roll stands for every foe in the Cone, and
// each makes a Dexterity saving throw for half. It returns what its turn tells of it.
func (r *emanationRun) dragonBreath(ctx context.Context, e *combat.Encounter, dragon *combat.EncounterActor) (string, error) {
	s := dragonOf(dragon)
	if s == nil || !activeEncounter(e) || dragon.HP <= 0 || dragon.IsIncapacitated() || !e.Budget.Action || e.Slowed(dragon.ID) || e.Budget.Dazed && e.Budget.Moved > 0 {
		return "", nil
	}
	foes := e.Cone(dragon.ID, srd521.DraconicBreathFeet)
	if len(foes) == 0 {
		return "", nil
	}
	e.Budget.Action = false
	caster, err := r.readAreaCaster(ctx, e)
	if err != nil {
		return "", err
	}
	roll, err := srd521.RollDraconicBreath(*s, r.dice)
	if err != nil {
		return "", ErrActionRefresh
	}
	told := []string{}
	for _, id := range foes {
		name := actorName(e, id)
		saver, err := r.breathSaver(ctx, e, caster, id, s.SaveDC)
		if err != nil {
			return "", err
		}
		if saver == nil {
			told = append(told, name+" needs a ruled Dexterity save")
			continue
		}
		save, err := saver.Save.Roll(r.dice)
		if err != nil {
			return "", err
		}
		amount := roll.Total
		if save.Success {
			amount /= 2
		}
		h, err := damageAreaTarget(withoutKillTracking(ctx), r.tx, r.campaignID, id, false, []srd521.DamagePart{{Type: roll.Type, Amount: amount}}, srd521.SummonDragonSpell, e, r.dice)
		if err != nil {
			return "", err
		}
		told = append(told, fmt.Sprintf("%s %s%s and takes %d %s damage%s", name, saveWord(save.Success, "dexterity"), saver.from(), h.Taken, roll.Type, strings.TrimSuffix(h.Note, ".")))
		if !activeEncounter(e) {
			break
		}
	}
	return fmt.Sprintf(" %s breathes %s in a %d-foot Cone (DC %d): %s.", dragon.Name, roll.Type, srd521.DraconicBreathFeet, s.SaveDC, strings.Join(told, "; ")), nil
}

// breathSaver is a foe's save against a Breath Weapon, or nil for a foe nobody ruled on. A
// spirit's breath is no spell, so Magic Resistance doesn't help.
func (r *emanationRun) breathSaver(ctx context.Context, e *combat.Encounter, caster *areaCaster, id uuid.UUID, dc int) (*areaSaver, error) {
	facts, err := game.FightFacts(ctx, r.tx, r.campaignID, id, caster.ID, caster.Location, true, e)
	if err != nil || facts == nil {
		return nil, err
	}
	if facts.Defense != nil && facts.Defense.MagicResistance {
		defense := *facts.Defense
		defense.MagicResistance = false
		own := *facts
		own.Defense = &defense
		facts = &own
	}
	return saverForFacts(ctx, r.tx, r.campaignID, caster.ID, id, "dexterity", "none", dc, e, facts)
}
