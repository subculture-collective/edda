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

// confirmAnimatedObjects gives life to the ruled objects (docs/summons.md): each
// becomes an NPC row with the caster's bond, and joins an active encounter right
// after the caster. The count and what each object is were read again under lock.
func confirmAnimatedObjects(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if pc.CurrentLocationID == nil || sheet.Spellcasting == nil || len(plan.Animates) == 0 {
		return ErrActionRefresh
	}
	var ids []uuid.UUID
	var joining []combat.EncounterActor
	names := map[string]int{}
	for _, o := range plan.Animates {
		summon, m, err := srd521.NewAnimatedObject(o.Kind, pc.ID.String(), request.ActionID.String(), r.SlotLevel, srd521.SpellAttackModifier(sheet).Value, sheet.Spellcasting.Modifier.Value, r.TimeAfter)
		if err != nil {
			return ErrActionRefresh
		}
		bond, err := json.Marshal(summon)
		if err != nil {
			return err
		}
		facts, err := game.SummonTargetFacts(pc.ID, game.CohortTarget{Distance: o.Feet, Cover: "none"}, nil)
		if err != nil {
			return err
		}
		name := "Animated " + o.Name
		if names[name]++; names[name] > 1 {
			name = fmt.Sprintf("%s (%d)", name, names[name])
		}
		hp, id := m.HP.Average, uuid.Nil
		if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,$2,$3,$4,jsonb_build_object('`+srd521.SummonKey+`',$5::jsonb,'srd521_target',$6::jsonb)) RETURNING id`, campaignID, name, hp, *pc.CurrentLocationID, bond, facts).Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		feet, sight := o.Feet, true
		joining = append(joining, combat.EncounterActor{ID: id, Name: name, Ally: true, HP: hp, MaxHP: hp, Speed: m.Speeds["walk"], Size: o.Kind,
			Foe: &combat.FoeFacts{Summon: &summon, Space: &combat.Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none", Revision: summon.CastID}}})
		r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: fmt.Sprintf("comes to life %d feet from you with AC %d and %d Hit Points", o.Feet, m.AC, hp), HPAfter: &hp})
	}
	// The player saw them come to life: the rows are known to the scene.
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Animate Objects','game_action','Objects come to life.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, campaignID, ids); err != nil {
		return err
	}
	if activeEncounter(encounter) {
		for _, a := range slices.Backward(joining) {
			encounter.JoinAlly(a)
		}
	}
	return nil
}

// settleObjects turns the objects Animate Objects no longer holds back into
// ordinary ones: those at 0 Hit Points, and all of a cast whose Concentration or
// minute is over. In an encounter each keeps its place in the turn order at 0 Hit
// Points, where it does nothing. The note says what became of them.
func settleObjects(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (string, error) {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return "", err
	}
	reverted, err := db.SettleAnimatedObjects(ctx, tx, campaignID, now)
	if err != nil {
		return "", err
	}
	if activeEncounter(encounter) {
		// The clock may have ended some before the encounter heard of it.
		for _, a := range encounter.Allies() {
			if a.HP <= 0 || a.Foe == nil || a.Foe.Summon == nil || !a.Foe.Summon.Animated() {
				continue
			}
			var alive bool
			if err := tx.QueryRow(ctx, `SELECT alive FROM npcs WHERE id=$1 AND campaign_id=$2`, a.ID, campaignID).Scan(&alive); err != nil {
				return "", err
			}
			if alive {
				continue
			}
			encounter.SetHP(a.ID, 0)
			if !slices.ContainsFunc(reverted, func(o db.RevertedObject) bool { return o.ID == a.ID }) {
				reverted = append(reverted, db.RevertedObject{ID: a.ID, Name: a.Name})
			}
		}
	}
	return revertedNote(reverted), nil
}

// revertedNote says which objects are ordinary ones again.
func revertedNote(reverted []db.RevertedObject) string {
	var whole, notes []string
	for _, o := range reverted {
		if o.Damage > 0 {
			notes = append(notes, fmt.Sprintf("%s is an ordinary object again, and takes the %d damage that was left.", o.Name, o.Damage))
			continue
		}
		whole = append(whole, o.Name)
	}
	switch n := len(whole); {
	case n == 1:
		notes = append(notes, whole[0]+" is an ordinary object again.")
	case n > 1:
		notes = append(notes, strings.Join(whole[:n-1], ", ")+" and "+whole[n-1]+" are ordinary objects again.")
	}
	return strings.Join(notes, " ")
}
