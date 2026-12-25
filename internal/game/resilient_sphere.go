package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const SphereObjectSizeKey = "srd521_sphere_object_size"

type SphereObjectSize struct {
	Scene uuid.UUID `json:"scene"`
	Size  string    `json:"size"`
}

func sphereFits(size string) bool {
	return slices.Contains([]string{"tiny", "small", "medium", "large"}, size)
}

func sphereTargets(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, lock bool) ([]CohortTarget, error) {
	needs := cohortNeeds{rangeFeet: 30}
	out := []CohortTarget{}
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	fits := func(id uuid.UUID, stats []byte) (bool, error) {
		size, err := resizedNow(ctx, db, c.ID, id, srd521.CurrentSize(stats, now), now)
		return sphereFits(size), err
	}
	if ok, err := fits(pc.ID, pc.Stats); err != nil {
		return nil, err
	} else if ok {
		self.SphereWilling = true
		out = append(out, self)
	}
	players, err := readCohortCharacters(ctx, db, c, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range players {
		var stored map[string]json.RawMessage
		if ok, err := fits(t.ID, t.Raw); err != nil {
			return nil, err
		} else if !ok || json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		f, ok := parseSpellTarget(stored[spellTargetKey], pc.ID, pc.CurrentLocationID, false)
		if ok && t.HP > 0 {
			t.SphereWilling = *f.Willing
			out = append(out, t)
		}
	}
	creatures, err := readCohortCreatures(ctx, db, c, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range creatures {
		f, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
		if !ok {
			continue
		}
		facts, err := ReadCreatureFacts(ctx, db, c.ID, t.ID, pc.ID, pc.CurrentLocationID, lock)
		if err != nil {
			return nil, err
		}
		if facts == nil {
			continue
		}
		size, err := creatureSizeNow(ctx, db, c.ID, t.ID, facts.Properties)
		if err == nil && sphereFits(size) {
			t.SphereWilling = *f.Willing
			out = append(out, t)
		}
	}
	objects, err := readCohortObjects(ctx, db, c, pc, nil, needs, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range objects {
		var raw []byte
		err := db.QueryRow(ctx, `SELECT properties->'`+SphereObjectSizeKey+`' FROM npcs WHERE id=$1 AND campaign_id=$2`, t.ID, c.ID).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var size SphereObjectSize
		if !exactFields(raw, "scene", "size") || json.Unmarshal(raw, &size) != nil || pc.CurrentLocationID == nil || size.Scene != *pc.CurrentLocationID || !sphereFits(size.Size) {
			continue
		}
		t.SphereWilling = true
		out = append(out, t)
	}
	return out, nil
}

// KnownSphereObject reuses the live, witnessed object eligibility for the GM's size fact.
func KnownSphereObject(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, id uuid.UUID) (bool, error) {
	targets, err := readCohortObjects(ctx, db, c, pc, []uuid.UUID{id}, cohortNeeds{rangeFeet: 30}, true)
	return len(targets) == 1, err
}
