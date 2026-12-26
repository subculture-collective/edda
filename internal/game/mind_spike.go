package game

import (
	"context"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// spiked is the creature a character's Mind Spike tracks and the place it is in now.
type spiked struct{ Name, Place string }

// spikedBy is the creature whose location the character knows through Mind Spike, or nil.
// The spell tells nothing about a creature on another plane, in a prison that hides it from
// Divination magic, or dead.
func spikedBy(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, c *srd521.Concentration, now int) (*spiked, error) {
	target, err := uuid.Parse(srd521.MindSpiked(c, now))
	if err != nil {
		return nil, nil
	}
	ethereal, err := etherealCreatures(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	prisons, err := imprisonedCreatures(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	if ethereal[target] != ethereal[actor] || srd521.PrisonHides(prisons[target]) {
		return nil, nil
	}
	var s spiked
	err = database.QueryRow(ctx, `SELECT n.name,l.name FROM npcs n JOIN locations l ON l.id=n.location_id WHERE n.id=$1 AND n.campaign_id=$2 AND n.alive`, target, campaign).Scan(&s.Name, &s.Place)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read where Mind Spike's target is: %w", err)
	}
	return &s, nil
}

// mindSpikeLine tells the storyteller whom the character tracks, or is "".
func mindSpikeLine(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, c *srd521.Concentration, now int) (string, error) {
	s, err := spikedBy(ctx, database, campaign, actor, c, now)
	if err != nil || s == nil {
		return "", err
	}
	return "always knows where " + s.Name + " is (Mind Spike), now in " + s.Place + ": " + s.Name + " can't hide from the character, and being Invisible doesn't help it against the character", nil
}

// projectMindSpike shows on the sheet where the creature Mind Spike tracks is.
func projectMindSpike(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	s, err := spikedBy(ctx, database, campaign, pc.ID, sheet.Concentration, now)
	if err != nil || s == nil {
		return err
	}
	sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: srd521.MindSpikeSpell, Label: "Mind Spike: " + s.Name + " is in " + s.Place, SourceID: srd521.SourceID(srd521.MindSpikeSpell)})
	return nil
}
