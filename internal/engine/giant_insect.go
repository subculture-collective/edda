package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmGiantInsect summons the insect (docs/summons.md): an NPC row with the caster's
// bond, which joins an active encounter right after the caster. The space it appears in was
// read again under lock.
func confirmGiantInsect(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt) error {
	space := game.ReadInsectSpace(pc.Stats, pc.CurrentLocationID)
	if sheet.Spellcasting == nil || space == nil || !space.CanAppear(srd521.GiantInsectRangeFeet) {
		return ErrActionRefresh
	}
	summon, m, err := srd521.NewGiantInsect(plan.Choice, pc.ID.String(), request.ActionID.String(), r.SlotLevel, srd521.SpellAttackModifier(sheet).Value, srd521.SpellSaveDC(sheet), r.TimeAfter)
	if err != nil {
		return ErrActionRefresh
	}
	name, hp := fmt.Sprintf("%s's giant %s", pc.Name, summon.Kind), m.HP.Average
	id, err := placeSummon(ctx, tx, campaignID, pc, name, hp, space.DistanceFeet, summon)
	if err != nil {
		return err
	}
	if err := logSummoned(ctx, tx, campaignID, "Giant Insect", fmt.Sprintf("A giant %s appears.", summon.Kind), id); err != nil {
		return err
	}
	if activeEncounter(encounter) {
		encounter.JoinAlly(summonedActor(id, name, hp, m.Speeds["walk"], m.Sizes[0], space.DistanceFeet, summon))
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, HPAfter: &hp,
		Outcome: fmt.Sprintf("appears %d feet from you with AC %d and %d Hit Points; it fights on your side, takes its turn right after yours and follows your spoken orders", space.DistanceFeet, m.AC, hp)})
	return nil
}

// placeSummon puts a summoned creature with these Hit Points into the caster's scene, feet
// away.
func placeSummon(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, name string, hp, feet int, summon srd521.Summon) (uuid.UUID, error) {
	bond, err := json.Marshal(summon)
	if err != nil {
		return uuid.Nil, err
	}
	facts, err := game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: feet, Cover: "none"}, nil)
	if err != nil {
		return uuid.Nil, err
	}
	id := uuid.Nil
	err = tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,$2,$3,$4,jsonb_build_object('`+srd521.SummonKey+`',$5::jsonb,'srd521_target',$6::jsonb)) RETURNING id`,
		campaignID, name, hp, *pc.CurrentLocationID, bond, facts).Scan(&id)
	return id, err
}

// logSummoned records that the player saw the creatures of a spell appear, so the scene
// knows them.
func logSummoned(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, spell, told string, ids ...uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,$2,'game_action',$3,$4::uuid[] FROM session_logs WHERE campaign_id=$1`, campaignID, spell, told, ids)
	return err
}

// summonedActor is a summoned creature that joins its caster's fight feet away.
func summonedActor(id uuid.UUID, name string, hp, speed int, size string, feet int, summon srd521.Summon) combat.EncounterActor {
	sight := true
	return combat.EncounterActor{ID: id, Name: name, Ally: true, HP: hp, MaxHP: hp, Speed: speed, Size: size,
		Foe: &combat.FoeFacts{Summon: &summon, Space: &combat.Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none", Revision: summon.CastID}}}
}

// insectOf is the insect's bond of an ally, or nil for any other creature.
func insectOf(a *combat.EncounterActor) *srd521.Summon {
	if a == nil || a.Foe == nil || a.Foe.Summon == nil || !a.Foe.Summon.Insect() {
		return nil
	}
	return a.Foe.Summon
}

// firesWebs reports a giant spider, which has a ranged attack.
func firesWebs(a *combat.EncounterActor) bool {
	s := insectOf(a)
	return s != nil && s.Kind == srd521.InsectSpider
}

// webQuarry is the foe a giant spider attacks from where it stands: the nearest one that its
// Web Bolts reach. It is nil for any other creature.
func webQuarry(e *combat.Encounter, ally *combat.EncounterActor) *combat.EncounterActor {
	if !firesWebs(ally) {
		return nil
	}
	return e.InSight(ally.ID, srd521.InsectWebFeet)
}

// insectAttack is what a giant insect attacks target with: a Poison Jab, or for one out of
// its reach a spider's Web Bolt.
func insectAttack(e *combat.Encounter, insect, target uuid.UUID) string {
	if firesWebs(encounterActor(e, insect)) && !e.InReach(insect, target, srd521.InsectJabFeet) {
		return srd521.InsectWeb
	}
	return srd521.InsectJab
}

// insectSpew is the Venomous Spew of a giant centipede, a Bonus Action on its turn after its
// attacks: on the foe it struck, or on the nearest one within 10 feet.
func (r *emanationRun) insectSpew(ctx context.Context, e *combat.Encounter, insect *combat.EncounterActor, struck uuid.UUID) error {
	s := insectOf(insect)
	if s == nil || s.Kind != srd521.InsectCentipede || !activeEncounter(e) || insect.HP <= 0 || insect.IsIncapacitated() || !e.Budget.BonusAction ||
		(e.Slowed(insect.ID) || e.Budget.Dazed) && struck != uuid.Nil {
		return nil
	}
	foe := encounterActor(e, struck)
	if foe == nil || !foe.Standing() || !e.InReach(insect.ID, foe.ID, srd521.InsectSpewFeet) || !e.CanSee(insect.ID, foe.ID) {
		foe = e.InSight(insect.ID, srd521.InsectSpewFeet)
	}
	if foe == nil {
		return nil
	}
	saver, err := statBlockSaver(ctx, r.tx, r.campaignID, insect.ID, foe, "constitution", s.SaveDC, e)
	if err != nil {
		return err
	}
	if saver == nil {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Venomous Spew needs a supported Constitution save of %s.", foe.Name))
		return nil
	}
	e.Budget.BonusAction = false
	saver.against(srd521.ConditionPoisoned)
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	note := fmt.Sprintf("Venomous Spew on %s: Constitution saving throw %d against DC %d%s.", foe.Name, save.Total, save.DC, saver.from())
	if save.Success {
		r.areaNotes = append(r.areaNotes, note+" Success: no effect.")
		return nil
	}
	instance := srd521.ConditionInstance{ID: "venomous-spew:" + uuid.NewString(), Condition: srd521.ConditionPoisoned, Source: srd521.GiantInsectSource}
	applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, foe.ID, e, instance, r.dice)
	if err != nil {
		return err
	}
	if !applied.Applied {
		r.areaNotes = append(r.areaNotes, note+" Failure: immune to Poisoned.")
		return nil
	}
	e.AddTimed(combat.TimedCondition{HolderID: foe.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: insect.ID, AtStart: true})
	r.areaNotes = append(r.areaNotes, note+" Failure: Poisoned until the start of the centipede's next turn.")
	return nil
}
