package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Match the saved spell choice and the original NPC ID. A copied NPC or
// altered manifestation must never grant a new resistance or ally. A level
// 18 Dragon Companion is authenticated by its exact top-level saved manifest
// instead of a concentration record.
const dragonCastJoin = `
 FROM player_characters p
 JOIN npcs n ON n.campaign_id=p.campaign_id
 JOIN turn_attempts a ON a.campaign_id=p.campaign_id AND a.status='completed'
 AND n.id::text=a.final_result#>>'{AppliedToolCalls,0,Result,receipt,results,0,target_id}'
 WHERE p.campaign_id=$1 AND p.id=$2
 AND (
   (NOT (n.properties->'srd521_draconic_spirit' ? 'non_concentrating')
    AND p.stats#>>'{srd521,casting,concentration,spell}'='summon-dragon'
    AND p.stats#>>'{srd521,casting,concentration,id}'=a.id::text)
   OR (
    n.properties#>>'{srd521_draconic_spirit,non_concentrating}'='true'
    AND p.stats->'` + srd521.DragonCompanionsKey + `'->(a.id::text)=n.properties->'srd521_draconic_spirit'
   )
 )
 AND n.properties#>>'{srd521_draconic_spirit,caster_id}'=p.id::text
 AND n.properties#>>'{srd521_draconic_spirit,cast_id}'=a.id::text
 AND a.final_result#>>'{AppliedToolCalls,0,Result,receipt,spell}'='summon-dragon'
 AND a.final_result#>>'{AppliedToolCalls,0,Result,receipt,time_after}'=n.properties#>>'{srd521_draconic_spirit,started_at}'
 AND regexp_replace(a.final_result#>>'{AppliedToolCalls,0,Result,receipt,choice}','^free-','')=
 (CASE WHEN n.properties#>>'{srd521_draconic_spirit,non_concentrating}'='true' THEN 'brief-' ELSE '' END)
 || (n.properties#>>'{srd521_draconic_spirit,resistance}') || '-' || (n.properties#>>'{srd521_draconic_spirit,breath}')
 AND a.final_result#>>'{AppliedToolCalls,0,Result,receipt,slot_level}'=n.properties#>>'{srd521_draconic_spirit,slot_level}'`

// Only a living manifestation of the caster's current spell joins combat.
// Check the paid receipt too, so a copy of the NPC properties cannot join.
func readDragonAlly(ctx context.Context, db statedb.DBTX, campaign, caster, cast uuid.UUID, lock bool) (*combat.EncounterActor, error) {
	const query = `SELECT n.id,n.hp,n.properties->'srd521_draconic_spirit'
` + dragonCastJoin + `
 AND a.id=$3 AND p.current_location_id=n.location_id
 AND p.hp>0 AND p.status='active' AND n.alive AND n.hp>0`
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF n"
	}
	var a combat.EncounterActor
	var raw []byte
	err := db.QueryRow(ctx, query+suffix, campaign, caster, cast).Scan(&a.ID, &a.HP, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m srd521.DraconicManifest
	if json.Unmarshal(raw, &m) != nil {
		return nil, fmt.Errorf("invalid Draconic Spirit")
	}
	block, err := m.Record()
	if err != nil {
		return nil, err
	}
	now, err := ReadSpellClock(ctx, db, campaign)
	if err != nil || now < m.StartedAt || now >= m.ExpiresAt {
		return nil, err
	}
	a.Name, a.Ally, a.MaxHP, a.Speed, a.Size = "Draconic Spirit", true, block.HP.Average, block.Speeds["walk"], "large"
	a.Foe = &combat.FoeFacts{Dragon: &m, Space: &combat.Space{DistanceFeet: m.Placement.Distance, LineOfSight: m.Placement.Visible, Cover: "none", Revision: m.Cast.String()}}
	return &a, nil
}

func prepareDragonAlly(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, s *StoredAction, lock bool) error {
	var saved struct {
		Companions map[string]srd521.DraconicManifest `json:"srd521_dragon_companions"`
		Build      struct {
			Casting *srd521.CastingBuild `json:"casting"`
		} `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &saved) != nil || saved.Build.Casting == nil {
		return nil
	}
	c := saved.Build.Casting
	candidates := map[uuid.UUID]bool{}
	if c.Concentration != nil && c.Concentration.Spell == srd521.SummonDragonSpell {
		cast, parseErr := uuid.Parse(c.Concentration.ID)
		if parseErr != nil {
			return parseErr
		}
		candidates[cast] = true
	}
	for _, manifest := range saved.Companions {
		if manifest.NonConcentrating && manifest.Caster == pc.ID {
			candidates[manifest.Cast] = true
		}
	}
	var best *combat.EncounterActor
	for cast := range candidates {
		ally, err := readDragonAlly(ctx, db, campaign, pc.ID, cast, lock)
		if err != nil {
			return err
		}
		if ally == nil || (best != nil && !preferDragon(ally.Foe.Dragon, best.Foe.Dragon)) {
			continue
		}
		best = ally
	}
	if best == nil {
		return nil
	}
	s.Dragon = best
	p := s.Preview
	p.ExpectedRevision = cantripDigest([]any{p.ExpectedRevision, s.Dragon})
	p.Options = append(p.Options, "Your Draconic Spirit acts immediately after you on your initiative. Without a verbal command it dodges and moves away from danger along a ruled safe path.")
	return nil
}

// RefreshDragon reconciles the private encounter with the actual NPC and
// concentration. Zero HP removes the ally without ending the caster's spell.
func RefreshDragon(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, e *combat.Encounter, lock bool) error {
	a := e.DragonSpirit()
	if a == nil {
		return nil
	}
	m := a.Foe.Dragon
	live, err := readDragonAlly(ctx, db, campaign, m.Caster, m.Cast, lock)
	if err != nil {
		return err
	}
	if live == nil {
		e.LeaveDragon()
		return nil
	}
	if live.ID != a.ID || !reflect.DeepEqual(live.Foe.Dragon, m) {
		return fmt.Errorf("saved Draconic Spirit no longer matches its cast")
	}
	a.HP = live.HP
	return nil
}

const DragonSceneKey = "srd521_dragon_scene"

type DragonConeMember struct {
	ID   uuid.UUID `json:"id"`
	Feet *int      `json:"feet"`
}

// DragonScene records the GM's complete, current cone and an optional
// unobstructed retreat away from danger. An ally can be caught in the cone.
type DragonScene struct {
	Actor     uuid.UUID          `json:"actor_id"`
	Spirit    uuid.UUID          `json:"spirit_id"`
	Encounter uuid.UUID          `json:"encounter_id"`
	Round     int                `json:"round"`
	Target    uuid.UUID          `json:"target_id"`
	RendFeet  *int               `json:"rend_feet"`
	Clear     bool               `json:"clear_path"`
	Complete  bool               `json:"complete_cone"`
	Cone      []DragonConeMember `json:"cone"`
	AvoidFeet int                `json:"safe_retreat_feet"`
}

func (r DragonScene) Order(e *combat.Encounter, actor uuid.UUID) *combat.DragonOrder {
	if e == nil || e.Status != "active" || r.Encounter != e.ID || r.Round != e.Round || !e.Active().Player || e.Active().ID != actor || r.Actor != actor || !r.Clear {
		return nil
	}
	a := e.DragonSpirit()
	if a == nil || a.ID != r.Spirit || a.Foe.Dragon.Caster != actor || r.AvoidFeet < 0 || r.AvoidFeet > a.Speed {
		return nil
	}
	o := &combat.DragonOrder{Caster: actor, Cast: a.Foe.Dragon.Cast, Encounter: e.ID, Round: e.Round, Target: r.Target}
	if r.Target == uuid.Nil {
		if r.AvoidFeet == 0 || r.RendFeet != nil || len(r.Cone) > 0 {
			return nil
		}
		return o
	}
	if !e.Living(r.Target) || r.RendFeet == nil || *r.RendFeet < 0 || *r.RendFeet > srd521.DraconicSpiritRendReach || !r.Complete || len(r.Cone) == 0 {
		return nil
	}
	o.RendFeet = *r.RendFeet
	seen := map[uuid.UUID]bool{}
	for _, v := range r.Cone {
		if seen[v.ID] || v.ID == r.Spirit || v.Feet == nil || *v.Feet < 0 || *v.Feet > srd521.DraconicSpiritBreathFeet || v.ID == o.Target && *v.Feet != o.RendFeet {
			return nil
		}
		if v.ID != actor && !e.Living(v.ID) && !e.IsAlly(v.ID) {
			return nil
		}
		seen[v.ID] = true
		o.Cone = append(o.Cone, combat.DragonVictim{ID: v.ID, Feet: *v.Feet})
	}
	return o
}

func prepareDragonCommand(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, s *StoredAction, lock bool) error {
	e, p := s.Encounter, s.Preview
	intent := p.Intent
	p.Available, p.Modifier, p.Targets, p.Costs = false, nil, nil, []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.SourceID(srd521.SummonDragonSpell)}
	p.Reason = "Choose attack or dodge for your own live Draconic Spirit."
	if intent != (ActionIntent{ActorID: pc.ID, Kind: combat.EncounterCommandDragon, EntryID: intent.EntryID}) || (intent.EntryID != "attack" && intent.EntryID != "dodge") {
		return nil
	}
	if err := RefreshDragon(ctx, db, campaign, e, lock); err != nil {
		return err
	}
	a := e.DragonSpirit()
	if a == nil || a.Foe.Dragon.Caster != pc.ID || a.HP <= 0 || a.IsIncapacitated() || a.CantTakeActions() {
		return nil
	}
	var saved struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &saved) != nil || saved.Build.Casting == nil || !saved.Build.Casting.Verbal || e.Active().IsIncapacitated() || a.Has(srd521.ConditionDeafened) {
		p.Reason = "You must be able to give a verbal command and the spirit must hear you."
		return nil
	}
	if a.Foe.DragonOrder != nil && a.Foe.DragonOrder.Round == e.Round {
		p.Reason = "The spirit already has a command for this turn."
		return nil
	}
	o := &combat.DragonOrder{Caster: pc.ID, Cast: a.Foe.Dragon.Cast, Encounter: e.ID, Round: e.Round}
	what := "Dodge"
	var defenses []*CreatureFacts
	if intent.EntryID == "attack" {
		var scene DragonScene
		if readContact(pc.Stats, DragonSceneKey, &scene) {
			o = scene.Order(e, pc.ID)
		}
		if scene.Target == uuid.Nil || o == nil {
			p.Reason = "A current ruling for Rend reach and every creature in the breath cone is required."
			return nil
		}
		var victims []string
		var target string
		for _, actor := range e.Foes() {
			if actor.ID == o.Target {
				target = actor.Name
			}
		}
		for _, v := range o.Cone {
			if v.ID == pc.ID {
				victims = append(victims, "you")
				continue
			}
			facts, err := ReadCreatureFacts(ctx, db, campaign, v.ID, pc.ID, pc.CurrentLocationID, lock)
			if err != nil {
				return err
			}
			if facts == nil {
				p.Reason = "Every creature in the cone needs a current Dexterity saving throw."
				return nil
			}
			defenses = append(defenses, facts)
			victims = append(victims, facts.Name)
		}
		what = fmt.Sprintf("make %d Rend attacks against %s and use its %s Breath Weapon on %s", srd521.DraconicSpiritRendCount(a.Foe.Dragon.Slot), target, a.Foe.Dragon.Breath, strings.Join(victims, ", "))
	}
	s.DragonOrder = o
	p.ExpectedRevision = cantripDigest([]any{p.ExpectedRevision, o, defenses})
	p.Options = []string{fmt.Sprintf("Verbally command your Draconic Spirit to %s immediately after your turn. No action required.", what)}
	p.Available, p.Reason = true, ""
	return nil
}
