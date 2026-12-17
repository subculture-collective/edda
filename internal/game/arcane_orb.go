package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const ArcaneOrbSource = "srd-5.2.1:content/items/arcane-focus/variant/orb"

// heldArcaneOrb reads one source-identified, equipped singleton. Its own
// hand supplies the Material and Somatic components; other equipped objects
// and grapple hands must leave room for it. Never infer an Orb from its name.
func heldArcaneOrb(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, lock bool) (uuid.UUID, error) {
	held, err := ReadHeldObjects(ctx, database, campaign, pc.ID, lock)
	if err != nil {
		return uuid.Nil, err
	}
	if len(held.Unclassified) == 0 {
		return uuid.Nil, nil
	}
	rows, err := database.Query(ctx, `SELECT id FROM items
		WHERE campaign_id=$1 AND player_character_id=$2 AND equipped AND item_type='misc' AND quantity=1
		AND rarity='common'
  AND ((properties->>'srd521_item'=$3 AND NOT properties ? 'srd521_id')
    OR (properties->>'srd521_id'='arcane-focus-orb' AND NOT properties ? 'srd521_item'))
  AND (properties - 'srd521_item' - 'srd521_id' - 'srd521_acquisition')='{}'::jsonb
		ORDER BY id`, campaign, pc.ID, ArcaneOrbSource)
	if err != nil {
		return uuid.Nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return uuid.Nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return uuid.Nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign)
	if err != nil {
		return uuid.Nil, err
	}
	var grappling []string
	if encounter != nil && encounter.Status == "active" {
		grappling = GrapplingHands(encounter, pc.ID)
	}
	for _, id := range ids {
		other := held
		other.Unclassified = nil
		found := false
		for _, item := range held.Unclassified {
			if item.ID == id {
				found = true
			} else {
				other.Unclassified = append(other.Unclassified, item)
			}
		}
		if found {
			if _, err := FreeHand(other, grappling); err == nil {
				return id, nil
			}
		}
	}
	return uuid.Nil, nil
}

func arcaneOrbCanSupply(b *srd521.Build, spell srd521.CohortSpell, choice string) bool {
	if b.Casting == nil || b.Features == nil || !spell.NeedsComponents(choice) {
		return false
	}
	need := spell.ComponentNeed()
	if need.Material == "" || need.Costly || need.Consumed {
		return false
	}
	if _, fromFeat := srd521.InitiateFreeList(choice); fromFeat {
		return false
	}
	var listed bool
	switch b.Class {
	case "warlock":
		_, listed = srd521.WarlockListSpell(spell.ID)
	case "sorcerer":
		_, listed = srd521.SorcererListSpell(spell.ID)
	case "wizard":
		_, listed = srd521.WizardListSpell(spell.ID)
	}
	return listed
}
