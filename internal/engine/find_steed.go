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

const (
	steedSource = "srd-5.2.1:spells/" + srd521.FindSteedSpell
	// steedGear is what a vanishing steed leaves: Edda keeps no inventory for
	// an NPC, so the GM keeps track of anything it carried.
	steedGear = "anything it was wearing or carrying stays where it was"
)

// companionActor is the place in an encounter of a creature that shares your
// Initiative: a steed, which is Large, or an animated object.
func companionActor(start combat.FoeStart) combat.EncounterActor {
	a, facts := start.Actor, start.Facts
	a.Ally, a.Size, a.Foe = true, "large", &facts
	if facts.Summon.Animated() {
		a.Size = facts.Summon.Size
	}
	return a
}

// steedQuarry is the foe an ally strikes. A steed whose caster is
// Incapacitated protects them first: it picks a foe engaged with it that is
// also beside the caster.
func steedQuarry(e *combat.Encounter, ally *combat.EncounterActor, engaged *combat.EncounterActor) *combat.EncounterActor {
	if engaged == nil || !ally.IsSteed() {
		return engaged
	}
	for _, a := range e.Actors {
		if a.Player && !a.IsIncapacitated() {
			return engaged
		}
	}
	for i := range e.Actors {
		a := &e.Actors[i]
		if a.Player || a.Ally || !a.Standing() || e.DistanceTo(a.ID) < 0 || e.DistanceTo(a.ID) > 5 {
			continue
		}
		if near, err := e.Within5(ally.ID, a.ID); err == nil && near {
			return a
		}
	}
	return engaged
}

// confirmSteed commits a Find Steed choice (docs/summons.md): the casting,
// which summons the caster's one steed, or the steed's Bonus Action. The
// scene ruling and the steed are read again under lock.
func confirmSteed(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, target game.CohortTarget, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	steed, err := game.ReadSteed(ctx, tx, campaignID, pc, true)
	if err != nil || pc.CurrentLocationID == nil || sheet.Spellcasting == nil {
		return ErrActionRefresh
	}
	scene, _ := game.ReadSteedScene(pc.Stats, pc.CurrentLocationID)
	if plan.Choice == srd521.CohortSteedBonus {
		return confirmSteedBonus(ctx, tx, campaignID, pc, steed, scene, target, sheet, encounter, request, r, dice)
	}
	creatureType, different, _, ok := srd521.ParseSteedCast(plan.Choice)
	space := scene.Space
	if !ok || space == nil || !space.CanAppear(srd521.SteedRangeFeet) {
		return ErrActionRefresh
	}
	summon, m, err := srd521.NewSteed(creatureType, pc.ID.String(), request.ActionID.String(), r.SlotLevel, srd521.SpellAttackModifier(sheet).Value, srd521.SpellSaveDC(sheet))
	if err != nil {
		return ErrActionRefresh
	}
	summon.FromItem = sheet.Spellcasting.Item != nil
	old := uuid.Nil
	if steed != nil {
		// A steed's spent Bonus Action stays spent until a Long Rest.
		old, summon.BonusSpent = steed.Target.ID, steed.Summon.BonusSpent
	}
	encoded, err := json.Marshal(summon)
	if err != nil {
		return err
	}
	facts, err := game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: space.DistanceFeet, Cover: "none"}, nil)
	if err != nil {
		return err
	}
	name := pc.Name + "'s steed (" + strings.ToUpper(creatureType[:1]) + creatureType[1:] + ")"
	hp, id := m.HP.Average, old
	outcome := fmt.Sprintf("appears with AC %d and %d Hit Points in an unoccupied space %d feet from you; it fights as your ally and takes its turn right after yours, and you can ride it", m.AC, hp, space.DistanceFeet)
	if m.Speeds["fly"] > 0 {
		outcome += "; Speed 60 ft., Fly 60 ft."
	}
	if steed != nil && !different {
		if err := guarded(ctx, tx, `UPDATE npcs SET name=$1,alive=true,hp=$2,location_id=$3,properties=(properties-'`+srd521.DeathRecordKey+`'-'`+srd521.ResistancesKey+`')||jsonb_build_object('`+srd521.SummonKey+`',$4::jsonb,'srd521_target',$5::jsonb),updated_at=clock_timestamp() WHERE id=$6 AND campaign_id=$7`, name, hp, *pc.CurrentLocationID, encoded, facts, id, campaignID); err != nil {
			return err
		}
	} else {
		if steed != nil {
			if err := guarded(ctx, tx, `UPDATE npcs SET alive=false,hp=0,location_id=NULL,properties=properties-'`+srd521.SummonKey+`'-'srd521_target',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, old, campaignID); err != nil {
				return err
			}
			outcome = "replaces your earlier steed, which disappears; " + steedGear + ". It " + outcome
		}
		if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,$2,$3,$4,jsonb_build_object('`+srd521.SummonKey+`',$5::jsonb,'srd521_target',$6::jsonb)) RETURNING id`, campaignID, name, hp, *pc.CurrentLocationID, encoded, facts).Scan(&id); err != nil {
			return err
		}
		// The player saw it appear: record the NPC as met, so it is known to
		// the scene and joins the caster's encounters.
		if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Find Steed','game_action','A steed appears.',ARRAY[$2]::uuid[] FROM session_logs WHERE campaign_id=$1`, campaignID, id); err != nil {
			return err
		}
	}
	if activeEncounter(encounter) {
		if old != uuid.Nil {
			encounter.Leave(old)
		}
		feet, sight := space.DistanceFeet, true
		encounter.JoinAlly(combat.EncounterActor{ID: id, Name: name, Ally: true, HP: hp, MaxHP: hp, Speed: m.Speeds["walk"], Size: "large",
			Foe: &combat.FoeFacts{Summon: &summon, Space: &combat.Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none", Revision: summon.CastID}}})
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: outcome, HPAfter: &hp})
	return nil
}

// confirmSteedBonus uses the Bonus Action of the steed's type: Fell Glare, Fey
// Step or Healing Touch. Each works once until a Long Rest.
func confirmSteedBonus(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, steed *game.SteedRow, scene srd521.SteedScene, target game.CohortTarget, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if steed == nil || !steed.Present || steed.Summon.BonusSpent {
		return ErrActionRefresh
	}
	ability := steed.Summon.SteedBonusAction()
	spent := steed.Summon
	spent.BonusSpent = true
	encoded, err := json.Marshal(spent)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.SummonKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`, encoded, steed.Target.ID, campaignID); err != nil {
		return err
	}
	var actor *combat.EncounterActor
	if activeEncounter(encounter) {
		if actor = encounterActor(encounter, steed.Target.ID); actor != nil {
			actor.Foe.Summon.BonusSpent = true
		}
	}
	r.SourceIDs = append(r.SourceIDs, steedSource)
	result := srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name}
	switch steed.Summon.Type {
	case "fiend":
		if !activeEncounter(encounter) || actor == nil || !scene.Sighted(target.ID.String(), ability.RangeFeet) {
			return ErrActionRefresh
		}
		saver, err := channelSaver(ctx, tx, campaignID, pc, target.ID, "wisdom", steed.Summon.SaveDC, encounter)
		if err != nil {
			return err
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		result.Outcome = ability.Name + ": " + saveWord(saved, "wisdom")
		if saved {
			result.Outcome += ": no effect"
			break
		}
		instance := srd521.ConditionInstance{ID: "fell-glare:" + request.ActionID.String(), Condition: srd521.ConditionFrightened, Source: steedSource, Creator: pc.ID.String()}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, instance, dice)
		if err != nil {
			return err
		}
		if !applied.Applied {
			result.Outcome += ": it is immune to the Frightened condition"
			break
		}
		encounter.AddFellGlare(instance.ID, pc.ID, target.ID)
		result.Outcome += ": it is Frightened until the end of your next turn"
	case "celestial":
		steedFeet := steed.Distance
		if actor != nil && actor.Foe.Space != nil && actor.Foe.Space.DistanceFeet != nil {
			steedFeet = *actor.Foe.Space.DistanceFeet
		}
		if target.ID == pc.ID {
			if steedFeet > ability.RangeFeet {
				return ErrActionRefresh
			}
			target.Kind = "character"
		} else if !scene.Sighted(target.ID.String(), ability.RangeFeet) {
			return ErrActionRefresh
		}
		rolled, total := make([]int, ability.HealingDice), steed.Summon.Slot
		for i := range rolled {
			rolled[i] = dice.Intn(ability.HealingSides) + 1
			total += rolled[i]
		}
		if target.Kind == "creature" {
			if err := tx.QueryRow(ctx, `SELECT COALESCE((properties->'srd521_target'->>'max_hp')::int,hp+$1) FROM npcs WHERE id=$2 AND campaign_id=$3 FOR UPDATE`, total, target.ID, campaignID).Scan(&target.MaxHP); err != nil {
				return err
			}
			if a := encounterActor(encounter, target.ID); activeEncounter(encounter) && a != nil && a.MaxHP > 0 {
				target.MaxHP = a.MaxHP
			}
		}
		r.Dice, r.Total = rolled, total
		healed, err := healCohortTarget(ctx, tx, campaignID, target, total, encounter, dice)
		if err != nil {
			return err
		}
		result = healed
		result.Outcome = ability.Name + ": " + healed.Outcome
	default:
		step := scene.Step
		if !step.Legal() {
			return ErrActionRefresh
		}
		facts, err := game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: step.CasterFeet, Cover: "none"}, nil)
		if err != nil {
			return err
		}
		rider := activeEncounter(encounter) && encounter.RidingHorse(pc.ID) && encounter.Mount.Horse == steed.Target.ID
		if rider {
			if facts, err = game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: 0, Cover: "none"}, nil); err != nil {
				return err
			}
		}
		if err := guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`, facts, steed.Target.ID, campaignID); err != nil {
			return err
		}
		if actor != nil && actor.Foe.Space != nil {
			feet := step.CasterFeet
			if rider {
				feet = 0
			}
			space := *actor.Foe.Space
			space.DistanceFeet = &feet
			actor.Foe.Space = &space
		}
		result = srd521.CohortResult{TargetID: steed.Target.ID.String(), Target: steed.Target.Name, Outcome: fmt.Sprintf("%s: teleports %d feet to an unoccupied space", ability.Name, step.Feet)}
		if rider {
			result.Outcome += ", carrying you"
		}
	}
	r.Results = append(r.Results, result)
	return nil
}

// steedLifeBond gives the steed the Hit Points a level 1+ spell restored to
// its caster, while the steed is within 5 feet.
func steedLifeBond(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	var hp int
	if err := tx.QueryRow(ctx, `SELECT hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID).Scan(&hp); err != nil || hp <= pc.HP {
		return err
	}
	steed, err := game.ReadSteed(ctx, tx, campaignID, pc, true)
	if err != nil || steed == nil || !steed.Present {
		return err
	}
	feet := steed.Distance
	if activeEncounter(encounter) {
		if space := encounter.SpaceOf(steed.Target.ID); space != nil && space.DistanceFeet != nil {
			feet = *space.DistanceFeet
		}
	}
	if feet > srd521.SteedLifeBondFeet || steed.Target.HP >= steed.Target.MaxHP {
		return nil
	}
	after := min(steed.Target.MaxHP, steed.Target.HP+hp-pc.HP)
	if err := guarded(ctx, tx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`, after, steed.Target.ID, campaignID); err != nil {
		return err
	}
	if activeEncounter(encounter) {
		encounter.SetHP(steed.Target.ID, after)
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: steed.Target.ID.String(), Target: steed.Target.Name, Outcome: fmt.Sprintf("Life Bond: regains %d Hit Points (%d to %d)", after-steed.Target.HP, steed.Target.HP, after), HPAfter: &after})
	return nil
}

// steedVanishes removes the dead caster's steed (the spell's "if you die").
func steedVanishes(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE npcs SET alive=false,hp=0,location_id=NULL,updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'=$2 AND properties->'`+srd521.SummonKey+`'->>'caster_id'=$3 AND alive`, campaignID, srd521.FindSteedSpell, caster.String())
	return err
}

// restSteedBonus lets the caster's steed use its Bonus Action again after a
// Long Rest.
func restSteedBonus(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties#-'{`+srd521.SummonKey+`,bonus_spent}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'=$2 AND properties->'`+srd521.SummonKey+`'->>'caster_id'=$3 AND properties->'`+srd521.SummonKey+`' ? 'bonus_spent'`, campaignID, srd521.FindSteedSpell, caster.String())
	return err
}
