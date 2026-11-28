package handlers

import (
	"fmt"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

// GetCharacterFeats returns the feats granted to the player character in a campaign.
func (h *CharacterHandlers) GetCharacterFeats(w http.ResponseWriter, r *http.Request) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid campaign id: %v", err))
		return
	}
	if h.Pool == nil {
		writeError(w, http.StatusInternalServerError, "database pool unavailable")
		return
	}

	pgCampaignID := dbutil.ToPgtype(campaignID)

	// Get the player character for this campaign.
	pcs, err := h.Queries.GetPlayerCharacterByCampaign(r.Context(), pgCampaignID)
	if err != nil || len(pcs) == 0 {
		writeError(w, http.StatusNotFound, "player character not found")
		return
	}
	characterID := dbutil.FromPgtype(pcs[len(pcs)-1].ID)

	granted, err := game.ListCharacterFeats(r.Context(), h.Pool, characterID)
	if err != nil {
		h.Logger.Error("get character feats", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to list character feats")
		return
	}
	feats := make([]api.FeatResponse, 0, len(granted))
	for _, f := range granted {
		feats = append(feats, api.FeatResponse{ID: f.ID.String(), FeatID: f.FeatID.String(), Name: f.Name, Description: f.Description, BonusType: f.BonusType, BonusValue: f.BonusValue, Prerequisites: f.Prerequisites})
	}

	writeJSON(w, http.StatusOK, feats)
}

// GetCharacterSkills returns the skills allocated to the player character in a campaign.
func (h *CharacterHandlers) GetCharacterSkills(w http.ResponseWriter, r *http.Request) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid campaign id: %v", err))
		return
	}
	if h.Pool == nil {
		writeError(w, http.StatusInternalServerError, "database pool unavailable")
		return
	}

	pgCampaignID := dbutil.ToPgtype(campaignID)

	// Get the player character for this campaign.
	pcs2, err := h.Queries.GetPlayerCharacterByCampaign(r.Context(), pgCampaignID)
	if err != nil || len(pcs2) == 0 {
		writeError(w, http.StatusNotFound, "player character not found")
		return
	}
	characterID := dbutil.FromPgtype(pcs2[len(pcs2)-1].ID)

	allocated, err := game.ListCharacterSkills(r.Context(), h.Pool, characterID)
	if err != nil {
		h.Logger.Error("get character skills", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to list character skills")
		return
	}
	skills := make([]api.SkillResponse, 0, len(allocated))
	for _, a := range allocated {
		skills = append(skills, api.SkillResponse{ID: a.ID.String(), SkillID: a.SkillID.String(), Name: a.Name, Description: a.Description, BaseAbility: a.BaseAbility, Points: a.Points})
	}

	writeJSON(w, http.StatusOK, skills)
}
