package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// flyingFall is the fall a flying character starts. Unavailable says why a
// grounded character starts none.
type flyingFall struct {
	HeightFeet  int      `json:"height_feet,omitempty"`
	Cause       string   `json:"cause"`
	Unavailable string   `json:"unavailable,omitempty"`
	SourceIDs   []string `json:"source_ids"`
}

func (f flyingFall) note() string {
	if f.Unavailable != "" {
		return fmt.Sprintf(" You can't stay aloft with %s. %s", f.Cause, f.Unavailable)
	}
	return fmt.Sprintf(" You can't stay aloft with %s: you fall %d feet. Resolve the fall to roll its damage.", f.Cause, f.HeightFeet)
}

// startFlyingFall declares one #147 fall in the caller's transaction when the
// flying character can no longer stay aloft, and ends the flight, so a second
// trigger finds nothing to start. A flight without a ruled height and landing
// starts none and keeps flying. It decides only that a fall starts: the
// declared fall owns the damage and the landing. encounter, when its player
// actor still holds the conditions, is the one in the caller's hands.
func startFlyingFall(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter) (*flyingFall, error) {
	_, _, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil || saves.Dead || game.HasDeclaredFall(stats) {
		return nil, err
	}
	flight, err := game.ReadFlight(ctx, tx, campaignID, actorID, stats)
	if err != nil || flight == nil {
		return nil, err
	}
	var actor combat.EncounterActor
	if held := encounterActor(encounter, actorID); held != nil {
		actor = *held
	} else {
		if actor.Conditions, err = srd521.DecodeConditions(stats); err != nil {
			return nil, err
		}
		exhaustion, err := srd521.DecodeExhaustion(stats)
		if err != nil {
			return nil, err
		}
		actor.Exhaustion = exhaustion.Level()
	}
	cause := flight.Grounds(actor.Conditions, combat.FlySpeed(actor, flight.FlySpeed))
	if cause == "" {
		return nil, nil
	}
	if !flight.Known() {
		return &flyingFall{Cause: cause, Unavailable: srd521.UnknownFlightReason, SourceIDs: []string{game.FlyingSource}}, nil
	}
	aloft, prevented := false, false
	encoded, err := json.Marshal(game.DeclaredFall{ID: "fall-" + uuid.NewString(), HeightFeet: flight.HeightFeet, Landing: flight.Landing, Flying: &aloft, OntoCreature: &aloft, FallPrevention: &prevented})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats-'`+srd521.FlightKey+`','{srd521_fall}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, actorID, campaignID); err != nil {
		return nil, err
	}
	return &flyingFall{HeightFeet: *flight.HeightFeet, Cause: cause, SourceIDs: []string{game.FlyingSource, "srd-5.2.1:content/rules-glossary/falling"}}, nil
}
