package handlers

import (
	"cmp"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/jackc/pgx/v5/pgtype"
)

func campaignToResponse(c statedb.Campaign) api.CampaignResponse {
	themes := c.Themes
	if themes == nil {
		themes = []string{}
	}
	rulesMode := c.RulesMode
	if rulesMode == "" {
		rulesMode = "narrative"
	}
	return api.CampaignResponse{
		ID:           dbutil.FromPgtype(c.ID).String(),
		Name:         c.Name,
		Description:  c.Description.String,
		Genre:        c.Genre.String,
		Tone:         c.Tone.String,
		Themes:       themes,
		Status:       c.Status,
		RulesMode:    rulesMode,
		RulesVersion: c.RulesVersion,
		CreatedBy:    dbutil.FromPgtype(c.CreatedBy).String(),
		CreatedAt:    timestamptzValue(c.CreatedAt),
		UpdatedAt:    timestamptzValue(c.UpdatedAt),
	}
}

func playerCharacterToResponse(pc statedb.PlayerCharacter) api.CharacterResponse {
	stats := unmarshalJSONMap(pc.Stats)
	// A declared effect's DC can be unknown to the player: clients read only
	// the sheet's projection of it.
	delete(stats, srd521.MisleadSpaceKey)
	delete(stats, srd521.MisleadDoubleKey)
	delete(stats, srd521.MisleadControlKey)
	delete(stats, srd521.MisleadDraftKey)
	delete(stats, srd521.MisleadSensesKey)
	delete(stats, "srd521_save_damage")
	delete(stats, srd521.HeldSaveKey)
	delete(stats, game.OilSquareRulingKey)
	delete(stats, game.CreatureBetweenKey)
	delete(stats, game.TinderboxFireRulingKey)
	delete(stats, game.BullseyeKey)
	delete(stats, "srd521_resourceful_recipient")
	delete(stats, game.BurningHazardKey)
	delete(stats, srd521.LeftGearKey)
	delete(stats, game.AnchorKey)
	delete(stats, "srd521_flaming_sphere_ruling")
	delete(stats, "srd521_flaming_sphere")
	delete(stats, game.SuffocationKey)
	delete(stats, srd521.CommuneNatureKey)
	delete(stats, game.MagicAuraKey)
	delete(stats, game.MagicAuraTouchKey)
	delete(stats, srd521.LegendLoreKey)
	delete(stats, srd521.ContactRulingKey)
	delete(stats, srd521.ScriptRulingKey)
	delete(stats, srd521.ScriptReadKey)
	delete(stats, game.DispelDepictionKey)
	delete(stats, srd521.ContactWindowKey)
	delete(stats, srd521.SpeakDeadRulingsKey)
	delete(stats, srd521.SpeakDeadWindowsKey)
	delete(stats, srd521.SpeakDeadTargetKey)
	delete(stats, game.SunburstOverlapKey)
	delete(stats, game.SwimHourKey)
	delete(stats, game.SwimHistoryKey)
	delete(stats, game.NutritionKey)
	delete(stats, game.WaterKey)
	// The body that an astral form left: the sheet says where it lies.
	delete(stats, srd521.AstralFormKey)
	delete(stats, game.AltitudeResidenceKey)
	// Individual extended travel rolls and prior day ledgers are private
	// to the acting character, not generic character or public world state.
	if travel, ok := stats["srd521_travel"].(map[string]any); ok {
		delete(travel, "saves")
		delete(travel, "previous")
		delete(travel, "altitude_seconds")
	}
	delete(stats, srd521.GlibnessStateKey)
	delete(stats, srd521.GlibnessWindowKey)
	delete(stats, srd521.InstantSummonsRulingKey)
	delete(stats, srd521.SummonsWhereKey)
	// The storyteller's answer can say that the destination is false or taken.
	delete(stats, game.TravelKey)
	delete(stats, game.StoryRulingKey)
	delete(stats, game.ScryingResistedKey)
	delete(stats, "srd521_dimension_door_offer")
	delete(stats, "srd521_dimension_door_consent")
	delete(stats, srd521.TerrainDiscoveryRulingKey)
	delete(stats, srd521.TerrainDiscernedKey)
	delete(stats, game.GazeRulingKey)
	delete(stats, game.GazeLinkKey)
	delete(stats, srd521.HallucinatoryPlacementKey)
	delete(stats, srd521.HallucinatoryMarksKey)
	delete(stats, srd521.HallucinatoryWitnessKey)
	delete(stats, srd521.DragonCompanionsKey)
	delete(stats, game.VioletDestinationKey)
	delete(stats, "srd521_prismatic_indigo")
	delete(stats, "srd521_fly_landing")
	delete(stats, srd521.FlightKey)
	delete(stats, srd521.WindWalkKey)
	delete(stats, "srd521_sanctum_placement")
	delete(stats, "srd521_sanctum_wards")
	delete(stats, srd521.ProgrammedDiscoveryAudienceKey)
	delete(stats, srd521.ProgrammedDiscernedKey)
	delete(stats, srd521.ProgrammedIllusionDraftKey)
	delete(stats, srd521.ProgrammedIllusionMarksKey)
	delete(stats, srd521.ProgrammedIllusionEventKey)
	delete(stats, srd521.MagicMouthRulingKey)
	delete(stats, srd521.MagicMouthObserveKey)
	delete(stats, srd521.GeasViolationKey)
	delete(stats, "srd521_held_ruling")
	delete(stats, "srd521_dream_ruling")
	delete(stats, "srd521_ward_spring")
	delete(stats, "srd521_ground_ruling")
	delete(stats, "srd521_mirage_ruling")
	delete(stats, "srd521_evil_hold")
	delete(stats, "srd521_natives")
	delete(stats, "srd521_heat_ruling")
	delete(stats, game.SleightKey)
	delete(stats, game.DivineSenseKey)
	delete(stats, game.WardDaysKey)
	// The records of creatures that a spell holds have their saving throws.
	delete(stats, game.StoryMagicKey)
	delete(stats, srd521.RisesKey)
	delete(stats, srd521.MinorIllusionRulingKey)
	delete(stats, srd521.MinorIllusionMarkKey)
	delete(stats, srd521.MajorImageRulingKey)
	delete(stats, srd521.MajorImageMarkKey)
	delete(stats, srd521.MajorImagePermanentKey)
	delete(stats, srd521.MajorImageMoveKey)
	delete(stats, srd521.MajorImageDiscernedKey)
	delete(stats, srd521.SeemingRulingKey)
	delete(stats, srd521.SeemingMarkKey)
	delete(stats, srd521.SeemingDiscernedKey)
	delete(stats, srd521.SeemingAudienceKey)
	delete(stats, srd521.DisguiseAudienceKey)
	delete(stats, srd521.DisguiseRulingKey)
	delete(stats, srd521.DisguiseMarkKey)
	delete(stats, srd521.DisguiseDiscernedKey)
	delete(stats, srd521.SilentImageRulingKey)
	delete(stats, srd521.SilentImageMoveKey)
	delete(stats, srd521.SilentImageMarkKey)
	delete(stats, srd521.SilentImageDiscernedKey)
	delete(stats, srd521.MinorIllusionFaintKey)
	delete(stats, srd521.TeleportCircleKey)
	delete(stats, srd521.ScryingRulingKey)
	delete(stats, srd521.ClairvoyanceRulingKey)
	delete(stats, srd521.ClairvoyanceSensorKey)
	delete(stats, srd521.ClairvoyanceViewKey)
	delete(stats, srd521.ClairvoyanceOrbKey)
	delete(stats, srd521.ArcaneEyeRulingKey)
	delete(stats, srd521.ArcaneEyeStateKey)
	delete(stats, srd521.AlterSelfAppearanceStateKey)
	delete(stats, srd521.AlterSelfAppearanceRulingKey)
	delete(stats, srd521.ScryingAttemptsKey)
	delete(stats, srd521.ScryingSensorKey)
	delete(stats, srd521.ScryingLocationRulingKey)
	delete(stats, srd521.ScryingLocationSensorKey)
	delete(stats, srd521.ScryingViewKey)
	delete(stats, srd521.ScryingOrbKey)
	delete(stats, game.SurfaceThoughtKey)
	delete(stats, game.ThoughtContactsKey)
	delete(stats, game.ThoughtAttentionKey)
	delete(stats, game.MessageStateKey)
	delete(stats, game.WordsPairKey)
	delete(stats, game.SendingStateKey)
	if creation, ok := stats["srd521_creation"].(map[string]any); ok {
		delete(creation, "pending_scores")
		if scores, ok := creation["ability_scores"].(map[string]any); ok {
			delete(scores, "rolls")
		}
	}
	// Origin rolls are private. Only the authenticated character read adds
	// a validated summary, never the raw record or its approval state.
	if build, ok := stats["srd521"].(map[string]any); ok {
		if casting, ok := build["casting"].(map[string]any); ok {
			if cohort, ok := casting["spell_cohort"].(map[string]any); ok {
				delete(cohort, "eyebite")
			}
		}
		if feat, ok := build["feat_selection"].(map[string]any); ok {
			delete(feat, "human_choice")
			delete(feat, "background_choice")
		}
		if choices, ok := build["creation_choices"].(map[string]any); ok {
			delete(choices, "origin")
		}
	}
	abilities := parseAbilities(pc.Abilities)

	return api.CharacterResponse{
		ID:                dbutil.FromPgtype(pc.ID).String(),
		CampaignID:        dbutil.FromPgtype(pc.CampaignID).String(),
		UserID:            dbutil.FromPgtype(pc.UserID).String(),
		Name:              pc.Name,
		Description:       pc.Description.String,
		Stats:             stats,
		HP:                int(pc.Hp),
		MaxHP:             int(pc.MaxHp),
		Experience:        int(pc.Experience),
		Level:             int(pc.Level),
		Status:            pc.Status,
		Abilities:         abilities,
		CurrentLocationID: optionalUUIDString(pc.CurrentLocationID),
	}
}

func locationToResponse(l statedb.Location, conns []statedb.GetConnectionsFromLocationRow) api.LocationResponse {
	connections := make([]api.LocationConnectionResponse, 0, len(conns))
	for _, c := range conns {
		connections = append(connections, api.LocationConnectionResponse{
			ToLocationID:  dbutil.FromPgtype(c.ConnectedLocationID).String(),
			Description:   c.Description.String,
			Bidirectional: c.Bidirectional,
			TravelTime:    c.TravelTime.String,
		})
	}
	properties := unmarshalJSONMap(l.Properties)
	delete(properties, "srd521_plane")
	return api.LocationResponse{
		ID:           dbutil.FromPgtype(l.ID).String(),
		CampaignID:   dbutil.FromPgtype(l.CampaignID).String(),
		Name:         l.Name,
		Description:  l.Description.String,
		Region:       l.Region.String,
		LocationType: l.LocationType.String,
		Properties:   properties,
		Connections:  connections,
	}
}

func npcToResponse(n statedb.Npc) api.NPCResponse {
	properties := unmarshalJSONMap(n.Properties)
	// A creature's Resistances are not disclosed before they apply; the damage
	// receipt then names the one that did.
	delete(properties, srd521.ResistancesKey)
	delete(properties, srd521.SpellImmunitiesKey)
	// Who charmed this NPC is knowledge held by that creature, not the party.
	delete(properties, srd521.CharmAwareKey)
	// Nor is what a spell made it remember.
	delete(properties, srd521.MemoryKey)
	delete(properties, srd521.PrisonImmuneKey)
	delete(properties, srd521.NightmareKey)
	// Its Hit Point maximum is private, and so is what lowers it.
	delete(properties, srd521.CursesKey)
	delete(properties, srd521.HPMaxReductionsKey)
	// What the players know of a body that will rise, or of who controls a Zombie, was told.
	delete(properties, srd521.RisesKey)
	delete(properties, srd521.WightZombieKey)
	delete(properties, srd521.OilCoatingKey)
	delete(properties, "srd521_prismatic_indigo")
	delete(properties, "srd521_conditions")
	// Its rest clock is not the players' knowledge.
	delete(properties, srd521.KnockOutKey)
	// Nor is what it has withstood.
	delete(properties, srd521.SparedKey)
	if object, ok := properties["srd521_object"].(map[string]any); ok {
		delete(object, "access_preventers")
		delete(object, "arcane_lock")
		delete(object, "arcane_lock_suppressed_until")
	}
	// What a Sprite learned with Heart Sight is the Sprite's knowledge.
	delete(properties, srd521.HeartSightKey)
	delete(properties, srd521.ScareKey)
	delete(properties, srd521.InkKey)
	delete(properties, srd521.DivineAidKey)
	delete(properties, srd521.PalmKey)
	delete(properties, srd521.TrainingKey)
	delete(properties, srd521.CreatureLongRestKey)
	delete(properties, srd521.ObjectBodyKey)
	if target, ok := properties["srd521_target"].(map[string]any); ok {
		delete(target, "eyebite_flight_route")
	}
	delete(properties, srd521.SpeakDeadTargetKey)
	delete(properties, game.FlameExposureKey)
	delete(properties, game.MagicAuraKey)
	return api.NPCResponse{
		ID:          dbutil.FromPgtype(n.ID).String(),
		CampaignID:  dbutil.FromPgtype(n.CampaignID).String(),
		Name:        n.Name,
		Description: n.Description.String,
		Personality: n.Personality.String,
		Disposition: int(n.Disposition),
		FactionID:   optionalUUIDString(n.FactionID),
		Alive:       n.Alive,
		HP:          optionalInt32Value(n.Hp),
		Stats:       unmarshalJSONMap(n.Stats),
		Properties:  properties,
	}
}

func questToResponse(q statedb.Quest, objs []statedb.QuestObjective) api.QuestResponse {
	objectives := make([]api.QuestObjectiveResponse, 0, len(objs))
	for _, o := range objs {
		objectives = append(objectives, api.QuestObjectiveResponse{
			ID:          dbutil.FromPgtype(o.ID).String(),
			Description: o.Description,
			Completed:   o.Completed,
			OrderIndex:  int(o.OrderIndex),
		})
	}
	return api.QuestResponse{
		ID:            dbutil.FromPgtype(q.ID).String(),
		CampaignID:    dbutil.FromPgtype(q.CampaignID).String(),
		ParentQuestID: optionalUUIDString(q.ParentQuestID),
		Title:         q.Title,
		Description:   q.Description.String,
		QuestType:     q.QuestType,
		Status:        q.Status,
		Objectives:    objectives,
	}
}

func itemToResponse(i statedb.Item) api.ItemResponse {
	properties := game.PlayerItemProperties(i.Properties)
	return api.ItemResponse{
		ID:                dbutil.FromPgtype(i.ID).String(),
		CampaignID:        dbutil.FromPgtype(i.CampaignID).String(),
		PlayerCharacterID: optionalUUIDString(i.PlayerCharacterID),
		Name:              i.Name,
		Description:       i.Description.String,
		ItemType:          i.ItemType,
		Rarity:            i.Rarity,
		Properties:        properties,
		Equipped:          i.Equipped,
		Quantity:          int(i.Quantity),
		MagicItem:         magicItemToResponse(i.Properties),
	}
}

func magicItemToResponse(properties []byte) *api.MagicItemResponse {
	item, ok := srd521.ReadMagicItem(properties)
	if !ok || !item.Playable() {
		return nil
	}
	_, held := srd521.ReadHandItem(properties)
	charges, most := srd521.KnownCharges(properties)
	var stores *api.SpellStoreResponse
	if levels, room, spells := item.Stores(); levels > 0 {
		stores = &api.SpellStoreResponse{Levels: levels, Room: room, Spells: spells}
	}
	return &api.MagicItemResponse{Stores: stores, ID: item.Family, Charges: charges, MaxCharges: most, Gives: item.Gives(), Worn: item.WornGear() || item.Armor(), Held: held,
		NeedsAttunement: item.NeedsAttunement(), Attuned: item.Attuned, Usable: item.Usable(), HeavyLoad: item.HeavyLoad()}
}

// withheldWarning replaces the error text of a tool's "*_warning" result in
// responses. That text is internal: it can name a provider or database address
// and quote an upstream reply. The stored tool call keeps it.
const withheldWarning = "details withheld"

func withholdWarnings(fields map[string]any) {
	for key, value := range fields {
		if text, ok := value.(string); ok && text != "" && strings.HasSuffix(key, "_warning") {
			fields[key] = withheldWarning
		}
	}
}

func engineStateChangesToAPI(changes []engine.StateChange) []api.StateChange {
	out := make([]api.StateChange, 0, len(changes))
	for _, sc := range changes {
		details := make(map[string]any, 2)
		if sc.OldValue != nil {
			var old any
			if json.Unmarshal(sc.OldValue, &old) == nil {
				details["old_value"] = old
			}
		}
		if sc.NewValue != nil {
			var nv any
			if json.Unmarshal(sc.NewValue, &nv) == nil {
				if fields, ok := nv.(map[string]any); ok {
					withholdWarnings(fields)
					for key, value := range fields {
						details[key] = value
					}
				}
				details["new_value"] = nv
			}
		}
		out = append(out, api.StateChange{
			EntityType: sc.Entity,
			EntityID:   sc.EntityID.String(),
			ChangeType: sc.Field,
			Details:    details,
		})
	}
	return out
}

// askedCheckToAPI leaves out the DC: the player learns only the outcome.
func askedCheckToAPI(asked *game.AskedCheck) *api.AskedCheck {
	if asked == nil {
		return nil
	}
	out := &api.AskedCheck{Kind: asked.Kind, Ability: asked.Ability, Skill: asked.Skill, Label: asked.Label(), Reason: asked.Reason, Circumstances: asked.Circumstances.Lines(), Status: api.AskedCheckWaiting}
	if asked.Rolled {
		out.Status = api.AskedCheckFailure
		if asked.Success {
			out.Status = api.AskedCheckSuccess
		}
		if asked.Note == "" {
			out.Total = &asked.Total
		}
	}
	return out
}

// stagedFightToAPI leaves out the stat blocks: the player finds out what the
// foes can do in the fight.
func stagedFightToAPI(fight *game.StagedFight) *api.StagedFight {
	if fight == nil {
		return nil
	}
	creatures := func(staged []game.StagedFoe) []api.StagedFoe {
		var out []api.StagedFoe
		for _, c := range staged {
			out = append(out, api.StagedFoe{ID: c.ID.String(), Name: c.Name})
		}
		return out
	}
	return &api.StagedFight{Foes: creatures(fight.Foes), Allies: creatures(fight.Allies), DistanceFeet: fight.DistanceFeet, Light: fight.Light, Underwater: fight.Water}
}

// namedCreature is one creature of a staged fight in the tool's answer.
type namedCreature struct {
	Name string `json:"name"`
}

func creatureNames(creatures []namedCreature) string {
	names := make([]string, len(creatures))
	for i, c := range creatures {
		names[i] = c.Name
	}
	return strings.Join(names, ", ")
}

// goodsEventLimit is how many goods an event names before it counts the rest.
const goodsEventLimit = 6

// storyRewardEvent shows a fight the storyteller staged, a price it named, or
// the experience, coins and items that changed hands, a spell that ended, a ward
// that went off, or what became of a wall.
func storyRewardEvent(call engine.AppliedToolCall) (api.ResolutionEvent, bool) {
	var result struct {
		Foes       []namedCreature `json:"foes"`
		Allies     []namedCreature `json:"allies"`
		XP         int             `json:"xp"`
		Quest      string          `json:"quest"`
		LevelReady bool            `json:"level_ready"`
		Coins      string          `json:"coins"`
		Reason     string          `json:"reason"`
		Price      string          `json:"price"`
		Label      string          `json:"label"`
		Name       string          `json:"name"`
		Quantity   int             `json:"quantity"`
		// Person is who carries an item for the character, or did.
		Person string `json:"person"`
		// Curse and Body tell a curse that ended, and a body that was destroyed before it
		// rose, from a spell that ended.
		Curse bool   `json:"curse"`
		Body  string `json:"body"`
		// Results are what a ward did to each creature, or what became of a wall.
		Results []string `json:"results"`
		Sells   []struct {
			Name string `json:"name"`
		} `json:"sells"`
		Buys []struct {
			Name string `json:"name"`
		} `json:"buys"`
	}
	if json.Unmarshal(call.Result, &result) != nil {
		return api.ResolutionEvent{}, false
	}
	event := api.ResolutionEvent{Type: call.Tool, Details: map[string]any{}}
	switch call.Tool {
	case domain.StageFightTool:
		event.Label, event.Outcome = "A fight is at hand", creatureNames(result.Foes)
		if len(result.Allies) > 0 {
			event.Details["allies"] = creatureNames(result.Allies)
		}
	case domain.AwardExperienceTool:
		event.Label, event.Outcome = "Experience", fmt.Sprintf("%d XP", result.XP)
		event.Details["level_ready"] = result.LevelReady
		if result.Quest != "" {
			event.Details["quest"] = result.Quest
		}
	case domain.GiveCoinsTool:
		event.Label, event.Outcome, event.Details["reason"] = "Coins", result.Coins, result.Reason
	case domain.AskPaymentTool:
		event.Label, event.Outcome, event.Details["reason"] = "Asked to pay", result.Price, result.Label
	case domain.OfferGoodsTool:
		names := make([]string, 0, len(result.Sells))
		for _, goods := range result.Sells {
			names = append(names, goods.Name)
		}
		event.Label, event.Outcome = "For sale here", goodsText(names)
		if len(names) == 0 {
			event.Label, event.Outcome = "Trade here", "nothing is for sale"
		}
		if n := len(result.Buys); n > 0 {
			event.Details["buys"] = n
		}
	case domain.GiveItemTool, domain.TakeItemTool:
		event.Label, event.Outcome, event.Details["reason"] = "Received", result.Name, result.Reason
		if call.Tool == domain.TakeItemTool {
			event.Label = "Gave up"
			if result.Person != "" {
				event.Label = "Handed to " + result.Person
			}
		} else if result.Person != "" {
			event.Label = "Back from " + result.Person
		}
		if result.Quantity > 1 {
			event.Outcome = fmt.Sprintf("%s × %d", result.Name, result.Quantity)
		}
	case domain.EndMagicTool:
		event.Label, event.Outcome, event.Details["reason"] = "Spell ended", result.Name, result.Reason
		if result.Curse {
			event.Label = "Curse ended"
		} else if result.Body != "" {
			event.Label, event.Outcome = "Body destroyed", result.Body
		}
	case domain.SpringWardTool:
		event.Label, event.Outcome, event.Details["reason"], event.Details["results"] = "Spell took effect", result.Name, result.Reason, result.Results
	case domain.HarmWallTool:
		event.Label, event.Outcome, event.Details["reason"], event.Details["results"] = "Your wall", result.Name, result.Reason, result.Results
	case domain.PlaceObjectTool:
		event.Label, event.Outcome = "In the scene", game.PlacedObjectsText(call.Result)
	}
	return event, event.Outcome != ""
}

func goodsText(names []string) string {
	if more := len(names) - goodsEventLimit; more > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:goodsEventLimit], ", "), more)
	}
	return strings.Join(names, ", ")
}

// askedCheckEvent shows a check the storyteller asked for, or the outcome the
// story took up. It never carries the DC.
func askedCheckEvent(call engine.AppliedToolCall) (api.ResolutionEvent, bool) {
	var check struct {
		Kind    string `json:"kind"`
		Ability string `json:"ability"`
		Skill   string `json:"skill"`
		Reason  string `json:"reason"`
		Rolled  bool   `json:"rolled"`
		Success bool   `json:"success"`
		Total   *int   `json:"total"`
		srd521.Circumstances
	}
	if json.Unmarshal(call.Result, &check) != nil || check.Kind == "" {
		return api.ResolutionEvent{}, false
	}
	event := api.ResolutionEvent{Type: call.Tool, Label: srd521.CheckLabel(check.Kind, check.Ability, check.Skill), Details: map[string]any{}}
	switch {
	case call.Tool == domain.RequestCheckTool:
		event.Outcome, event.Details["reason"] = api.AskedCheckWaiting, check.Reason
		if lines := check.Lines(); len(lines) > 0 {
			event.Details["circumstances"] = lines
		}
	case !check.Rolled:
		event.Outcome = "not rolled"
	case check.Success:
		event.Outcome = api.AskedCheckSuccess
	default:
		event.Outcome = api.AskedCheckFailure
	}
	if check.Total != nil {
		event.Details["total"] = *check.Total
	}
	return event, true
}

func engineResolutionEventsToAPI(applied []engine.AppliedToolCall) []api.ResolutionEvent {
	out := make([]api.ResolutionEvent, 0)
	for _, call := range applied {
		if call.Tool == "srd_encounter" {
			out = appendEncounterEvents(out, call.Result)
			continue
		}
		switch call.Tool {
		case "skill_check":
			if event, ok := skillCheckResolutionEvent(call); ok {
				out = append(out, event)
			}
		case domain.RequestCheckTool, domain.AskedCheckTool:
			if event, ok := askedCheckEvent(call); ok {
				out = append(out, event)
			}
		case domain.StageFightTool, domain.AwardExperienceTool, domain.GiveCoinsTool, domain.AskPaymentTool, domain.OfferGoodsTool, domain.GiveItemTool, domain.TakeItemTool, domain.EndMagicTool, domain.SpringWardTool, domain.HarmWallTool, domain.PlaceObjectTool:
			if event, ok := storyRewardEvent(call); ok {
				out = append(out, event)
			}
		case "srd_action_surge":
			var result struct {
				Receipt *srd521.ActionSurgeReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.ActionSurge {
				out = append(out, api.ResolutionEvent{Type: "srd_action_surge", Label: "Action Surge", Outcome: "one additional Action except Magic", Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_tactical_mind":
			var result struct {
				Receipt *srd521.TacticalMindReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.TacticalMind {
				out = append(out, api.ResolutionEvent{Type: "srd_tactical_mind", Label: "Tactical Mind", Outcome: result.Receipt.Outcome, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_heroic_warrior":
			var result struct {
				Receipt *srd521.HeroicWarriorReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.Kind == srd521.HeroicWarrior && result.Receipt.RulesVersion == "srd-5.2.1" {
				out = append(out, api.ResolutionEvent{Type: "srd_heroic_warrior", Label: "Heroic Warrior", Outcome: result.Receipt.Reason, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_countercharm":
			var result struct {
				Receipt *srd521.CountercharmReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && len(result.Receipt.Dice) >= 1 {
				outcome := "failure"
				if result.Receipt.Success {
					outcome = "success"
				}
				out = append(out, api.ResolutionEvent{Type: "srd_countercharm", Label: "Countercharm", Outcome: outcome, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_advancement":
			var result struct {
				Receipt *srd521.AdvancementReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.AdvanceLevel {
				out = append(out, api.ResolutionEvent{Type: "srd_advancement", Label: result.Receipt.Label(), Outcome: "advanced", Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_spell":
			var result struct {
				Receipt *srd521.SpellReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.SpellCast {
				out = append(out, api.ResolutionEvent{Type: "srd_spell", Label: "Cure Wounds", Outcome: "healed", Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_acid_arrow":
			var result struct {
				Receipt *srd521.AcidArrowReceipt `json:"receipt"`
				Delayed []srd521.DelayedDamage   `json:"delayed_damage"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Spell == srd521.AcidArrowSpell {
				out = append(out, api.ResolutionEvent{Type: "srd_acid_arrow", Label: "Acid Arrow", Outcome: result.Receipt.Attack.Outcome, Details: map[string]any{"receipt": result.Receipt}})
				// A cast that defeats its target closes its own delayed damage.
				out = appendDelayedEvents(out, result.Delayed)
			}
		case "srd_counterspell":
			var result struct {
				Receipt *srd521.CounterspellReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && slices.Contains([]string{srd521.CounterspellPending, srd521.CounterspellResolved, srd521.CounterspellCountered, srd521.CounterspellAbandoned}, result.Receipt.Status) {
				out = append(out, api.ResolutionEvent{Type: "srd_counterspell", Label: "Counterspell", Outcome: result.Receipt.Status, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_detect_magic":
			var result struct {
				Receipt *srd521.DetectMagicReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Spell == srd521.DetectMagicID && (result.Receipt.Kind == srd521.SpellCast || result.Receipt.Kind == srd521.DetectMagicStudy) {
				out = append(out, api.ResolutionEvent{Type: "srd_detect_magic", Label: "Detect Magic", Outcome: result.Receipt.Reason, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_spell_cohort":
			var result struct {
				Receipt *srd521.CohortCastReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.SpellCast {
				if _, ok := srd521.CohortSpellByID(result.Receipt.Spell); ok {
					out = append(out, api.ResolutionEvent{Type: "srd_spell_cohort", Label: result.Receipt.Label, Outcome: result.Receipt.Reason, Details: map[string]any{"receipt": result.Receipt}})
				}
			}
		case "srd_light":
			var result struct {
				Receipt *srd521.LightReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && slices.Contains([]string{srd521.SpellCast, srd521.DismissLight, srd521.CoverLight, srd521.UncoverLight}, result.Receipt.Kind) {
				out = append(out, api.ResolutionEvent{Type: "srd_light", Label: "Light", Outcome: result.Receipt.Kind, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_fall":
			var result struct {
				Receipt *srd521.FallReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" {
				out = append(out, api.ResolutionEvent{Type: "srd_fall", Label: "Fall", Outcome: fmt.Sprintf("%d bludgeoning damage", result.Receipt.Damage), Details: map[string]any{"receipt": result.Receipt}})
				// The caster's Concentration save after the fall is shown like other casts' effects.
				out = appendEffectEvents(out, result.Receipt.Concentration)
			}
		case "srd_save_damage":
			var result struct {
				Receipt *srd521.SaveDamageReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && (result.Receipt.Outcome == "success" || result.Receipt.Outcome == "failure") {
				out = append(out, api.ResolutionEvent{Type: "srd_save_damage", Label: "Saving throw against damage", Outcome: fmt.Sprintf("%d %s damage", result.Receipt.Damage, result.Receipt.DamageType), Details: map[string]any{"receipt": result.Receipt}})
				out = appendEffectEvents(out, result.Receipt.Concentration)
			}
		case "srd_death_save":
			var result struct {
				Receipt *srd521.ZeroHPReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil {
				out = appendZeroHPEvents(out, result.Receipt)
			}
		case "srd_door":
			var result struct {
				Receipt *srd521.DoorReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.OpenDoor {
				out = append(out, api.ResolutionEvent{Type: "srd_door", Label: "Open door", Outcome: result.Receipt.After, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_coins":
			var result struct {
				Receipt *srd521.EconomyReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && srd521.IsEconomy(result.Receipt.Kind) {
				out = append(out, api.ResolutionEvent{Type: "srd_coins", Label: "Coins", Outcome: result.Receipt.Reason, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_crafting":
			var result struct {
				Receipt *srd521.CraftReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && srd521.IsCrafting(result.Receipt.Kind) {
				out = append(out, api.ResolutionEvent{Type: "srd_crafting", Label: "Crafting", Outcome: result.Receipt.Reason, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_transport":
			var result struct {
				Receipt *srd521.TransportReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && srd521.IsTransport(result.Receipt.Kind) {
				out = append(out, api.ResolutionEvent{Type: "srd_transport", Label: "Load", Outcome: result.Receipt.Reason, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_trinket":
			var result struct {
				Receipt *srd521.TrinketReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Die >= 1 && result.Receipt.Die <= 100 {
				out = append(out, api.ResolutionEvent{Type: "srd_trinket", Label: "Creation trinket", Outcome: result.Receipt.Description, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_creation_choice":
			var result struct {
				Receipt *srd521.CreationChoiceReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && srd521.IsCreationChoice(result.Receipt.Kind) {
				out = append(out, api.ResolutionEvent{Type: "srd_creation_choice", Label: "Creation choice", Outcome: result.Receipt.Name, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_travel":
			var result struct {
				Receipt *srd521.TravelReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.TravelHour {
				nameConcentrations(result.Receipt.Expired)
				out = append(out, api.ResolutionEvent{Type: "srd_travel", Label: "Travel", Outcome: "arrived at " + result.Receipt.To, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_equipment":
			var result struct {
				Receipt *srd521.EquipmentReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && srd521.IsEquipment(result.Receipt.Kind) {
				nameConcentrations(result.Receipt.Expired)
				out = append(out, api.ResolutionEvent{Type: "srd_equipment", Label: "Equipment change", Outcome: result.Receipt.Kind, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_consumable":
			var result struct {
				Receipt *srd521.HealingReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.ConsumableUse {
				outcome := "healed"
				if result.Receipt.Poison != nil {
					outcome = "damage"
				}
				out = append(out, api.ResolutionEvent{Type: "srd_consumable", Label: cmp.Or(result.Receipt.Item, "Potion of Healing"), Outcome: outcome, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_attack":
			var result struct {
				Receipt *srd521.AttackReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &result) == nil && result.Receipt != nil && result.Receipt.RulesVersion == "srd-5.2.1" && result.Receipt.Kind == srd521.MartialAttack && (result.Receipt.Outcome == "hit" || result.Receipt.Outcome == "miss" || result.Receipt.Outcome == "critical-hit") {
				label := "Weapon attack"
				if weapon := srd521.WeaponBaseLabel(result.Receipt.Weapon); weapon != "" {
					label = weapon + " attack"
				}
				out = append(out, api.ResolutionEvent{Type: "srd_attack", Label: label, Outcome: result.Receipt.Outcome, Details: map[string]any{"receipt": result.Receipt}})
			}
		case "srd_check":
			if event, ok := srdCheckResolutionEvent(call); ok {
				out = append(out, event)
			}
		}
		// These follow the action's own receipt: only a clock advance adds
		// them, apart from the lifecycle action whose receipt comes first.
		if call.Tool == "srd_effect" || call.Tool == "srd_spell" || call.Tool == "srd_attack" || call.Tool == "srd_consumable" {
			var result struct {
				Receipt *srd521.EffectReceipt   `json:"receipt"`
				Effects []*srd521.EffectReceipt `json:"concentration_receipts"`
			}
			if json.Unmarshal(call.Result, &result) == nil {
				if call.Tool == "srd_effect" {
					out = appendEffectEvents(out, result.Receipt)
				}
				out = appendEffectEvents(out, result.Effects...)
			}
			// An opportunity attack resumes the withdrawing creature's turn,
			// which Spirit Guardians can act on.
			var emanation emanationEvents
			if json.Unmarshal(call.Result, &emanation) == nil {
				out = appendEmanationEvents(out, emanation.Saves, func(string) bool { return true })
				out = appendSpeedEvents(out, emanation.Speeds)
			}
		}
		// Resolving a pending reaction can also hand the turn back to the
		// Champion. Its action has its own tool name, but the same typed Rally.
		var result struct {
			Rally *srd521.HeroicRallyReceipt `json:"heroic_rally"`
		}
		if json.Unmarshal(call.Result, &result) == nil {
			out = appendHeroicRallyEvent(out, result.Rally)
		}
	}
	return out
}

func appendHeroicRallyEvent(out []api.ResolutionEvent, r *srd521.HeroicRallyReceipt) []api.ResolutionEvent {
	if r == nil || r.RulesVersion != "srd-5.2.1" || r.Kind != srd521.HeroicRally || !r.Turn.Valid() {
		return out
	}
	return append(out, api.ResolutionEvent{Type: "srd_heroic_rally", Label: "Heroic Rally", Outcome: r.Reason, Details: map[string]any{"receipt": r}})
}

// appendEncounterEvents adds an encounter action's receipts in the order they
// were resolved: each NPC attack and the Concentration saves it caused, the new
// player turn's 0 HP receipts, then effects the clock expired. A record without
// concentration_after_attack lists its saves after all the attacks.
func appendEncounterEvents(out []api.ResolutionEvent, raw json.RawMessage) []api.ResolutionEvent {
	var result struct {
		NPCReceipts []*srd521.AttackReceipt `json:"npc_receipts"`
		Effects     []*srd521.EffectReceipt `json:"concentration_receipts"`
		// AfterAttack numbers, from 1, the attack that caused each save.
		AfterAttack []int `json:"concentration_after_attack"`
		// A player turn that starts at 0 HP: the repair of a missing
		// Unconscious, if due, then the Death Saving Throw.
		Repair    *srd521.ZeroHPReceipt      `json:"unconscious_repair"`
		DeathSave *srd521.ZeroHPReceipt      `json:"death_save"`
		Rally     *srd521.HeroicRallyReceipt `json:"heroic_rally"`
		// Delayed damage resolved or closed by this action's turn changes.
		Delayed []srd521.DelayedDamage `json:"delayed_damage"`
		emanationEvents
	}
	if json.Unmarshal(raw, &result) != nil {
		return out
	}
	// Saves on a movement step come before the creature's attacks, and saves
	// for ending a turn after them.
	out = appendEmanationEvents(out, result.Saves, func(trigger string) bool { return trigger != srd521.TriggerTurnEnd })
	out = appendSpeedEvents(out, result.Speeds)
	saved := 0
	for i, receipt := range result.NPCReceipts {
		if receipt != nil && receipt.RulesVersion == "srd-5.2.1" && (receipt.Weapon == "Unarmed Strike" || receipt.Weapon == "Scimitar" || receipt.Weapon == "Light Crossbow" || receipt.Weapon == "Bite" || receipt.Weapon == "Claw") {
			out = append(out, api.ResolutionEvent{Type: "srd_attack", Label: "NPC " + receipt.Weapon, Outcome: receipt.Outcome, Details: map[string]any{"receipt": receipt}})
		}
		for saved < min(len(result.AfterAttack), len(result.Effects)) && result.AfterAttack[saved] == i+1 {
			out = appendEffectEvents(out, result.Effects[saved])
			saved++
		}
	}
	out = appendEmanationEvents(out, result.Saves, func(trigger string) bool { return trigger == srd521.TriggerTurnEnd })
	out = appendDelayedEvents(out, result.Delayed)
	out = appendHeroicRallyEvent(out, result.Rally)
	out = appendZeroHPEvents(out, result.Repair, result.DeathSave)
	return appendEffectEvents(out, result.Effects[saved:]...)
}

// emanationEvents is what Spirit Guardians committed during one action. Only
// the player-safe receipts are ever saved in history.
type emanationEvents struct {
	Saves  []*srd521.EmanationReceipt `json:"emanation_saves"`
	Speeds []*srd521.SpeedReceipt     `json:"emanation_speeds"`
}

func appendEmanationEvents(out []api.ResolutionEvent, saves []*srd521.EmanationReceipt, include func(trigger string) bool) []api.ResolutionEvent {
	for _, r := range saves {
		if r != nil && r.RulesVersion == "srd-5.2.1" && r.Spell == srd521.SpiritGuardians && (r.Outcome == "success" || r.Outcome == "failure") && include(r.Trigger) {
			out = append(out, api.ResolutionEvent{Type: "srd_emanation_save", Label: "Spirit Guardians save", Outcome: r.Outcome, Details: map[string]any{"receipt": r}})
		}
	}
	return out
}

func appendSpeedEvents(out []api.ResolutionEvent, speeds []*srd521.SpeedReceipt) []api.ResolutionEvent {
	for _, r := range speeds {
		if r != nil && r.RulesVersion == "srd-5.2.1" {
			out = append(out, api.ResolutionEvent{Type: "srd_emanation_speed", Label: "Spirit Guardians Speed", Outcome: r.Reason, Details: map[string]any{"receipt": r}})
		}
	}
	return out
}

// appendDelayedEvents adds each delayed damage event that resolved or closed.
func appendDelayedEvents(out []api.ResolutionEvent, events []srd521.DelayedDamage) []api.ResolutionEvent {
	for _, event := range events {
		if (event.Spell == srd521.AcidArrowSpell || event.Spell == srd521.VitriolicSphereSpell) && (event.Status == srd521.DelayedResolved || event.Status == srd521.DelayedUnavailable) {
			out = append(out, api.ResolutionEvent{Type: "srd_delayed_damage", Label: "Delayed damage", Outcome: event.Reason, Details: map[string]any{"receipt": event}})
		}
	}
	return out
}

// nameConcentrations names the spells on decoded copies sent to clients, so
// data saved without names shows them too. It skips absent effects.
func nameConcentrations(effects ...*srd521.Concentration) {
	for _, c := range effects {
		if c != nil {
			c.SpellLabel = srd521.ConcentrationLabel(c.Spell)
		}
	}
}

// appendEffectEvents adds each saved caster effect receipt, skipping those that
// are absent, with its concentration spells named.
func appendEffectEvents(out []api.ResolutionEvent, receipts ...*srd521.EffectReceipt) []api.ResolutionEvent {
	for _, r := range receipts {
		if r != nil && r.RulesVersion == "srd-5.2.1" {
			nameConcentrations(r.Before, r.After)
			out = append(out, api.ResolutionEvent{Type: "srd_effect", Label: "Caster effects and recovery", Outcome: r.Reason, Details: map[string]any{"receipt": r}})
		}
	}
	return out
}

// appendZeroHPEvents adds each saved 0 HP receipt under the one event type
// clients show them as, skipping those that are absent.
func appendZeroHPEvents(out []api.ResolutionEvent, receipts ...*srd521.ZeroHPReceipt) []api.ResolutionEvent {
	for _, r := range receipts {
		if r != nil && r.RulesVersion == "srd-5.2.1" {
			out = append(out, api.ResolutionEvent{Type: "srd_death_save", Label: "0 HP", Outcome: r.Reason, Details: map[string]any{"receipt": r}})
		}
	}
	return out
}

// SRD results use only the typed player receipt, never the raw argument/result
// merging used by legacy skill_check. This also protects history/action readback.
func srdCheckResolutionEvent(call engine.AppliedToolCall) (api.ResolutionEvent, bool) {
	var result struct {
		Receipt *api.CheckReceipt `json:"receipt"`
	}
	if err := json.Unmarshal(call.Result, &result); err != nil || result.Receipt == nil {
		return api.ResolutionEvent{}, false
	}
	receipt := result.Receipt
	if receipt.RulesVersion != "srd-5.2.1" || (receipt.Kind != "ability-check" && receipt.Kind != "saving-throw") ||
		(receipt.Outcome != "unknown" && receipt.Outcome != "success" && receipt.Outcome != "failure") {
		return api.ResolutionEvent{}, false
	}
	label := receipt.Ability + " saving throw"
	if receipt.Kind == "ability-check" {
		label = receipt.Ability + " check"
		if receipt.Skill != "" {
			label = receipt.Skill + " check"
		}
	}
	return api.ResolutionEvent{
		Type: "srd_check", Label: label, Outcome: receipt.Outcome,
		Details: map[string]any{"receipt": receipt},
	}, true
}

func skillCheckResolutionEvent(call engine.AppliedToolCall) (api.ResolutionEvent, bool) {
	var args map[string]any
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return api.ResolutionEvent{}, false
	}
	var result map[string]any
	if err := json.Unmarshal(call.Result, &result); err != nil {
		return api.ResolutionEvent{}, false
	}

	skill, _ := args["skill"].(string)
	if skill == "" {
		skill = "Skill"
	}
	success, _ := result["success"].(bool)
	outcome := "failure"
	if success {
		outcome = "success"
	}

	details := make(map[string]any, len(result)+len(args))
	for key, value := range result {
		details[key] = value
	}
	for _, key := range []string{"character_id", "skill", "difficulty", "advantage", "disadvantage"} {
		if value, ok := args[key]; ok {
			details[key] = value
		}
	}
	details["dice_sides"] = float64(20)

	return api.ResolutionEvent{
		Type:    "skill_check",
		Label:   skill + " check",
		Outcome: outcome,
		Details: details,
	}, true
}

func engineTurnResultToAPI(tr *engine.TurnResult) api.TurnResponse {
	actionID := ""
	if tr.ActionID != uuid.Nil {
		actionID = tr.ActionID.String()
	}
	return api.TurnResponse{
		ActionID: actionID, Recovered: tr.Recovered,
		TurnNumber:       tr.TurnNumber,
		Narrative:        engine.CleanNarrativeText(tr.Narrative),
		StateChanges:     engineStateChangesToAPI(tr.StateChanges),
		ResolutionEvents: engineResolutionEventsToAPI(tr.AppliedToolCalls),
		CombatActive:     tr.CombatActive,
	}
}

func sessionLogToEntry(sl statedb.SessionLog) api.SessionLogEntry {
	choices := openingChoicesFromToolCalls(sl.ToolCalls)
	resolutionEvents := engineResolutionEventsToAPI(appliedToolCallsFromSessionLog(sl.ToolCalls))
	return api.SessionLogEntry{
		TurnNumber:       int(sl.TurnNumber),
		PlayerInput:      sl.PlayerInput,
		InputType:        sl.InputType,
		LLMResponse:      engine.CleanNarrativeText(sl.LlmResponse),
		Choices:          choices,
		ResolutionEvents: resolutionEvents,
		CreatedAt:        sl.CreatedAt.Time,
	}
}

func appliedToolCallsFromSessionLog(toolCalls []byte) []engine.AppliedToolCall {
	if len(toolCalls) == 0 {
		return []engine.AppliedToolCall{}
	}
	var calls []engine.AppliedToolCall
	if err := json.Unmarshal(toolCalls, &calls); err != nil {
		return []engine.AppliedToolCall{}
	}
	return calls
}

func openingChoicesFromToolCalls(toolCalls []byte) []string {
	if len(toolCalls) == 0 {
		return nil
	}

	var payload []struct {
		Type    string   `json:"type"`
		Choices []string `json:"choices"`
	}
	if err := json.Unmarshal(toolCalls, &payload); err != nil {
		return nil
	}
	for _, call := range payload {
		if call.Type == "opening_choices" {
			if len(call.Choices) == 0 {
				return nil
			}
			return call.Choices
		}
	}
	return nil
}

// unmarshalJSONMap decodes raw JSON bytes into a map; returns empty map on
// nil/empty input or decode failure.
func unmarshalJSONMap(data []byte) map[string]any {
	if len(data) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	if json.Unmarshal(data, &m) != nil {
		return map[string]any{}
	}
	return m
}

// parseAbilities decodes raw JSON bytes into a slice of CharacterAbility.
func parseAbilities(data []byte) []api.CharacterAbility {
	if len(data) == 0 {
		return []api.CharacterAbility{}
	}
	var abs []api.CharacterAbility
	if json.Unmarshal(data, &abs) != nil {
		return []api.CharacterAbility{}
	}
	return abs
}

func factToResponse(f statedb.WorldFact) api.FactResponse {
	return api.FactResponse{
		ID:           dbutil.FromPgtype(f.ID).String(),
		CampaignID:   dbutil.FromPgtype(f.CampaignID).String(),
		Fact:         f.Fact,
		Category:     f.Category,
		Source:       f.Source,
		SupersededBy: optionalUUIDString(f.SupersededBy),
		PlayerKnown:  f.PlayerKnown,
		CreatedAt:    timestamptzRFC3339(f.CreatedAt),
	}
}

func relationshipToResponse(r statedb.EntityRelationship) api.RelationshipResponse {
	return api.RelationshipResponse{
		ID:               dbutil.FromPgtype(r.ID).String(),
		CampaignID:       dbutil.FromPgtype(r.CampaignID).String(),
		SourceEntityType: r.SourceEntityType,
		SourceEntityID:   dbutil.FromPgtype(r.SourceEntityID).String(),
		TargetEntityType: r.TargetEntityType,
		TargetEntityID:   dbutil.FromPgtype(r.TargetEntityID).String(),
		RelationshipType: r.RelationshipType,
		Description:      r.Description.String,
		Strength:         optionalInt32Value(r.Strength),
		PlayerAware:      r.PlayerAware,
		CreatedAt:        timestamptzRFC3339(r.CreatedAt),
	}
}

func languageToResponse(l statedb.Language) api.LanguageResponse {
	return api.LanguageResponse{
		ID:          dbutil.FromPgtype(l.ID).String(),
		CampaignID:  dbutil.FromPgtype(l.CampaignID).String(),
		Name:        l.Name,
		Description: l.Description,
		PlayerKnown: l.PlayerKnown,
		CreatedAt:   timestamptzRFC3339(l.CreatedAt),
	}
}

func cultureToResponse(c statedb.Culture) api.CultureResponse {
	return api.CultureResponse{
		ID:             dbutil.FromPgtype(c.ID).String(),
		CampaignID:     dbutil.FromPgtype(c.CampaignID).String(),
		Name:           c.Name,
		LanguageID:     optionalUUIDString(c.LanguageID),
		BeliefSystemID: optionalUUIDString(c.BeliefSystemID),
		PlayerKnown:    c.PlayerKnown,
		CreatedAt:      timestamptzRFC3339(c.CreatedAt),
	}
}

func beliefSystemToResponse(b statedb.BeliefSystem) api.BeliefSystemResponse {
	return api.BeliefSystemResponse{
		ID:          dbutil.FromPgtype(b.ID).String(),
		CampaignID:  dbutil.FromPgtype(b.CampaignID).String(),
		Name:        b.Name,
		PlayerKnown: b.PlayerKnown,
		CreatedAt:   timestamptzRFC3339(b.CreatedAt),
	}
}

func economicSystemToResponse(e statedb.EconomicSystem) api.EconomicSystemResponse {
	return api.EconomicSystemResponse{
		ID:          dbutil.FromPgtype(e.ID).String(),
		CampaignID:  dbutil.FromPgtype(e.CampaignID).String(),
		Name:        e.Name,
		PlayerKnown: e.PlayerKnown,
		CreatedAt:   timestamptzRFC3339(e.CreatedAt),
	}
}

func mapLocationToResponse(l statedb.Location) api.MapLocationResponse {
	return api.MapLocationResponse{
		ID:            dbutil.FromPgtype(l.ID).String(),
		CampaignID:    dbutil.FromPgtype(l.CampaignID).String(),
		Name:          l.Name,
		Description:   l.Description.String,
		Region:        l.Region.String,
		LocationType:  l.LocationType.String,
		PlayerVisited: l.PlayerVisited,
		PlayerKnown:   l.PlayerKnown,
	}
}

func optionalUUIDString(id pgtype.UUID) *string {
	if !id.Valid {
		return nil
	}
	s := dbutil.FromPgtype(id).String()
	return &s
}

func optionalInt32Value(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	i := int(v.Int32)
	return &i
}

func timestamptzValue(ts pgtype.Timestamptz) time.Time {
	return ts.Time
}

func timestamptzRFC3339(ts pgtype.Timestamptz) string {
	return ts.Time.Format(time.RFC3339)
}
