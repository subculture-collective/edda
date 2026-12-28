package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// PlayerRecords is the saved campaign data a player reads beside the narrative:
// the current character, what that character carries and the campaign's quests.
type PlayerRecords struct {
	// Character is nil when the campaign has no character.
	Character *CharacterRecord
	Inventory []domain.Item
	// Quests holds every quest, finished ones too, oldest first.
	Quests []QuestRecord
}

// CharacterRecord is the current character as its sheet shows it.
type CharacterRecord struct {
	domain.PlayerCharacter
	RulesVersion string
	// Location is the current location's name, or empty without one.
	Location string
	// Sheet is the server-derived sheet of an SRD 5.2.1 character. It is nil
	// for other rules, and when SheetError says why it could not be derived.
	Sheet      *srd521.CharacterSheet
	SheetError error
	// Waiting is the choice that the character's last roll left open, or nil.
	Waiting *WaitingChoice
	// Crunch holds the feats and skill points in a crunch campaign. It is nil in
	// other rules modes, and without a database to read them from.
	Crunch *Allocations
}

// QuestRecord is a quest with its objectives in order.
type QuestRecord struct {
	domain.Quest
	Objectives     []domain.QuestObjective
	Notes, History []QuestEntry
}

// QuestEntry is a saved note or history snapshot, newest first.
type QuestEntry struct {
	CreatedAt time.Time
	Text      string
}

// PlayerItemProperties returns the item fields visible in both player clients.
func PlayerItemProperties(raw []byte) map[string]any {
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return map[string]any{}
	}
	delete(fields, srd521.MagicMouthItemKey)
	delete(fields, srd521.MagicMouthEventsKey)
	delete(fields, srd521.InstantSummonsObjectKey)
	delete(fields, srd521.InstantSummonsGemKey)
	delete(fields, srd521.ScriptItemKey)
	delete(fields, srd521.ItemRegeneratedKey)
	delete(fields, srd521.ItemReadyKey)
	delete(fields, srd521.ItemLeftKey)
	delete(fields, srd521.ItemDawnsKey)
	delete(fields, srd521.BookStudyKey)
	delete(fields, srd521.BookSpentKey)
	delete(fields, srd521.FalsePotionKey)
	// WizardBookHint names the spells of a book the character can read.
	delete(fields, srd521.BookSpellsKey)
	delete(fields, srd521.BookReadersKey)
	// Only whoever is attuned to an item knows its charges. A Wand of Magic
	// Detection tells its user what is left.
	if item, ok := srd521.ReadMagicItem(raw); ok && (srd521.MaxCharges(item.Family) > 0 || srd521.IsSpellItem(item.Family)) {
		if !item.Attuned && item.Family != srd521.WandOfMagicDetectionID {
			delete(fields, srd521.ItemChargesKey)
		}
		delete(fields, srd521.ItemRechargedKey)
	} else if ok && item.Family == srd521.BeltOfDwarvenkindID {
		delete(fields, srd521.ItemRechargedKey)
	}
	return fields
}

// LoadPlayerRecords reads the campaign's records. database may be nil, which
// leaves out feats and skill points, and an SRD sheet's saved effects and
// exploration choices.
func LoadPlayerRecords(ctx context.Context, queries statedb.Querier, database statedb.DBTX, campaignID uuid.UUID) (*PlayerRecords, error) {
	pgID := dbutil.ToPgtype(campaignID)
	campaign, err := queries.GetCampaignByID(ctx, pgID)
	if err != nil {
		return nil, fmt.Errorf("read campaign: %w", err)
	}
	records := &PlayerRecords{}

	characters, err := queries.GetPlayerCharacterByCampaign(ctx, pgID)
	if err != nil {
		return nil, fmt.Errorf("read character: %w", err)
	}
	if len(characters) > 0 {
		// The same current character the turn loader acts as: the newest.
		pc := characters[len(characters)-1]
		character := &CharacterRecord{PlayerCharacter: playerCharacterToDomain(pc), RulesVersion: campaign.RulesVersion}
		if pc.CurrentLocationID.Valid {
			location, err := queries.GetLocationByID(ctx, statedb.GetLocationByIDParams{ID: pc.CurrentLocationID, CampaignID: pgID})
			if err != nil {
				return nil, fmt.Errorf("read character location: %w", err)
			}
			character.Location = location.Name
		}
		if campaign.RulesVersion == string(domain.RulesVersionSRD521) {
			character.Sheet, character.SheetError = ProjectCharacterSheet(ctx, database, pc)
			if database != nil && character.SheetError == nil {
				if character.Waiting, err = ReadWaitingChoice(ctx, database, campaignToDomain(campaign), character.PlayerCharacter); err != nil {
					return nil, fmt.Errorf("read waiting choice: %w", err)
				}
			}
		}
		if campaign.RulesMode == string(domain.RulesModeCrunch) && database != nil {
			if character.Crunch, err = loadAllocations(ctx, database, character.ID); err != nil {
				return nil, err
			}
		}
		records.Character = character

		items, err := queries.ListItemsByPlayer(ctx, statedb.ListItemsByPlayerParams{CampaignID: pgID, PlayerCharacterID: pc.ID})
		if err != nil {
			return nil, fmt.Errorf("read inventory: %w", err)
		}
		reader, err := WithSpellbook(ctx, database, pc)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			view := itemToDomain(item)
			view.CanUnpack, view.ClothingTraits = EquipmentHints(ctx, database, campaign, pc, item)
			view.CanConsult = BookHint(ctx, database, campaign, pc, item)
			view.CanChangeArmor = ArmorHint(ctx, database, campaign, pc, item)
			for _, spell := range ItemSpells(pc, item) {
				cast := domain.ItemCastOption{ID: spell.ID, Label: spell.Label, Required: spell.ChoiceRequired}
				if len(spell.SlotLevels) > 0 {
					cast.Level = spell.SlotLevels[0]
				}
				if len(spell.SlotLevels) > 1 {
					cast.Levels = spell.SlotLevels
				}
				for _, choice := range spell.Choices {
					cast.Options = append(cast.Options, choice.ID)
				}
				view.Casts = append(view.Casts, cast)
			}
			if copying := SpellbookCopyHint(reader, item); copying != nil {
				view.SpellbookCopy = SpellbookCopyText(*copying)
			}
			view.BookWork = WizardBookLines(WizardBookHint(reader, item), db.FromPgUUID(item.ID))
			view.CanWrite = WritingHint(ctx, database, campaign, pc, item)
			view.ToolTasks = ToolHints(ctx, database, campaign, pc, item)
			records.Inventory = append(records.Inventory, view)
		}
	}

	quests, err := queries.ListQuestsByCampaign(ctx, pgID)
	if err != nil {
		return nil, fmt.Errorf("read quests: %w", err)
	}
	if len(quests) == 0 {
		return records, nil
	}
	ids := make([]pgtype.UUID, len(quests))
	for i, quest := range quests {
		ids[i] = quest.ID
	}
	objectives, err := queries.ListObjectivesByQuests(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read quest objectives: %w", err)
	}
	byQuest := make(map[uuid.UUID][]domain.QuestObjective, len(quests))
	for _, objective := range objectives {
		id := dbutil.FromPgtype(objective.QuestID)
		byQuest[id] = append(byQuest[id], questObjectiveToDomain(objective))
	}
	notes, err := queries.ListCampaignQuestNotes(ctx, pgID)
	if err != nil {
		return nil, fmt.Errorf("read quest notes: %w", err)
	}
	history, err := queries.ListCampaignQuestHistory(ctx, pgID)
	if err != nil {
		return nil, fmt.Errorf("read quest history: %w", err)
	}
	notesByQuest := make(map[pgtype.UUID][]QuestEntry)
	for _, n := range notes {
		notesByQuest[n.QuestID] = append(notesByQuest[n.QuestID], QuestEntry{n.CreatedAt.Time, n.Content})
	}
	historyByQuest := make(map[pgtype.UUID][]QuestEntry)
	for _, h := range history {
		historyByQuest[h.QuestID] = append(historyByQuest[h.QuestID], QuestEntry{h.CreatedAt.Time, h.Snapshot})
	}
	for _, quest := range quests {
		record := QuestRecord{Quest: questToDomain(quest)}
		record.Notes = notesByQuest[quest.ID]
		record.History = historyByQuest[quest.ID]
		record.Objectives = byQuest[record.ID]
		records.Quests = append(records.Quests, record)
	}
	return records, nil
}

func loadAllocations(ctx context.Context, database statedb.DBTX, characterID uuid.UUID) (*Allocations, error) {
	feats, err := ListCharacterFeats(ctx, database, characterID)
	if err != nil {
		return nil, fmt.Errorf("read feats: %w", err)
	}
	skills, err := ListCharacterSkills(ctx, database, characterID)
	if err != nil {
		return nil, fmt.Errorf("read skills: %w", err)
	}
	return &Allocations{Feats: feats, Skills: skills}, nil
}

// FormatCampaignTime writes a campaign clock value, in seconds, as the web
// client does.
func FormatCampaignTime(seconds int) string {
	return fmt.Sprintf("Day %d, %02d:%02d:%02d", seconds/86400+1, seconds/3600%24, seconds/60%60, seconds%60)
}

// ErrSheetLoadFailed marks a ProjectCharacterSheet error from inside the
// server. Its text can name tables, hosts and credentials, so it is for logs
// only. Every other error from there says what is wrong with the saved build
// and may be shown to the player.
var ErrSheetLoadFailed = errors.New("load character sheet")

// ProjectCharacterSheet derives the sheet of a saved SRD 5.2.1 character as
// every client shows it: the rules projection, the saved conditions and, when
// database is not nil, the active spell effects and exploration choices. It
// returns no sheet with an error.
func ProjectCharacterSheet(ctx context.Context, database statedb.DBTX, pc statedb.PlayerCharacter) (*srd521.CharacterSheet, error) {
	pc, err := WithSpellbook(ctx, database, pc)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSheetLoadFailed, err)
	}
	sheet, err := srd521.Project(pc.Stats, int(pc.Level), int(pc.Hp), int(pc.MaxHp), int(pc.Experience))
	if errors.Is(err, srd521.ErrCoverageUnavailable) {
		return nil, fmt.Errorf("%w: %w", ErrSheetLoadFailed, err)
	}
	if err != nil {
		return nil, err
	}
	if c := sheet.Concentration; c != nil {
		c.SpellLabel = srd521.ConcentrationLabel(c.Spell)
	}
	if err := addClassOptions(sheet, pc); err != nil {
		return nil, err
	}
	actorForLore := playerCharacterToDomain(pc)
	projectLoreChoices(sheet, pc.Stats, actorForLore.CurrentLocationID)
	sheet.Fall = PendingFall(pc.Stats)
	sheet.SaveDamage = PendingSaveDamage(pc.Stats)
	sheet.DeathSaves = ZeroHPState(pc.Stats, int(pc.Hp))
	sheet.Prone = ReadConditions(pc.Stats).IsProne()
	if database != nil {
		if err := applySavedEffects(ctx, database, pc, sheet); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSheetLoadFailed, err)
		}
		if sheet.Economy, err = ReadSheetEconomy(ctx, database, dbutil.FromPgtype(pc.CampaignID), playerCharacterToDomain(pc)); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSheetLoadFailed, err)
		}
		if sheet.Transports, err = ReadSheetTransports(ctx, database, dbutil.FromPgtype(pc.CampaignID), dbutil.FromPgtype(pc.ID)); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSheetLoadFailed, err)
		}
		if sheet.Crafting, err = ReadSheetCrafting(ctx, database, dbutil.FromPgtype(pc.CampaignID), playerCharacterToDomain(pc)); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSheetLoadFailed, err)
		}
		encounter, loadErr := ReadEncounter(ctx, database, dbutil.FromPgtype(pc.CampaignID))
		if loadErr != nil {
			return nil, fmt.Errorf("%w: %w", ErrSheetLoadFailed, loadErr)
		}
		if encounter != nil && encounter.Status == "active" {
			for _, a := range encounter.Actors {
				if a.Player && a.ID == dbutil.FromPgtype(pc.ID) {
					sheet.Prone = a.Has(srd521.ConditionProne)
				}
			}
		}
	}
	return sheet, nil
}

// addClassOptions lists the classes that an earned level can be taken in.
func addClassOptions(sheet *srd521.CharacterSheet, pc statedb.PlayerCharacter) error {
	if pc.Level >= 20 || sheet.Progression.CurrentXP < sheet.Progression.NextLevelXP {
		return nil
	}
	// A first Fighter or Cleric record moves onto the class record with it.
	stats, changed, err := srd521.UpgradeLegacyRecord(pc.Stats, int(pc.Level))
	if err != nil {
		return nil // the preview says why this record can't advance
	}
	view := sheet
	if changed {
		if view, err = srd521.Project(stats, int(pc.Level), int(pc.Hp), int(pc.MaxHp), int(pc.Experience)); err != nil {
			return err
		}
	}
	var saved struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &saved); err != nil {
		return err
	}
	sheet.ClassOptions = srd521.ClassOptions(saved.Build, view, int(pc.Level))
	return nil
}

func projectDragonBreathRecipient(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, sheet *srd521.CharacterSheet, now int) error {
	grant, err := readDragonBreathGrant(ctx, database, campaign, recipient, now, false)
	if err != nil || grant == nil {
		return err
	}
	if sheet.Spellcasting == nil {
		sheet.Spellcasting = &srd521.Spellcasting{}
	}
	action := srd521.Spell{
		ID: srd521.DragonsBreathSpell, Label: "Dragon's Breath", GrantedAction: true,
		Playable: true, ComponentsAvailable: true, Components: []string{}, SlotLevels: []int{},
		SourceID: srd521.SourceID(srd521.DragonsBreathSpell), ChoiceRequired: true,
		Choices: []srd521.SpellChoice{{ID: srd521.CohortRepeat, Label: "Exhale (Magic action; no slot)", Slotless: true}},
	}
	for i, spell := range sheet.Spellcasting.Spells {
		if spell.ID == action.ID {
			if !spell.Playable || !spell.Prepared {
				sheet.Spellcasting.Spells[i] = action
			}
			return nil
		}
	}
	sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, action)
	return nil
}

// applySavedEffects adds the effects and choices at the campaign's current time.
func applySavedEffects(ctx context.Context, database statedb.DBTX, pc statedb.PlayerCharacter, sheet *srd521.CharacterSheet) error {
	campaignID, actor := dbutil.FromPgtype(pc.CampaignID), playerCharacterToDomain(pc)
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil {
		return fmt.Errorf("read spell clock: %w", err)
	}
	var cast struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &cast) == nil {
		srd521.AddItemFollowUps(sheet, cast.Build, now)
		srd521.AddGlobeUses(sheet, cast.Build, actor.ID.String(), now)
	}
	if err := projectCircleKnowledge(ctx, database, campaignID, actor, sheet); err != nil {
		return err
	}
	projectContactChoices(pc.Stats, now, sheet)
	projectDeadChoices(pc.Stats, now, sheet)
	if err := projectGlibnessChoices(ctx, database, campaignID, pc.Stats, now, sheet); err != nil {
		return err
	}
	stress, err := srd521.DecodeWishStress(pc.Stats)
	if err != nil {
		return err
	}
	if stress != nil {
		srd521.AddWishRest(sheet, stress)
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "wish-stress", Label: stress.Text(now), SourceID: srd521.SourceID(srd521.WishSpell)})
	}
	srd521.DropEmptyFollowUps(sheet)
	if err := ProjectScryingOrb(ctx, database, campaignID, actor, sheet, now); err != nil {
		return err
	}
	if err := ProjectClairvoyanceOrb(ctx, database, campaignID, actor, sheet, now); err != nil {
		return err
	}
	if err := ProjectScriptRead(ctx, database, domain.Campaign{ID: campaignID}, actor, sheet, now); err != nil {
		return err
	}
	if err := ProjectScriptDismiss(ctx, database, domain.Campaign{ID: campaignID}, actor, sheet, now); err != nil {
		return err
	}
	if err := projectStoryMagic(ctx, database, campaignID, actor, sheet, now); err != nil {
		return err
	}
	projectAstral(pc.Stats, sheet)
	if err := projectMindSpike(ctx, database, campaignID, actor, sheet, now); err != nil {
		return err
	}
	if err := projectUndead(ctx, database, campaignID, actor.ID, sheet, now); err != nil {
		return err
	}
	if err := projectFleeting(ctx, database, campaignID, actor.ID, sheet, now); err != nil {
		return err
	}
	if err := projectFamiliar(ctx, database, campaignID, actor, sheet); err != nil {
		return err
	}
	if err := ApplyFaithAC(ctx, database, campaignID, actor.ID, now, sheet); err != nil {
		return fmt.Errorf("apply Shield of Faith: %w", err)
	}
	sheet.Light = readLightEffect(pc.Stats)
	if err := ApplyLight(ctx, database, campaignID, actor.ID, now, sheet); err != nil {
		return fmt.Errorf("apply Light: %w", err)
	}
	// An active Innate Sorcery or Dragon Wings is listed at the campaign's current time.
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) == nil {
		srd521.ApplyInnateSorcery(envelope.Build, sheet, now)
		srd521.ApplyDragonWings(envelope.Build, sheet, now)
		srd521.ShowWildShapeTime(sheet, envelope.Build, now)
		srd521.ApplyDraconicFlight(envelope.Build, sheet, now)
		srd521.ProjectHolyNimbus(sheet, envelope.Build, now)
		srd521.ProjectDivineSense(sheet, envelope.Build, now)
	}
	weather, err := ReadScenePrecipitation(ctx, database, campaignID, actor.CurrentLocationID)
	if err != nil {
		return err
	}
	if weather.Heavy() {
		sources := []srd521.PerceptionSource{srd521.PrecipitationPerception(weather.Mode)}
		enhanced, err := EnhanceAbilityCastID(ctx, database, campaignID, actor.ID, "wisdom", now)
		if err != nil {
			return err
		}
		if enhanced != "" {
			sources = append(sources, srd521.PerceptionSource{Label: srd521.EnhanceAdvantage, SourceID: srd521.EnhanceSource, Effect: srd521.PerceptionAdvantage})
		}
		if item, has := sheet.ItemAdvantage("perception"); has {
			sources = append(sources, srd521.PerceptionSource{Label: item.Label, SourceID: item.SourceID, Effect: srd521.PerceptionAdvantage})
		}
		sheet.PassivePerception = srd521.ProjectPassivePerception(sheet.Skills["perception"], sources...)
	}
	// Freedom of Movement slips a restraint for 5 feet of movement; a Ring of
	// Free Action does not.
	if free, ring := srd521.Unhindered(pc.Stats, now); free && !ring {
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: srd521.FreedomOfMovementSpell, Label: "Freedom of Movement", SourceID: srd521.SourceID(srd521.FreedomOfMovementSpell), Playable: true})
	}
	if err := ApplySpeciesActions(ctx, database, campaignID, actor, sheet, now); err != nil {
		return fmt.Errorf("read species actions: %w", err)
	}
	if err := projectFailedSave(ctx, database, campaignID, actor.ID, pc.Stats, sheet, now); err != nil {
		return fmt.Errorf("read failed save: %w", err)
	}
	if err := ApplyClassActions(ctx, database, campaignID, actor, sheet, now); err != nil {
		return fmt.Errorf("read class actions: %w", err)
	}
	if err := ApplyExploration(ctx, database, domain.Campaign{ID: campaignID}, actor, sheet); err != nil {
		return fmt.Errorf("read exploration choices: %w", err)
	}
	if err := projectDragonBreathRecipient(ctx, database, campaignID, actor.ID, sheet, now); err != nil {
		return err
	}
	return nil
}

// EquipmentHints derives inventory controls from the same owner and preview
// used by confirmation. Failed reads leave the inventory usable without actions.
func EquipmentHints(ctx context.Context, db statedb.DBTX, campaign statedb.Campaign, pc statedb.PlayerCharacter, item statedb.Item) (bool, []string) {
	if campaign.RulesVersion != string(domain.RulesVersionSRD521) || item.CampaignID != campaign.ID || item.PlayerCharacterID != pc.ID || item.Quantity < 1 {
		return false, nil
	}
	id := ReadItemIdentity(item.Properties)
	if id.Unreadable {
		return false, nil
	}
	if traits := srd521.ClothingTraits(id.Identity); len(traits) > 0 {
		return false, traits
	}
	if db == nil || OwnedPack(item.Properties, item.ItemType, item.Rarity, int(item.Quantity), item.Equipped) == nil {
		return false, nil
	}
	action, err := PrepareStoredAction(ctx, db, campaignToDomain(campaign), playerCharacterToDomain(pc), ActionIntent{ActorID: dbutil.FromPgtype(pc.ID), Kind: srd521.ItemUse, EntryID: dbutil.FromPgtype(item.ID).String() + ":unpack"}, false)
	return err == nil && action != nil && action.Preview != nil && action.Preview.Available, nil
}
