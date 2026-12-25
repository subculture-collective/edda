package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func init() {
	cohortRules[srd521.MassHealSpell] = "Creatures you can see within 60 feet share 700 Hit Points. Each one, in the order you choose them, regains what it's missing until the 700 are spent. A creature that regains Hit Points also loses the Blinded, Deafened and Poisoned conditions. You don't split the points yourself. In an encounter it reaches only you."
	cohortRules[srd521.RegenerateSpell] = "A 1 minute casting: a creature you touch regains 4d8 + 15 Hit Points. Then, for 1 hour, it regains 1 Hit Point at the start of each of its turns in a fight, or for every 6 seconds of campaign time outside one. Any severed body part it has regrows after 2 minutes. A new casting replaces the old one, and Dispel Magic doesn't end it. You can't cast it during a fight."
	cohortRules[srd521.ResurrectionSpell] = "A 1 hour casting: a dead creature you touch returns with all its Hit Points if it died no more than a century ago, not of old age, was not Undead when it died and its spirit is willing. It neutralizes poisons, closes mortal wounds and restores missing body parts. It leaves a -4 penalty on every D20 Test that each of the creature's completed Long Rests reduces by 1. Raising a creature dead 365 days or longer strains you: until you finish a Long Rest you can't cast spells and have Disadvantage on D20 Tests. A creature's remains need a ruled maximum to be targeted. Consumes a diamond you own recorded at 1,000 GP or more. Outside encounters only."
	cohortRules[srd521.TrueResurrectionSpell] = "A 1 hour casting: a dead creature you touch returns with all its Hit Points if it died no more than 200 years ago (Gentle Repose days don't count), not of old age, and its spirit is willing. It restores an Undead creature to life, replaces a lost body, neutralizes poisons and ends the curses on your own character. You need the creature's remains or your dead character to touch. If the GM rules that nothing is left of the body of one that died elsewhere, speak its name instead: it gets a new body beside you, and what it carried comes with it. Remains need a ruled maximum. Consumes a diamond you own recorded at 25,000 GP or more. Outside encounters only."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.MassHealSpell)
}

// remainsMaxHP is a dead creature's maximum, from the ruling it had as a spell
// target; its row holds no maximum.
func remainsMaxHP(properties []byte) int {
	var stored struct {
		Target struct {
			MaxHP int `json:"max_hp"`
		} `json:"srd521_spell_target"`
	}
	if json.Unmarshal(properties, &stored) != nil {
		return 0
	}
	return max(0, stored.Target.MaxHP)
}

// prepareRestoration offers the creatures Mass Heal, Regenerate, the two Resurrections
// and Reincarnate can reach, and names a missing material.
func prepareRestoration(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, characters func(cohortNeeds) ([]CohortTarget, error), rangeFeet, now int, lock bool) (string, error) {
	switch plan.Spell.ID {
	case srd521.MassHealSpell, srd521.RegenerateSpell:
		needs := cohortNeeds{rangeFeet: rangeFeet, visible: plan.Spell.ID == srd521.MassHealSpell}
		found, err := characters(needs)
		if err != nil {
			return "", err
		}
		creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
		if err != nil {
			return "", err
		}
		plan.Targets = append(append([]CohortTarget{self}, living(found)...), creatures...)
		if plan.Spell.ID == srd521.MassHealSpell {
			plan.MaxTargets = len(plan.Targets)
		}
		return "", nil
	}

	found, err := characters(cohortNeeds{rangeFeet: rangeFeet})
	if err != nil {
		return "", err
	}
	remains, err := readCohortRemains(ctx, database, campaign, pc, rangeFeet, lock)
	if err != nil {
		return "", err
	}
	for i := range remains {
		remains[i].MaxHP = remainsMaxHP(remains[i].Raw)
	}
	dead := deadHere(append(found, remains...))
	gp := srd521.ResurrectionDiamondMinGP
	switch plan.Spell.ID {
	case srd521.ReincarnateSpell:
		return prepareReincarnate(ctx, database, campaign, pc, plan, dead, now, lock)
	case srd521.TrueResurrectionSpell:
		gp = srd521.TrueResurrectionDiamondMinGP
		lost, err := readLostBodies(ctx, database, campaign, pc, lock)
		if err != nil {
			return "", err
		}
		dead = append(dead, deadHere(lost)...)
	}
	plan.Targets = slices.DeleteFunc(dead, func(t CohortTarget) bool { return !srd521.Resurrectable(t.Raw, now, plan.Spell.ID) })
	if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.RevivifyDiamondID, gp, lock); err != nil {
		return "", err
	}
	if plan.Material == nil {
		return fmt.Sprintf("%s consumes a diamond you own recorded at %s GP or more.", plan.Spell.Label, map[int]string{srd521.ResurrectionDiamondMinGP: "1,000", srd521.TrueResurrectionDiamondMinGP: "25,000"}[gp]), nil
	}
	return "", nil
}

// regrowthLine tells the storyteller on whom here Regenerate works, because the story
// decides which body parts a creature lost.
func regrowthLine(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) (string, error) {
	rows, err := database.Query(ctx, `SELECT CASE WHEN w.id=p.id THEN 'the character' ELSE w.name END FROM player_characters p JOIN (
			SELECT id,name,campaign_id,current_location_id AS place,stats AS facts FROM player_characters WHERE status='active'
			UNION ALL SELECT id,name,campaign_id,location_id,properties FROM npcs WHERE alive
		) w ON w.campaign_id=p.campaign_id AND w.place=p.current_location_id
		WHERE p.id=$1 AND p.campaign_id=$2 AND (w.facts#>>'{`+srd521.RegenerateKey+`,ends_at}')::bigint>$3 ORDER BY w.id<>p.id,w.name,w.id`, actor, campaign, now)
	if err != nil {
		return "", fmt.Errorf("read who regenerates: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", fmt.Errorf("read who regenerates: %w", err)
	}
	if len(names) == 0 {
		return "", nil
	}
	return "Regenerate works on " + joinNames(names) + ": any severed body part grows back after 2 minutes", nil
}
