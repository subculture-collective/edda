package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ReadEncounter restores the latest durable fixture, including completed state.
// The indexed campaign history query has no recent-turn cutoff.
func ReadEncounter(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID) (*combat.Encounter, error) {
	var data []byte
	var actor pgtype.UUID
	var valid bool
	err := database.QueryRow(ctx, `WITH public_latest AS (
 SELECT call->'Result'->'encounter' AS data,NULL::uuid AS actor_id,true AS authoritative,l.turn_number,position
 FROM session_logs l CROSS JOIN LATERAL jsonb_array_elements(COALESCE(l.tool_calls,'[]'::jsonb)) WITH ORDINALITY AS t(call,position)
 WHERE l.campaign_id=$1 AND call->'Result' ? 'encounter' ORDER BY l.turn_number DESC,position DESC LIMIT 1
 ), private_latest AS (
 SELECT s.state AS data,s.actor_id,EXISTS(SELECT 1 FROM turn_attempts a JOIN player_characters p ON p.id=s.actor_id AND p.campaign_id=s.campaign_id JOIN campaigns c ON c.id=s.campaign_id WHERE a.id=s.action_id AND a.campaign_id=s.campaign_id AND a.turn_number=s.turn_number AND a.status='completed' AND p.user_id=c.created_by) AS authoritative,s.turn_number,9223372036854775807::bigint AS position
 FROM srd521_private_encounter_snapshots s WHERE s.campaign_id=$1 ORDER BY s.turn_number DESC LIMIT 1
 ), latest AS (
 SELECT data,actor_id,authoritative FROM (SELECT * FROM public_latest UNION ALL SELECT * FROM private_latest) states ORDER BY turn_number DESC,position DESC LIMIT 1
 )
 SELECT COALESCE((SELECT data FROM latest),'null'::jsonb),(SELECT actor_id FROM latest),COALESCE((SELECT authoritative FROM latest),true)`, dbutil.ToPgtype(campaignID)).Scan(&data, &actor, &valid)
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, fmt.Errorf("invalid private encounter snapshot")
	}
	var encounter *combat.Encounter
	if err := json.Unmarshal(data, &encounter); err != nil {
		return nil, err
	}
	if encounter != nil {
		players := 0
		for _, a := range encounter.Actors {
			if a.Player {
				players++
			}
		}
		if actor.Valid && !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == dbutil.FromPgtype(actor) }) {
			return nil, fmt.Errorf("invalid private encounter owner")
		}
		if len(encounter.PrivateMocked) > 0 && !actor.Valid {
			return nil, fmt.Errorf("private encounter association in public state")
		}
		for _, id := range encounter.PrivateMocked {
			if !slices.Contains(encounter.Mocked, id) || !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == id && !a.Player }) {
				return nil, fmt.Errorf("invalid private encounter association")
			}
		}
		// A fight whose last foe left for another plane keeps only the player.
		if (len(encounter.Actors) < 2 && encounter.Status == "active") || players != 1 || encounter.Turn < 0 || encounter.Turn >= len(encounter.Actors) || encounter.Round < 1 {
			return nil, fmt.Errorf("invalid saved encounter")
		}
		if encounter.Status == "active" {
			encounter.Refocus()
		}
	}
	if encounter != nil && encounter.Reaction == nil {
		encounter.Reaction = &combat.ReactionState{Available: true}
	}
	// A live Invisibility spell makes the player Invisible.
	if err := MarkSpellInvisible(ctx, database, campaignID, encounter); err != nil {
		return nil, err
	}
	if err := BindEncounterWeather(ctx, database, campaignID, encounter); err != nil {
		return nil, err
	}
	if encounter.IceTracked() && encounter.Status == "active" {
		if !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == encounter.Ice.Actor }) {
			return nil, fmt.Errorf("Invalid ice actor occupancy.")
		}
		var location *uuid.UUID
		if err := database.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE campaign_id=$1 AND id=$2`, campaignID, encounter.Ice.Actor).Scan(&location); err != nil {
			return nil, err
		}
		if location == nil || *location != encounter.Ice.Location {
			return nil, fmt.Errorf("Slippery ice occupancy belongs to a different actual scene.")
		}
	}
	if err := SyncBefuddlement(ctx, database, campaignID, encounter, false); err != nil {
		return nil, err
	}
	return encounter, lookFrom(ctx, encounter)
}

const hurledReason = "This creature is away in the Lower Planes until the end of the Warlock's next turn."

// awayGate takes the creatures that are away on another plane out of a spell's
// targets, and holds a spell left with no one to aim at. One that is an object is still
// here for a Dispel Magic (objectGate).
func awayGate(encounter *combat.Encounter, result *StoredAction) string {
	if encounter == nil || encounter.Status != "active" || result.Cohort == nil {
		return ""
	}
	reason := ""
	away := func(id uuid.UUID) bool { return encounter.Away(id) && !encounter.ShapeOf(id).IsObject() }
	for _, t := range result.Cohort.Targets {
		if away(t.ID) {
			reason = awayReason(encounter, t.ID)
		}
	}
	result.Cohort.Targets = slices.DeleteFunc(result.Cohort.Targets, func(t CohortTarget) bool { return away(t.ID) })
	result.Preview.Targets = slices.DeleteFunc(result.Preview.Targets, func(t ActionTarget) bool { return away(t.ID) })
	if len(result.Cohort.Targets) > 0 {
		return ""
	}
	return reason
}

// PrepareStoredAction adds a durable encounter fingerprint and enforces turn
// ownership on the same path used by confirmation. Preparation never rolls.
// The actor's conditions gate every kind here, so web, TUI and confirmation
// share one availability and disabled reason.
func PrepareStoredAction(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	if intent.ItemID != uuid.Nil {
		pc.Stats = srd521.WithItemCaster(pc.Stats)
	}
	if intent.CastFrom != uuid.Nil {
		ctx = CastingFrom(ctx, intent.CastFrom)
	}
	result, err := prepareStoredAction(ctx, database, campaign, pc, intent, lock)
	if err != nil || result == nil || result.Preview == nil {
		return result, err
	}
	encounter := result.Encounter
	if encounter == nil {
		if encounter, err = ReadEncounter(ctx, database, campaign.ID); err != nil {
			return nil, err
		}
	}
	if result.Preview.Available {
		if err := bindOilSquare(ctx, database, campaign.ID, pc, encounter, result, intent); err != nil {
			return nil, err
		}
	}
	championInitiative := false
	if intent.Kind == combat.EncounterStart && intent.EntryID == "" {
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		championInitiative = err == nil && srd521.HasRemarkableAthlete(sheet)
	}
	reason, err := conditionReason(pc.Stats, pc.HP, encounter, intent, championInitiative)
	if err != nil {
		reason = err.Error()
	}
	if reason != "" {
		result.Preview.Available = false
		result.Preview.Reason = reason
	}
	if intent.Kind == srd521.SpellCast && intent.EntryID == wakesClone {
		// Nothing that holds back a living caster holds back a soul.
		return result, nil
	}
	held, err := pendingCastGate(ctx, database, campaign.ID, pc.ID, intent.Kind)
	if err != nil {
		return nil, err
	}
	if held == "" {
		held = failedSaveGate(pc.Stats, intent.Kind)
	}
	if held == "" {
		held = armorCastGate(pc, intent, result)
	}
	if held == "" {
		if held, err = silenceGate(ctx, database, campaign.ID, pc, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = castHands(ctx, database, campaign.ID, pc, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = meldGate(ctx, database, campaign.ID, pc, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = mistGate(ctx, database, campaign.ID, pc, intent); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = cloudGate(ctx, database, campaign.ID, pc, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = etherealGate(ctx, database, campaign.ID, pc, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = antimagicGate(ctx, database, campaign.ID, pc, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = prisonGate(ctx, database, campaign.ID, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		if held, err = objectGate(ctx, database, campaign.ID, intent, result); err != nil {
			return nil, err
		}
	}
	if held == "" {
		held = awayGate(encounter, result)
	}
	if held == "" {
		held = castFromGate(pc, intent, result, encounter)
	}
	castOrigins(pc, intent, result, encounter)
	if held == "" {
		if held, err = wildShapeGate(ctx, database, campaign.ID, pc, intent); err != nil {
			return nil, err
		}
	}
	if held != "" {
		result.Preview.Available = false
		result.Preview.Reason = held
	}
	if result.Preview.Available && intent.Kind == srd521.EndConcentration && (slices.Contains(result.Preview.SourceIDs, srd521.MajorImageSource) || slices.Contains(result.Preview.SourceIDs, srd521.SilentImageSource)) {
		now, err := ReadSpellClock(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		var env struct {
			Build srd521.Build `json:"srd521"`
		}
		sheet, readErr := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if json.Unmarshal(pc.Stats, &env) != nil || readErr != nil || (!srd521.CanDismissMajorImage(&env.Build, sheet, now) && !srd521.CanDismissSilentImage(&env.Build, sheet, now)) {
			result.Preview.Available = false
			result.Preview.Reason = "No current Major Image concentration remains."
		}
	}
	if result.Preview.Available {
		if result.IsCohortCast() && encounter != nil && encounter.Status == "active" && encounter.Slowed(pc.ID) {
			cast := result.Cohort
			if cast.Spell.Somatic && cast.Spell.NeedsComponents(cast.Choice) && !cast.Metamagic.Has("subtle-spell") {
				result.Preview.Options = append(result.Preview.Options, fmt.Sprintf("Slow: this spell has a Somatic component; a d100 of %d or less makes the cast fail without refunding its costs.", srd521.SlowSomaticFailurePercent))
			}
		}
		air, airErr := ReadSuffocation(pc.Stats)
		if airErr != nil {
			result.Preview.Available = false
			result.Preview.Reason = "Suffocation history unavailable."
		}
		if air != nil {
			if (encounter == nil || encounter.Status != "active") && intent.Kind != combat.EncounterStart {
				result.Preview.Available = false
				result.Preview.Reason = "The current no-air exposure needs a GM ruling on breathing before non-encounter actions."
			}
			if intent.Kind == combat.EncounterEndTurn {
				now, err := ReadSpellClock(ctx, database, campaign.ID)
				if err != nil {
					return nil, err
				}
				if pc.CurrentLocationID == nil || *pc.CurrentLocationID != air.Location || air.StartedAt > now {
					result.Preview.Available = false
					result.Preview.Reason = "Refresh the current breathing scene before ending this turn."
				} else {
					mod, err := AirConstitution(pc, now)
					if err != nil || air.Remaining(now) > 0 && air.Mode == srd521.AirlessMode && mod != air.Mod {
						result.Preview.Available = false
						result.Preview.Reason = "Refresh changed breathing capacity before ending this turn."
					}
				}
				if result.Preview.Available {
					if srd521.SuffocationDue(air.Mode, air.StartedAt, air.BreathSeconds, now) {
						result.Preview.Options = append(result.Preview.Options, "Suffocating: gain one Exhaustion level at this own turn end.")
					} else {
						result.Preview.Options = append(result.Preview.Options, fmt.Sprintf("Holding breath: %d seconds remain at this own turn end.", air.Remaining(now)))
					}
				}
			}
		}
	}
	if result.Preview.Available && encounter.IceTracked() {
		switch intent.Kind {
		case combat.EncounterBlinkSteps, combat.EncounterMount, combat.EncounterDragonWings, combat.EncounterDraconicFlight, combat.EncounterCloudsJaunt:
			result.Preview.Available = false
			result.Preview.Reason = "A separate ice occupancy ruling is required for teleportation, mounts or flight."
		case srd521.SpellCast:
			if result.Cohort != nil && result.Cohort.Teleport != nil {
				result.Preview.Available = false
				result.Preview.Reason = "Teleportation needs a GM ruling on the ice at its destination."
			}
		}
	}
	if result.Preview.Available && encounter.IceTracked() && intent.Kind == combat.EncounterEndTurn && encounter.Ice.Occupied {
		result.Preview.Options = append(result.Preview.Options, "If still on known slippery ice, the next own turn start requires DC 10 Dexterity saving throw.")
	}
	if result.Preview.Available {
		w, err := ReadScenePrecipitation(ctx, database, campaign.ID, pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		result.SceneWeather = w
		_, sight := SightPerceptionTarget(intent.EntryID)
		perception := intent.Kind == srd521.AbilityCheck && (intent.Skill == "perception" || sight)
		if w != nil && (perception || intent.Kind == srd521.TravelHour || intent.Kind == srd521.SpellCast || encounter != nil && encounter.Status == "active") {
			raw, err := json.Marshal([]any{result.Preview.ExpectedRevision, w})
			if err != nil {
				return nil, err
			}
			result.Preview.ExpectedRevision = fmt.Sprintf("weather-v1:%x", sha256.Sum256(raw))
		}
		if w.Heavy() && perception {
			result.Preview.Options = append(result.Preview.Options, "Whole-scene "+w.Mode+": Disadvantage on all Wisdom (Perception) checks.")
			result.Preview.SourceIDs = append(result.Preview.SourceIDs, srd521.PrecipitationSource)
		}
	}
	if result.Preview.Available {
		if err := ruleAskedCheck(ctx, database, campaign, pc, result); err != nil {
			return nil, err
		}
		armorCheckNote(pc, intent, encounter, result)
		if err := bindMissileClock(ctx, database, campaign.ID, result, lock); err != nil {
			return nil, err
		}
		if err := applyBlessNote(ctx, database, campaign.ID, pc.ID, result.Preview); err != nil {
			return nil, err
		}
		if err := applyCohortNote(ctx, database, campaign.ID, pc.ID, result.Preview); err != nil {
			return nil, err
		}
		p := result.Preview
		if p.Intent.Kind == srd521.AbilityCheck && p.Intent.Ability == "charisma" {
			if effect := ReadGlibness(pc.Stats, result.Clock); effect != nil {
				encoded, err := json.Marshal([]any{p.ExpectedRevision, effect, result.Clock})
				if err != nil {
					return nil, err
				}
				p.ExpectedRevision = fmt.Sprintf("glibness-v1:%x", sha256.Sum256(encoded))
				p.Options = append(p.Options, "Glibness: after confirming this Charisma check you may choose to keep its rolled number or replace it with 15. The original modifiers stay.")
				p.SourceIDs = append(p.SourceIDs, srd521.GlibnessSource)
			}
		}
	}
	return result, nil
}

// conditionReason names why the actor's conditions forbid intent; that reason
// replaces any other. An active encounter owns the player's conditions;
// otherwise they come from stats, strictly decoded so unknown state fails
// closed. Only ending a turn, declining a Reaction, movement, a fall with no
// Reaction, a Death Saving Throw and an ally's aid stay open, and movement
// closes at Speed 0. A saving throw against a declared effect is not an
// action, so it stays open too. A dead character has no choices. One at 0 HP without
// Unconscious (left by an older build) has only the Death Saving Throw that
// repairs it or, in an active encounter, ending its turn and declining a
// Reaction; the repair then runs when its next turn starts.
func conditionReason(stats []byte, hp int, encounter *combat.Encounter, intent ActionIntent, championInitiative ...bool) (string, error) {
	saves, err := srd521.DecodeDeathSaves(stats)
	if err != nil {
		return "", err
	}
	if saves.Dead {
		if intent.Kind == srd521.SpellCast && intent.EntryID == wakesClone {
			return "", nil
		}
		return whyDead(stats), nil
	}
	conditions, err := srd521.DecodeConditions(stats)
	if encounter != nil && encounter.Status == "active" {
		for _, a := range encounter.Actors {
			if a.Player {
				if (intent.Kind == DismissJump || intent.Kind == srd521.DismissLight) && intent.ActorID != uuid.Nil && a.ID != intent.ActorID {
					continue
				}
				conditions, err = a.Conditions, a.Validate()
			}
		}
	}
	if err != nil {
		return "", err
	}
	switch intent.Kind {
	case combat.EncounterEndTurn, combat.EncounterDecline, srd521.DeathSave, srd521.AllyAid, srd521.CounterspellDecline, srd521.HeroicWarrior, srd521.FailedSaveChoice:
		// An ally's aid is the ally's action, not the player's. Declining
		// always closes a pending cast, even one its caster cannot finish. What
		// a character does about a failed saving throw is no action.
		return "", nil
	case srd521.SpellCast:
		// Being thrown from stone is no action, whatever the caster's state.
		if intent.EntryID == srd521.MeldStoneSpell+":"+srd521.MeldExpelled || leavesDream(intent) || ofItself(intent.EntryID) {
			return "", nil
		}
	case srd521.DismissLight, DismissJump:
		// The caster may dismiss a timed spell with no action whenever they are
		// not Incapacitated. This remains available off turn in an encounter.
		if !conditions.IsIncapacitated() {
			return "", nil
		}
	}
	if hp == 0 && !conditions.Unconscious {
		if encounter != nil && encounter.Status == "active" {
			return missingUnconsciousEncounterReason, nil
		}
		return missingUnconsciousReason, nil
	}
	trance := inTrance(conditions)
	if trance && intent.Kind == combat.EncounterStart {
		return tranceReason, nil
	}
	// Rolling Initiative isn't an action; keep the existing death/unknown
	// state refusals, but let an eligible conscious Champion roll and have
	// Incapacitated cancel the feature's Advantage.
	if intent.Kind == combat.EncounterStart && len(championInitiative) == 1 && championInitiative[0] && hp > 0 && !conditions.IsUnconscious() {
		return "", nil
	}
	switch intent.Kind {
	case srd521.ShortRest, srd521.LongRest:
		if hp > 0 && !conditions.IsUnconscious() && conditions.HasFromSource(srd521.ConditionIncapacitated, srd521.ContactOtherPlaneSource) {
			return "", nil
		}
	case srd521.SaveDamageResolve, srd521.SavingThrow:
		// A saving throw is not an action. Conditions decide how it rolls.
		return "", nil
	case srd521.FallResolve:
		if intent.Skill == "" {
			return "", nil
		}
	case combat.EncounterMove, combat.EncounterJump, combat.EncounterApproach, combat.EncounterRetreat, combat.EncounterMount, combat.EncounterDropProne, combat.EncounterExtinguish, combat.EncounterStand:
		return conditions.UnavailableReason(true), nil
	}
	if trance {
		return tranceReason, nil
	}
	return conditions.UnavailableReason(false), nil
}

func prepareStoredAction(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	if intent.ItemID != uuid.Nil {
		if reason := itemCastRoute(intent, pc.Stats); reason != "" {
			return refusedAction(ctx, campaign, pc, intent, reason)
		}
	}
	if reason := cmp.Or(jarReason(pc, intent), astralReason(pc, intent), shapeReason(pc, intent)); reason != "" {
		return refusedAction(ctx, campaign, pc, intent, reason)
	}
	if intent.Kind == srd521.SeemingDismiss {
		return prepareSeemingDismiss(ctx, database, campaign, pc, intent, lock)
	}
	if _, ok, _ := srd521.SeemingObservationTarget(intent.Kind, intent.EntryID); intent.Kind == srd521.SeemingObserve || ok {
		return prepareSeemingObservation(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsTerrainDiscovery(intent.Kind, intent.EntryID) {
		return prepareTerrainDiscovery(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.FeatureGazeTwoMinds {
		return prepareGaze(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsDisguiseObservation(intent.Kind, intent.EntryID) {
		return prepareDisguiseObservation(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.DepictionSpell(srd521.DepictionObserverSpell(intent.Kind, intent.EntryID)) {
		return prepareMajorImageObservation(ctx, database, campaign, pc, intent, lock)
	}
	if _, ok, _ := srd521.ProgrammedInspectionTarget(intent.Kind, intent.EntryID); intent.Kind == srd521.ProgrammedObserve || ok {
		return prepareProgrammedDiscovery(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.MinorIllusionTouch || (intent.Kind == srd521.AbilityCheck && (intent.EntryID == srd521.MinorIllusionStudy || intent.EntryID == srd521.MinorIllusionImageStudy)) {
		return prepareIllusionStudy(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.AmmoStoreAction || intent.Kind == srd521.AmmoRecoverAction {
		return prepareAmmoAction(ctx, database, campaign, pc, intent, lock)
	}
	if intent.EntryID == srd521.BurstEntry && (intent.Kind == srd521.AbilityCheck || intent.Kind == srd521.SavingThrow) {
		return prepareBurstCheck(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.AbilityCheck && intent.EntryID == EasyAthleticsEntry {
		return prepareEasyAthletics(ctx, database, campaign, pc, intent)
	}
	if _, ok := SightPerceptionTarget(intent.EntryID); ok && intent.Kind == srd521.AbilityCheck {
		return prepareSightPerception(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsEconomy(intent.Kind) {
		return prepareEconomy(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsCrafting(intent.Kind) {
		return prepareCraftWorkday(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.BackpackStore {
		return prepareBackpack(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.OilDouse {
		return prepareOilDouse(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.GearUse {
		return prepareGear(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsTransport(intent.Kind) {
		return prepareTransport(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.OpenDoor {
		return prepareOpenDoor(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == DismissJump {
		return prepareJumpDismissal(ctx, database, campaign, pc, intent, lock)
	}
	if IsLightIntent(intent) && intent.Kind != srd521.SpellCast {
		return prepareLight(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.FallResolve {
		return prepareFall(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.SaveDamageResolve {
		return prepareSaveDamage(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.DeathSave {
		return prepareDeathSave(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsCounterspell(intent.Kind) {
		return prepareCounterspell(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.FirstAid {
		return prepareFirstAid(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.AllyAid {
		return prepareAllyAid(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == combat.EncounterStand {
		// Outside an active encounter Prone lives on the actor (#147).
		encounter, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		if encounter == nil || encounter.Status != "active" {
			return prepareProneStand(ctx, campaign, pc, intent)
		}
	}
	if intent.Kind == srd521.DeepWaterSwimHour {
		return prepareSwimHour(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.TravelHour {
		return prepareTravel(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.BardicInspirationGive {
		return prepareBardicInspiration(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.SpeciesAction {
		return prepareSpeciesAction(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.FontOfInspirationUse {
		return prepareFontOfInspiration(ctx, database, campaign, pc, intent, lock)
	}
	if IsWildResurgence(intent.Kind) {
		return prepareWildResurgence(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.FeatureMagicalCunning {
		return prepareMagicalCunning(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.FeaturePactOfTheBlade {
		return preparePactBlade(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.WarlockBookAction {
		return prepareWarlockBook(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.EndGaseousForm {
		return prepareEndGaseousForm(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.WindWalkTurn {
		return prepareWindWalkTurn(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.EndAnimalShape {
		return prepareEndAnimalShape(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.TirelessKind {
		return prepareTireless(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == combat.EncounterLargeForm {
		return prepareLargeForm(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.FailedSaveChoice {
		return prepareFailedSave(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.TempHPChoice {
		return prepareTempHPChoice(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.FlexibleToPoints || intent.Kind == srd521.FlexibleToSlot {
		return prepareFlexibleCasting(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.TacticalMind || intent.Kind == srd521.HeroicInspiration || intent.Kind == srd521.HeroicWarrior {
		return prepareStoredActionBase(ctx, database, campaign, pc, intent, lock, false)
	}
	base := intent
	switch intent.Kind {
	case combat.EncounterStart, combat.EncounterReact:
		base.Kind = srd521.MartialAttack
		if _, unarmed := UnarmedReaction(intent); unarmed || isFormAttack(intent) {
			base = ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"}
		}
		if intent.Kind == combat.EncounterStart && (intent.EntryID == "" || intent.EntryID == srd521.PersistentRageEntry || intent.EntryID == srd521.UncannyMetabolismEntry) {
			// A character with no supported attack starts without a weapon.
			if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil && (InBeastShape(pc.Stats) || sheet.Spellcasting != nil || srd521.IsBarbarianFixture(sheet) || srd521.IsClassFeatureFixture(sheet) || srd521.IsFeatSelectionFixture(sheet) || srd521.HasRemarkableAthlete(sheet)) {
				base = ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"}
			}
		}
	case combat.EncounterSleight, combat.EncounterHelp, combat.EncounterGaze, combat.EncounterGiantBoon, combat.EncounterCloudsJaunt, combat.EncounterStonesEndurance, combat.EncounterSnare, combat.EncounterAbsorb, combat.EncounterCatchArrow, combat.EncounterStormsThunder, combat.EncounterChampionCriticalMove, srd521.ActionSurge, combat.EncounterBlinkSteps, combat.EncounterNightSpirit, combat.EncounterRage, combat.EncounterSecondWind, combat.EncounterWholeness, combat.EncounterLayOnHands, combat.EncounterChannelDivinity, combat.EncounterHolyNimbus, combat.EncounterPresence, combat.EncounterLandsAid, combat.EncounterSanctuary, combat.EncounterSanctuaryMove, combat.EncounterSuperior, combat.EncounterEndPalm, combat.EncounterStandDown, combat.EncounterInnateSorcery, combat.EncounterNaturesVeil, combat.EncounterDragonWings, combat.EncounterDraconicFlight, combat.EncounterBreathWeapon, combat.EncounterWildShape, combat.EncounterSteadyAim, combat.EncounterCommandUndead, combat.EncounterCommandFamiliar, combat.EncounterOrderFamiliar, combat.EncounterFamiliarAttack, combat.EncounterEndTurn, combat.EncounterMove, combat.EncounterJump, combat.EncounterDash, combat.EncounterDodge, combat.EncounterDisengage, combat.EncounterApproach, combat.EncounterRetreat, combat.EncounterMount, combat.EncounterDropProne, combat.EncounterExtinguish, combat.EncounterStand, combat.EncounterDecline, combat.EncounterDeflect, combat.EncounterUncannyDodge, combat.EncounterHellishRebuke, combat.EncounterHuntersDefense, combat.EncounterShield, combat.EncounterCounterspell, combat.EncounterCuttingWords, combat.EncounterFate, combat.EncounterFamiliarWard, srd521.CountercharmAction, combat.EncounterUnarmed, combat.EncounterDamageChoice, combat.EncounterRollChoice, combat.EncounterAlertSwap:
		base = ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"}
	case combat.EncounterHide:
		// The preview shows the Dexterity (Stealth) modifier.
		base = ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "dexterity", Skill: "stealth"}
	case combat.EncounterEscape:
		// The preview shows the chosen escape check's modifier.
		base = ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength", Skill: "athletics"}
		if intent.Skill == "acrobatics" {
			base.Ability, base.Skill = "dexterity", "acrobatics"
		}
	}
	// A player at 0 HP can still end its encounter turn, or decline a pending
	// Reaction that the turn cannot continue without.
	result, err := prepareStoredActionBase(ctx, database, campaign, pc, base, lock, intent.Kind == combat.EncounterEndTurn || intent.Kind == combat.EncounterDecline, intent.Kind == combat.EncounterStart)
	if err != nil {
		return nil, err
	}
	if intent.Kind == combat.EncounterStart && base.Kind == srd521.AbilityCheck {
		if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
			result.Preview.Available = false
		} else {
			result.Targets, err = readMartialTargets(ctx, database, campaign, pc, lock, true)
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(result.Targets, func(t MartialTarget) bool { return t.BanditAdmission != nil }) {
				encoded, err := json.Marshal([]any{result.Preview.ExpectedRevision, result.Targets})
				if err != nil {
					return nil, err
				}
				result.Preview.ExpectedRevision = fmt.Sprintf("bandit-initiative-v1:%x", sha256.Sum256(encoded))
			}
		}
	}
	detonate := intent.Kind == combat.EncounterEndPalm && (intent.EntryID == srd521.PalmDetonateEntry || intent.EntryID == srd521.PalmDetonateAttackEntry)
	if _, unarmed := UnarmedReaction(intent); (unarmed || intent.Kind == combat.EncounterUnarmed || intent.Kind == combat.EncounterDamageChoice || intent.Kind == combat.EncounterRollChoice || intent.Kind == combat.EncounterGiantBoon || detonate || isFormAttack(intent)) && result.Preview.Available {
		if result.Targets, err = readMartialTargets(ctx, database, campaign, pc, lock); err != nil {
			return nil, err
		}
	}
	p := result.Preview
	if intent.Kind == combat.EncounterStart {
		if _, o, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && o.TacticalMaster != "" {
			p.Intent, p.Available, p.Reason = intent, false, "Tactical Master replaces mastery on a weapon attack, not on Initiative."
			return result, nil
		}
	}
	if _, o, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && o.TrueStrike != "" &&
		intent.Kind != srd521.MartialAttack {
		p.Available = false
		p.Reason = "True Strike requires your normal Magic action; slowed casting and Reactions are unavailable."
		return result, nil
	}
	if result.Drawn && p.Available && intent.Kind != srd521.MartialAttack {
		p.Available, p.Reason = false, "Hold this weapon first: only an attack on your own turn draws one."
	}
	if p.Available && (intent.Kind == srd521.SpellCast || intent.Kind == srd521.DetectMagicStudy || srd521.IsLifecycle(intent.Kind) || srd521.IsEquipment(intent.Kind) || intent.Kind == srd521.MartialAttack || strings.HasPrefix(intent.Kind, "combat-")) {
		effects, err := faithRevision(ctx, database, campaign.ID, lock)
		if err != nil {
			return nil, err
		}
		data, _ := json.Marshal([]string{p.ExpectedRevision, effects})
		p.ExpectedRevision = fmt.Sprintf("effects-v1:%x", sha256.Sum256(data))
	}
	result.Clock, err = ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	encodedClock, err := json.Marshal([]any{p.ExpectedRevision, result.Clock})
	if err != nil {
		return nil, err
	}
	if intent.Kind == combat.EncounterSleight || intent.Kind == combat.EncounterHelp || intent.Kind == combat.EncounterGaze || intent.Kind == combat.EncounterGiantBoon || intent.Kind == combat.EncounterCloudsJaunt || intent.Kind == combat.EncounterStonesEndurance || intent.Kind == combat.EncounterSnare || intent.Kind == combat.EncounterAbsorb || intent.Kind == combat.EncounterCatchArrow || intent.Kind == combat.EncounterStormsThunder || intent.Kind == srd521.ActionSurge || intent.Kind == combat.EncounterBlinkSteps || intent.Kind == combat.EncounterNightSpirit || intent.Kind == combat.EncounterRage || intent.Kind == combat.EncounterSecondWind || intent.Kind == combat.EncounterWholeness || intent.Kind == combat.EncounterLayOnHands || intent.Kind == combat.EncounterChannelDivinity || intent.Kind == combat.EncounterHolyNimbus || intent.Kind == combat.EncounterPresence || intent.Kind == combat.EncounterLandsAid || intent.Kind == combat.EncounterSanctuary || intent.Kind == combat.EncounterSanctuaryMove || intent.Kind == combat.EncounterSuperior || intent.Kind == combat.EncounterEndPalm || intent.Kind == combat.EncounterStandDown || intent.Kind == combat.EncounterInnateSorcery || intent.Kind == combat.EncounterNaturesVeil || intent.Kind == combat.EncounterDragonWings || intent.Kind == combat.EncounterDraconicFlight || intent.Kind == combat.EncounterBreathWeapon || intent.Kind == combat.EncounterWildShape || intent.Kind == combat.EncounterSteadyAim || intent.Kind == combat.EncounterCommandUndead || intent.Kind == combat.EncounterCommandFamiliar || intent.Kind == combat.EncounterOrderFamiliar || intent.Kind == combat.EncounterFamiliarAttack || srd521.IsLifecycle(intent.Kind) || intent.Kind == srd521.SpellCast || intent.Kind == combat.EncounterEndTurn || intent.Kind == combat.EncounterStart || intent.Kind == combat.EncounterReact || intent.Kind == combat.EncounterDecline || intent.Kind == combat.EncounterMove || intent.Kind == combat.EncounterJump || intent.Kind == combat.EncounterDash || intent.Kind == combat.EncounterDodge || intent.Kind == combat.EncounterDisengage || intent.Kind == combat.EncounterHide || intent.Kind == combat.EncounterEscape || intent.Kind == combat.EncounterUnarmed || intent.Kind == combat.EncounterDamageChoice || intent.Kind == combat.EncounterRollChoice || intent.Kind == combat.EncounterDeflect || intent.Kind == combat.EncounterUncannyDodge || intent.Kind == combat.EncounterHellishRebuke || intent.Kind == combat.EncounterHuntersDefense || intent.Kind == combat.EncounterShield || intent.Kind == combat.EncounterCounterspell || intent.Kind == combat.EncounterCuttingWords || intent.Kind == combat.EncounterFate || intent.Kind == combat.EncounterApproach || intent.Kind == combat.EncounterRetreat || intent.Kind == combat.EncounterMount || intent.Kind == combat.EncounterDropProne || intent.Kind == combat.EncounterExtinguish || intent.Kind == combat.EncounterStand || intent.Kind == srd521.DetectMagicStudy || intent.Kind == combat.EncounterAlertSwap {
		p.ExpectedRevision = fmt.Sprintf("clock-v1:%x", sha256.Sum256(encodedClock))
	}
	if _, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		c := envelope.Build.Casting
		last := envelope.Build.LastFighterLongRest
		if c != nil {
			last = c.LastLongRest
		}
		if f := envelope.Build.Features; f != nil {
			last = f.LastLongRest
		}
		if m := envelope.Build.Monk; m != nil {
			last = m.LastLongRest
		}
		if intent.Kind == srd521.LongRest && last != nil && result.Clock-*last < 16*3600 {
			p.Available = false
			p.Reason = "Wait 16 hours after the previous Long Rest before starting another."
		}
	}

	defer func() {
		if p.Encounter != nil {
			// Posture needs only the actor's costs and options. The encounter
			// contains private positions, conditions and speeds even after Public.
			movement := intent.Kind == combat.EncounterMove || intent.Kind == combat.EncounterApproach || intent.Kind == combat.EncounterRetreat
			posture := intent.Kind == combat.EncounterJump || result.MovementRuling != nil || intent.Kind == combat.EncounterMount || intent.Kind == combat.EncounterDropProne || intent.Kind == combat.EncounterExtinguish || intent.Kind == combat.EncounterStand || intent.Kind == combat.EncounterMove && intent.EntryID == "crawl"
			for _, actor := range p.Encounter.Actors {
				if movement && actor.ID == pc.ID && (actor.IsProne() || p.Encounter.Difficult(pc.ID)) {
					posture = true
				}
			}
			// Lance grip needs the private mount relation only on the server.
			// Its player-facing preview already lists legal targets and reach.
			privateHearing := result.Cohort != nil && slices.ContainsFunc(result.Cohort.Targets, func(t CohortTarget) bool { return t.HearingNPC != uuid.Nil })
			if privateHearing || posture || (result.lance != nil && p.Encounter.Mount != nil) {
				p.Encounter = nil
				return
			}
			p.Encounter = p.Encounter.Public()
		}
	}()
	if base != intent {
		p.Intent = intent
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	result.Encounter = encounter
	p.Encounter = encounter
	if encounter != nil {
		encoded, err := json.Marshal([]any{p.ExpectedRevision, encounter, BefuddlementRevision(encounter)})
		if err != nil {
			return nil, err
		}
		p.ExpectedRevision = fmt.Sprintf("encounter-v1:%x", sha256.Sum256(encoded))
	}
	unavailable := func(reason string) (*StoredAction, error) { p.Available = false; p.Reason = reason; return result, nil }
	active := encounter != nil && encounter.Status == "active"
	if _, o, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && o.TrueStrike != "" &&
		active && encounter.Slowed(pc.ID) {
		p.Available = false
		p.Reason = "True Strike with slowed Somatic casting is unavailable."
		return result, nil
	}

	if active && (intent.Kind == srd521.HunterChoice || srd521.IsWeaponMasteryChoice(intent.Kind)) {
		p.Encounter = nil
		return unavailable("Make an initial class feature choice outside an encounter.")
	}
	// While Alert's Initiative Swap waits, only its answer is available.
	if (active && encounter.AlertSwap) || intent.Kind == combat.EncounterAlertSwap {
		return prepareAlertSwap(result, encounter, intent, unavailable)
	}
	// Detect Magic has no encounter action-budget slice; it fails closed there.
	if active && (intent.Kind == srd521.DetectMagicStudy || (!result.IsCohortCast() && intent.Kind == srd521.SpellCast && intent.EntryID == srd521.DetectMagicID)) {
		return unavailable("Detect Magic is available outside encounters only.")
	}
	if active && p.Available && encounter.Active().ID == pc.ID && encounter.Budget.Quickened && result.LeveledCastAttempt(intent) {
		return unavailable("You used Quickened Spell this turn: you can't cast a level 1 or higher spell.")
	}
	if active && p.Available && srd521.IsItemActivation(intent.Kind) && (result.Item == nil || !result.Item.Encounter) {
		return unavailable("That item action is available outside encounters only.")
	}
	// Rolling Initiative interrupts a rest, so none starts during an encounter.
	if active && p.Available && (intent.Kind == srd521.ShortRest || intent.Kind == srd521.LongRest) {
		return unavailable("Rolling Initiative interrupts a rest; finish the encounter first.")
	}
	// The existing two-actor encounter has no allied participant slice.
	if active && !result.IsCohortCast() && intent.Kind == srd521.SpellCast && intent.EntryID == "cure-wounds" {
		result.HealingTargets = nil
		p.Targets = []ActionTarget{{ID: pc.ID, Label: pc.Name + " (self; touch)"}}
		p.Options = []string{"Cure Wounds; self only in the two-actor encounter; verbal and somatic components; 2d8 + Wisdom capped at maximum HP; one level 1 slot; Magic action."}
	}
	if active && intent.Kind == srd521.SpellCast && srd521.IsBlessEntry(intent.EntryID) && len(p.Targets) > 0 {
		result.HealingTargets = alliesToHelp(encounter, srd521.BlessRangeFeet)
		p.Targets = p.Targets[:1]
		for _, ally := range result.HealingTargets {
			p.Targets = append(p.Targets, ActionTarget{ID: ally.ID, Label: ally.Name + " (ally)", DistanceFeet: ally.Space.DistanceFeet, ReachFeet: srd521.BlessRangeFeet})
		}
	}
	if active && result.IsCohortCast() && p.Available {
		applyCohortEncounter(result, encounter, pc)
		globeLimits(result, encounter, pc, intent.SlotLevel)
	}
	// Revalidate membership on every encounter action, including NPC resolution.
	// Never send stale encounter actors/stats when a target is no longer public.
	if encounter != nil {
		members, err := readMartialTargets(ctx, database, campaign, pc, lock)
		if err != nil {
			return nil, err
		}
		result.encounterMembers = members
		// Every foe still in the fight must remain a public member with its
		// stat block; a new ruling replaces its space.
		found := false
		for _, actor := range encounter.Actors {
			if actor.Player || (encounter.Multi() && actor.HP <= 0) {
				continue
			}
			// A creature freed from its binding in the fight is in nobody's service.
			if actor.Ally && actor.Foe != nil && actor.Foe.Summon != nil && actor.Foe.Summon.Released() {
				continue
			}
			var member *MartialTarget
			for i := range members {
				if members[i].ID == actor.ID {
					member = &members[i]
				}
			}
			if member == nil {
				found = false
				break
			}
			found = true
			if active {
				if member.Horse != nil || actor.Foe != nil && actor.Foe.Horse != nil {
					if !actor.Ally || actor.Foe == nil || actor.Foe.Horse == nil || member.Horse == nil || actor.Foe.Horse.Form != member.Horse.Form || actor.HP != member.HP {
						p.Encounter = nil
						return unavailable("The encounter ally requires a fresh ruling.")
					}
					actor.Foe.Horse = member.Horse
				}
				bandit, beast := encounter.FoeProfile(actor.ID)
				foe := encounter.RosterOf(actor.ID)
				if (foe == nil) != (member.Foe == nil) || (foe != nil && member.Foe != nil && *foe != *member.Foe) ||
					(bandit == nil) != (member.Bandit == nil) ||
					(bandit != nil && member.Bandit != nil && *bandit != *member.Bandit) ||
					(beast == nil) != (member.Beast == nil) ||
					(beast != nil && member.Beast != nil && *beast != *member.Beast) {
					p.Encounter = nil
					return unavailable("The stat-block profile changed; the encounter needs a GM ruling.")
				}
			}
			if space := encounter.SpaceOf(actor.ID); space == nil || space.Revision != member.Space.Revision {
				encounter.SetFoeSpace(actor.ID, member.Space)
			}
		}
		if !found && active {
			p.Encounter = nil
			return unavailable("The encounter target is no longer available; clarify scene membership.")
		}
		if !found {
			p.Encounter = nil
		}
		// The Emanation follows the caster's saved concentration; its
		// membership is part of the stale-preview check.
		encounter.SetClock(result.Clock)
		if err := RefreshEmanation(ctx, database, campaign.ID, encounter, result.Clock); err != nil {
			return nil, err
		}
		// Include membership, current HP and new rulings in stale-preview detection.
		encoded, err := json.Marshal([]any{p.ExpectedRevision, encounter, members})
		if err != nil {
			return nil, err
		}
		p.ExpectedRevision = fmt.Sprintf("space-v1:%x", sha256.Sum256(encoded))
	}
	if active && intent.Kind == srd521.ConsumableUse {
		potionReaches(pc, result.Potion, encounter, p)
	}
	if grip := result.lance; grip != nil && p.Available {
		result.MountedLance = encounter.RidingHorse(pc.ID)
		weapon := grip.weapon.ForRider(result.MountedLance)
		if reason := srd521.WeaponHandsReason(weapon, grip.others, grip.shield); reason != "" {
			return unavailable(reason)
		}
		p.Options[0] = weaponOption(grip.sheet, weapon)
	}
	if intent.Kind == srd521.ActionSurge {
		// These ownership inputs are read again under the confirmation's actor
		// and campaign locks, so an ownership change invalidates the preview.
		var owner, actorOwner string
		if err := database.QueryRow(ctx, `SELECT c.created_by::text,COALESCE(p.user_id::text,'') FROM campaigns c JOIN player_characters p ON p.campaign_id=c.id WHERE c.id=$1 AND p.id=$2`, campaign.ID, pc.ID).Scan(&owner, &actorOwner); err != nil {
			return nil, err
		}
		if owner != actorOwner {
			return unavailable("Action Surge requires a Fighter owned by the campaign owner.")
		}
		ownership, err := json.Marshal([]any{p.ExpectedRevision, owner, actorOwner})
		if err != nil {
			return nil, err
		}
		p.ExpectedRevision = fmt.Sprintf("surge-v1:%x", sha256.Sum256(ownership))
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		// The level-two Human Soldier Fighter has one use. The isolated Fighter
		// fixture has one from level 2 and two from level 17.
		fixtureUses := 0
		if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil {
			fixtureUses, _ = srd521.FixtureActionSurgeUses(sheet)
			if fixtureUses > 0 {
				_, maximum := srd521.FixtureActionSurgeUses(sheet)
				p.Options = []string{fmt.Sprintf("Spend one of %d Action Surge uses (%d remain) for one additional Action this turn, except Magic. It can be used once per turn. Bonus Action, Reaction and movement are unchanged. A Short or Long Rest regains every use.", maximum, fixtureUses)}
			}
		}
		legacy := json.Unmarshal(pc.Stats, &envelope) == nil && srd521.SupportsActionSurge(pc.Stats, pc.Level) && srd521.ActionSurgeUses(envelope.Build) == 1
		if (!legacy && fixtureUses < 1) || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
			return unavailable("Action Surge requires the level-two Human Soldier Fighter or a Fighter, with one available use.")
		}
		if !active {
			return unavailable("Action Surge requires your active ordinary encounter turn.")
		}
		p.Modifier = nil
		if fixtureUses == 0 {
			p.Options = []string{"Spend one Action Surge use for one additional Action this turn, except Magic. Bonus Action, Reaction and movement are unchanged. Recover on a Short or Long Rest."}
		}
		p.Costs = []ActionCost{{ResourceID: "action-surge", Amount: 1}}
		p.SourceIDs = []string{"srd-5.2.1:content/fighter/action-surge"}
	}
	if !p.Available {
		return result, nil
	}
	if intent.Kind == srd521.SpellCast && intent.EntryID == srd521.AcidArrowSpell && !result.IsCohortCast() {
		if err := applyAcidArrowTarget(ctx, database, campaign, pc, result, encounter, lock); err != nil {
			return nil, err
		}
		if !p.Available {
			return result, nil
		}
	}
	if IsSpiritGuardiansCast(intent) && !result.IsCohortCast() {
		applySpiritGuardiansCast(pc, result, encounter)
		if !p.Available {
			return result, nil
		}
	}
	if intent.Kind == combat.EncounterStart || intent.Kind == srd521.MartialAttack || intent.Kind == combat.EncounterReact || intent.Kind == combat.EncounterUnarmed || isFormAttack(intent) {
		if (intent.Kind == combat.EncounterUnarmed || isFormAttack(intent)) && !active {
			return unavailable("No supported encounter is active.")
		}
		// The actor's own carried Light (#264) raises declared light at the target.
		emitter, err := ReadCarriedIllumination(ctx, database, campaign.ID, pc, result.Clock, lock)
		if err != nil {
			return nil, err
		}
		if emitter != nil {
			encoded, err := json.Marshal([]any{p.ExpectedRevision, emitter})
			if err != nil {
				return nil, err
			}
			p.ExpectedRevision = fmt.Sprintf("lit-v1:%x", sha256.Sum256(encoded))
		}
		tremorsense := 0
		if active {
			if tremorsense, err = feltThroughStone(ctx, database, campaign.ID, pc, encounter, result.Clock); err != nil {
				return nil, err
			}
			if tremorsense > 0 {
				p.ExpectedRevision = fmt.Sprintf("felt-v1:%x", sha256.Sum256([]byte(p.ExpectedRevision)))
			}
		}
		reach := 5
		if isFormAttack(intent) {
			strike, err := FormAttack(pc.Stats, result.Clock, intent)
			if err != nil {
				return unavailable(err.Error())
			}
			reach = formReach(strike.Form, strike.Action)
		}
		legal := []MartialTarget{}
		p.Targets = []ActionTarget{}
		// A start brings in a whole encounter group: its beasts that have Pack
		// Tactics read the other foes of the group as their pack.
		groupFoes, standing := map[string]int{}, map[string]bool{}
		for _, target := range result.Targets {
			if !target.Ally && target.Group != "" {
				groupFoes[target.Group]++
				standing[target.Group] = standing[target.Group] || !target.KnockOut.Live()
			}
		}
		for _, target := range result.Targets {
			// An ally is never a target. A start brings in its group's allies.
			if target.Ally {
				if intent.Kind == combat.EncounterStart && (target.Group != "" || target.Summon != nil) && target.Space.Validate() == nil {
					result.Allies = append(result.Allies, target)
				}
				continue
			}
			if active {
				belongs := false
				for _, actor := range encounter.Actors {
					if !actor.Player && actor.ID == target.ID {
						belongs = true
					}
				}
				if !belongs {
					continue
				}
				target.Space = *encounter.SpaceOf(target.ID)
			}
			option := ActionTarget{ID: target.ID, Label: target.Name, DistanceFeet: target.Space.DistanceFeet, ReachFeet: reach}
			if intent.Kind == combat.EncounterStart && target.Bandit != nil {
				m, _, err := target.Bandit.Record()
				if err != nil {
					return unavailable(err.Error())
				}
				// It picks its weapon on its turn: show its longest normal range.
				option.ReachFeet = longestRange(m)
			}
			if intent.Kind == combat.EncounterStart && target.Foe != nil {
				reach, err := target.Foe.FoeReach()
				if err != nil {
					return unavailable(err.Error())
				}
				option.ReachFeet = reach
			}
			var spatialErr error
			if intent.Kind == combat.EncounterStart {
				spatialErr = target.Space.Validate()
				if target.Beast != nil {
					spatialErr = combat.BeastFactsWith(target.Beast, &target.Space, target.Group != "" && groupFoes[target.Group] > 1)
				}
				if spatialErr == nil && target.KnockOut.Live() && !standing[target.Group] {
					spatialErr = fmt.Errorf("%s", "It is knocked out, and no standing foe here would fight beside it.")
				}
			} else {
				spatialErr = target.Space.Reaches(reach)
				if weapon, ok := attackWeapon(result.Weapon, intent.EntryID); ok && intent.Kind == srd521.MartialAttack {
					// The weapon's reach, or its range for a Ranged or thrown weapon.
					option.ReachFeet = weapon.ReachFeet()
					if weapon.Ranged() || weapon.Thrown {
						option.ReachFeet = weapon.Range.LongFeet
						if active && encounter.Underwater() {
							option.ReachFeet = weapon.Range.NormalFeet
						}
					}
					if _, spatialErr = WeaponSpace(target.Space, weapon, true); spatialErr == nil && active {
						spatialErr = encounter.Shoots(weapon, target.ID)
					}
				}
				// A creature ruled inside a Heavily Obscured area can't be seen.
				unseen := spatialErr == nil && active && encounter.Unseen(target.ID)
				// Hurl Through Hell or Banishment sent it to another plane.
				if spatialErr == nil && active && encounter.Away(target.ID) {
					spatialErr = fmt.Errorf("%s", awayReason(encounter, target.ID))
				}
				// Declared light (#145) must also let the actor see the target.
				// Legacy facts without light keep the line-of-sight ruling.
				if spatialErr == nil && target.Space.Light != "" {
					lit, _ := illuminate(target.Space, emitter)
					sight, err := lit.Sight(ReadSenses(pc.Stats))
					if err != nil {
						spatialErr = err
					} else if !sight.Seen {
						unseen = true
					}
				}
				// Tremorsense still locates a creature on the same stone.
				if spatialErr == nil && unseen {
					if target.felt(tremorsense) {
						encounter.Felt = append(encounter.Felt, target.ID)
						p.Options = append(p.Options, fmt.Sprintf("Tremorsense: you can't see %s, but you feel where it stands. Your attack has Disadvantage.", target.Name))
					} else {
						spatialErr = fmt.Errorf("You can't see this target; unseen attacks need a GM ruling.")
					}
				}
			}
			if spatialErr != nil {
				option.UnavailableReason = spatialErr.Error()
			} else {
				legal = append(legal, target)
			}
			p.Targets = append(p.Targets, option)
		}
		result.Targets = legal
		// Hunter's Lore: the defenses of a creature your own Hunter's Mark is on,
		// from its trusted stat block, for the targets you can attack.
		if intent.Kind == srd521.MartialAttack || intent.Kind == combat.EncounterUnarmed {
			if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil {
				for _, t := range legal {
					block, _ := t.statBlock()
					if lore := srd521.HuntersLoreFor(sheet, t.ID.String(), result.Clock, block); lore != nil {
						p.Options = append(p.Options, lore.Text(t.Name))
						p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/ranger/hunter/hunters-lore")
					}
				}
			}
		}
		if item, options, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && intent.Kind == srd521.MartialAttack && options.OutsideAttack() {
			switch {
			case !active && options.Speed:
				return unavailable("A Scimitar of Speed's Bonus Action attack needs your turn in an encounter.")
			case !active:
				return unavailable("The Light property's extra attack needs your turn in an encounter.")
			case !options.Speed && encounter.Budget.LightWeapon == item && !encounter.OtherOfStack(options.Throw, result.Spare):
				return unavailable("The Light property's extra attack needs a different Light weapon from the one your Attack action used.")
			}
		}
		if _, options, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && intent.Kind == srd521.MartialAttack && !active {
			for _, need := range []struct {
				asked bool
				name  string
			}{{options.Reckless, "Reckless Attack"}, {len(options.Brutal) > 0, "Brutal Strike"}, {options.Stun, "Stunning Strike"}} {
				if need.asked {
					return unavailable(need.name + " needs your turn in an encounter.")
				}
			}
		}
		if _, options, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && intent.Kind == srd521.MartialAttack && options.Cleave != "" {
			second, err := uuid.Parse(options.Cleave)
			switch {
			case !active || !encounter.Multi():
				return unavailable("Cleave needs an encounter with a second foe.")
			case err != nil || !slices.ContainsFunc(legal, func(t MartialTarget) bool { return t.ID == second }):
				return unavailable("The Cleave target must be another foe within your reach.")
			}
		}
		if _, options, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && intent.Kind == srd521.MartialAttack {
			if _, reason := superiorPreyOffer(p, pc, encounter, result.Clock, options.SuperiorPrey); reason != "" {
				return unavailable(reason)
			}
		}
		if _, options, ok := srd521.ParseWeaponEntry(intent.EntryID); ok && intent.Kind == srd521.MartialAttack && options.Horde != "" {
			second, err := uuid.Parse(options.Horde)
			switch {
			case !active || !encounter.Multi():
				return unavailable("Horde Breaker needs an encounter with a second foe.")
			case err != nil || !slices.ContainsFunc(legal, func(t MartialTarget) bool { return t.ID == second }):
				return unavailable("The Horde Breaker target must be another foe within the weapon's range.")
			case encounter.Budget.HordeBreakerUsed:
				return unavailable("Horde Breaker was already used this turn.")
			case encounter.AttackedThisTurn(second):
				return unavailable("You already attacked that creature this turn.")
			}
		}
		if len(legal) == 0 {
			// Reach does not block an encounter start; attacks need it.
			if intent.Kind == combat.EncounterStart {
				return unavailable("No legal target. Clarify unresolved scene facts.")
			}
			return unavailable("No legal target. Clarify unresolved scene facts or choose a target within reach.")
		}
	}
	if intent.Kind == combat.EncounterStart {
		if active {
			return unavailable("An encounter is already active.")
		}
		p.Options = []string{"Two-actor encounter; tied initiative: player first. Confirm to roll initiative."}
		if rules := waterRules(FightWater(slices.Concat(result.Targets, result.Allies))); rules != nil {
			p.Options = append(p.Options, rules...)
			p.SourceIDs = append(p.SourceIDs, srd521.UnderwaterSource, srd521.SwimmingSource)
		}
		groups := map[string][]string{}
		var order []string
		for _, target := range result.Targets {
			if target.Group != "" {
				if groups[target.Group] == nil {
					order = append(order, target.Group)
				}
				groups[target.Group] = append(groups[target.Group], target.Name)
			}
		}
		for _, ally := range result.Allies {
			if ally.Summon != nil && ally.Summon.Steed() {
				p.Options = append(p.Options, fmt.Sprintf("%s, your steed, fights on your side: it shares your Initiative and takes its turn right after yours, going to the nearest foe and attacking it. Mount it with the mount choices.", ally.Name))
				continue
			}
			if ally.Summon != nil && ally.Summon.Phantom() {
				what := fmt.Sprintf("Mount it with the mount choices to ride at its Speed of %d feet. The spell ends when it takes any damage, and it is gone a minute later.", srd521.PhantomSteedFeet)
				if ally.Summon.Fading {
					what = "It is fading, so nobody can mount it any more."
				}
				p.Options = append(p.Options, fmt.Sprintf("%s goes with you: it has its own initiative, and on its turn it takes the Dodge action. It doesn't attack. %s", ally.Name, what))
				continue
			}
			if ally.Summon != nil && ally.Summon.Animated() {
				p.Options = append(p.Options, fmt.Sprintf("%s fights on your side: it shares your Initiative and takes its turn right after yours. It follows your last command (a Bonus Action on your turn) or, with none, takes the Dodge action.", ally.Name))
				continue
			}
			if ally.Summon != nil && (ally.Summon.Transformed() || ally.Summon.Insect() || ally.Summon.Draconic()) {
				p.Options = append(p.Options, fmt.Sprintf("%s fights on your side: it shares your Initiative and takes its turn right after yours. It follows your last spoken order (no action, on your turn) or, with none, takes the Dodge action.", ally.Name))
				continue
			}
			if ally.Summon != nil && ally.Summon.Serves() {
				initiative := "it has its own initiative"
				if ally.Summon.SharesInitiative() {
					initiative = "it shares your Initiative and takes its turn right after yours"
				}
				p.Options = append(p.Options, fmt.Sprintf("%s serves you and fights on your side: %s. On its turn it follows your last spoken order (no action, on your turn) or, with none, takes the Dodge action.", ally.Name, initiative))
				continue
			}
			if ally.Summon != nil && ally.Summon.Familiar() {
				p.Options = append(p.Options, fmt.Sprintf("%s, your familiar, fights on your side with its own initiative: %s", ally.Name, familiarTurn(*ally.Summon)))
				continue
			}
			if ally.Summon != nil {
				spell, _ := srd521.CohortSpellByID(ally.Summon.Source)
				p.Options = append(p.Options, fmt.Sprintf("%s, the %s you made with %s, fights on your side with its own initiative: on its turn it follows your last command (a Bonus Action on your turn) or, with none, takes the Dodge action.", ally.Name, ally.Summon.Kind, spell.Label))
				continue
			}
			if ally.Horse != nil && groups[ally.Group] != nil {
				p.Options = append(p.Options, "A Riding Horse joins this group. Use the Riding Horse choices on your turn.")
				continue
			}
			if groups[ally.Group] != nil {
				against := ""
				if len(order) > 1 {
					against = " against " + groups[ally.Group][0]
				}
				p.Options = append(p.Options, fmt.Sprintf("%s fights on your side%s: on its turn it goes to the nearest foe and attacks it. A foe next to it that isn't within 5 feet of you attacks it.", ally.Name, against))
			}
		}
		for _, g := range order {
			if len(groups[g]) > 1 {
				p.Options = append(p.Options, fmt.Sprintf("%s fight together: starting the encounter with any of them brings in all, each with its own initiative; tied totals keep you first.", strings.Join(groups[g], ", ")))
			}
		}
		if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil && sheet.Speed != nil {
			p.Options = append(p.Options, fmt.Sprintf("Your walking Speed is %d feet; it is your movement each turn.", sheet.Speed.Value))
			if srd521.IsBarbarianFixture(sheet) {
				p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/fast-movement")
			}
		}
		for _, target := range result.Targets {
			if target.Bandit != nil {
				m, _, err := target.Bandit.Record()
				if err != nil {
					return unavailable(err.Error())
				}
				p.Options = append(p.Options, fmt.Sprintf("%s: Bandit AC %d; initiative %+d; speed %d feet; it picks its weapon by distance on its turn.", target.Name, m.AC, m.Initiative.Modifier, m.Speeds["walk"]))
				if note := beyondRangeNote(target.Name, target.Space, longestRange(m), "range", m.Speeds["walk"]); note != "" {
					p.Options = append(p.Options, note)
					continue
				}
				for _, action := range m.Actions {
					profile := *target.Bandit
					profile.ActionID = action.ID
					status := "Legal: "
					if err := combat.BanditAttack(&profile, &target.Space); err != nil {
						status = "Unavailable: " + err.Error() + " "
					}
					p.Options = append(p.Options, status+action.Text)
				}
			} else if target.Foe != nil {
				m, err := target.Foe.Record()
				if err != nil {
					return unavailable(err.Error())
				}
				p.Options = append(p.Options, foeStartOptions(target, m, FightWater(slices.Concat(result.Targets, result.Allies)))...)
			} else if target.Beast != nil {
				m, attacks, err := target.Beast.Record()
				if err != nil {
					return unavailable(err.Error())
				}
				p.Options = append(p.Options, fmt.Sprintf("%s: %s AC %d; initiative %+d; speed %d feet; target size %s.", target.Name, m.Name, m.AC, m.Initiative.Modifier, m.Speeds["walk"], target.Beast.TargetSize))
				if note := beyondRangeNote(target.Name, target.Space, 5, "reach", m.Speeds["walk"]); note != "" {
					p.Options = append(p.Options, note)
				} else if err := target.Space.Melee(); err != nil {
					p.Options = append(p.Options, "Unavailable at the declared facts: "+err.Error())
				}
				p.Options = append(p.Options, beastOptions(m, attacks)...)
			} else {
				p.Options = append(p.Options, target.Name+": Unarmed Strike +2, 1 Bludgeoning; speed 30 feet.")
				// It has no approach rule: out of reach, it passes its turn.
				if distance := *target.Space.DistanceFeet; distance > 5 {
					p.Options = append(p.Options, fmt.Sprintf("%s starts %d feet away, beyond its 5-foot reach. It does not move closer; on its turn it does not attack while you stay beyond 5 feet.", target.Name, distance))
				} else if err := target.Space.Melee(); err != nil {
					p.Options = append(p.Options, "Unavailable at the declared facts: "+err.Error())
				}
			}
		}
		for _, target := range result.Targets {
			if target.Bandit != nil {
				p.SourceIDs = append(p.SourceIDs, srd521.BanditID)
				break
			}
		}
		for _, target := range result.Targets {
			if target.Beast != nil {
				m, _ := target.Beast.Pinned()
				p.SourceIDs = append(p.SourceIDs, m.ID)
				break
			}
		}
		for _, target := range result.Targets {
			if target.Foe != nil {
				m, _ := target.Foe.Record()
				if !slices.Contains(p.SourceIDs, m.ID) {
					p.SourceIDs = append(p.SourceIDs, m.ID)
				}
			}
		}
		p.Costs = []ActionCost{}
		p.CostStatus = "encounter"
		if reason := initiativeRecoveryNotes(pc, intent.EntryID, p); reason != "" {
			return unavailable(reason)
		}
		if intent.EntryID == srd521.UncannyMetabolismEntry {
			if reason := prepareMetabolism(pc, p); reason != "" {
				return unavailable(reason)
			}
		}
		if result.Warning, err = warningWeapon(ctx, database, campaign.ID, pc.ID, lock); err != nil {
			return nil, err
		}
		forecastInitiative(p, pc)
		if w := result.Warning; w != nil {
			p.Options = append(p.Options, fmt.Sprintf("%s: you and your allies within %d feet have Advantage on Initiative rolls.", w.Name, srd521.WarningFeet))
			p.SourceIDs = append(p.SourceIDs, w.Item.Source())
		}
		forecastCarriedEmanation(p, pc.Stats, result.Targets, result.Clock)
		return result, nil
	}
	if !active && intent.Kind == combat.EncounterDraconicFlight {
		if p.Available {
			prepareDraconicFlight(pc, intent, result.Clock, false, p)
		}
		return result, nil
	}
	if !active && intent.Kind == combat.EncounterWildShape && !isFormAttack(intent) {
		if p.Available {
			prepareWildShape(pc, intent, nil, result, p)
		}
		return result, nil
	}
	if !active && intent.Kind == combat.EncounterEndPalm {
		if p.Available {
			if err := prepareEndPalm(ctx, database, campaign.ID, pc, intent, result, nil, lock); err != nil {
				return nil, err
			}
		}
		return result, nil
	}
	if _, _, gathers := gathersWithin(intent); gathers && !active {
		if p.Available {
			if err := prepareGathered(ctx, database, campaign, pc, intent, result, lock); err != nil {
				return nil, err
			}
		}
		return result, nil
	}
	if reason := fightOnly(intent); reason != "" && !active {
		return unavailable(reason)
	}
	if !active && intent.Kind == combat.EncounterSleight {
		return unavailable("In a fight only. Outside one, tell the storyteller what you try, and it asks for the check.")
	}
	if !active {
		switch intent.Kind {
		case combat.EncounterHelp, combat.EncounterGaze, combat.EncounterGiantBoon, combat.EncounterCloudsJaunt, combat.EncounterStonesEndurance, combat.EncounterSnare, combat.EncounterAbsorb, combat.EncounterCatchArrow, combat.EncounterStormsThunder, combat.EncounterChampionCriticalMove, srd521.ActionSurge, combat.EncounterBlinkSteps, combat.EncounterNightSpirit, combat.EncounterRage, combat.EncounterSecondWind, combat.EncounterWholeness, combat.EncounterLayOnHands, combat.EncounterChannelDivinity, combat.EncounterHolyNimbus, combat.EncounterPresence, combat.EncounterLandsAid, combat.EncounterSanctuary, combat.EncounterSanctuaryMove, combat.EncounterSuperior, combat.EncounterStandDown, combat.EncounterInnateSorcery, combat.EncounterNaturesVeil, combat.EncounterDragonWings, combat.EncounterDraconicFlight, combat.EncounterBreathWeapon, combat.EncounterWildShape, combat.EncounterSteadyAim, combat.EncounterCommandUndead, combat.EncounterCommandFamiliar, combat.EncounterOrderFamiliar, combat.EncounterFamiliarAttack, combat.EncounterEndTurn, combat.EncounterMove, combat.EncounterJump, combat.EncounterDash, combat.EncounterDodge, combat.EncounterDisengage, combat.EncounterHide, combat.EncounterEscape, combat.EncounterApproach, combat.EncounterRetreat, combat.EncounterMount, combat.EncounterDropProne, combat.EncounterExtinguish, combat.EncounterStand, combat.EncounterDecline, combat.EncounterReact, combat.EncounterDeflect, combat.EncounterUncannyDodge, combat.EncounterHellishRebuke, combat.EncounterHuntersDefense, combat.EncounterShield, combat.EncounterCounterspell, combat.EncounterCuttingWords, combat.EncounterFate, combat.EncounterFamiliarWard, srd521.CountercharmAction, combat.EncounterUnarmed, combat.EncounterDamageChoice, combat.EncounterRollChoice, combat.EncounterAlertSwap:
			return unavailable("No supported encounter is active.")
		}
		return result, nil
	}
	if encounter.GiantPaused() {
		preparePausedGiantHit(pc, intent, result, encounter)
		return result, nil
	}
	if encounter.CriticalMove != nil && encounter.CriticalMove.Withdrawal {
		if intent.Kind != combat.EncounterChampionCriticalMove {
			return unavailable("Choose or decline Champion critical movement before continuing.")
		}
		prepareChampionCriticalMove(pc, intent, encounter, p)
		return result, nil
	}
	if encounter.FatePending() {
		applyFate(pc, result, encounter, intent)
		return result, nil
	}
	if intent.Kind == combat.EncounterStonesEndurance || encounter.StonesEndurancePending() {
		applyStonesEndurance(pc, result, encounter, intent)
		return result, nil
	}
	if intent.Kind == combat.EncounterSnare || encounter.SnarePending() {
		return result, applySnare(ctx, database, campaign, pc, result, encounter, intent, lock)
	}
	if encounter.DamagedPending() {
		return applyDamaged(ctx, database, campaign, pc, result, encounter, intent, lock)
	}
	if encounter.ShieldPending() && (intent.Kind == combat.EncounterShield || !encounter.DeflectPending() && !encounter.CuttingWordsPending()) {
		return result, applyShield(ctx, database, campaign, pc, result, encounter, intent, lock)
	}
	if encounter.DeflectPending() {
		applyDeflect(pc, result, encounter, intent)
		return result, nil
	}
	if encounter.CuttingWordsPending() {
		applyCuttingWords(pc, result, encounter, intent)
		return result, nil
	}
	if encounter.FoeSpellPending() {
		return result, applyCounterspell(ctx, database, campaign, pc, result, encounter, intent, lock)
	}
	if encounter.FamiliarWardPending() {
		applyFamiliarWard(result, encounter, intent)
		return result, nil
	}
	if encounter.CharmPending() {
		applyCountercharm(result, encounter, intent)
		return result, nil
	}
	if encounter.Reaction.Pending != nil {
		if intent.Kind != combat.EncounterReact && intent.Kind != combat.EncounterDecline {
			return unavailable("Choose or decline the pending reaction before continuing.")
		}
		trigger := encounter.Reaction.Pending
		if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !trigger.Whispers && encounter.Active().ID != trigger.TargetID {
			return unavailable("This reaction trigger is unavailable.")
		}
		p.Options = []string{"Opportunity attack before the visible foe leaves your reach. Declining spends no reaction. The NPC withdrawal then resumes."}
		if trigger.Whispers {
			p.Options = []string{"Opportunity attack before the creature flees from your Dissonant Whispers. Declining spends no reaction. The creature then flees, and your turn goes on."}
		}
		p.CostStatus = "encounter"
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/combat/opportunity-attacks", "srd-5.2.1:content/combat/reactions")
		if intent.Kind == combat.EncounterDecline {
			if intent.EntryID != "" {
				return unavailable("Choose the supported reaction response.")
			}
			p.Modifier = nil
			p.Targets = []ActionTarget{}
			p.Costs = []ActionCost{}
			return result, forecastEmanation(ctx, database, result, encounter, intent)
		}
		weapon, knockOut := ReactionWeapon(intent.EntryID)
		if trigger.Form != "" {
			strike, err := FormAttack(pc.Stats, result.Clock, intent)
			if err != nil || srd521.FormAttackPrefix+strike.Action.ID != trigger.Form {
				return unavailable(fmt.Sprintf("This Opportunity Attack uses your form's own attack, %s.", trigger.Form))
			}
			p.Modifier = nil
			p.Options = append(p.Options, strike.Form.FormAttackText(strike.Action.ID))
			knockOut = strike.KnockOut
		} else if weapon != trigger.WeaponID.String() {
			return unavailable("This Opportunity Attack uses the weapon that was offered with it.")
		}
		if knockOut {
			p.Options = append(p.Options, srd521.KnockOutPreview())
		}
		copy := *encounter
		state := *encounter.Reaction
		copy.Reaction = &state
		if err := copy.SpendReaction(); err != nil {
			return unavailable(err.Error())
		}
		p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
		if p.Options, p.SourceIDs, err = withAttackConditions(encounter, p.Options, p.SourceIDs); err != nil {
			return unavailable(err.Error())
		}
		return result, forecastEmanation(ctx, database, result, encounter, intent)
	}
	if intent.Kind == combat.EncounterReact || intent.Kind == combat.EncounterDecline || intent.Kind == combat.EncounterDeflect || intent.Kind == combat.EncounterUncannyDodge || intent.Kind == combat.EncounterHellishRebuke || intent.Kind == combat.EncounterHuntersDefense || intent.Kind == combat.EncounterShield || intent.Kind == combat.EncounterCounterspell || intent.Kind == combat.EncounterAbsorb || intent.Kind == combat.EncounterCuttingWords || intent.Kind == combat.EncounterFate || intent.Kind == combat.EncounterFamiliarWard || intent.Kind == srd521.CountercharmAction || intent.Kind == combat.EncounterStormsThunder {
		return unavailable("No eligible reaction is pending.")
	}
	if encounter.Active().ID != pc.ID {
		return unavailable("Wait for the active actor's turn.")
	}
	// Do not pretend arbitrary checks are encounter actions in this slice.
	switch intent.Kind {
	case srd521.ActionSurge:
	case srd521.EquipmentEquip, srd521.EquipmentRemove:
		if result.Worn != nil && result.Worn.Item.Family == srd521.IounStoneID {
			if !p.Available {
				return result, nil
			}
			stoneCost(result, encounter)
			break
		}
		if result.Hands == nil {
			return unavailable("Armor, Shields and worn magic items are changed outside encounters. Weapons and Spellcasting Foci can be held or put away on your turn.")
		}
		if !p.Available {
			return result, nil
		}
		handCost(result, encounter)
	case combat.EncounterChampionCriticalMove:
		prepareChampionCriticalMove(pc, intent, encounter, p)
		if !p.Available {
			return result, nil
		}
	case combat.EncounterRage:
		if prepareRage(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterSecondWind:
		if prepareSecondWind(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterWholeness:
		if prepareWholeness(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterLayOnHands:
		if prepareLayOnHands(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterChannelDivinity:
		if err := prepareChannel(ctx, database, campaign, pc, intent, encounter, result, lock); err != nil {
			return nil, err
		}
		if !p.Available {
			return result, nil
		}
	case combat.EncounterHolyNimbus:
		if prepareHolyNimbus(pc, intent, encounter, result.Clock, p); !p.Available {
			return result, nil
		}
	case combat.EncounterPresence:
		if prepareIntimidatingPresence(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterSleight:
		if err := prepareSleight(ctx, database, campaign.ID, pc, intent, encounter, result); err != nil || !p.Available {
			return result, err
		}
	case combat.EncounterHelp:
		if prepareHelp(p, intent, encounter, pc); !p.Available {
			return result, nil
		}
	case combat.EncounterGaze:
		if prepareGazeLink(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterLandsAid:
		if prepareLandsAid(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterSanctuary, combat.EncounterSanctuaryMove:
		if prepareSanctuary(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterSuperior:
		if prepareSuperior(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterEndPalm:
		if err := prepareEndPalm(ctx, database, campaign.ID, pc, intent, result, encounter, lock); err != nil {
			return nil, err
		}
		if !p.Available {
			return result, nil
		}
	case combat.EncounterStandDown:
		if prepareStandDown(intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterInnateSorcery:
		if prepareInnateSorcery(pc, intent, encounter, result.Clock, p); !p.Available {
			return result, nil
		}
	case combat.EncounterNaturesVeil:
		if prepareNaturesVeil(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterSteadyAim:
		if prepareSteadyAim(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterCommandUndead:
		if prepareSummonCommand(p, intent, encounter, pc); !p.Available {
			return result, nil
		}
	case combat.EncounterCommandFamiliar:
		if prepareFamiliarCommand(p, intent, encounter, pc); !p.Available {
			return result, nil
		}
	case combat.EncounterOrderFamiliar:
		if prepareFamiliarOrder(p, intent, encounter, pc); !p.Available {
			return result, nil
		}
	case combat.EncounterFamiliarAttack:
		if prepareFamiliarStrike(p, intent, encounter, pc); !p.Available {
			return result, nil
		}
	case combat.EncounterDragonWings:
		if prepareDragonWings(pc, intent, encounter, result.Clock, p); !p.Available {
			return result, nil
		}
	case combat.EncounterDraconicFlight:
		if prepareDraconicFlight(pc, intent, result.Clock, true, p); !p.Available {
			return result, nil
		}
	case combat.EncounterBreathWeapon:
		if err := prepareBreathWeapon(ctx, database, campaign, pc, intent, encounter, result, lock); err != nil || !p.Available {
			return result, err
		}
	case combat.EncounterBlinkSteps:
		if prepareBlinkSteps(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterCloudsJaunt:
		if prepareCloudsJaunt(pc, intent, encounter, result.Clock, p); !p.Available {
			return result, nil
		}
	case combat.EncounterGiantBoon:
		if prepareGiantBoon(pc, intent, result, encounter); !p.Available {
			return result, nil
		}
	case combat.EncounterNightSpirit:
		if err := prepareNightSpirit(ctx, database, pc, intent, encounter, result.Clock, p); err != nil || !p.Available {
			return result, err
		}
	case combat.EncounterWildShape:
		if prepareWildShape(pc, intent, encounter, result, p); !p.Available {
			return result, nil
		}
	case srd521.MartialAttack:
		weapon, _ := attackWeapon(result.Weapon, intent.EntryID)
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return unavailable(err.Error())
		}
		if result.MartialArts {
			weapon = srd521.MonkAttack(sheet, weapon)
		}
		// A Loading weapon fires one shot per action, whatever Extra Attack gives.
		_, o, _ := srd521.ParseWeaponEntry(intent.EntryID)
		if active && !o.OutsideAttack() {
			if reason := srd521.LoadingShotReason(weapon, encounter.Budget.LoadingFired, encounter.Budget.Attacks); reason != "" {
				return unavailable(reason)
			}
		}
		// The encounter's own account replaces the preview's Heavy and armor
		// notes.
		p.Options = slices.DeleteFunc(p.Options, func(o string) bool {
			return strings.HasPrefix(o, "Disadvantage: Heavy") || strings.HasPrefix(o, "Disadvantage: no training")
		})
		// With several foes the notes describe the focus while it is a legal
		// target, otherwise the first legal one.
		view := encounter
		if encounter.Multi() && len(result.Targets) > 0 && !slices.ContainsFunc(result.Targets, func(t MartialTarget) bool { return t.ID == encounter.FocusFoe().ID }) {
			if view, err = encounter.Focused(result.Targets[0].ID); err != nil {
				return unavailable(err.Error())
			}
		}
		facts, sources, err := view.PlayerWeaponAttack(weapon, srd521.HeavyDisadvantage(sheet, weapon))
		if err != nil {
			return unavailable(err.Error())
		}
		facts.PactWeapon, facts.SpellAbility = result.PactWeapon, result.attackSpell(sheet, intent.EntryID)
		sources = append(sources, sheet.HinderWeaponAttack(&facts, weapon)...)
		if o.Stun {
			if reason := stunTargets(p, result); reason != "" {
				return unavailable(reason)
			}
		}
		if view.Multi() {
			p.Options = append(p.Options, "Attack roll notes below are for "+view.FocusFoe().Name+".")
		}
		if reason := weaponStrikes(p, sheet, view, weapon, o, &facts, &sources); reason != "" {
			return unavailable(reason)
		}
		p.Options, p.SourceIDs = attackFactsNote(facts, sources, p.Options, p.SourceIDs)
	case combat.EncounterDamageChoice:
		if prepareDamageChoice(pc, intent, encounter, p); !p.Available {
			return result, nil
		}
	case combat.EncounterRollChoice:
		if w := encounter.RollWindowOpen(); w != nil && w.Action == combat.RollSpellDamage {
			if err := prepareEmpoweredDecision(ctx, database, campaign, pc, result, w, encounter, intent, lock); err != nil || !p.Available {
				return result, err
			}
		} else if w != nil && w.Action == combat.RollSpellAttack {
			if err := prepareSeekingDecision(ctx, database, campaign, pc, result, w, encounter, intent, lock); err != nil || !p.Available {
				return result, err
			}
		} else if prepareRollChoice(pc, intent, encounter, result.Clock, p); !p.Available {
			return result, nil
		}
	case combat.EncounterUnarmed:
		if err := applyUnarmed(ctx, database, campaign, pc, result, encounter, intent, lock); err != nil {
			return nil, err
		}
		if !p.Available {
			return result, nil
		}
		if choice, ok := srd521.ParseUnarmedEntry(intent.EntryID); ok && choice.Option == srd521.UnarmedDamage {
			if _, reason := superiorPreyOffer(p, pc, encounter, result.Clock, choice.SuperiorPrey); reason != "" {
				return unavailable(reason)
			} else if choice.SuperiorPrey != "" {
				p.SourceIDs = append(p.SourceIDs, srd521.SuperiorHuntersPreySource)
			}
		}
	case combat.EncounterEscape:
		if intent.EntryID != "" || intent.SlotLevel != 0 || (intent.Skill != "athletics" && intent.Skill != "acrobatics" && intent.Skill != srd521.FreeEscapeSkill) || (intent.Ability != "" && (intent.Ability != "strength" || intent.Skill != "acrobatics")) {
			return unavailable("Choose Athletics or Acrobatics to escape the grapple.")
		}
		raging := encounter.RageOf(pc.ID) != nil
		if intent.Ability != "" {
			sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
			check := srd521.Check{Kind: srd521.AbilityCheck, Ability: "strength", Skill: "acrobatics", Raging: raging}
			if err != nil || !srd521.PrimalKnowledgeApplies(sheet, check) {
				return unavailable("Primal Knowledge needs a raging Barbarian of level 3.")
			}
			modifier, _, err := srd521.CheckModifier(sheet, check)
			if err != nil {
				return unavailable(err.Error())
			}
			p.Modifier = &modifier
		}
		turn := *encounter
		turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
		for i := range turn.Actors {
			turn.Actors[i].Conditions = turn.Actors[i].Conditions.Clone()
		}
		if intent.Skill == srd521.FreeEscapeSkill {
			// Freedom of Movement: 5 feet of movement, no check and no action.
			if _, err := turn.SpendFreeEscape(pc.ID); err != nil {
				return unavailable(err.Error())
			}
			p.Modifier = nil
			p.Targets = []ActionTarget{}
			p.Costs = []ActionCost{{ResourceID: "movement-feet", Amount: 5}}
			p.Options = []string{"Freedom of Movement: spend 5 feet of movement to escape a nonmagical restraint automatically. No check is rolled and no action is spent."}
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/spells/freedom-of-movement")
			break
		}
		if err := turn.Spend(pc.ID, combat.EncounterEscape); err != nil {
			return unavailable(err.Error())
		}
		held := encounter.Escapable()
		if held != nil && srd521.EscapableSpellSource(held.Source) && intent.Skill != "athletics" {
			return unavailable("Webs, grasping plants, rubble and ice are escaped with a Strength (Athletics) check.")
		}
		p.Targets = []ActionTarget{}
		p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
		p.Options = []string{"Escape: the server rolls this check against the grappler's escape DC. On a success the grapple ends; either way the action is spent."}
		if held != nil && srd521.HeldGear(*held) != "" {
			hold, _ := srd521.GearHoldFrom(held.Source)
			way, ok := srd521.EscapeWith(*held, intent.Skill)
			if !ok {
				return unavailable(fmt.Sprintf("Getting out of the %s takes a %s check.", hold.Name, hold.Escapes[0].Check()))
			}
			p.Options = []string{fmt.Sprintf("Escape: a %s check gets you out of the %s. Either way the action is spent, and a failed check deals you %d Piercing damage.", way.Check(), hold.Name, hold.Harm)}
		}
		if held != nil && held.Source == srd521.RubbleSource {
			p.Options = []string{fmt.Sprintf("Escape: a DC %d Strength (Athletics) check digs you out of the rubble. Either way the action is spent.", srd521.RubbleDC)}
		}
		if held != nil && held.Source == srd521.IceSource {
			p.Options = []string{"Escape: a Strength (Athletics) check against the caster's spell save DC breaks you out of the ice. Either way the action is spent."}
		}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/grappled")
		if intent.Ability == "strength" {
			p.Options = append(p.Options, "Primal Knowledge: this Acrobatics check uses Strength in place of Dexterity and keeps your Acrobatics proficiency.")
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/primal-knowledge")
		}
		if (intent.Skill == "athletics" || intent.Ability == "strength") && raging {
			p.Options = append(p.Options, "Rage: Advantage on this Strength check.")
			p.SourceIDs = append(p.SourceIDs, rageSource)
		}

	case srd521.EndConcentration, srd521.SpellCast, srd521.ConsumableUse, srd521.ItemUse:
	case combat.EncounterMount:
		if intent != (ActionIntent{ActorID: pc.ID, Kind: combat.EncounterMount, EntryID: intent.EntryID}) {
			return unavailable("Choose only a mounted action.")
		}
		if MountChoice(intent.EntryID) == "" {
			return unavailable("Choose a supported mounted action.")
		}
		size := srd521.CurrentSize(pc.Stats, result.Clock)
		if size == "" || encounter.Active().Size != "" && encounter.Active().Size != size {
			return unavailable("A current rider size is required.")
		}
		encounter.Active().Size = size
		p.Options = []string{mountText(encounter, intent.EntryID)}
		p.Costs = []ActionCost{}
		if intent.EntryID == "move" {
			p.Costs = []ActionCost{{ResourceID: "horse-movement-feet", Amount: 5}}
		} else if intent.EntryID == "dash" || intent.EntryID == "dodge" || intent.EntryID == "disengage" {
			p.Costs = []ActionCost{{ResourceID: "horse-action", Amount: 1}}
		} else {
			cost, err := encounter.MountCost()
			if err != nil {
				return unavailable(err.Error())
			}
			p.Costs = []ActionCost{{ResourceID: "movement-feet", Amount: cost}}
			p.Options = append(p.Options, fmt.Sprintf("Spend %d feet of your movement.", cost))
		}
		p.SourceIDs = append(p.SourceIDs, srd521.RidingHorseID, "srd-5.2.1:content/mounts-and-other-animals/horse-riding")
	case combat.EncounterMove, combat.EncounterJump, combat.EncounterDash, combat.EncounterDodge, combat.EncounterDisengage, combat.EncounterHide, combat.EncounterEndTurn, combat.EncounterApproach, combat.EncounterRetreat, combat.EncounterDropProne, combat.EncounterExtinguish, combat.EncounterStand, combat.EncounterDecline:
		if (intent.Kind == combat.EncounterMove || intent.Kind == combat.EncounterJump || intent.Kind == combat.EncounterStand || intent.Kind == combat.EncounterDropProne) && (intent.Quantity != 0 || intent.Coins != nil || intent.Craft != nil || intent.Load != nil) {
			return unavailable("Movement uses the encounter's saved facts.")
		}
		crawl := intent.Kind == combat.EncounterMove && intent.EntryID == "crawl"
		if crawl && !encounter.Active().IsProne() {
			return unavailable("Crawling requires being Prone.")
		}
		restoring := intent.Kind == combat.EncounterEndTurn && intent.EntryID != ""
		cunning := intent.EntryID == combat.CunningActionEntry && (intent.Kind == combat.EncounterDash || intent.Kind == combat.EncounterDisengage || intent.Kind == combat.EncounterHide)
		wind := intent.Kind == combat.EncounterDash && (intent.EntryID == srd521.StepOfTheWindEntry || intent.EntryID == srd521.StepOfTheWindFocusEntry)
		retreat := intent.Kind == combat.EncounterDash && intent.EntryID == srd521.ExpeditiousRetreatEntry
		rush := intent.Kind == combat.EncounterDash && intent.EntryID == srd521.AdrenalineRushEntry
		patient := intent.Kind == combat.EncounterDisengage && (intent.EntryID == srd521.PatientDefenseEntry || intent.EntryID == srd521.PatientDefenseFocusEntry)
		spirits := intent.Kind == combat.EncounterDisengage && intent.EntryID == srd521.ConjureWoodlandBeingsSpell
		if intent.EntryID != "" && !crawl && !restoring && !cunning && !wind && !retreat && !rush && !patient && !spirits && intent.Kind != combat.EncounterJump || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
			return unavailable("Choose a supported encounter action.")
		}
		if retreat && !encounter.Expeditious(encounter.Active().ID) {
			return unavailable("Expeditious Retreat's Bonus Action Dash needs the spell, with your Concentration on it.")
		}
		var orc *srd521.CharacterSheet
		if rush {
			var envelope struct {
				Build *srd521.Build `json:"srd521"`
			}
			if orc, err = srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil || json.Unmarshal(pc.Stats, &envelope) != nil {
				return unavailable("Adrenaline Rush needs an Orc.")
			}
			if reason := srd521.AdrenalineRushReason(envelope.Build, orc, result.Clock); reason != "" {
				return unavailable(reason)
			}
		}
		if spirits && !woodlandActive(pc.Stats, result.Clock) {
			return unavailable("Conjure Woodland Beings' Bonus Action Disengage needs your own live spell.")
		}
		if cunning || wind || patient {
			sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
			switch {
			case patient && (err != nil || !srd521.HasFeature(sheet, srd521.FeatureMonksFocus)):
				return unavailable("Patient Defense needs a Monk of level 2 or more.")
			case intent.EntryID == srd521.PatientDefenseFocusEntry && srd521.FocusLeft(sheet) < 1:
				return unavailable("Patient Defense's Disengage and Dodge needs 1 Focus Point; none is left.")
			case cunning && (err != nil || !srd521.HasFeature(sheet, srd521.FeatureCunningAction) && !NimbleEscape(pc.Stats, result.Clock, intent)):
				return unavailable("Cunning Action needs a Rogue of level 2 or more.")
			case wind && (err != nil || !srd521.HasFeature(sheet, srd521.FeatureMonksFocus)):
				return unavailable("Step of the Wind needs a Monk of level 2 or more.")
			case intent.EntryID == srd521.StepOfTheWindFocusEntry && srd521.FocusLeft(sheet) < 1:
				return unavailable("Step of the Wind's Disengage and Dash needs 1 Focus Point; none is left.")
			}
		}
		stealth := p.Modifier
		p.Modifier = nil
		p.Targets = []ActionTarget{}
		p.Costs = []ActionCost{}
		p.Options = []string{"End turn resolves the NPC turn through saved dice mechanics."}
		if restoring {
			// The entry names the one condition Self-Restoration removes from
			// the Monk as the turn ends. Declining to name one ends the turn alone.
			sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
			if err != nil {
				return unavailable("Action previews are unavailable for this character build.")
			}
			if _, err := srd521.ResolveSelfRestoration(sheet, encounter.Active().Conditions, intent.EntryID); err != nil {
				return unavailable("Self-Restoration needs a Monk of level 10 who has that condition.")
			}
			p.Options = append(p.Options, fmt.Sprintf("Self-Restoration: as your turn ends, you remove the %s condition from yourself. It removes no other condition and affects no other creature.", intent.EntryID))
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/self-restoration", "srd-5.2.1:content/rules-glossary/"+intent.EntryID)
		}
		if intent.Kind == combat.EncounterJump {
			if err := prepareJump(result, encounter, pc, intent); err != nil {
				return unavailable(err.Error())
			}
		}
		if intent.Kind == combat.EncounterMove || intent.Kind == combat.EncounterApproach || intent.Kind == combat.EncounterRetreat {
			ruled, matching, err := ApplyMovementRuling(pc, encounter, intent, result.Clock)
			if err != nil {
				p.Encounter = nil
				return unavailable(err.Error())
			}
			if ruled != nil && (ruled.Ice != "" || ruled.acrobatic()) {
				valid, err := verifyMovementRulingSource(ctx, database, campaign.ID, ruled)
				if err != nil {
					return nil, err
				}
				if !valid {
					if ruled.acrobatic() {
						return unavailable("Acrobatic Movement needs a confirmed GM ruling for this crossing.")
					}
					return unavailable("The ice transition needs an actual confirmed GM ruling.")
				}
			}
			result.MovementRuling = ruled
			p.Costs = []ActionCost{{ResourceID: "movement-feet", Amount: encounter.MoveCost()}}
			p.Options = []string{fmt.Sprintf("Spend %d feet of movement without changing distance.", encounter.MoveCost())}
			if intent.Kind != combat.EncounterMove {
				p.Options = []string{"Change the declared exact distance by 5 feet on a clear path."}
			}
			// A climb, a swim or a step on ice keeps to its own ruling.
			if intent.Kind == combat.EncounterApproach && (ruled == nil || ruled.Mode == "walk" && ruled.Ice == "") {
				if _, err := applyCreatureBetween(ctx, database, campaign.ID, pc, encounter, result.Clock); err != nil {
					return nil, err
				}
				encounter.AimPast()
				if result.Passage, err = encounter.Passage(); err != nil {
					return unavailable(err.Error())
				}
				if pass := result.Passage; pass != nil {
					cost, err := encounter.PassageCost()
					if err != nil {
						return unavailable(err.Error())
					}
					p.Costs = []ActionCost{{ResourceID: "movement-feet", Amount: cost}}
					p.Options = []string{fmt.Sprintf("Halfling Nimbleness: move %d feet toward %s, through %s's space, and end on the ground beyond. It costs %d feet of movement.", pass.Feet, pass.Foe, pass.Creature, cost)}
					if pass.Rough > 0 {
						p.Options = append(p.Options, fmt.Sprintf("%s's space is Difficult Terrain: those %d feet cost double.", pass.Creature, pass.Rough))
					}
					p.SourceIDs = append(p.SourceIDs, srd521.HalflingSource)
				}
			}
			if ruled != nil && ruled.Mode != "walk" {
				if ruled.acrobatic() {
					surface := map[string]string{"acrobatic-wall": "vertical surface", "acrobatic-liquid": "liquid"}[ruled.Mode]
					p.Options = []string{fmt.Sprintf("GM-ruled Acrobatic Movement: cross 10 feet of %s on your turn and end on safe ground; it costs %d feet of movement.", surface, encounter.MoveCost())}
					p.SourceIDs = append(p.SourceIDs, srd521.AcrobaticMovementSource)
				} else {
					p.Options = []string{fmt.Sprintf("GM-ruled %s: 5 feet costs %d movement; matching Speed: %t.", ruled.Mode, encounter.MoveCost(), matching)}
					p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/"+map[string]string{"climb": "climbing", "swim": "swimming"}[ruled.Mode])
				}
			}
			if intent.Kind != combat.EncounterMove {
				aimedMove(encounter, p)
			}
			if note := swimNote(encounter); note != "" {
				p.Options = append(p.Options, note)
				p.SourceIDs = append(p.SourceIDs, srd521.SwimmingSource)
			}
			if ruled != nil && ruled.Ice != "" {
				p.Options = append(p.Options, "GM-ruled ice transition: "+ruled.Ice+". A DC 10 Dexterity saving throw against Prone is required on first entry per turn or own turn start on ice.")
				if encounter.IceEntryDue(ruled.Ice) {
					p.Options = append(p.Options, "This first entry requires the save now.")
				} else {
					p.Options = append(p.Options, "No additional ice save this step.")
				}
				p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/gameplay-toolbox/slippery-ice")
			}
			if encounter.Thickets(pc.ID) {
				label, source := "Overgrown plants", srd521.PlantGrowthSpell
				if !slices.Contains(encounter.Overgrown, pc.ID) {
					label, source = "A wall of thorns", srd521.WallOfThornsSpell
				}
				p.Options = append(p.Options, fmt.Sprintf("%s: this %d-foot step costs %d feet of movement in total.", label, ruled.StepFeet(), encounter.MoveCost()))
				p.SourceIDs = append(p.SourceIDs, srd521.SourceID(source))
			} else if encounter.Difficult(pc.ID) {
				p.Options = append(p.Options, fmt.Sprintf("Difficult Terrain: this %d-foot step costs %d feet of movement in total.", ruled.StepFeet(), encounter.MoveCost()))
				p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/difficult-terrain")
			}
			if foe := encounter.Provoker(); intent.Kind == combat.EncounterRetreat && foe != nil {
				p.Options = append(p.Options, fmt.Sprintf("This step leaves %s's reach and provokes an Opportunity Attack: before you move, it spends its Reaction on one melee attack against you%s. Disengage first to avoid it.", foe.Name, encounter.QuickNote()))
				p.SourceIDs = append(p.SourceIDs, combat.OpportunitySource)
			}
			if encounter.Active().IsProne() {
				p.Options = append(p.Options, fmt.Sprintf("Prone: you crawl, so these 5 feet cost %d feet of movement.", encounter.MoveCost()))
				p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/prone", "srd-5.2.1:content/rules-glossary/crawling")
			}
			if ride := rideText(encounter); ride != "" {
				p.Costs[0].ResourceID = "horse-movement-feet"
				p.Options = append(p.Options, ride)
				p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/mounts-and-other-animals/horse-riding")
			}
		}
		if intent.Kind == combat.EncounterDash {
			p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
			p.Options = []string{fmt.Sprintf("Dash adds %d feet of movement this turn.", encounter.BaseSpeed())}
		}
		if intent.Kind == combat.EncounterDisengage {
			p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
			p.Options = []string{"Disengage: your movement provokes no Opportunity Attacks for the rest of this turn."}
			p.SourceIDs = append(p.SourceIDs, combat.DisengageSource)
		}
		if intent.Kind == combat.EncounterDodge {
			p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
			p.Options = []string{"Dodge: until the start of your next turn, attack rolls against you from an attacker you can see have Disadvantage. You lose the benefit while you are Incapacitated or your Speed is 0."}
			p.SourceIDs = append(p.SourceIDs, combat.DodgeSource)
		}
		if intent.Kind == combat.EncounterHide {
			halfling, err := applyCreatureBetween(ctx, database, campaign.ID, pc, encounter, result.Clock)
			if err != nil {
				return nil, err
			}
			if reason := encounter.HideReason(); reason != "" {
				if halfling && !encounter.Ruled() && encounter.Multi() {
					reason += " Naturally Stealthy also lets you Hide behind a larger creature: ask the GM to rule that one stands between you and your foes."
				}
				return unavailable(reason)
			}
			p.Modifier = stealth
			p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
			p.Options = []string{fmt.Sprintf("Hide: a DC %d Dexterity (Stealth) check. On a %d or higher you have the Invisible condition, and your total is the DC to find you; a lower total fails and changes nothing. It ends if you make a sound louder than a whisper, an enemy finds you, you make an attack roll or you cast a spell with a Verbal component.", srd521.HideDC, srd521.HideDC)}
			p.SourceIDs = append(p.SourceIDs, srd521.HideSource)
			if behind, _ := encounter.HiddenBehind(); behind != "" {
				p.Options = append(p.Options, fmt.Sprintf("Naturally Stealthy: %s stands between you and your foes, so you can Hide behind it.", behind))
				p.SourceIDs = append(p.SourceIDs, srd521.HalflingSource)
			}
		}
		if wind {
			p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
			p.Options = []string{fmt.Sprintf("Step of the Wind: Dash with your Bonus Action; %d feet are added to this turn's movement.", encounter.BaseSpeed())}
			if encounter.StepFree() {
				// Fleet Step: the Bonus Action just spent covers this Step.
				p.Costs = []ActionCost{{ResourceID: srd521.FeatureFleetStep, Amount: 1}}
				p.Options = []string{fmt.Sprintf("Fleet Step: Step of the Wind right after a Bonus Action, with no Bonus Action of its own; %d feet are added to this turn's movement.", encounter.BaseSpeed())}
				p.SourceIDs = append(p.SourceIDs, srd521.FleetStepSource)
			}
			if intent.EntryID == srd521.StepOfTheWindFocusEntry {
				// From Monk level 10 a willing ally of Large or smaller size
				// within 5 feet may ride along; each living ally is offered
				// with its own availability.
				if monk, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil && srd521.StepPassengerReason(monk) == "" {
					for _, a := range encounter.Actors {
						if a.Ally && a.HP > 0 {
							option := ActionTarget{ID: a.ID, Label: a.Name, UnavailableReason: encounter.PassengerReason(a.ID)}
							if d := encounter.DistanceTo(a.ID); d >= 0 {
								option.DistanceFeet = &d
							}
							p.Targets = append(p.Targets, option)
						}
					}
				}
				p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureMonksFocus, Amount: 1})
				p.Options = []string{fmt.Sprintf("Step of the Wind (1 Focus Point): Disengage and Dash with your Bonus Action. %d feet are added to this turn's movement, and your movement provokes no Opportunity Attacks for the rest of this turn. Your jump distance doubles for this turn.", encounter.BaseSpeed())}
				if encounter.StepFree() {
					p.Options = append(p.Options, "Fleet Step: this Step takes no Bonus Action of its own; the Focus Point is still spent.")
				}
				p.SourceIDs = append(p.SourceIDs, combat.DisengageSource)
			}
			p.SourceIDs = append(p.SourceIDs, srd521.StepOfTheWindSource)
		}
		if patient {
			p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
			p.Options = []string{"Patient Defense: Disengage with your Bonus Action. Your movement provokes no Opportunity Attacks for the rest of this turn."}
			p.SourceIDs = append(p.SourceIDs, combat.DisengageSource)
			if intent.EntryID == srd521.PatientDefenseFocusEntry {
				p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureMonksFocus, Amount: 1})
				p.Options = []string{"Patient Defense (1 Focus Point): Disengage and Dodge with your Bonus Action. Your movement provokes no Opportunity Attacks for the rest of this turn, and until the start of your next turn attack rolls against you from an attacker you can see have Disadvantage."}
				p.SourceIDs = append(p.SourceIDs, combat.DodgeSource)
				if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil && srd521.PatientDefenseGivesTempHP(sheet) {
					p.Options = append(p.Options, fmt.Sprintf("Heightened Focus: roll 2d%d and gain that many Temporary Hit Points. They do not add to Temporary Hit Points you already have; you choose which to keep. This is not healing.", srd521.MartialArtsDie(sheet.MonkLevel)))
					p.SourceIDs = append(p.SourceIDs, srd521.PatientDefenseTempHPSources()...)
				}
			}
			p.SourceIDs = append(p.SourceIDs, srd521.PatientDefenseSource)
		}
		if retreat {
			p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
			p.Options = []string{fmt.Sprintf("Expeditious Retreat: Dash with your Bonus Action; %d feet are added to this turn's movement.", encounter.BaseSpeed())}
			p.SourceIDs = append(p.SourceIDs, srd521.ExpeditiousRetreatSource)
		}
		if rush {
			left := srd521.SpeciesUsesLeft(orc, srd521.TraitAdrenalineRush)
			p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.TraitAdrenalineRush, Amount: 1}}
			p.Options = []string{fmt.Sprintf("Adrenaline Rush: Dash with your Bonus Action and gain %d Temporary Hit Points; %d feet are added to this turn's movement. If you already have Temporary Hit Points, they don't add together: you choose which to keep. %d of %d uses remain after it, until a Short or Long Rest.", orc.Proficiency.Value, encounter.BaseSpeed(), left-1, left)}
			p.SourceIDs = append(p.SourceIDs, srd521.OrcSource)
		}
		if spirits {
			p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
			p.Options = []string{"Conjure Woodland Beings: Disengage with your Bonus Action. Your movement provokes no Opportunity Attacks for the rest of this turn."}
			p.SourceIDs = append(p.SourceIDs, combat.DisengageSource, srd521.SourceID(srd521.ConjureWoodlandBeingsSpell))
		}
		if cunning {
			p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
			p.Options = append(p.Options, CunningName(pc.Stats, result.Clock, intent)+": you take this action with your Bonus Action instead of your action.")
			p.SourceIDs = append(p.SourceIDs, srd521.CunningActionSource)
		}
		if intent.Kind == combat.EncounterExtinguish {
			if intent.Quantity != 0 || intent.Coins != nil || intent.Craft != nil || intent.Load != nil {
				return unavailable("Extinguishing uses the current ruled hazard and ground.")
			}
			burn, err := ReadBurningHazard(pc.Stats)
			if err != nil || burn == nil {
				return unavailable("No declared Burning hazard to extinguish.")
			}
			ground := BurningGroundRevision(encounter)
			if ground == "" || burn.GroundRevision != ground {
				return unavailable("The GM must confirm safe ground to roll on this turn before extinguishing.")
			}
			p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
			p.Options = []string{"Spend one action to drop Prone and roll, extinguishing your declared Burning hazard. Independent fire effects remain."}
			p.SourceIDs = append(p.SourceIDs, srd521.BurningHazardSource)
		}
		if intent.Kind == combat.EncounterDropProne {
			p.Options = []string{"Drop Prone without spending an action or movement."}
			p.SourceIDs = append(p.SourceIDs, srd521.DropProneSource)
			flight, err := ReadFlight(ctx, database, campaign.ID, pc.ID, pc.Stats)
			if err != nil {
				return unavailable(err.Error())
			}
			if flight != nil && !flight.Hover {
				fall := "You are flying and can't hover. " + srd521.UnknownFlightReason
				if flight.Known() {
					fall = fmt.Sprintf("You are flying and can't hover: dropping Prone starts a %d-foot fall.", *flight.HeightFeet)
				}
				p.Options = append(p.Options, fall)
				p.SourceIDs = append(p.SourceIDs, FlyingSource)
			}
		}
		if intent.Kind == combat.EncounterStand {
			p.Costs = []ActionCost{{ResourceID: "movement-feet", Amount: encounter.StandCost()}}
			p.Options = []string{"Stand up from Prone for half your speed in movement."}
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
		}
	default:
		return unavailable("Use a supported encounter action or end your turn.")
	}
	if intent.Kind == combat.EncounterEndTurn && encounter.Bandit != nil {
		// Preview the Bandit's turn on a copy: it may walk, then picks its weapon.
		turn := npcTurn(encounter)
		closed, bandit, err := turn.BanditTurn()
		if err != nil {
			return unavailable(err.Error())
		}
		distance := *turn.Space.DistanceFeet
		if ally := turn.AllyShot(); bandit == nil && ally != nil {
			p.Options = []string{fmt.Sprintf("End turn: the Bandit has no attack on you and shoots at %s.", ally.Name)}
		} else if bandit == nil {
			p.Options = []string{fmt.Sprintf("End turn: the Bandit moves %d feet toward %s and, at %d feet, has no legal attack; it does not attack.", closed, pc.Name, distance)}
		} else {
			_, a, err := bandit.Record()
			if err != nil {
				return unavailable(err.Error())
			}
			p.Options = []string{"End turn resolves one Bandit " + a.Text}
			if closed > 0 {
				p.Options = append([]string{fmt.Sprintf("The Bandit first moves %d feet toward %s, ending %d feet away.", closed, pc.Name, distance)}, p.Options...)
			}
		}
	}
	if intent.Kind == combat.EncounterEndTurn && encounter.Foe != nil {
		options, err := foeTurnPreview(pc, encounter)
		if err != nil {
			return unavailable(err.Error())
		}
		p.Options = options
	}
	if intent.Kind == combat.EncounterEndTurn && encounter.Beast != nil {
		m, attacks, err := encounter.Beast.Record()
		if err != nil {
			return unavailable(err.Error())
		}
		// Preview the Beast's turn on a copy: out of reach, it approaches first.
		turn := npcTurn(encounter)
		closed, reach, err := turn.Approach(5)
		if err != nil {
			return unavailable(err.Error())
		}
		p.SourceIDs = append(p.SourceIDs, m.ID)
		if !reach {
			p.Options = []string{fmt.Sprintf("End turn: the %s moves %d feet toward %s and is still %d feet away, out of reach; it does not attack.", m.Name, closed, pc.Name, *turn.Space.DistanceFeet)}
		} else if err := turn.Space.Melee(); err != nil {
			p.Options = []string{fmt.Sprintf("End turn: the %s does not attack %s. %s", m.Name, pc.Name, err)}
		} else {
			advantage, err := turn.BeastAdvantage()
			if err != nil {
				return unavailable(err.Error())
			}
			p.Options = append([]string{fmt.Sprintf("End turn resolves the %s's action against %s, in order:", m.Name, pc.Name)}, beastOptions(m, attacks)...)
			if closed > 0 {
				p.Options = append([]string{fmt.Sprintf("The %s first moves %d feet toward %s, ending within 5 feet.", m.Name, closed, pc.Name)}, p.Options...)
			}
			if len(advantage) > 0 {
				p.Options = append(p.Options, "Advantage on each attack: "+strings.Join(advantage, "; ")+".")
			}
		}
	}
	if intent.Kind == combat.EncounterEndTurn {
		if err := encounter.Space.Validate(); err != nil {
			return unavailable(err.Error())
		}
		if encounter.Bandit == nil && encounter.Beast == nil && encounter.Foe == nil {
			// The ordinary fixture NPC does not move: without a legal melee
			// attack, it passes its turn.
			turn := npcTurn(encounter)
			if err := turn.Space.Melee(); err != nil {
				p.Options = []string{fmt.Sprintf("End turn: %s does not attack %s. %s", turn.Active().Name, pc.Name, err)}
			}
		}
	}
	if intent.Kind == combat.EncounterEndTurn {
		turn := npcTurn(encounter)
		if npc := turn.Active(); !npc.Player && npc.IsIncapacitated() {
			p.Options = []string{fmt.Sprintf("End turn: %s is Incapacitated and does not attack.", npc.Name)}
		} else if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil && srd521.HasFeature(sheet, srd521.FeatureDeflectAttacks) && encounter.Reaction.Available {
			p.Options = append(p.Options, "A hit that deals Bludgeoning, Piercing or Slashing damage (any type from Monk level 13) pauses for your Deflect Attacks decision.")
		}
		if note, searches := seekerPreview(turn, pc.Name); searches {
			p.Options = []string{note}
		} else if note != "" {
			p.Options = append([]string{note}, p.Options...)
		}
		for _, name := range turn.NPCStood() {
			p.Options = append(p.Options, name+" stands up from Prone as its turn starts, if it can.")
		}
	}
	if intent.Kind == combat.EncounterEndTurn {
		p.Options, p.SourceIDs = inkForecast(encounter, p.Options, p.SourceIDs)
	}
	if intent.Kind == combat.EncounterEndTurn && encounter.AtPeace() {
		p.Options = append(p.Options, "Nobody left standing fights you. You can end the fight instead.")
	}
	if intent.Kind == combat.EncounterEndTurn {
		if reasons := npcTurn(encounter).NPCAttackDisadvantage(); len(reasons) > 0 {
			p.Options = append(p.Options, "Disadvantage on the NPC's first attack roll ("+strings.Join(reasons, "; ")+").")
		}
	}
	if intent.Kind == combat.EncounterEndTurn {
		if names := tendingNames(encounter); pc.HP == 0 && len(names) > 0 {
			p.Options = append(p.Options, "On its turn a companion who can get to you tends you, with healing or with the Help action: "+strings.Join(names, ", ")+".")
		}
		for _, actor := range encounter.Actors {
			if actor.Player {
				continue
			}
			for range encounter.PendingAtTurnEnd(actor.ID) {
				p.Options = append(p.Options, fmt.Sprintf("At the end of %s's turn, the pending Acid Arrow deals 2d4 more Acid damage.", actor.Name))
			}
			for _, t := range encounter.TurnEffectsOn(actor.ID) {
				switch t.Kind {
				case combat.TurnEffectSearing:
					p.Options = append(p.Options, fmt.Sprintf("At the start of %s's turn, Searing Smite deals %dd%d Fire damage, then it makes a Constitution saving throw that ends the spell on a success.", actor.Name, t.Dice, t.Sides))
				case combat.TurnEffectCommand:
					p.Options = append(p.Options, fmt.Sprintf("On its turn %s follows your Command (%s).", actor.Name, t.Choice))
				}
			}
		}
	}
	// Thirsting Blade's second attack of the Attack action is for the bonded
	// pact weapon only.
	if (intent.Kind == srd521.MartialAttack || intent.Kind == combat.EncounterUnarmed) && encounter.Budget.PactExtra && !result.PactWeapon && !strings.Contains(intent.EntryID, "+light") && !strings.Contains(intent.EntryID, "+nick") {
		return unavailable("Thirsting Blade's second attack is for your bonded pact weapon only.")
	}
	// Spend only on a copy so previews remain read-only.
	copy := *encounter
	copy.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
	if intent.Kind == srd521.SpellCast {
		if err := result.SpendCast(&copy, pc.ID, intent); err != nil {
			return unavailable(err.Error())
		}
	} else if intent.Kind != srd521.EndConcentration && intent.Kind != combat.EncounterChampionCriticalMove && intent.Kind != combat.EncounterGiantBoon {
		kind := result.SpendKind(intent)
		haste := kind == combat.EncounterUtilize && encounter.Budget.HasteAction
		if err := copy.Spend(pc.ID, kind); err != nil {
			return unavailable(err.Error())
		}
		// Haste's extra action pays for the Utilize and leaves the action free.
		if haste {
			for i, c := range p.Costs {
				if c.ResourceID == srd521.ActionUtilize+"-action" {
					p.Costs[i].ResourceID = "haste-action"
				}
			}
			p.Options = append(p.Options, "Haste's extra action pays for the Utilize action; your action stays free.")
		}
	}

	if err := forecastEmanation(ctx, database, result, encounter, intent); err != nil {
		return nil, err
	}
	if !p.Available {
		return result, nil
	}

	p.CostStatus = "encounter"
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/combat/initiative", "srd-5.2.1:content/combat/your-turn")
	return result, nil
}

// forecastEmanation previews the Spirit Guardians saves and halved movement of
// one confirmed encounter action.
func forecastEmanation(ctx context.Context, database statedb.DBTX, result *StoredAction, encounter *combat.Encounter, intent ActionIntent) error {
	if encounter.Emanation == nil || encounter.WhispersPending() {
		return nil
	}
	forecast := emanationForecast{database: database, members: result.encounterMembers, preview: result.Preview}
	switch intent.Kind {
	case combat.EncounterMove, combat.EncounterJump, combat.EncounterApproach, combat.EncounterRetreat:
		return forecast.casterStep(ctx, encounter, intent)
	case combat.EncounterEndTurn:
		turn := npcTurn(encounter)
		if turn.Emanation == nil {
			result.Preview.Options = append(result.Preview.Options, "Spirit Guardians ends before the next turn: no save and no halved Speed after it.")
			return nil
		}
		return forecast.creatureTurn(ctx, turn, npcMovement)
	case combat.EncounterReact, combat.EncounterDecline:
		turn := forecastCopy(encounter)
		turn.Reaction.Pending = nil
		return forecast.creatureTurn(ctx, turn, withdrawal)
	}
	return nil
}

// seekerPreview says what the foe whose turn comes next does about a hidden player,
// or "" when nobody hides from it. searches says its action goes on looking.
func seekerPreview(turn *combat.Encounter, player string) (note string, searches bool) {
	foe := turn.Active()
	found, seeks := turn.SeeksPlayer()
	if found {
		return fmt.Sprintf("%s sees %s: nothing hides you from it any more, and Hide ends.", foe.Name, player), false
	}
	if !seeks {
		return "", false
	}
	if _, ok := FoeCheck(turn, foe.ID, "perception", "wis"); !ok {
		return "", false
	}
	if ally := turn.EngagedAlly(foe.ID); ally != nil && !turn.Disarmed(foe.ID) {
		return fmt.Sprintf("%s doesn't know where %s is and attacks %s.", foe.Name, player, ally.Name), true
	}
	harder := ""
	if by := turn.PlayerUnnoticed(); by != "" {
		harder = " with Disadvantage (" + by + ")"
	}
	return fmt.Sprintf("%s doesn't know where %s is. It takes the Search action: a Wisdom (Perception) check%s against your Stealth total, DC %d. If it finds you, Hide ends and it comes closer.", foe.Name, player, harder, turn.PlayerHidden().DiscoveryDC), true
}

// longestRange is the farthest normal range among a stat block's attacks.
func longestRange(m srd521.Monster) int {
	feet := 0
	for _, a := range m.Actions {
		feet = max(feet, a.Attack.Range)
	}
	return feet
}

// beyondRangeNote tells a start preview what an NPC declared beyond limit feet
// does about it on its turn. It is empty within that distance. The space must
// already be validated.
func beyondRangeNote(name string, space combat.Space, limit int, measure string, speed int) string {
	distance := *space.DistanceFeet
	if distance <= limit {
		return ""
	}
	note := fmt.Sprintf("%s starts %d feet away, beyond its %d-foot %s", name, distance, limit, measure)
	// Try one step on this copy: the turn moves only along a clear path.
	if space.Move(combat.EncounterApproach) != nil {
		return note + ". Moving closer needs line of sight and no cover; while these facts stand it stays there and does not attack."
	}
	return fmt.Sprintf("%s; it moves closer on its turn, up to its %d-foot speed, and attacks only if it ends within %d feet.", note, speed, limit)
}

// beastOptions previews each pinned attack in resolution order and the stop rule.
func beastOptions(m srd521.Monster, attacks []srd521.MonsterAction) []string {
	options := []string{}
	for _, a := range m.Actions {
		if a.ID == "multiattack" {
			options = append(options, a.Text+" One action; Bite resolves before Claw, and a target reduced to 0 HP ends the sequence.")
		}
	}
	for i, a := range attacks {
		options = append(options, fmt.Sprintf("%d. %s", i+1, a.Text))
	}
	for _, t := range m.Traits {
		options = append(options, t.Text)
	}
	return options
}

// withAttackConditions adds the Advantage and Disadvantage the creatures'
// conditions give the player's attack roll to a preview, so the confirmation
// rolls exactly what the preview showed. A player Charmed by the target
// cannot attack it.
func withAttackConditions(encounter *combat.Encounter, options, sources []string) ([]string, []string, error) {
	facts, conditionSources, err := encounter.PlayerAttack()
	if err != nil {
		return options, sources, err
	}
	options, sources = attackFactsNote(facts, conditionSources, options, sources)
	return options, sources, nil
}

// attackFactsNote says how facts change a previewed attack roll.
func attackFactsNote(facts srd521.IncomingAttack, conditionSources, options, sources []string) ([]string, []string) {
	switch {
	case len(facts.Advantage) > 0 && len(facts.Disadvantage) > 0:
		options = append(options, "Advantage ("+strings.Join(facts.Advantage, "; ")+") and Disadvantage ("+strings.Join(facts.Disadvantage, "; ")+") cancel: roll one d20.")
		sources = append(sources, "srd-5.2.1:content/d20-tests/advantage-disadvantage")
	case len(facts.Advantage) > 0:
		options = append(options, "Advantage on this attack roll ("+strings.Join(facts.Advantage, "; ")+"): roll two d20s and keep the higher.")
		sources = append(sources, "srd-5.2.1:content/d20-tests/advantage-disadvantage")
	case len(facts.Disadvantage) > 0:
		options, sources = disadvantageNote(facts.Disadvantage, options, sources)
	}
	if facts.CriticalOnHit != "" {
		options = append(options, "Any hit is a Critical Hit ("+facts.CriticalOnHit+").")
	}
	return options, append(sources, conditionSources...)
}

// disadvantageNote says why a previewed attack roll has Disadvantage.
func disadvantageNote(reasons, options, sources []string) ([]string, []string) {
	options = append(options, "Disadvantage on this attack roll ("+strings.Join(reasons, "; ")+"): roll two d20s and keep the lower.")
	return options, append(sources, "srd-5.2.1:content/d20-tests/advantage-disadvantage")
}

// npcTurn copies the encounter and advances the copy to the NPC's turn, so a
// preview can move the NPC without changing the stored encounter. An Octopus that the
// ending turn leaves an enemy beside swims away first.
func npcTurn(encounter *combat.Encounter) *combat.Encounter {
	turn := turnCopy(encounter)
	for _, id := range turn.InkDue() {
		turn.ReleaseInk(id)
	}
	turn.Advance()
	turn.ExpireEmanation()
	return turn
}

// turnCopy copies the encounter and the facts of its creatures.
func turnCopy(encounter *combat.Encounter) *combat.Encounter {
	turn := *encounter
	turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
	for i := range turn.Actors {
		if facts := turn.Actors[i].Foe; facts != nil {
			copied := *facts
			turn.Actors[i].Foe = &copied
		}
	}
	if encounter.Reaction != nil {
		reaction := *encounter.Reaction
		turn.Reaction = &reaction
	}
	turn.Emanation = encounter.Emanation.Clone()
	turn.Afflictions = slices.Clone(encounter.Afflictions)
	return &turn
}

// forecastInitiative tells a combat-start preview what changes the player's
// Initiative roll. It rolls nothing.
func forecastInitiative(p *ActionPreview, pc domain.PlayerCharacter) {
	superiorInspirationForecast(p, pc)
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return
	}
	if srd521.HasRemarkableAthlete(sheet) {
		p.Options = append(p.Options, "Initiative: Remarkable Athlete grants Advantage. Disadvantage cancels it.")
		p.SourceIDs = append(p.SourceIDs, srd521.RemarkableAthleteSource)
	}
	if srd521.HasFeature(sheet, srd521.FeatureFeralInstinct) {
		p.Options = append(p.Options, "Initiative: Advantage from Feral Instinct. You roll two d20s once and keep the higher.")
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/feral-instinct")
	}
	if item, has := sheet.ItemAdvantage(srd521.AdvantageInitiative); has {
		p.Options = append(p.Options, "Initiative: Advantage from the "+item.Label+".")
		p.SourceIDs = append(p.SourceIDs, item.SourceID)
	}
}

// initiativeRecoveryNotes says what rolling Initiative gives back: Persistent
// Rage's Rage uses when the start entry chooses it, and Archdruid's Wild Shape
// use when none remains. It returns why a chosen recovery is unavailable.
func initiativeRecoveryNotes(pc domain.PlayerCharacter, entry string, p *ActionPreview) string {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil {
		if entry == srd521.PersistentRageEntry {
			return "Persistent Rage needs a Barbarian of level 15."
		}
		return ""
	}
	if entry == srd521.PersistentRageEntry {
		if reason := srd521.PersistentRageReason(&envelope.Build, sheet); reason != "" {
			return reason
		}
		current, maximum := srd521.RageUses(sheet)
		p.Options = append(p.Options, fmt.Sprintf("Persistent Rage: as you roll Initiative, regain all spent Rage uses (%d to %d). You can't do this again until you finish a Long Rest.", current, maximum))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/persistent-rage")
	} else if srd521.PersistentRageReason(&envelope.Build, sheet) == "" {
		p.Options = append(p.Options, "Persistent Rage is not chosen: start with its entry to regain all spent Rage uses as you roll Initiative.")
	}
	if change := srd521.PerfectFocus(sheet, entry == srd521.UncannyMetabolismEntry); change != nil {
		p.Options = append(p.Options, fmt.Sprintf("Perfect Focus: as you roll Initiative without Uncanny Metabolism, you regain Focus Points until you have %d (%d now).", change.After, change.Before))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/perfect-focus")
	}
	if srd521.FateSpent(&envelope.Build) {
		p.Options = append(p.Options, "Improve Fate: rolling Initiative regains its spent use.")
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/feats/boon-of-fate")
	}
	preview := envelope.Build
	if features := envelope.Build.Features; features != nil {
		copied := *features
		preview.Features = &copied
	}
	if change := srd521.ApplyArchdruid(&preview, sheet); change != nil {
		p.Options = append(p.Options, "Archdruid: you have no Wild Shape use left, so rolling Initiative regains one.")
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/druid/archdruid")
	}
	return ""
}
