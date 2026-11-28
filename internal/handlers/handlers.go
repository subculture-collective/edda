package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// CampaignHandlers handles campaign CRUD and session history.
type CampaignHandlers struct {
	Engine  engine.GameEngine
	Queries statedb.Querier
	Logger  logging.Logger
	Pool    db.DBTX
}

// CharacterHandlers handles character data, feats, and skills.
type CharacterHandlers struct {
	Queries statedb.Querier
	Logger  logging.Logger
	Pool    db.DBTX
}

// WorldHandlers handles NPCs, locations, quests, facts, codex, relationships, and map.
type WorldHandlers struct {
	Queries statedb.Querier
	Logger  logging.Logger
}

// ActionHandlers handles turn processing and WebSocket connections.
type ActionHandlers struct {
	Engine      engine.GameEngine
	Queries     statedb.Querier
	Provider    llm.Provider
	Logger      logging.Logger
	TurnTimeout time.Duration
}

// StartupHandlers handles campaign creation wizard (interviews, proposals, world build).
type StartupHandlers struct {
	Provider         llm.Provider
	WorldgenProvider llm.Provider
	Queries          statedb.Querier
	Logger           logging.Logger
	Pool             db.DBTX
	// TrinketDice rolls the creation trinket; nil uses random dice.
	TrinketDice srd521.Dice
	sessions    *startupSessionStore
}

// NewStartupHandlers creates a StartupHandlers with an initialized session store.
func NewStartupHandlers(provider llm.Provider, queries statedb.Querier, logger logging.Logger, pool db.DBTX) *StartupHandlers {
	if logger == nil {
		logger = logging.WrapCharmLogger(log.Default().WithPrefix("handlers"))
	}
	return &StartupHandlers{
		Provider: provider,
		Queries:  queries,
		Logger:   logger,
		Pool:     pool,
		sessions: newStartupSessionStore(),
	}
}

// writeJSON writes a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Default().WithPrefix("handlers").Error("writeJSON encode", "error", err)
	}
}

// writeError writes a JSON error response.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// campaignIDFromURL extracts and parses the campaign ID from the {id} URL parameter.
func campaignIDFromURL(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(chi.URLParam(r, "id"))
}
