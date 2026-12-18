package game

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"github.com/google/uuid"
)

const WordsPairKey = "srd521_words_pair"

type WordsPairRuling struct {
	First  uuid.UUID `json:"first_id"`
	Second uuid.UUID `json:"second_id"`
	Feet   *int      `json:"feet"`
}

func (r WordsPairRuling) Valid() bool {
	return r.First != uuid.Nil && r.Second != uuid.Nil && r.First != r.Second && r.Feet != nil && *r.Feet >= 0 && *r.Feet <= 1000000
}

type WordsPair struct {
	WordsPairRuling
	Scene uuid.UUID `json:"scene"`
	At    int       `json:"at"`
	// During combat the ruling is valid only for the exact encounter
	// snapshot authorized by the GM, not after a reposition or turn change.
	Encounter string `json:"encounter,omitempty"`
}

func WordsPairSnapshot(e *combat.Encounter) string {
	if e == nil || e.Status != "active" {
		return ""
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return "invalid"
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func ReadWordsPair(stats []byte, scene *uuid.UUID, now int, enc *combat.Encounter, targets []CohortTarget) *WordsPair {
	var saved struct {
		Pair *WordsPair `json:"srd521_words_pair"`
	}
	if scene == nil || json.Unmarshal(stats, &saved) != nil || saved.Pair == nil {
		return nil
	}
	p := saved.Pair
	if !p.Valid() || *p.Feet > 10 || p.Scene != *scene || p.At != now || p.Encounter == "invalid" || p.Encounter != WordsPairSnapshot(enc) {
		return nil
	}
	for _, id := range []uuid.UUID{p.First, p.Second} {
		if !slices.ContainsFunc(targets, func(t CohortTarget) bool { return t.ID == id }) {
			return nil
		}
	}
	if enc != nil && enc.Status == "active" {
		for _, id := range []uuid.UUID{p.First, p.Second} {
			if !slices.ContainsFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.ID == id && !a.Player && !a.Ally }) {
				return nil
			}
			space := enc.SpaceOf(id)
			if space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || *space.DistanceFeet > 60 || enc.Unseen(id) {
				return nil
			}
		}
	}
	return p
}
