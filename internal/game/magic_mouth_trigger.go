package game

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type MagicMouthObservation struct {
	srd521.MagicMouthObservation
	Scene uuid.UUID `json:"scene"`
	At    int       `json:"campaign_second"`
	Turn  int       `json:"turn"`
}

type MagicMouthTriggered struct {
	Observation MagicMouthObservation
	Mark        srd521.MagicMouthMark
	Events      map[string]int
}

func (o MagicMouthObservation) Key() string { return fmt.Sprintf("%s:%s", o.Cast, o.Event) }

func MagicMouthSceneTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	var turn int
	err := db.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1`, campaign).Scan(&turn)
	return turn, err
}

func prepareMagicMouthTrigger(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	const unavailable = "No current supported Magic Mouth trigger was observed for a marked object."
	var o MagicMouthObservation
	if pc.CurrentLocationID == nil || !readContact(pc.Stats, srd521.MagicMouthObserveKey, &o) || o.Scene != *pc.CurrentLocationID || !o.Valid() {
		return unavailable, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	turn, err := MagicMouthSceneTurn(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if o.At != now || o.Turn != turn {
		return unavailable, nil
	}
	objects, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	for _, item := range objects {
		if item.ID != o.Object || item.Quantity != 1 {
			continue
		}
		marks, err := srd521.DecodeMagicMouthMarks(item.Properties)
		if err != nil {
			return unavailable, nil
		}
		events, err := srd521.DecodeMagicMouthEvents(item.Properties)
		if err != nil {
			return unavailable, nil
		}
		if _, ok := events[o.Key()]; ok {
			return unavailable, nil
		}
		for _, m := range marks {
			if m.Caster != pc.ID || m.StartedAt > now || !o.Triggers(m) {
				continue
			}
			plan.MagicMouth = &MagicMouthPlan{Marks: marks, Trigger: &MagicMouthTriggered{Observation: o, Mark: m, Events: events}}
			plan.Targets = []CohortTarget{{ID: item.ID, Name: item.Name, Kind: "item", Raw: item.Properties}}
			return "", nil
		}
	}
	return unavailable, nil
}
