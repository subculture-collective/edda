package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type ProgrammedDraft struct {
	Declaration srd521.ProgrammedDeclaration `json:"declaration"`
	At          int                          `json:"at"`
}

type ProgrammedEvent struct {
	Observation srd521.ProgrammedObservation `json:"observation"`
	Scene       uuid.UUID                    `json:"location_id"`
	At          int                          `json:"at"`
	Turn        int                          `json:"turn"`
}

type ProgrammedPlan struct {
	Draft ProgrammedDraft
	Event *ProgrammedEvent
	Mark  *srd521.ProgrammedMark
	Marks map[uuid.UUID]srd521.ProgrammedMark
}

func ReadProgrammedDraft(stats []byte) (ProgrammedDraft, bool) {
	var d ProgrammedDraft
	ok := readContact(stats, srd521.ProgrammedIllusionDraftKey, &d)
	return d, ok
}
func ReadProgrammedMarks(stats []byte) (map[uuid.UUID]srd521.ProgrammedMark, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	result := map[uuid.UUID]srd521.ProgrammedMark{}
	if raw, ok := envelope[srd521.ProgrammedIllusionMarksKey]; ok {
		if err := json.Unmarshal(raw, &result); err != nil || result == nil {
			return nil, fmt.Errorf("unreadable Programmed Illusion marks")
		}
		for key, mark := range result {
			if !mark.Valid() || mark.Declaration.Site.Point != key {
				return nil, fmt.Errorf("unreadable Programmed Illusion marks")
			}
		}
	}
	return result, nil
}

func ProgrammedTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	var turn int
	err := db.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1`, campaign).Scan(&turn)
	return turn, err
}

func prepareProgrammedIllusion(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const missing = "No current authorized Programmed Illusion site or event."
	if pc.CurrentLocationID == nil {
		return missing, nil
	}
	draft, ok := ReadProgrammedDraft(pc.Stats)
	if !ok || !draft.Declaration.Valid() || draft.Declaration.Site.Scene != *pc.CurrentLocationID {
		return missing, nil
	}
	marks, err := ReadProgrammedMarks(pc.Stats)
	if err != nil {
		return missing, nil
	}
	p := &ProgrammedPlan{Draft: draft, Marks: marks}
	if prior, ok := marks[draft.Declaration.Site.Point]; ok {
		if prior.Caster != pc.ID || prior.Declaration.Site.Scene != *pc.CurrentLocationID {
			return missing, nil
		}
		p.Mark = &prior
	}
	switch plan.Choice {
	case srd521.ProgrammedIllusionTrigger:
		var ev ProgrammedEvent
		if !readContact(pc.Stats, srd521.ProgrammedIllusionEventKey, &ev) || ev.Scene != *pc.CurrentLocationID || ev.At != now || p.Mark == nil {
			return missing, nil
		}
		turn, err := ProgrammedTurn(ctx, db, campaign.ID)
		if err != nil {
			return "", err
		}
		if ev.Turn != turn || !ev.Observation.Triggers(*p.Mark, now) {
			return "The observed event cannot activate this Programmed Illusion now.", nil
		}
		p.Event = &ev
	case srd521.ProgrammedIllusionStatus:
		if p.Mark == nil || p.Mark.Phase(now) == "unavailable" {
			return missing, nil
		}
	default:
		if draft.At != now {
			return missing, nil
		}
		material, err := readCostlyItem(ctx, db, campaign.ID, pc.ID, srd521.MagicMouthJadeID, srd521.ProgrammedIllusionJadeGP, lock)
		if err != nil {
			return "", err
		}
		if material == nil {
			return "Programmed Illusion needs owned jade dust worth 25+ GP (retained).", nil
		}
		plan.Material = material
	}
	plan.Targets = []CohortTarget{{ID: draft.Declaration.Site.Point, Kind: "programmed-illusion", Name: "Authorized illusion area"}}
	plan.ProgrammedIllusion = p
	return "", nil
}
