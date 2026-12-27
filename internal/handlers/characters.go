package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"net/http"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

// GetCharacter returns the player character for a campaign.
func (h *CharacterHandlers) GetCharacter(w http.ResponseWriter, r *http.Request) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid campaign id: %v", err))
		return
	}

	pcs, err := h.Queries.GetPlayerCharacterByCampaign(r.Context(), dbutil.ToPgtype(campaignID))
	if err != nil {
		h.Logger.Error("get character for campaign", "campaign_id", campaignID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to get character")
		return
	}
	if len(pcs) == 0 {
		writeError(w, http.StatusNotFound, "no character found for campaign")
		return
	}

	campaign, err := h.Queries.GetCampaignByID(r.Context(), dbutil.ToPgtype(campaignID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get character rules version")
		return
	}
	response := playerCharacterToResponse(pcs[len(pcs)-1])
	response.RulesVersion = campaign.RulesVersion
	response.NeedsName = domain.CharacterNameBlank(response.Name)
	if campaign.RulesVersion == string(domain.RulesVersionSRD521) {
		response.Sheet, err = game.ProjectCharacterSheet(r.Context(), h.Pool, pcs[len(pcs)-1])
		switch {
		case errors.Is(err, game.ErrSheetLoadFailed):
			h.Logger.Error("load character sheet", "campaign_id", campaignID, "error", logging.Redact(err.Error()))
			response.SheetUnavailable = sheetLoadFailed
		case err != nil:
			// What is wrong with the saved build. It holds no internal detail.
			response.SheetUnavailable = err.Error()
		}
		if h.Pool != nil {
			// The character stays readable without it, as without a sheet.
			asked, err := game.ReadAskedCheck(r.Context(), h.Pool, campaignID)
			if err != nil {
				h.Logger.Error("read the asked check", "campaign_id", campaignID, "error", logging.Redact(err.Error()))
			}
			response.AskedCheck = askedCheckToAPI(asked)
		}
		// The player starts a staged fight on the sheet, so without a sheet
		// there is none to offer.
		if h.Pool != nil && response.Sheet != nil {
			fight, err := game.ReadStagedFight(r.Context(), h.Pool, campaignID, dbutil.FromPgtype(pcs[len(pcs)-1].ID))
			if err != nil {
				h.Logger.Error("read the staged fight", "campaign_id", campaignID, "error", logging.Redact(err.Error()))
			}
			response.StagedFight = stagedFightToAPI(fight)
		}
	}
	pc := pcs[len(pcs)-1]
	var results []string
	if response.Sheet != nil {
		results = srd521.PrivateOriginResults(pc.Stats)
	}
	if response.Sheet != nil && (srd521.IsCreationChoiceFixture(response.Sheet) || len(results) > 0) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok || user == uuid.Nil || user != dbutil.FromPgtype(pc.UserID) || user != dbutil.FromPgtype(campaign.CreatedBy) || pc.Status != "active" {
			writeError(w, http.StatusNotFound, "character unavailable")
			return
		}
		if campaign.Status == "active" {
			response.Sheet.OriginResults = results
			if pc.Level == 1 && pc.Hp == pc.MaxHp && pc.Experience == 0 {
				if _, err := game.CampaignBackgroundChoices(r.Context(), h.Pool, campaignID, pc.Stats, response.Sheet, ""); err != nil {
					writeError(w, http.StatusInternalServerError, "could not load character choices")
					return
				}
			}
		}
		w.Header().Set("Cache-Control", "private, no-store")
	}
	writeJSON(w, http.StatusOK, response)
}

// RenameCharacter saves a new name for one of the campaign's characters. The
// caller must have checked that the user owns the campaign.
func (h *CharacterHandlers) RenameCharacter(w http.ResponseWriter, r *http.Request) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid campaign id: %v", err))
		return
	}
	var req api.CharacterRenameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	characterID, err := uuid.Parse(req.CharacterID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid character id")
		return
	}

	err = world.RenameCharacter(r.Context(), h.Queries, dbutil.ToPgtype(campaignID), dbutil.ToPgtype(characterID), req.Name)
	switch {
	case errors.Is(err, domain.ErrCharacterNameRequired), errors.Is(err, domain.ErrCharacterNameTooLong):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, world.ErrCharacterNotFound):
		writeError(w, http.StatusNotFound, "character not found")
	case err != nil:
		h.Logger.Error("rename character", "campaign_id", campaignID, "character_id", characterID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to rename character")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// sheetLoadFailed is the sheet_unavailable reason for a failure inside the
// server. The cause is logged and not sent, because database and game errors
// can name tables, hosts and credentials.
const sheetLoadFailed = "The character sheet could not be loaded. Try again."

// GetCharacterInventory returns the inventory items for the player character.
func (h *CharacterHandlers) GetCharacterInventory(w http.ResponseWriter, r *http.Request) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid campaign id: %v", err))
		return
	}

	pcs, err := h.Queries.GetPlayerCharacterByCampaign(r.Context(), dbutil.ToPgtype(campaignID))
	if err != nil || len(pcs) == 0 {
		writeError(w, http.StatusNotFound, "no character found for campaign")
		return
	}

	items, err := h.Queries.ListItemsByPlayer(r.Context(), statedb.ListItemsByPlayerParams{
		CampaignID:        dbutil.ToPgtype(campaignID),
		PlayerCharacterID: pcs[len(pcs)-1].ID,
	})
	if err != nil {
		h.Logger.Error("list inventory for campaign", "campaign_id", campaignID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to list inventory")
		return
	}

	var campaign statedb.Campaign
	if h.Pool != nil {
		campaign, _ = h.Queries.GetCampaignByID(r.Context(), dbutil.ToPgtype(campaignID))
	}
	wizard := pcs[len(pcs)-1]
	if h.Pool != nil {
		if wizard, err = game.WithSpellbook(r.Context(), h.Pool, wizard); err != nil {
			h.Logger.Error("read spellbook for inventory", "campaign_id", campaignID, "error", err)
			writeError(w, http.StatusInternalServerError, "failed to list inventory")
			return
		}
	}
	resp := make([]api.ItemResponse, 0, len(items))
	for _, item := range items {
		view := itemToResponse(item)
		view.CanUnpack, view.ClothingTraits = game.EquipmentHints(r.Context(), h.Pool, campaign, pcs[len(pcs)-1], item)
		view.CanConsult = game.BookHint(r.Context(), h.Pool, campaign, pcs[len(pcs)-1], item)
		view.CanChangeArmor = game.ArmorHint(r.Context(), h.Pool, campaign, pcs[len(pcs)-1], item)
		if user, ok := auth.UserFromContext(r.Context()); ok && item.Quantity == 1 && item.ItemType == "misc" && pcs[len(pcs)-1].UserID == dbutil.ToPgtype(user) {
			_, view.CanCrushSummons = game.MarkedSummonsSapphire(item.Properties, dbutil.FromPgtype(item.ID), dbutil.FromPgtype(pcs[len(pcs)-1].ID))
		}
		view.CanWrite = game.WritingHint(r.Context(), h.Pool, campaign, pcs[len(pcs)-1], item)
		view.Spells = game.ItemSpells(pcs[len(pcs)-1], item)
		view.SpellbookCopy = game.SpellbookCopyHint(wizard, item)
		view.WizardBook = game.WizardBookHint(wizard, item)
		view.ToolTasks = game.ToolHints(r.Context(), h.Pool, campaign, pcs[len(pcs)-1], item)
		resp = append(resp, view)
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetCharacterAbilities returns the abilities for the player character.
func (h *CharacterHandlers) GetCharacterAbilities(w http.ResponseWriter, r *http.Request) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid campaign id: %v", err))
		return
	}

	pcs, err := h.Queries.GetPlayerCharacterByCampaign(r.Context(), dbutil.ToPgtype(campaignID))
	if err != nil || len(pcs) == 0 {
		writeError(w, http.StatusNotFound, "no character found for campaign")
		return
	}

	writeJSON(w, http.StatusOK, parseAbilities(pcs[len(pcs)-1].Abilities))
}
