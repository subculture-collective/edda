package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GM rulings are server-owned facts that the campaign owner, acting as game
// master, declares through a trusted adapter. No model tool reaches them.

// ErrRulingNotFound hides whether a campaign, character or connection exists
// outside the caller's campaign.
var ErrRulingNotFound = errors.New("not found")

// RulingRefusal explains why a ruling was not recorded. Conflict marks a
// refusal caused by current state rather than by the declared facts.
type RulingRefusal struct {
	Reason   string
	Conflict bool
}

func (r RulingRefusal) Error() string { return r.Reason }

// RouteRuling is the route fact recorded on one connection.
type RouteRuling struct {
	FromID uuid.UUID          `json:"from_location_id"`
	ToID   uuid.UUID          `json:"to_location_id"`
	Route  srd521.TravelRoute `json:"route"`
}

// beginRuling takes the campaign turn lock and the campaign row, so a ruling
// never interleaves with a turn or confirmation. ownerID uuid.Nil skips the
// owner filter for the local trusted TUI.
func (e *Engine) beginRuling(ctx context.Context, campaignID, ownerID uuid.UUID) (pgx.Tx, func(), error) {
	if e.turnDB == nil {
		return nil, nil, ErrActionRefresh
	}
	release, err := e.acquireTurn(ctx, campaignID)
	if err != nil {
		return nil, nil, err
	}
	tx, err := e.turnDB.Begin(ctx)
	if err != nil {
		release()
		return nil, nil, err
	}
	done := func() { rollbackTurnTx(tx); release() }
	var owner any
	if ownerID != uuid.Nil {
		owner = db.ToPgUUID(ownerID)
	}
	var rules string
	err = tx.QueryRow(ctx, `SELECT rules_version FROM campaigns WHERE id=$1 AND ($2::uuid IS NULL OR created_by=$2) FOR UPDATE`, db.ToPgUUID(campaignID), owner).Scan(&rules)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrRulingNotFound
	}
	if err == nil && rules != string(domain.RulesVersionSRD521) {
		err = RulingRefusal{Reason: "GM rulings apply only to SRD 5.2.1 campaigns."}
	}
	var pending bool
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM turn_attempts WHERE campaign_id=$1 AND status IN ('pending_mechanics','pending_narration'))`, db.ToPgUUID(campaignID)).Scan(&pending)
	}
	if err == nil && pending {
		err = ErrTurnRecoveryRequired
	}
	if err != nil {
		done()
		return nil, nil, err
	}
	return tx, done, nil
}

// recordRuling appends the ruling to the session log as a meta entry and
// commits it with the fact it records.
func recordRuling(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, tool string, args any, text string) error {
	return recordSceneRuling(ctx, tx, campaignID, tool, args, text, []uuid.UUID{})
}

func recordSceneRuling(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, tool string, args any, text string, involved []uuid.UUID) error {
	encoded, err := json.Marshal(args)
	if err != nil {
		return err
	}
	calls, err := marshalAppliedToolCalls([]AppliedToolCall{{Tool: tool, Arguments: encoded}})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'GM ruling','meta',$2,$3,$4::uuid[] FROM session_logs WHERE campaign_id=$1`, db.ToPgUUID(campaignID), text, calls, involved); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE campaigns SET updated_at=clock_timestamp() WHERE id=$1`, db.ToPgUUID(campaignID)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeclareRoute records travel route facts on the one connection that leads
// from one location to another, in either direction of a bidirectional
// connection. The facts pass the same strict parser the travel preview uses.
func (e *Engine) DeclareRoute(ctx context.Context, campaignID, ownerID, fromID, toID uuid.UUID, facts []byte) (*RouteRuling, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	route, err := game.ParseTravelRoute(facts)
	if err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	rows, err := tx.Query(ctx, `SELECT lc.id,f.name,t.name FROM location_connections lc JOIN locations f ON f.campaign_id=lc.campaign_id AND f.id=$2 JOIN locations t ON t.campaign_id=lc.campaign_id AND t.id=$3 WHERE lc.campaign_id=$1 AND ((lc.from_location_id=$2 AND lc.to_location_id=$3) OR (lc.bidirectional AND lc.from_location_id=$3 AND lc.to_location_id=$2)) FOR UPDATE OF lc`, db.ToPgUUID(campaignID), db.ToPgUUID(fromID), db.ToPgUUID(toID))
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	var from, to string
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id, &from, &to); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	switch {
	case len(ids) == 0:
		return nil, ErrRulingNotFound
	case len(ids) > 1:
		return nil, RulingRefusal{Reason: "More than one connection leads there; the route is ambiguous.", Conflict: true}
	}
	if route.ForestCheck == "foraging" {
		route.ForageDeclaration = uuid.NewString()
	}
	encoded, err := json.Marshal(route)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE location_connections SET srd521_route=$1::jsonb WHERE id=$2 AND campaign_id=$3`, encoded, db.ToPgUUID(ids[0]), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	road := "no road"
	if *route.GoodRoad {
		road = "a good road"
	}
	ruling := &RouteRuling{FromID: fromID, ToID: toID, Route: route}
	text := fmt.Sprintf("GM ruling: the route from %s to %s is %d feet of %s terrain with %s.", from, to, *route.DistanceFeet, route.Terrain, road)
	if route.SpecialHours != nil {
		text += fmt.Sprintf(" Special movement: exact %d-hour leg.", *route.SpecialHours)
	}
	if route.Scale != "" {
		text += fmt.Sprintf(" Explicit %s scale.", route.Scale)
	}
	if route.ForestCheck != "" || route.PaceCheck != nil {
		plan, _ := srd521.PlanTravel(route, srd521.PaceSlow)
		text += fmt.Sprintf(" Public check: %s (%s), DC %d.", plan.CheckLabel, plan.CheckSkill, plan.CheckDC)
	}
	var history any = ruling
	if route.ForestCheck == "foraging" {
		// The declaration can be on a hidden route. The existing route owner
		// stores its private facts in the connection, not the public history.
		history = struct {
			Check string `json:"check"`
		}{"foraging"}
		text = "GM ruling: a forest foraging opportunity was recorded."
	}
	if err := recordRuling(ctx, tx, campaignID, "gm_declare_route", history, text); err != nil {
		return nil, err
	}
	return ruling, nil
}

// DeclareFall records a pending fall on the owner's character. The server
// assigns its ID; the facts must pass DeclaredFall.Validate, and an
// unresolved declaration is never replaced.
func (e *Engine) DeclareFall(ctx context.Context, campaignID, ownerID, actorID uuid.UUID, fall game.DeclaredFall) (*game.DeclaredFall, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, actorID, ownerID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if fall.ID != "" {
		return nil, RulingRefusal{Reason: "The server assigns the fall id."}
	}
	// A flying declaration records altitude while Fly, Gaseous Form, a flying item
	// or Draconic Flight is active. The ordinary fall belongs to the later instant when flight is lost.
	aloft := fall.Flying != nil && *fall.Flying
	means := "Fly"
	if aloft {
		now, err := game.ReadSpellClock(ctx, tx, campaignID)
		if err != nil {
			return nil, err
		}
		sources, err := game.ReadCohortEffects(ctx, tx, campaignID, actorID, srd521.FlySpell, now)
		if err != nil {
			return nil, err
		}
		mist, err := game.GaseousFormOn(ctx, tx, campaignID, actorID, now)
		if err != nil {
			return nil, err
		}
		if mist != nil {
			means = "Gaseous Form"
		} else if len(sources) == 0 {
			var envelope struct {
				Build *srd521.Build `json:"srd521"`
			}
			if json.Unmarshal(pc.Stats, &envelope) != nil {
				return nil, RulingRefusal{Reason: "This character's flight can't be read."}
			}
			if _, out := srd521.DraconicFlightUntil(envelope.Build, now); !out {
				return nil, RulingRefusal{Reason: "Flight without an active Fly spell, Potion of Flying, Gaseous Form, flying item or Draconic Flight needs a GM ruling."}
			}
			means = "Draconic Flight"
		} else if sources[0].Item != nil {
			means = "the " + sources[0].Item.Name
		}
		grounded := false
		fall.Flying = &grounded
	}
	if err := fall.Validate(); err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	if pc.Status != "active" {
		return nil, RulingRefusal{Reason: "Only an active character can fall.", Conflict: true}
	}
	if game.HasDeclaredFall(pc.Stats) {
		return nil, RulingRefusal{Reason: "Resolve the declared fall before declaring another.", Conflict: true}
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, RulingRefusal{Reason: "Falls during an encounter are not supported.", Conflict: true}
	}
	fall.ID = "fall-" + uuid.NewString()
	encoded, err := json.Marshal(fall)
	if err != nil {
		return nil, err
	}
	if aloft {
		// Compute the fall for loss of the final source. ExpireCastingEffects
		// waits for that loss and Feather Fall can intervene before damage.
		end, err := srd521.ResolveFlyEnd(srd521.FlyEnd{AloftFeet: fall.HeightFeet})
		if err != nil {
			return nil, RulingRefusal{Reason: end.Reason}
		}
		err = guarded(ctx, tx, `UPDATE player_characters SET stats=CASE WHEN NOT $1::boolean THEN stats-'srd521_fly_landing' ELSE jsonb_set(stats,'{srd521_fly_landing}',$2::jsonb) END,updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, end.Falls, encoded, actorID, campaignID)
		if err != nil {
			return nil, err
		}
		fall.Flying = &aloft
		text := fmt.Sprintf("%s is %d feet above the landing while %s lasts.", pc.Name, *fall.HeightFeet, means)
		if err := recordRuling(ctx, tx, campaignID, "gm_fly_height", fall, text); err != nil {
			return nil, err
		}
		return &fall, nil
	}
	if game.HasFlyLanding(pc.Stats) {
		return nil, RulingRefusal{Reason: "Resolve the active flight before declaring another fall.", Conflict: true}
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, db.ToPgUUID(actorID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	landing := map[string]string{srd521.FallSolid: "solid ground", srd521.FallWater: "water"}[fall.Landing]
	text := fmt.Sprintf("GM ruling: %s falls %d feet onto %s. Resolve the fall to roll its damage.", pc.Name, *fall.HeightFeet, landing)
	if err := recordRuling(ctx, tx, campaignID, "gm_declare_fall", fall, text); err != nil {
		return nil, err
	}
	return &fall, nil
}

// SetAlignmentApproval changes one private GM fact, never the character's
// alignment. The owner must still confirm a choice through the usual action.
func (e *Engine) SetAlignmentApproval(ctx context.Context, campaignID, ownerID, actorID uuid.UUID, alignment string, approved bool) error {
	if ownerID == uuid.Nil || actorID == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return err
	}
	defer done()
	campaign, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, actorID, ownerID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if !srd521.AlignmentAllowed(alignment, true) || srd521.AlignmentAllowed(alignment, false) {
		return RulingRefusal{Reason: "This alignment does not accept a ruling."}
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || campaign.Status != domain.CampaignStatusActive || pc.Status != "active" || !srd521.IsCreationChoiceFixture(sheet) {
		return ErrRulingNotFound
	}
	open := false
	for _, choice := range sheet.CreationChoices {
		if choice.Kind == srd521.ChooseOrigin && srd521.AlignmentChoice(choice.EntryID) == alignment {
			open = true
			break
		}
	}
	if !open {
		return ErrRulingNotFound
	}
	query := `DELETE FROM srd521_alignment_approval WHERE campaign_id=$1 AND actor_id=$2 AND alignment=$3`
	if approved {
		query = `INSERT INTO srd521_alignment_approval(campaign_id,actor_id,alignment) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`
	}
	if _, err = tx.Exec(ctx, query, campaignID, actorID, alignment); err != nil {
		return err
	}
	// Private facts never enter the session log.
	return tx.Commit(ctx)
}

// ruledCharacter reads the active character an owner rules for: actor, or the
// one the caller plays.
func (e *Engine) ruledCharacter(ctx context.Context, campaign, owner, actor uuid.UUID) (c domain.Campaign, pc domain.PlayerCharacter, err error) {
	if owner == uuid.Nil {
		return c, pc, ErrRulingNotFound
	}
	if actor == uuid.Nil {
		if selected, named := ActorFromContext(ctx); named {
			actor = selected
		}
	}
	if actor == uuid.Nil {
		actor, err = e.currentCharacterID(ctx, campaign)
		if err != nil {
			return c, pc, ErrRulingNotFound
		}
	}
	c, pc, err = game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, pc, ErrRulingNotFound
	}
	if err != nil {
		return c, pc, err
	}
	if c.RulesVersion != domain.RulesVersionSRD521 || c.Status != domain.CampaignStatusActive || pc.Status != "active" {
		return c, pc, ErrRulingNotFound
	}
	return c, pc, nil
}

func (e *Engine) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	c, pc, err := e.ruledCharacter(ctx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	actor = pc.ID
	scene := &game.RulingScene{Actor: actor, Name: pc.Name, Location: pc.CurrentLocationID}
	scene.DimensionDoor, err = game.ReadDoorScene(ctx, e.baseDB, c, pc)
	if err != nil {
		return nil, err
	}
	sphereObjects, sphereTargets, err := game.FlamingSphereFacts(ctx, e.baseDB, c, pc, false)
	if err != nil {
		return nil, err
	}
	sphereClock, err := game.ReadSpellClock(ctx, e.baseDB, campaign)
	if err != nil {
		return nil, err
	}
	sphereEncounter, err := game.ReadEncounter(ctx, e.baseDB, campaign)
	if err != nil {
		return nil, err
	}
	if scene.LiveAreas, err = game.LiveSceneForms(ctx, e.baseDB, c, pc); err != nil {
		return nil, err
	}
	pack, err := game.CanCast(ctx, e.baseDB, pc, srd521.ConjureAnimalsSpell)
	if err != nil {
		return nil, err
	}
	if pack {
		scene.SpectralPackRevision = game.PackPose(pc, sphereEncounter)
	}
	if pack := game.ReadLivePack(ctx, e.baseDB, campaign, pc, sphereClock); pack != nil {
		scene.SpectralPackCast = &pack.Cast
		if sphereEncounter != nil && sphereEncounter.Status == "active" {
			for _, a := range sphereEncounter.Actors {
				if !a.Player {
					scene.SpectralPackCreatures = append(scene.SpectralPackCreatures, game.RulingExit{ID: a.ID, Name: a.Name})
				}
			}
		}
	}
	scene.FlamingSphereRevision = game.FlamingSphereRevision(pc, game.FlamingSpherePose(pc, sphereEncounter, sphereObjects, sphereTargets, sphereClock))
	if scene.FlamingSphereRevision != "" {
		for _, o := range sphereObjects {
			scene.FlamingSphereObjects = append(scene.FlamingSphereObjects, game.RulingExit{ID: o.ID, Name: o.Name})
		}
		for _, t := range sphereTargets {
			scene.FlamingSphereTargets = append(scene.FlamingSphereTargets, game.RulingExit{ID: t.ID, Name: t.Name})
		}
	}

	scene.TravelRecord, _ = game.ReadTravelDay(pc.Stats)
	encounter, err := game.ReadEncounter(ctx, e.baseDB, campaign)
	if err != nil {
		return nil, err
	}
	scene.TravelMount, err = game.PrepareTravelMountPlan(ctx, e.baseDB, c, pc, encounter, false)
	if err != nil {
		return nil, err
	}
	bullseye, err := game.ReadBullseyeFacts(ctx, e.baseDB, c, pc, false)
	if err != nil {
		return nil, err
	}
	scene.BullseyeRevision = game.BullseyeRevision(pc, bullseye, encounter)
	if scene.BullseyeRevision != "" {
		scene.BullseyeLanterns = bullseye.Lanterns
		for _, t := range bullseye.Targets {
			scene.BullseyeTargets = append(scene.BullseyeTargets, game.RulingExit{ID: t.ID, Name: t.Name})
		}
	}
	fireObjects, err := game.TinderboxFireObjects(ctx, e.baseDB, c, pc, false)
	if err != nil {
		return nil, err
	}
	fireClock, err := game.ReadSpellClock(ctx, e.baseDB, campaign)
	if err != nil {
		return nil, err
	}
	fireWeather, err := game.ReadScenePrecipitation(ctx, e.baseDB, campaign, pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	scene.TinderboxFireRevision = game.TinderboxFireRevision(pc, game.TinderboxFirePose(pc, encounter, fireObjects, fireClock, fireWeather))
	if scene.TinderboxFireRevision != "" {
		for _, o := range fireObjects {
			scene.TinderboxFireChoices = append(scene.TinderboxFireChoices, game.RulingExit{ID: o.ID, Name: o.Name})
		}
	}
	scene.OilSquareRevision = game.OilSquareRevision(pc, encounter)
	if scene.OilSquareRevision != "" {
		if encounter.OilSquare != nil {
			scene.OilSquareID = &encounter.OilSquare.ID
			scene.OilSquareLit = encounter.OilSquare.Ignited
		}
		for _, a := range encounter.Actors {
			if a.Player || !encounter.Unseen(a.ID) {
				scene.OilSquareChoices = append(scene.OilSquareChoices, game.RulingExit{ID: a.ID, Name: a.Name})
			}
		}
	}
	if scene.BetweenRevision = game.CreatureBetweenRevision(pc, encounter); scene.BetweenRevision != "" {
		scene.BetweenCreatures = game.CreatureBetweenChoices(encounter)
	}
	scene.MovementRevision = game.MovementRulingRevision(pc, encounter)
	scene.IceRevision = game.IceDeclarationRevision(pc, encounter)
	if current, err := game.ReadMovementRuling(pc.Stats); err == nil && current != nil && current.Ice != "" {
		scene.MovementRevision = ""
	}
	if encounter.IceTracked() {
		scene.IceTracked = true
		scene.IceOccupied = encounter.Ice.Occupied
		scene.MovementRevision = ""
	}
	if pc.CurrentLocationID != nil {
		weather, err := game.ReadScenePrecipitation(ctx, e.baseDB, campaign, pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		flames, err := game.ReadFlameChoices(ctx, e.baseDB, c, pc, false)
		if err != nil {
			return nil, err
		}
		_, ready, err := game.RainFlames(ctx, e.baseDB, campaign, *pc.CurrentLocationID, flames, false)
		if err != nil {
			return nil, err
		}
		scene.WeatherRevision = game.WeatherRevision(pc, encounter, weather, flames, ready)
		scene.WeatherFlames = flames
		scene.RainReady = ready
		if weather != nil {
			scene.WeatherMode = weather.Mode
		}
		ground, err := game.ReadSceneGround(ctx, e.baseDB, campaign, pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		scene.GroundRevision, scene.GroundMode = game.GroundRevision(pc, ground), ground.Ground()
	}
	scene.Nutrition, err = game.PrepareNutritionPlan(ctx, e.baseDB, c, pc, encounter, false)
	if err != nil {
		return nil, err
	}
	now, err := game.ReadSpellClock(ctx, e.baseDB, campaign)
	if err != nil {
		return nil, err
	}
	if source, _, err := game.SunburstCurrentDarkness(ctx, e.baseDB, campaign, pc, encounter, now); err != nil {
		return nil, err
	} else if source != nil {
		scene.SunburstOverlapRevision, scene.SunburstDarknessSlot = source.Revision, source.Slot
	}
	scene.SwimRevision = game.SwimHourRevision(pc, now, encounter)
	scene.AltitudeRevision = game.AltitudeRevision(pc, now, encounter)
	if r, err := game.ReadAltitudeResidence(pc.Stats); err == nil && r != nil && pc.CurrentLocationID != nil && r.Location == *pc.CurrentLocationID && r.Since <= now {
		scene.Altitude = r
		scene.AltitudeAcclimated = r.Acclimated(now)
		scene.AltitudeResidenceDays = (now - r.Since) / 86400
	}
	scene.SwimHistory, _ = game.ReadSwimHistory(pc.Stats)
	if air, err := game.ReadSuffocation(pc.Stats); err == nil {
		scene.AirRevision = game.AirRevision(pc, encounter, now)
		scene.AirActiveTurn = game.AirActiveTurn(pc, encounter)
		if air != nil && air.StartedAt <= now {
			scene.Air = &game.SuffocationView{Mode: air.Mode, BreathSeconds: air.BreathSeconds, Remaining: air.Remaining(now)}
			ledger, err := srd521.DecodeExhaustion(pc.Stats)
			if err == nil {
				_, rec := srd521.RemoveExhaustionSource(ledger, srd521.SuffocationSource)
				scene.AirRecoveryAvailable = len(rec.Removed) == 0 || game.AirRecoveryBudget(encounter)
			}
		}
	}
	if game.BurningOwnTurn(pc, encounter) {
		objects, err := game.ReadBurningObjects(ctx, e.baseDB, c, pc, false)
		if err != nil {
			return nil, err
		}
		hazard, err := game.ReadBurningHazard(pc.Stats)
		if err == nil {
			scene.BurningRevision = game.BurningRulingRevision(pc, encounter, objects)
			scene.BurningObjects = objects
			scene.BurningActive = hazard != nil
			scene.BurningGroundAvailable = game.BurningGroundRevision(encounter) != ""
		}
	}
	if err := scene.LoadExits(ctx, e.baseDB, campaign); err != nil {
		return nil, err
	}
	if scene.Location != nil {
		scene.Party, err = game.ReadTravelParty(ctx, e.baseDB, campaign, false)
		if err != nil {
			return nil, err
		}
		scene.PartyChoices, err = game.PartyChoices(ctx, e.baseDB, campaign, owner, *scene.Location)
		if err != nil {
			return nil, err
		}
	}
	return scene, nil
}

// DeclareDoor creates a known ordinary object, never reclassifies a creature.
// Its history link is part of the same transaction as the object.
func (e *Engine) DeclareDoor(ctx context.Context, campaign, owner uuid.UUID, d game.DoorDeclaration) (uuid.UUID, error) {
	if owner == uuid.Nil {
		return uuid.Nil, ErrRulingNotFound
	}
	facts, err := d.Facts()
	if err != nil {
		return uuid.Nil, RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return uuid.Nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrRulingNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return uuid.Nil, ErrRulingNotFound
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return uuid.Nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return uuid.Nil, conflict("Declare doors outside an encounter.")
	}
	props, err := json.Marshal(map[string]any{"srd521_door": facts})
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties)
 SELECT $1,$2,1,$3,$4::jsonb FROM locations WHERE campaign_id=$1 AND id=$3
 AND NOT EXISTS(SELECT 1 FROM npcs WHERE campaign_id=$1 AND location_id=$3
 AND lower(name)=lower($2) AND properties#>>'{srd521_door,actor_id}'=$5
 AND properties#>>'{srd521_door,hidden}'='false') RETURNING id`, campaign, d.Name, d.Location, props, d.Actor.String()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, conflict("Check the current scene and choose a distinct door name.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := recordSceneRuling(ctx, tx, campaign, "gm_declare_door", d, "GM ruling: declared an ordinary door.", []uuid.UUID{id}); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}
