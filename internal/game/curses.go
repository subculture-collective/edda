package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// cursedAttunements matches the cursed magic items their holder is attuned to.
const cursedAttunements = `properties->'` + srd521.ItemAttunedKey + `'='true'::jsonb AND properties->'` + srd521.ItemCursedKey + `'='true'::jsonb`

// CreatureCurses are the curses on one creature, each read from the effect that
// placed it: its live Geas, the live Hexes on it and, in an encounter, each
// Bestow Curse and the curse of a Mummy's Rotting Fist.
type CreatureCurses struct {
	Geas   string
	Hexes  []CohortEffect
	Bestow []combat.TurnEffect
	// Memory says that Modify Memory changed what it remembers, which is no
	// curse but which Remove Curse restores all the same.
	Memory bool
	// Befuddled says that a Befuddlement is on it, which only Greater Restoration,
	// Heal and Wish end.
	Befuddled bool
}

// Any reports a creature that Remove Curse does something for.
func (c CreatureCurses) Any() bool { return c.Geas != "" || c.Memory || len(c.Hexes)+len(c.Bestow) > 0 }

// readCreatureCurses reads what curses a creature now.
func readCreatureCurses(ctx context.Context, database statedb.DBTX, campaignID, id uuid.UUID, encounter *combat.Encounter, now int) (CreatureCurses, error) {
	var c CreatureCurses
	var properties []byte
	if err := database.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&properties); err != nil {
		return c, err
	}
	if geas, ok := srd521.LiveGeas(properties, now); ok {
		c.Geas = geas.CastID
	}
	c.Memory = len(srd521.AlteredMemories(properties)) > 0
	mind, err := befuddled(properties, id, now)
	if err != nil {
		return c, err
	}
	c.Befuddled = mind != nil
	if c.Hexes, err = ReadCohortEffects(ctx, database, campaignID, id, srd521.HexSpell, now); err != nil {
		return c, err
	}
	if encounter != nil && encounter.Status == "active" {
		for _, t := range encounter.TurnEffectsOn(id) {
			if t.Kind == combat.TurnEffectBestowCurse || t.Kind == combat.TurnEffectRottingFist {
				c.Bestow = append(c.Bestow, t)
			}
		}
	}
	return c, nil
}

// prepareRemoveCurse offers each of the characters that carries a curse, every
// known creature the caster can touch, and each cursed magic item one of the
// characters is attuned to. A creature is offered whether or not it is cursed,
// so the offer says nothing about it.
func prepareRemoveCurse(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, characters []CohortTarget, rangeFeet, now int, lock bool) error {
	for _, t := range characters {
		if curses, err := srd521.DecodeCurses(t.Raw); err == nil && len(curses) > 0 {
			plan.Targets = append(plan.Targets, t)
		}
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet}, lock)
	if err != nil {
		return err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	plan.Curses = map[uuid.UUID]CreatureCurses{}
	for _, t := range creatures {
		if plan.Curses[t.ID], err = readCreatureCurses(ctx, database, campaign.ID, t.ID, encounter, now); err != nil {
			return err
		}
	}
	plan.Targets = append(plan.Targets, creatures...)
	items, err := readCohortItems(ctx, database, campaign, pc, cursedAttunements, characters[1:], lock)
	if err != nil {
		return err
	}
	for _, t := range items {
		t.Detail = " (cursed item; ends the Attunement)"
		plan.Targets = append(plan.Targets, t)
	}
	return nil
}
