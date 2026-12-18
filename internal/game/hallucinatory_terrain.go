package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type HallucinatoryDraft struct {
	Placement srd521.HallucinatoryPlacement `json:"placement"`
	At        int                           `json:"at"`
	Turn      int                           `json:"turn"`
}
type HallucinatoryObservation struct {
	Witness srd521.TerrainWitness `json:"witness"`
	At      int                   `json:"at"`
	Turn    int                   `json:"turn"`
}
type HallucinatoryPlan struct {
	Draft       *HallucinatoryDraft
	Observation *HallucinatoryObservation
	Mark        *srd521.HallucinatoryMark
	Marks       map[uuid.UUID]srd521.HallucinatoryMark
}

func ReadHallucinatoryMarks(stats []byte) (map[uuid.UUID]srd521.HallucinatoryMark, error) {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(stats, &raw); err != nil {
		return nil, err
	}
	result := map[uuid.UUID]srd521.HallucinatoryMark{}
	if mark, ok := raw[srd521.HallucinatoryMarksKey]; ok {
		if err := json.Unmarshal(mark, &result); err != nil || result == nil {
			return nil, fmt.Errorf("invalid terrain marks")
		}
		for id, m := range result {
			if !m.Valid() || m.Placement.Point != id {
				return nil, fmt.Errorf("invalid terrain mark")
			}
		}
	}
	return result, nil
}
func HallucinatoryTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	return readGlibnessTurn(ctx, db, campaign)
}

func HallucinatoryActualTerrain(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, p srd521.HallucinatoryPlacement, lock bool) (bool, error) {
	q := `SELECT location_type FROM locations WHERE campaign_id=$1 AND id=$2`
	if lock {
		q += " FOR UPDATE"
	}
	var actual string
	if err := db.QueryRow(ctx, q, campaign, p.Location).Scan(&actual); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return actual == p.Natural, nil
}

func SelectHallucinatoryWitness(marks map[uuid.UUID]srd521.HallucinatoryMark, actor uuid.UUID, w srd521.TerrainWitness, now int) (srd521.HallucinatoryMark, bool) {
	m, ok := marks[w.Point]
	if !ok || m.Caster != actor || !w.Observes(m, now) {
		return m, false
	}
	// A second same-strength cast at an overlapping site does not combine
	// its senses with the first. Only the most recent containing this actual
	// witness is eligible.
	for _, other := range marks {
		if other.Cast != m.Cast && other.Caster == actor && other.Live(now) && other.StartedAt >= m.StartedAt &&
			w.InCube(other.Placement) {
			return m, false
		}
	}
	return m, true
}

func prepareHallucinatoryTerrain(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int, lock bool) (string, error) {
	if pc.CurrentLocationID == nil {
		return "Hallucinatory Terrain needs an authorized known natural site.", nil
	}
	marks, err := ReadHallucinatoryMarks(pc.Stats)
	if err != nil {
		return "Hallucinatory Terrain has no readable owned site.", nil
	}
	turn, err := HallucinatoryTurn(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	plan := &HallucinatoryPlan{Marks: marks}
	if p.Choice == srd521.HallucinatoryWitness {
		var w HallucinatoryObservation
		if !readContact(pc.Stats, srd521.HallucinatoryWitnessKey, &w) || w.At != now || w.Turn != turn || w.Witness.Scene != *pc.CurrentLocationID {
			return "No current authorized witness in the terrain.", nil
		}
		m, ok := SelectHallucinatoryWitness(marks, pc.ID, w.Witness, now)
		if !ok {
			return "No live Hallucinatory Terrain at the witness's point.", nil
		}
		actual, err := HallucinatoryActualTerrain(ctx, db, c.ID, m.Placement, lock)
		if err != nil {
			return "", err
		}
		if !actual {
			return "The witness's known natural site no longer matches the cast.", nil
		}
		targets, err := readCohortCreatures(ctx, db, c, pc, cohortNeeds{anywhere: true}, lock)
		if err != nil {
			return "", err
		}
		for _, t := range targets {
			if t.ID == w.Witness.Creature {
				p.Targets = []CohortTarget{t}
			}
		}
		if len(p.Targets) != 1 {
			return "No known living creature matches the authorized witness.", nil
		}
		plan.Observation, plan.Mark = &w, &m
	} else {
		var d HallucinatoryDraft
		if !readContact(pc.Stats, srd521.HallucinatoryPlacementKey, &d) || !d.Placement.Valid() || d.Placement.Location != *pc.CurrentLocationID || d.At != now || d.Turn != turn {
			return "Hallucinatory Terrain needs a current natural 150-foot cube within 300 feet.", nil
		}
		if old, ok := marks[d.Placement.Point]; ok && (old.Caster != pc.ID || !old.Placement.SamePoint(d.Placement.SanctumCube)) {
			return "The known natural point no longer matches the original site.", nil
		}
		ok, err := HallucinatoryActualTerrain(ctx, db, c.ID, d.Placement, lock)
		if err != nil {
			return "", err
		}
		if !ok {
			return "The known site does not have that actual natural terrain.", nil
		}
		plan.Draft = &d
		p.Targets = []CohortTarget{{ID: d.Placement.Point, Kind: "hallucinatory-terrain", Name: "Authorized natural area"}}
	}
	p.Hallucinatory = plan
	return "", nil
}
