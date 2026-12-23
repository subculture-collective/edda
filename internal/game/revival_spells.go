package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

func init() {
	cohortRules[srd521.MassHealSpell] = "Creatures you can see within 60 feet share 700 Hit Points. Each one, in the order you choose them, regains what it's missing until the 700 are spent. A creature that regains Hit Points also loses the Blinded, Deafened and Poisoned conditions. You don't split the points yourself. In an encounter it reaches only you."
	cohortRules[srd521.RegenerateSpell] = "A 1 minute casting: a creature you touch regains 4d8 + 15 Hit Points. Then, for 1 hour, it regains 1 Hit Point at the start of each of its turns in a fight, or for every 6 seconds of campaign time outside one. A new casting replaces the old one. Edda tracks no severed body parts, so none regrow, and Dispel Magic doesn't end it. You can't cast it during a fight."
	cohortRules[srd521.ResurrectionSpell] = "A 1 hour casting: a dead creature you touch returns with all its Hit Points if it died less than a year ago, not of old age, was not Undead when it died and its spirit is willing. The spell allows up to a century, but raising a creature dead a year or more strains the caster, and Edda doesn't play that strain. It neutralizes poisons, closes mortal wounds and restores missing body parts. It leaves a -4 penalty on every D20 Test that each of the creature's completed Long Rests reduces by 1. A creature's remains need a ruled maximum to be targeted. Consumes a diamond you own recorded at 1,000 GP or more. Outside encounters only."
	cohortRules[srd521.TrueResurrectionSpell] = "A 1 hour casting: a dead creature you touch returns with all its Hit Points if it died no more than 200 years ago (Gentle Repose days don't count), not of old age, and its spirit is willing. It restores an Undead creature to life, replaces a lost body, neutralizes poisons and ends the curses on your own character. Edda tracks no magical contagions. You need the creature's remains or your dead character to touch, and remains need a ruled maximum. Consumes a diamond you own recorded at 25,000 GP or more. Outside encounters only."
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

// prepareRestoration offers the creatures Mass Heal, Regenerate and the two
// Resurrections can reach, and names a missing diamond.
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
	tooOld := false
	plan.Targets = slices.DeleteFunc(append(found, remains...), func(t CohortTarget) bool {
		saves, decodeErr := srd521.DecodeDeathSaves(t.Raw)
		if (t.Kind == "character" && (decodeErr != nil || !saves.Dead)) || t.MaxHP < 1 || !srd521.Resurrectable(t.Raw, now, plan.Spell.ID) {
			return true
		}
		if dead, ok := srd521.DeadSeconds(t.Raw, now); plan.Spell.ID == srd521.ResurrectionSpell && ok && dead >= srd521.ResurrectionTaxSeconds {
			tooOld = true
			return true
		}
		return false
	})
	gp := srd521.ResurrectionDiamondMinGP
	if plan.Spell.ID == srd521.TrueResurrectionSpell {
		gp = srd521.TrueResurrectionDiamondMinGP
	}
	if plan.Material, err = readCostlyItem(ctx, database, campaign.ID, pc.ID, srd521.RevivifyDiamondID, gp, lock); err != nil {
		return "", err
	}
	switch {
	case tooOld && len(plan.Targets) == 0:
		return "That creature has been dead a year or more. Resurrection would strain you, and Edda doesn't play that strain.", nil
	case plan.Material == nil:
		return fmt.Sprintf("%s consumes a diamond you own recorded at %s GP or more.", plan.Spell.Label, map[int]string{srd521.ResurrectionDiamondMinGP: "1,000", srd521.TrueResurrectionDiamondMinGP: "25,000"}[gp]), nil
	}
	return "", nil
}
