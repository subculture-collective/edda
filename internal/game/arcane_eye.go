package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type ArcaneEyeDraft struct {
	Ruling   srd521.ArcaneEyeRuling
	At, Turn int
}

type ArcaneEyePlan struct {
	Ruling srd521.ArcaneEyeRuling
	Sensor *srd521.ArcaneEyeSensor
}

func ReadArcaneEye(stats []byte, actor uuid.UUID, c *srd521.Concentration, now int) *srd521.ArcaneEyeSensor {
	var saved struct {
		Eye *srd521.ArcaneEyeSensor `json:"srd521_arcane_eye"`
	}
	if json.Unmarshal(stats, &saved) != nil || saved.Eye == nil || !saved.Eye.Live(actor, c, now) {
		return nil
	}
	return saved.Eye
}

func prepareArcaneEye(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int) (string, error) {
	var draft ArcaneEyeDraft
	turn, err := readGlibnessTurn(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if !readContact(pc.Stats, srd521.ArcaneEyeRulingKey, &draft) || draft.At != now || draft.Turn != turn {
		return "A current GM ruling is required for the Arcane Eye's site, route or observation.", nil
	}
	r := draft.Ruling
	if plan.Choice == srd521.ArcaneEyeMove || plan.Choice == srd521.ArcaneEyePerceive {
		s := ReadArcaneEye(pc.Stats, pc.ID, casting.Concentration, now)
		if s == nil || r.Cast != s.Cast {
			return "No live Arcane Eye has that current ruling.", nil
		}
		valid := r.Valid(false) && r.Route == uuid.Nil && r.Location == s.Location
		if plan.Choice == srd521.ArcaneEyeMove {
			valid = r.Valid(false) && r.Route != uuid.Nil && !slices.Contains(s.Routes, r.Route)
		}
		if !valid {
			return "No live Arcane Eye has that current ruling.", nil
		}
		plan.ArcaneEye = &ArcaneEyePlan{Ruling: r, Sensor: s}
		plan.Targets = []CohortTarget{{ID: pc.ID, Name: pc.Name, Kind: "self"}}
		return "", nil
	}
	if pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID || !r.Valid(true) {
		return "Arcane Eye needs a visible GM-authorized point within 30 feet.", nil
	}
	plan.ArcaneEye = &ArcaneEyePlan{Ruling: r}
	plan.Targets = []CohortTarget{{ID: pc.ID, Name: pc.Name, Kind: "self"}}
	return "", nil
}
