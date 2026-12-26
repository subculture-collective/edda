package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.SummonDragonSpell] = "A Draconic Spirit, a Large Dragon that flies 60 feet, appears within 60 feet while you concentrate, up to 1 hour. It has AC 14 + the spell's level and 50 Hit Points, with 10 more for each slot level above 5, and it acts right after you. It takes the Dodge action until you order it to attack, which costs no action: summon-dragon:attack or summon-dragon:dodge. It then makes half as many Rend attacks as the spell's level with your spell attack, reach 10 feet, 1d6 + 4 + the spell's level Piercing damage each, and breathes: each foe in a 30-foot Cone makes a Dexterity save against your spell save DC, 2d6 damage of the type you chose, half on a success. It resists Acid, Cold, Fire, Lightning and Poison damage, and you resist the one of them you chose until the spell ends. The spirit disappears at 0 Hit Points or when the spell ends."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.SummonDragonSpell)
}

const (
	// dragonSpaceKey, in the caster's stats, says where its next Draconic Spirit appears.
	dragonSpaceKey     = "srd521_dragon_space"
	dragonSpaceProfile = "srd521-dragon-space-v1"
)

// ReadDragonSpace reads the ruled space at the caster's location, or nil.
func ReadDragonSpace(stats []byte, location *uuid.UUID) *srd521.FamiliarSpace {
	return readSummonSpace(stats, location, dragonSpaceKey, dragonSpaceProfile)
}

// dragonSpace asks where a Draconic Spirit appears.
func (b *sceneBuilder) dragonSpace() *SceneForm {
	reach := srd521.SummonDragonRangeFeet
	if b.build.Features != nil && slices.Contains(b.build.Features.Metamagic, "distant-spell") {
		reach = srd521.DistantRange(reach, false)
	}
	return b.summonSpace("Draconic Spirit", dragonSpaceKey, dragonSpaceProfile, srd521.SummonDragonRangeFeet, reach)
}

// prepareSummonDragon offers a casting at the ruled space within feet, and returns what
// blocks it. Dragon Companion and an item's casting need no Material component.
func prepareSummonDragon(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, feet int, lock bool) (string, error) {
	if blocked := appearsAt(pc, plan, ReadDragonSpace(pc.Stats, pc.CurrentLocationID), feet); blocked != "" || !plan.Spell.Costly {
		return blocked, nil
	}
	material, err := plan.costly(ctx, database, campaign.ID, pc.ID, srd521.SummonDragonComponentID, srd521.SummonDragonComponentGP, lock)
	if err != nil {
		return "", err
	}
	if material == nil {
		return "Summon Dragon needs an object engraved with a dragon, worth at least 500 GP.", nil
	}
	plan.Material = material
	return "", nil
}
