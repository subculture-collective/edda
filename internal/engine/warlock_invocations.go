package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// repellingBlast pushes a Large or smaller creature up to 10 feet straight away
// after a hit with the cantrip Repelling Blast chose, and returns what to add to
// the cast's outcome ("" when the invocation doesn't apply). Positions exist
// only in an encounter; elsewhere the push is only named.
func repellingBlast(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, spell srd521.CohortSpell, creature uuid.UUID, outcome string, encounter *combat.Encounter) (string, error) {
	if !srd521.HasFeature(sheet, srd521.FeatureRepelling+":"+spell.ID) || (outcome != "hit" && outcome != "critical-hit") {
		return "", nil
	}
	if !activeEncounter(encounter) || encounterActor(encounter, creature) == nil {
		return "; Repelling Blast could push it up to 10 feet straight away (no positions are tracked outside encounters)", nil
	}
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2`, creature, campaignID).Scan(&properties); err != nil {
		return "", err
	}
	size, err := game.CreatureSize(properties, encounter.Bandit, encounter.Beast)
	if err != nil {
		return "; Repelling Blast needs the creature's size, which is not known, so it isn't pushed", nil
	}
	if ok, err := srd521.PushSizeAllows(size); err != nil || !ok {
		return "; Repelling Blast can't push a creature of its size", nil
	}
	moved := encounter.MasteryPush(srd521.RepellingBlastFeet)
	if moved == 0 {
		return "; Repelling Blast pushes it nowhere: the declared path is blocked", nil
	}
	return fmt.Sprintf("; Repelling Blast pushes it %d feet straight away: the distance is now %d feet", moved, *encounter.Space.DistanceFeet), nil
}
