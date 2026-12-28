package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const athleticsTextPreview = "Make an Athletics check"

var previewParameters = []string{"actor_id", "kind", "ability", "skill", "entry_id", "item_id", "cast_from", "into_item", "fast_hands", "slot_level", "quantity", "paid", "change", "received", "items", "animals", "assistants", "day", "hours"}

// previewCoins reads the coins a coin action names, each parameter written as
// "2pp,5gp". With none of the three present the intent names no coins.
func previewCoins(values url.Values) (*srd521.CoinTender, error) {
	if !values.Has("paid") && !values.Has("change") && !values.Has("received") {
		return nil, nil
	}
	var tender srd521.CoinTender
	for name, into := range map[string]*srd521.Coins{"paid": &tender.Paid, "change": &tender.Change, "received": &tender.Received} {
		coins, err := srd521.ParseCoins(values.Get(name))
		if err != nil {
			return nil, err
		}
		*into = coins
	}
	return &tender, nil
}

// previewLoad reads the records and animals a load or hitch names, each
// parameter a comma-separated list of IDs. An empty parameter names none, which
// unloads or unhitches. With neither present the intent names no arrangement.
func previewLoad(values url.Values) (*game.LoadSelection, error) {
	if !values.Has("items") && !values.Has("animals") {
		return nil, nil
	}
	selection := game.LoadSelection{Items: []uuid.UUID{}, Animals: []uuid.UUID{}}
	for name, into := range map[string]*[]uuid.UUID{"items": &selection.Items, "animals": &selection.Animals} {
		ids, err := previewIDs(values.Get(name), srd521.MaxLoadEntries)
		if err != nil {
			return nil, err
		}
		*into = append(*into, ids...)
	}
	return &selection, nil
}

// previewIDs reads a comma-separated list of at most maximum IDs.
func previewIDs(value string, maximum int) ([]uuid.UUID, error) {
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	if len(parts) > maximum {
		return nil, errors.New("too many entries")
	}
	ids := []uuid.UUID{}
	for _, part := range parts {
		id, err := uuid.Parse(part)
		if err != nil || id == uuid.Nil {
			return nil, errors.New("invalid id")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// previewCraft reads a project's assistants, or one workday's campaign day and
// hours. With none of the three present the intent names no crafting choice.
func previewCraft(values url.Values) (*game.CraftSelection, error) {
	if !values.Has("assistants") && !values.Has("day") && !values.Has("hours") {
		return nil, nil
	}
	assistants, err := previewIDs(values.Get("assistants"), srd521.MaxCraftAssistants)
	if err != nil {
		return nil, err
	}
	selection := &game.CraftSelection{Assistants: assistants}
	for name, into := range map[string]*int{"day": &selection.Day, "hours": &selection.Hours} {
		if !values.Has(name) {
			continue
		}
		n, err := strconv.Atoi(values.Get(name))
		if err != nil || n < 1 || n > 1_000_000 {
			return nil, errors.New("invalid " + name)
		}
		*into = n
	}
	return selection, nil
}

type textActionPreviewRequest struct {
	ActorID string `json:"actor_id"`
	Input   string `json:"input"`
}

// PreviewAction reads a single statement snapshot after campaign authorization.
// GET is deliberate: preparation has no dice, mutation or confirmation path.
func (h *CharacterHandlers) PreviewAction(w http.ResponseWriter, r *http.Request) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid campaign id")
		return
	}
	userID, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	values := r.URL.Query()
	for name, entries := range values {
		if len(entries) != 1 || !slices.Contains(previewParameters, name) {
			writeError(w, http.StatusBadRequest, "invalid action preview parameters")
			return
		}
	}
	slotLevel := 0
	if raw := values.Get("slot_level"); raw != "" {
		var err error
		slotLevel, err = strconv.Atoi(raw)
		if err != nil || slotLevel < 1 || slotLevel > 9 {
			writeError(w, http.StatusBadRequest, "invalid slot level")
			return
		}
	}
	quantity := 0
	if raw := values.Get("quantity"); raw != "" {
		var err error
		quantity, err = strconv.Atoi(raw)
		maximum := srd521.MaxProvisionQuantity
		if values.Get("kind") == srd521.ShipRepair {
			maximum = srd521.MaxRepairHitPoints
		}
		if err != nil || quantity < 1 || quantity > maximum {
			writeError(w, http.StatusBadRequest, "invalid quantity")
			return
		}
	}
	coins, err := previewCoins(values)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid coins")
		return
	}
	load, err := previewLoad(values)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid load")
		return
	}
	craft, err := previewCraft(values)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid crafting choice")
		return
	}
	actorID, err := uuid.Parse(values.Get("actor_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid actor id")
		return
	}
	var itemID uuid.UUID
	if raw := values.Get("item_id"); raw != "" {
		if itemID, err = uuid.Parse(raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid item id")
			return
		}
	}
	var castFrom uuid.UUID
	if raw := values.Get("cast_from"); raw != "" {
		if castFrom, err = uuid.Parse(raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid creature id")
			return
		}
	}
	var into uuid.UUID
	if raw := values.Get("into_item"); raw != "" {
		if into, err = uuid.Parse(raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid item id")
			return
		}
	}
	if h.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "action previews unavailable")
		return
	}
	campaign, pc, err := game.ReadActionSnapshot(r.Context(), h.Pool, campaignID, actorID, userID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "character action not found")
		return
	}
	if err != nil {
		h.Logger.Error("read action preview", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to prepare action preview")
		return
	}
	prepared, err := game.PreviewFightAction(r.Context(), h.Pool, campaign, pc, game.ActionIntent{ActorID: actorID, ItemID: itemID, Into: into, FastHands: values.Get("fast_hands") == "true", CastFrom: castFrom, Kind: values.Get("kind"), Ability: values.Get("ability"), Skill: values.Get("skill"), EntryID: values.Get("entry_id"), SlotLevel: slotLevel, Quantity: quantity, Coins: coins, Load: load, Craft: craft})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare action preview")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, prepared.Preview)
}

// PreviewTextAction maps one documented SRD text action to the same read-only
// prepared action used by the typed preview. It never executes free text or
// infers circumstances, outcomes, targets, modifiers, or grants from prose.
func (h *CharacterHandlers) PreviewTextAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		writeTextPreviewClarification(w)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeTextPreviewClarification(w)
		return
	}
	var request textActionPreviewRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF || request.Input != athleticsTextPreview {
		writeTextPreviewClarification(w)
		return
	}
	actorID, err := uuid.Parse(request.ActorID)
	if err != nil || actorID == uuid.Nil {
		writeTextPreviewClarification(w)
		return
	}
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid campaign id")
		return
	}
	userID, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if h.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "action previews unavailable")
		return
	}
	campaign, pc, err := game.ReadActionSnapshot(r.Context(), h.Pool, campaignID, actorID, userID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "character action not found")
		return
	}
	if err != nil {
		h.Logger.Error("read text action preview", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to prepare action preview")
		return
	}
	prepared, err := game.PrepareStoredAction(r.Context(), h.Pool, campaign, pc, game.ActionIntent{ActorID: actorID, Kind: "ability-check", Skill: "athletics"}, false)
	if err != nil {
		h.Logger.Error("prepare text action preview", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to prepare action preview")
		return
	}
	writeJSON(w, http.StatusOK, prepared.Preview)
}

func writeTextPreviewClarification(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "Use the exact supported text: Make an Athletics check.")
}
