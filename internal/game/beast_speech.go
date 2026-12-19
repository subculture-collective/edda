package game

import (
	"context"
	"crypto/sha256"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type SpeechBeast struct {
	ID           uuid.UUID
	Name         string
	Intelligence int
	Revision     string
}

// ReadSpeechBeasts reuses known, actor-bound, current-scene roster and pinned
// creature records. It cannot infer Beast from a name, an unknown stat block,
// or the appearance of a Fey familiar.
func ReadSpeechBeasts(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]SpeechBeast, error) {
	targets, err := readMartialTargets(ctx, db, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	var out []SpeechBeast
	for _, t := range targets {
		kind, err := MagicCreatureType(ctx, db, campaign.ID, t.ID, t.CreatureType())
		if err != nil {
			return nil, err
		}
		if t.Space.Validate() != nil || !*t.Space.LineOfSight || t.Space.Cover == "total" || kind != "beast" {
			continue
		}
		stat, err := t.statBlock()
		if err != nil || stat == nil {
			continue
		}
		score, ok := stat.Abilities["int"]
		if !ok || score.Score <= 0 {
			continue
		}
		h := sha256.Sum256(t.targetFacts)
		out = append(out, SpeechBeast{ID: t.ID, Name: t.Name, Intelligence: score.Score, Revision: fmt.Sprintf("%x", h)})
	}
	return out, nil
}

func LiveBeastSpeech(pc domain.PlayerCharacter, now int) (srd521.RangerEffect, bool) {
	effects, err := srd521.DecodeRangerEffects(pc.Stats)
	if err != nil {
		return srd521.RangerEffect{}, false
	}
	return srd521.SpeakWithAnimalsEffect(effects, pc.ID.String(), now)
}
