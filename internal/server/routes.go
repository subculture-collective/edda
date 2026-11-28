package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/export"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/journal"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/llmaccess"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/saves"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

func NewRouterWithProvider(logger logging.Logger, gameEngine engine.GameEngine, queries statedb.Querier, provider llm.Provider, pool *pgxpool.Pool, defaultUserID uuid.UUID, cfg config.Config, saveStore *saves.Store) http.Handler {
	return NewRouterWithProviders(logger, gameEngine, queries, provider, provider, provider, pool, defaultUserID, cfg, saveStore)
}

// NewRouterWithProviders routes world creation and journal summaries independently
// of other startup requests. A missing workflow provider uses the default.
func NewRouterWithProviders(logger logging.Logger, gameEngine engine.GameEngine, queries statedb.Querier, provider, worldgenProvider, summaryProvider llm.Provider, pool *pgxpool.Pool, defaultUserID uuid.UUID, cfg config.Config, saveStore *saves.Store) http.Handler {
	return newRouter(logger, gameEngine, queries, provider, worldgenProvider, summaryProvider, pool, defaultUserID, cfg, saveStore, nil)
}

// NewRouterWithAccess is the production router: every model call resolves its
// provider from the signed-in account through access, routes that need a model
// refuse accounts without one, and /me/llm-provider manages the account's own.
func NewRouterWithAccess(logger logging.Logger, gameEngine engine.GameEngine, queries statedb.Querier, access *llmaccess.API, pool *pgxpool.Pool, defaultUserID uuid.UUID, cfg config.Config, saveStore *saves.Store) http.Handler {
	return newRouter(logger, gameEngine, queries, access.Resolver.Provider(llm.FlowDefault), access.Resolver.Provider(llm.FlowWorldgen), access.Resolver.Provider(llm.FlowSummary), pool, defaultUserID, cfg, saveStore, access)
}

func newRouter(logger logging.Logger, gameEngine engine.GameEngine, queries statedb.Querier, provider, worldgenProvider, summaryProvider llm.Provider, pool *pgxpool.Pool, defaultUserID uuid.UUID, cfg config.Config, saveStore *saves.Store, access *llmaccess.API) http.Handler {
	if worldgenProvider == nil {
		worldgenProvider = provider
	}
	if summaryProvider == nil {
		summaryProvider = provider
	}
	handlerLogger := logging.WithPrefix(logger, "handlers")
	logger = logging.WithPrefix(logger, "server")
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(loggingMiddleware(logger))
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:*", "http://127.0.0.1:*", "https://gm.subcult.tv", "http://gm.subcult.tv", "https://edda.subcult.tv"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	campaignH := &handlers.CampaignHandlers{Engine: gameEngine, Queries: queries, Logger: handlerLogger, Pool: pool}
	charH := &handlers.CharacterHandlers{Queries: queries, Logger: handlerLogger, Pool: pool}
	worldH := &handlers.WorldHandlers{Queries: queries, Logger: handlerLogger}
	actionH := &handlers.ActionHandlers{Engine: gameEngine, Queries: queries, Provider: provider, Logger: handlerLogger, TurnTimeout: cfg.LLM.Ollama.RequestTimeout()}
	startupH := handlers.NewStartupHandlers(provider, queries, handlerLogger, pool)
	startupH.WorldgenProvider = worldgenProvider
	registerAPIRoutes(logger, r, campaignH, charH, worldH, actionH, startupH, pool, defaultUserID, cfg, saveStore, summaryProvider, access)
	return r
}

func registerAPIRoutes(logger logging.Logger, r chi.Router, campaignH *handlers.CampaignHandlers, charH *handlers.CharacterHandlers, worldH *handlers.WorldHandlers, actionH *handlers.ActionHandlers, startupH *handlers.StartupHandlers, pool *pgxpool.Pool, defaultUserID uuid.UUID, cfg config.Config, saveStore *saves.Store, provider llm.Provider, access *llmaccess.API) {
	// needsModel guards routes that call a model, so an account without a
	// provider gets "connect a model provider" instead of a model error.
	needsModel := func(next http.Handler) http.Handler { return next }
	if access != nil {
		needsModel = access.RequireProvider
	}
	var authMW auth.AuthMiddleware
	// One instance per server: tickets and open sockets are tracked in memory.
	wsSessions := auth.NewWebSocketSessions()
	if cfg.Server.JWTSecret != "" {
		authMW = auth.NewJWTMiddleware(cfg.Server.JWTSecret, campaignH.Queries, wsSessions)
	} else {
		authMW = auth.NewNoOpMiddleware(defaultUserID)
	}

	r.Route("/api", func(r chi.Router) {
		r.Use(disableCacheMiddleware)
		r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(logger, w, http.StatusOK, map[string]any{"status": "ok", "engine_ready": campaignH != nil && campaignH.Engine != nil})
		})
		r.Route("/v1", func(r chi.Router) {
			if cfg.Server.JWTSecret != "" {
				r.Route("/auth", func(r chi.Router) {
					authH := auth.NewAuthHandlers(auth.NewDBAuthQuerier(pool), campaignH.Queries, wsSessions, cfg.Server.JWTSecret).
						WithReservedEmails(cfg.Server.OwnerEmails)
					if cfg.Server.AllowRegistration {
						r.Post("/register", authH.Register)
					} else {
						r.Post("/register", func(w http.ResponseWriter, _ *http.Request) {
							writeJSON(logger, w, http.StatusForbidden, map[string]any{"error": "registration is closed"})
						})
					}
					r.Post("/login", authH.Login)
					r.Post("/logout", authH.Logout)
				})
			}
			r.Group(func(r chi.Router) {
				r.Use(authMW.Authenticate)
				if cfg.Server.JWTSecret != "" {
					authH := auth.NewAuthHandlers(auth.NewDBAuthQuerier(pool), campaignH.Queries, wsSessions, cfg.Server.JWTSecret)
					r.Get("/auth/me", authH.Me)
					r.Post("/auth/ws-ticket", wsSessions.IssueTicket)
				}
				if access != nil {
					access.Routes(r)
				}
				r.Route("/campaigns", func(r chi.Router) {
					r.Get("/", campaignH.ListCampaigns)
					r.Post("/", campaignH.CreateCampaign)
					r.Route("/start", func(r chi.Router) {
						r.Use(needsModel)
						r.Post("/campaign-interview", startupH.StartCampaignInterview)
						r.Post("/campaign-interview/{sessionID}", startupH.StepCampaignInterview)
						r.Post("/proposals", startupH.GenerateCampaignProposals)
						r.Post("/name", startupH.GenerateCampaignName)
						r.Post("/character-interview", startupH.StartCharacterInterview)
						r.Post("/character-interview/{sessionID}", startupH.StepCharacterInterview)
						r.Post("/world", startupH.BuildWorld)
					})
					r.Route("/{id}", func(r chi.Router) {
						r.Use(campaignH.RequireOwnership)
						r.Get("/", campaignH.GetCampaign)
						r.Put("/", campaignH.UpdateCampaign)
						r.Delete("/", campaignH.DeleteCampaign)
						r.Get("/history", campaignH.GetSessionHistory)
						r.Get("/character", charH.GetCharacter)
						r.Put("/character/name", charH.RenameCharacter)
						r.Get("/character/action-preview", charH.PreviewAction)
						r.Post("/character/action-preview", charH.PreviewTextAction)
						r.Post("/character/fall", actionH.DeclareFall)
						r.Post("/economy/charges", actionH.OpenCharge)
						r.Post("/economy/offers", actionH.OpenOffer)
						r.Post("/economy/valuables", actionH.OpenValuable)
						r.Post("/economy/lifestyle-periods", actionH.OpenLifestylePeriod)
						r.Post("/economy/inclusion-marks", actionH.MarkInclusion)
						r.Delete("/economy/records/{record}", actionH.WithdrawEconomyRecord)
						r.Post("/economy/magic-item-policy", actionH.OpenMagicPolicy)
						r.Get("/economy/magic-item-guide", actionH.MagicItemGuide)
						r.Post("/transport/animals", actionH.DeclareTransport(srd521.TransportAnimal))
						r.Post("/transport/drawn-vehicles", actionH.DeclareTransport(srd521.TransportDrawnVehicle))
						r.Post("/transport/vessels", actionH.DeclareTransport(srd521.TransportVessel))
						r.Post("/transport/barding", actionH.DeclareBarding)
						r.Post("/transport/vessels/{vessel}/berth", actionH.SetVesselBerth)
						r.Post("/transport/vessels/{vessel}/damage", actionH.DamageVessel)
						r.Delete("/transport/records/{record}", actionH.WithdrawTransport)
						r.Get("/action-suggestions", charH.SuggestActions)
						r.Get("/character/inventory", charH.GetCharacterInventory)
						r.Get("/character/abilities", charH.GetCharacterAbilities)
						r.Get("/character/feats", charH.GetCharacterFeats)
						r.Get("/character/skills", charH.GetCharacterSkills)
						r.Get("/locations", worldH.ListLocations)
						r.Get("/locations/{lid}", worldH.GetLocation)
						r.Put("/locations/{lid}/routes/{to}", actionH.DeclareRoute)
						r.Get("/npcs/encountered", worldH.ListEncounteredNPCs)
						r.Get("/npcs", worldH.ListNPCs)
						r.Get("/npcs/{nid}/dialogue", worldH.GetNPCDialogue)
						r.Get("/npcs/{nid}", worldH.GetNPC)
						r.Get("/quests", worldH.ListQuests)
						r.Get("/quests/{qid}", worldH.GetQuest)
						r.Get("/quests/{qid}/notes", worldH.ListQuestNotes)
						r.Post("/quests/{qid}/notes", worldH.CreateQuestNote)
						r.Delete("/quests/{qid}/notes/{noteID}", worldH.DeleteQuestNote)
						r.Get("/quests/{qid}/history", worldH.ListQuestHistory)
						r.Get("/facts", worldH.ListKnownFacts)
						r.Get("/relationships", worldH.ListAwareRelationships)
						r.Get("/codex/languages", worldH.ListKnownLanguages)
						r.Get("/codex/cultures", worldH.ListKnownCultures)
						r.Get("/codex/beliefs", worldH.ListKnownBeliefSystems)
						r.Get("/codex/economies", worldH.ListKnownEconomicSystems)
						r.Get("/map", worldH.GetMapData)
						r.With(needsModel).Post("/action", actionH.ProcessAction)
						r.With(needsModel).Post("/action/confirm", actionH.ConfirmAction)
						r.Get("/action", actionH.GetActionReceipt)
						r.Get("/ws", actionH.HandleWebSocket)
						savesH := saves.NewHandlers(saveStore)
						r.Post("/saves", savesH.ManualSave)
						r.Get("/saves", savesH.ListSaves)
						r.Post("/start-over", savesH.StartOver)
						r.Get("/time", savesH.GetTime)
						exportH := export.NewHandlers(export.NewStore(pool))
						r.Get("/export/json", exportH.ExportJSON)
						r.Get("/export/transcript", exportH.ExportTranscript)
						r.Get("/export/character", exportH.ExportCharacterSheet)
						r.Get("/export/chapters", exportH.ExportChapters)
						journalStore := journal.NewStore(pool)
						journalH := journal.NewHandlersWithSummarizer(journalStore, journal.NewSummarizer(provider, journalStore))
						r.Route("/journal", func(r chi.Router) {
							r.Get("/chapters", journalH.ListChapters)
							r.With(needsModel).Post("/chapters", journalH.GenerateChapter)
							r.Get("/reminder", journalH.GetReturnReminder)
							r.Get("/summaries", journalH.ListSummaries)
							r.Get("/entries", journalH.ListEntries)
							r.Post("/entries", journalH.CreateEntry)
							r.Delete("/entries/{eid}", journalH.DeleteEntry)
							r.With(needsModel).Post("/summarize", journalH.Summarize)
						})
					})
				})
			})
		})
	})
}

func disableCacheMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0, s-maxage=0")
		headers.Set("Pragma", "no-cache")
		headers.Set("Expires", "0")
		headers.Set("Surrogate-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(logger logging.Logger, w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		logger.Error("encode json response", "error", err)
	}
}

func loggingMiddleware(logger logging.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)
			logger.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration", time.Since(start).Round(time.Millisecond),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}
