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

func registerAPIRoutes(logger logging.Logger, r chi.Router, campaignH *handlers.CampaignHandlers, charH *handlers.CharacterHandlers, worldH *handlers.WorldHandlers, actionH *handlers.ActionHandlers, startupH *handlers.StartupHandlers, pool *pgxpool.Pool, defaultUserID uuid.UUID, cfg config.Config, saveStore *saves.Store, provider llm.Provider, access *llmaccess.API) (campaignRoutes *handlers.CampaignRoutes) {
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
						// The class options and the trinket roll call no model.
						r.Get("/creation-options", startupH.CreationOptions)
						r.Get("/trinket", startupH.PreviewCreationTrinket)
						r.Post("/trinket", startupH.RollCreationTrinket)
						models := r.With(needsModel)
						models.Post("/campaign-interview", startupH.StartCampaignInterview)
						models.Post("/campaign-interview/{sessionID}", startupH.StepCampaignInterview)
						models.Post("/proposals", startupH.GenerateCampaignProposals)
						models.Post("/name", startupH.GenerateCampaignName)
						models.Post("/character-interview", startupH.StartCharacterInterview)
						models.Post("/character-interview/{sessionID}", startupH.StepCharacterInterview)
						models.Post("/world", startupH.BuildWorld)
					})
					r.Route("/{id}", func(subtree chi.Router) {
						// Register through campaign, not subtree: it records which
						// rules versions each write route accepts.
						campaign := campaignH.CampaignRoutes(subtree)
						campaignRoutes = campaign
						campaign.Get("/", campaignH.GetCampaign)
						campaign.Put("/", handlers.LegacyRulesWrite, campaignH.UpdateCampaign)
						campaign.Delete("/", handlers.LegacyRulesWrite, campaignH.DeleteCampaign)
						campaign.Get("/history", campaignH.GetSessionHistory)
						campaign.Get("/character", charH.GetCharacter)
						// A name has no rules effect, and either rules version may need one.
						campaign.Put("/character/name", handlers.AnyRulesWrite, charH.RenameCharacter)
						campaign.Get("/character/action-preview", charH.PreviewAction)
						// Only prepares the one documented sheet check. The handler has no
						// execution path, so it stays open to SRD campaigns.
						campaign.Post("/character/action-preview", handlers.AnyRulesWrite, charH.PreviewTextAction)
						// GM rulings (this one, the economy, transport and crafting records
						// and travel routes) write server-owned SRD facts; the engine refuses them for
						// legacy campaigns itself.
						campaign.Post("/character/fall", handlers.AnyRulesWrite, actionH.DeclareFall)
						campaign.Post("/character/geas-violation", handlers.AnyRulesWrite, actionH.DeclareGeasViolation)
						campaign.Post("/rulings/travel-party", handlers.AnyRulesWrite, actionH.DeclareTravelParty)
						campaign.Put("/character/commune-nature", handlers.AnyRulesWrite, actionH.SetNatureRuling)
						campaign.Put("/character/magic-aura-touch", handlers.AnyRulesWrite, actionH.SetMagicAuraTouch)
						campaign.Put("/character/legend-lore", handlers.AnyRulesWrite, actionH.SetLegendLoreRuling)
						campaign.Put("/character/identify-touch", handlers.AnyRulesWrite, actionH.SetIdentifyRuling)
						campaign.Put("/character/familiar-touch", handlers.AnyRulesWrite, actionH.SetFamiliarTouch)
						campaign.Put("/character/contact-plane", handlers.AnyRulesWrite, actionH.SetContactRuling)
						campaign.Put("/character/speak-with-dead", handlers.AnyRulesWrite, actionH.SetSpeakDeadRuling)
						campaign.Put("/character/instant-summons", handlers.AnyRulesWrite, actionH.SetInstantSummonsRuling)
						campaign.Put("/character/mislead-operation", handlers.AnyRulesWrite, actionH.SetMisleadOperation)
						campaign.Put("/character/mislead-space", handlers.AnyRulesWrite, actionH.SetMisleadSpace)
						campaign.Put("/character/arcane-sword", handlers.AnyRulesWrite, actionH.SetArcaneSwordRuling)
						campaign.Put("/character/cantrip-ruling", handlers.AnyRulesWrite, actionH.SetCantripRuling)
						campaign.Put("/character/terrain-discovery", handlers.AnyRulesWrite, actionH.TerrainDiscoveryRuling)
						campaign.Put("/character/gaze-two-minds", handlers.AnyRulesWrite, actionH.SetGazeRuling)
						campaign.Put("/character/hallucinatory-terrain", handlers.AnyRulesWrite, actionH.HallucinatoryTerrainRuling)
						campaign.Put("/rulings/sphere-object-size", handlers.AnyRulesWrite, actionH.SetSphereObjectSize)
						campaign.Put("/rulings/space", handlers.AnyRulesWrite, actionH.DeclareSpace)
						campaign.Put("/character/magic-mouth", handlers.AnyRulesWrite, actionH.SetMagicMouthRuling)
						campaign.Put("/character/magic-mouth-trigger", handlers.AnyRulesWrite, actionH.SetMagicMouthObservation)
						campaign.Put("/character/private-sanctum", handlers.AnyRulesWrite, actionH.SetPrivateSanctumPlacement)
						campaign.Put("/character/minor-illusion", handlers.AnyRulesWrite, actionH.SetMinorIllusionRuling)
						campaign.Put("/character/dragon-scene", handlers.AnyRulesWrite, actionH.DragonScene)
						campaign.Put("/character/summon-dragon", handlers.AnyRulesWrite, actionH.SummonDragonPlacement)
						campaign.Put("/character/programmed-illusion", handlers.AnyRulesWrite, actionH.ProgrammedIllusionRuling)
						campaign.Put("/character/major-image", handlers.AnyRulesWrite, actionH.SetMajorImageRuling)
						campaign.Put("/character/major-image-move", handlers.AnyRulesWrite, actionH.SetMajorImageMoveRuling)
						campaign.Put("/character/silent-image", handlers.AnyRulesWrite, actionH.SetSilentImageRuling)
						campaign.Put("/character/disguise-self", handlers.AnyRulesWrite, actionH.SetDisguiseSelfRuling)
						campaign.Put("/character/seeming", handlers.AnyRulesWrite, actionH.SetSeemingRuling)
						campaign.Put("/character/seeming-audience", handlers.AnyRulesWrite, actionH.SetSeemingAudience)
						campaign.Put("/character/disguise-audience", handlers.AnyRulesWrite, actionH.SetDisguiseAudience)
						campaign.Put("/character/silent-image-move", handlers.AnyRulesWrite, actionH.SetSilentImageMoveRuling)
						campaign.Put("/character/teleportation-circle", handlers.AnyRulesWrite, actionH.SetCircleTeleport)
						campaign.Post("/character/teleportation-circle/floors", handlers.AnyRulesWrite, actionH.RegisterCircleFloor)
						campaign.Get("/character/teleportation-circle/floors", actionH.GetCircleAuthoring)
						campaign.Put("/character/programmed-discovery", handlers.AnyRulesWrite, actionH.ProgrammedDiscoveryAudience)
						campaign.Put("/character/scrying", handlers.AnyRulesWrite, actionH.SetScryingRuling)
						campaign.Put("/character/scrying-location", handlers.AnyRulesWrite, actionH.SetScryingLocation)
						campaign.Put("/character/scrying-view", handlers.AnyRulesWrite, actionH.SetScryingView)
						campaign.Put("/character/scrying-orb", handlers.AnyRulesWrite, actionH.SetScryingOrb)
						campaign.Put("/character/clairvoyance", handlers.AnyRulesWrite, actionH.SetClairvoyanceRuling)
						campaign.Put("/character/clairvoyance-view", handlers.AnyRulesWrite, actionH.SetClairvoyanceView)
						campaign.Put("/character/clairvoyance-orb", handlers.AnyRulesWrite, actionH.SetClairvoyanceOrb)
						campaign.Put("/character/arcane-eye", handlers.AnyRulesWrite, actionH.SetArcaneEyeRuling)
						campaign.Put("/character/alter-self", handlers.AnyRulesWrite, actionH.SetAlterSelfAppearanceRuling)
						campaign.Get("/character/druidic", actionH.Druidic)
						campaign.Post("/character/druidic", handlers.AnyRulesWrite, actionH.Druidic)
						campaign.Get("/character/body-age", actionH.BodyAge)
						campaign.Post("/character/body-age", handlers.AnyRulesWrite, actionH.BodyAge)
						campaign.Put("/character/surface-thought", handlers.AnyRulesWrite, actionH.SetSurfaceThought)
						campaign.Put("/character/spell-message", handlers.AnyRulesWrite, actionH.SpellMessage)
						campaign.Put("/character/words-of-creation-pair", handlers.AnyRulesWrite, actionH.SetWordsPair)
						campaign.Get("/character/beast-speech", actionH.BeastSpeech)
						campaign.Post("/character/beast-speech", handlers.AnyRulesWrite, actionH.BeastSpeech)
						campaign.Put("/character/beast-speech", handlers.AnyRulesWrite, actionH.BeastSpeech)
						campaign.Put("/character/spell-sending", handlers.AnyRulesWrite, actionH.SpellSending)
						campaign.Put("/character/illusory-script", handlers.AnyRulesWrite, actionH.SetScriptRuling)
						campaign.Put("/character/illusory-script-read", handlers.AnyRulesWrite, actionH.SetScriptRead)
						campaign.Put("/character/dispel-depiction", handlers.AnyRulesWrite, actionH.DeclareDispelDepiction)
						campaign.Post("/character/book-check", handlers.AnyRulesWrite, actionH.DeclareBookCheck)
						bookReview := actionH.BookStudyPrecondition(cfg.Server.JWTSecret)
						campaign.Get("/character/book-study-review", bookReview)
						campaign.Post("/character/book-study-review", handlers.AnyRulesWrite, bookReview)
						campaign.Put("/character/alignment-approval", handlers.AnyRulesWrite, actionH.SetAlignmentApproval)
						campaign.Put("/missile-wand/dawn", handlers.AnyRulesWrite, actionH.SetMissileDawn)
						campaign.Put("/backgrounds", handlers.AnyRulesWrite, actionH.PublishBackground)
						campaign.Post("/economy/charges", handlers.AnyRulesWrite, actionH.OpenCharge)
						campaign.Post("/economy/deckhand-agreements", handlers.AnyRulesWrite, actionH.OpenDeckhandAgreement)
						campaign.Get("/economy/deckhand-agreements/{record}", actionH.ReadDeckhandAgreement)
						campaign.Put("/economy/settlement", handlers.AnyRulesWrite, actionH.SetSettlement)
						campaign.Post("/economy/offers", handlers.AnyRulesWrite, actionH.OpenOffer)
						campaign.Post("/economy/valuables", handlers.AnyRulesWrite, actionH.OpenValuable)
						campaign.Post("/economy/lifestyle-periods", handlers.AnyRulesWrite, actionH.OpenLifestylePeriod)
						campaign.Post("/economy/inclusion-marks", handlers.AnyRulesWrite, actionH.MarkInclusion)
						campaign.Delete("/economy/records/{record}", handlers.AnyRulesWrite, actionH.WithdrawEconomyRecord)
						campaign.Post("/economy/magic-item-policy", handlers.AnyRulesWrite, actionH.OpenMagicPolicy)
						campaign.Get("/economy/magic-item-policy", actionH.ReadMagicPolicy)
						campaign.Get("/economy/magic-item-guide", actionH.MagicItemGuide)
						campaign.Get("/economy/magic-item-offer", actionH.ReadMagicOffer)
						campaign.Post("/economy/magic-item-offer", handlers.AnyRulesWrite, actionH.OpenBasicPotionOffer)
						campaign.Delete("/economy/magic-item-offer/{record}", handlers.AnyRulesWrite, actionH.WithdrawBasicMagicOffer)
						campaign.Post("/transport/animals", handlers.AnyRulesWrite, actionH.DeclareTransport(srd521.TransportAnimal))
						campaign.Post("/transport/drawn-vehicles", handlers.AnyRulesWrite, actionH.DeclareTransport(srd521.TransportDrawnVehicle))
						campaign.Post("/transport/vessels", handlers.AnyRulesWrite, actionH.DeclareTransport(srd521.TransportVessel))
						campaign.Post("/transport/barding", handlers.AnyRulesWrite, actionH.DeclareBarding)
						campaign.Post("/transport/vessels/{vessel}/berth", handlers.AnyRulesWrite, actionH.SetVesselBerth)
						campaign.Get("/transport/vessels/{vessel}/berth-location", actionH.VesselBerthLocation)
						campaign.Put("/transport/vessels/{vessel}/berth-location", handlers.AnyRulesWrite, actionH.VesselBerthLocation)
						campaign.Get("/transport/vessels/{vessel}/deckhands", actionH.VesselDeckhands)
						campaign.Get("/transport/vessels/{vessel}/deck-identity", actionH.VesselDeckIdentity)
						campaign.Put("/transport/vessels/{vessel}/deck-identity", handlers.AnyRulesWrite, actionH.VesselDeckIdentity)
						campaign.Get("/transport/vessels/{vessel}/gangway-access", actionH.VesselGangwayAccess)
						campaign.Put("/transport/vessels/{vessel}/gangway-access", handlers.AnyRulesWrite, actionH.VesselGangwayAccess)
						campaign.Put("/transport/vessels/{vessel}/deckhands", handlers.AnyRulesWrite, actionH.VesselDeckhands)
						campaign.Delete("/transport/vessels/{vessel}/deckhands", handlers.AnyRulesWrite, actionH.VesselDeckhands)
						campaign.Post("/transport/vessels/{vessel}/damage", handlers.AnyRulesWrite, actionH.DamageVessel)
						campaign.Delete("/transport/records/{record}", handlers.AnyRulesWrite, actionH.WithdrawTransport)
						campaign.Get("/crafting/rulings", actionH.ListCraftRulings)
						campaign.Post("/crafting/rulings", handlers.AnyRulesWrite, actionH.RecordCraftRuling)
						campaign.Post("/crafting/rulings/{ruling}/disclose", handlers.AnyRulesWrite, actionH.DiscloseCraftRuling)
						campaign.Delete("/crafting/rulings/{ruling}", handlers.AnyRulesWrite, actionH.WithdrawCraftRuling)
						campaign.Get("/action-suggestions", charH.SuggestActions)
						campaign.Get("/character/inventory", charH.GetCharacterInventory)
						campaign.Get("/character/backpacks", charH.ReadBackpacks)
						campaign.Get("/character/abilities", charH.GetCharacterAbilities)
						campaign.Get("/character/feats", charH.GetCharacterFeats)
						campaign.Get("/character/skills", charH.GetCharacterSkills)
						campaign.Get("/locations", worldH.ListLocations)
						campaign.Get("/locations/{lid}", worldH.GetLocation)
						campaign.Get("/rulings/scene", actionH.RulingScene)
						campaign.Post("/rulings/dimension-door", handlers.AnyRulesWrite, actionH.DeclareDimensionDoor)
						campaign.Post("/rulings/dimension-door-consent", handlers.AnyRulesWrite, actionH.ConsentDimensionDoor)
						campaign.Post("/rulings/doors", handlers.AnyRulesWrite, actionH.DeclareDoor)
						campaign.Post("/rulings/backpack-volume", handlers.AnyRulesWrite, actionH.DeclareBackpackVolume)
						campaign.Post("/rulings/sunburst-overlap", handlers.AnyRulesWrite, actionH.DeclareSunburstOverlap)
						campaign.Post("/rulings/movement-step", handlers.AnyRulesWrite, actionH.DeclareMovementStep)
						campaign.Post("/rulings/oil-square", handlers.AnyRulesWrite, actionH.DeclareOilSquare)
						campaign.Post("/rulings/spell-scene", handlers.AnyRulesWrite, actionH.DeclareScene)
						campaign.Post("/rulings/spell-scene/ask", handlers.AnyRulesWrite, actionH.AskScene)
						campaign.Post("/rulings/creature-between", handlers.AnyRulesWrite, actionH.DeclareCreatureBetween)
						campaign.Post("/rulings/flaming-sphere", handlers.AnyRulesWrite, actionH.DeclareFlamingSphere)
						campaign.Post("/rulings/tinderbox-fire", handlers.AnyRulesWrite, actionH.DeclareTinderboxFire)
						campaign.Post("/rulings/bullseye-lantern", handlers.AnyRulesWrite, actionH.DeclareBullseye)
						campaign.Post("/rulings/spectral-pack", handlers.AnyRulesWrite, actionH.DeclareSpectralPack)
						campaign.Get("/rulings/faith-recipients", actionH.ListFaithRecipients)
						campaign.Post("/rulings/faith-recipients", handlers.AnyRulesWrite, actionH.DeclareFaithRecipient)
						campaign.Get("/rulings/bandit-disclosure", actionH.PreviewBanditDisclosure)
						campaign.Put("/rulings/bandit-disclosure", handlers.AnyRulesWrite, actionH.ConfirmBanditDisclosure)
						campaign.Get("/rulings/local-route", actionH.ReviewLocalRoute)
						campaign.Get("/rulings/local-route/availability", actionH.LocalRouteAvailability)
						campaign.Put("/rulings/local-route/reveal", handlers.AnyRulesWrite, actionH.ConfirmLocalRoute(false))
						campaign.Put("/rulings/local-route/connect", handlers.AnyRulesWrite, actionH.ConfirmLocalRoute(true))
						campaign.Get("/rulings/bandit-admission", actionH.ListBanditAdmissions)
						campaign.Put("/rulings/bandit-admission", handlers.AnyRulesWrite, actionH.SetBanditAdmission)
						campaign.Get("/rulings/medicine-helper", actionH.ListMedicineHelpers)
						campaign.Post("/rulings/medicine-helper", handlers.AnyRulesWrite, actionH.DeclareMedicineHelper)
						campaign.Get("/rulings/potion-helper", actionH.ListPotionHelpers)
						campaign.Post("/rulings/potion-helper", handlers.AnyRulesWrite, actionH.DeclarePotionHelper)
						campaign.Get("/rulings/healers-kit-helper", actionH.ListKitHelpers)
						campaign.Post("/rulings/healers-kit-helper", handlers.AnyRulesWrite, actionH.DeclareKitHelper)
						campaign.Post("/rulings/hearing", handlers.AnyRulesWrite, actionH.DeclareHearingContact)
						campaign.Delete("/rulings/hearing/{token}", handlers.AnyRulesWrite, actionH.RevokeHearingContact)
						campaign.Get("/character/hearing-contacts", actionH.HearingContacts)
						campaign.Post("/rulings/swim-hour", handlers.AnyRulesWrite, actionH.DeclareSwimHour)
						campaign.Post("/rulings/nutrition-day", handlers.AnyRulesWrite, actionH.DeclareNutritionDay)
						campaign.Post("/rulings/altitude", handlers.AnyRulesWrite, actionH.DeclareAltitude)
						campaign.Post("/rulings/travel-mount", handlers.AnyRulesWrite, actionH.DeclareTravelMount)
						campaign.Post("/rulings/burning-contact", handlers.AnyRulesWrite, actionH.DeclareBurningContact)
						campaign.Post("/rulings/glass-bottle", handlers.AnyRulesWrite, actionH.DeclareGlassBottle)
						campaign.Post("/rulings/summons-handoff", handlers.AnyRulesWrite, actionH.DeclareSummonsHandoff)
						campaign.Post("/rulings/air", handlers.AnyRulesWrite, actionH.DeclareAir)
						campaign.Post("/rulings/weather", handlers.AnyRulesWrite, actionH.DeclareWeather)
						campaign.Post("/rulings/ground", handlers.AnyRulesWrite, actionH.DeclareGround)
						campaign.Put("/locations/{lid}/routes/{to}", handlers.AnyRulesWrite, actionH.DeclareRoute)
						campaign.Get("/npcs/encountered", worldH.ListEncounteredNPCs)
						campaign.Get("/npcs", worldH.ListNPCs)
						campaign.Get("/npcs/{nid}/dialogue", worldH.GetNPCDialogue)
						campaign.Get("/npcs/{nid}", worldH.GetNPC)
						campaign.Get("/quests", worldH.ListQuests)
						campaign.Get("/quests/{qid}", worldH.GetQuest)
						campaign.Get("/quests/{qid}/notes", worldH.ListQuestNotes)
						campaign.Post("/quests/{qid}/notes", handlers.LegacyRulesWrite, worldH.CreateQuestNote)
						campaign.Delete("/quests/{qid}/notes/{noteID}", handlers.LegacyRulesWrite, worldH.DeleteQuestNote)
						campaign.Get("/quests/{qid}/history", worldH.ListQuestHistory)
						campaign.Get("/facts", worldH.ListKnownFacts)
						campaign.Get("/relationships", worldH.ListAwareRelationships)
						campaign.Get("/codex/languages", worldH.ListKnownLanguages)
						campaign.Get("/codex/cultures", worldH.ListKnownCultures)
						campaign.Get("/codex/beliefs", worldH.ListKnownBeliefSystems)
						campaign.Get("/codex/economies", worldH.ListKnownEconomicSystems)
						campaign.Get("/map", worldH.GetMapData)
						// Tells the story. In an SRD 5.2.1 campaign the engine offers the
						// storyteller only tools that leave the rules state alone.
						campaign.With(needsModel).Post("/action", handlers.AnyRulesWrite, actionH.ProcessAction)
						// Runs a typed action that the engine validates against the campaign's
						// own rules.
						campaign.With(needsModel).Post("/action/confirm", handlers.AnyRulesWrite, actionH.ConfirmAction)
						campaign.Get("/action", actionH.GetActionReceipt)
						campaign.Get("/ws", actionH.HandleWebSocket)
						savesH := saves.NewHandlers(saveStore)
						campaign.Post("/saves", handlers.LegacyRulesWrite, savesH.ManualSave)
						campaign.Get("/saves", savesH.ListSaves)
						campaign.Post("/start-over", handlers.LegacyRulesWrite, savesH.StartOver)
						campaign.Get("/time", savesH.GetTime)
						exportH := export.NewHandlers(export.NewStore(pool))
						campaign.Get("/export/json", exportH.ExportJSON)
						campaign.Get("/export/transcript", exportH.ExportTranscript)
						campaign.Get("/export/character", exportH.ExportCharacterSheet)
						campaign.Get("/export/chapters", exportH.ExportChapters)
						journalStore := journal.NewStore(pool)
						journalH := journal.NewHandlersWithSummarizer(journalStore, journal.NewSummarizer(provider, journalStore))
						campaign.Route("/journal", func(journalRoutes *handlers.CampaignRoutes) {
							journalRoutes.Get("/chapters", journalH.ListChapters)
							// Chapter generation only reads committed player-visible history and
							// writes its own revisions, so it is safe for either rules version.
							journalRoutes.With(needsModel).Post("/chapters", handlers.AnyRulesWrite, journalH.GenerateChapter)
							journalRoutes.Get("/reminder", journalH.GetReturnReminder)
							journalRoutes.Get("/summaries", journalH.ListSummaries)
							journalRoutes.Get("/entries", journalH.ListEntries)
							journalRoutes.Post("/entries", handlers.LegacyRulesWrite, journalH.CreateEntry)
							journalRoutes.Delete("/entries/{eid}", handlers.LegacyRulesWrite, journalH.DeleteEntry)
							journalRoutes.With(needsModel).Post("/summarize", handlers.LegacyRulesWrite, journalH.Summarize)
						})
					})
				})
			})
		})
	})
	return campaignRoutes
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
