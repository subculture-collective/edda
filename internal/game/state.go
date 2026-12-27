package game

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
)

// CampaignTime represents the in-game clock for a campaign.
type CampaignTime struct {
	Day    int
	Hour   int
	Minute int
}

// GameState is a snapshot of campaign data needed for the LLM context window.
type GameState struct {
	Campaign                   domain.Campaign
	Player                     domain.PlayerCharacter
	CurrentLocation            domain.Location
	CurrentLocationConnections []domain.LocationConnection
	NearbyNPCs                 []domain.NPC
	ActiveQuests               []domain.Quest
	ActiveQuestObjectives      map[uuid.UUID][]domain.QuestObjective
	PlayerInventory            []domain.Item
	WorldFacts                 []domain.WorldFact
	Time                       *CampaignTime
	RulesMode                  string
	CombatActive               bool
	ActiveCombatState          json.RawMessage
	// AskedCheck is the check an SRD 5.2.1 storyteller asked for last turn.
	AskedCheck *AskedCheck
	// StagedFight is the fight the storyteller staged and nobody has started.
	StagedFight *StagedFight
	// AskedPayment is the price the storyteller named and nobody has paid.
	AskedPayment *AskedPayment
	// GoodsOnOffer is what the storyteller put on offer at this location.
	GoodsOnOffer *GoodsOnOffer
	// HeldItems lists by person what each carries for the character.
	HeldItems map[uuid.UUID][]string
	// SceneEffects are the magical effects on an SRD 5.2.1 character that the
	// scene has to show, such as Invisibility.
	SceneEffects []string
	// SceneObjects are the things at an SRD 5.2.1 character's place that spells can
	// aim at (docs/scene-objects.md).
	SceneObjects []string
}

// CreateCampaignParams holds parameters for creating a new campaign.
type CreateCampaignParams struct {
	RulesVersion domain.RulesVersion
	Name         string
	Description  string
	Genre        string
	Tone         string
	Themes       []string
	UserID       uuid.UUID
}

// StateManager provides campaign-level composite operations over the database.
type StateManager interface {
	// GetOrCreateDefaultUser returns the default single-player user,
	// creating one if none exists.
	GetOrCreateDefaultUser(ctx context.Context) (*domain.User, error)

	// CreateCampaign creates a new campaign.
	CreateCampaign(ctx context.Context, params CreateCampaignParams) (*domain.Campaign, error)

	// GatherState assembles all relevant campaign state in one call,
	// returning a snapshot suitable for LLM context construction.
	GatherState(ctx context.Context, campaignID uuid.UUID) (*GameState, error)

	// SaveSessionLog persists a turn's session log entry.
	SaveSessionLog(ctx context.Context, log domain.SessionLog) error

	// ListRecentSessionLogs returns the most recent session log entries for a campaign.
	ListRecentSessionLogs(ctx context.Context, campaignID uuid.UUID, limit int) ([]domain.SessionLog, error)

	// GetCampaignByID returns the campaign for the given ID.
	GetCampaignByID(ctx context.Context, campaignID uuid.UUID) (*domain.Campaign, error)
}
