package game

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ReadPotions reads the potions still working on a character at campaign second
// now, and the effects of the items it wears. A creature that is no character has
// none.
func ReadPotions(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]srd521.PotionEffect, error) {
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT CASE WHEN stats ? $3::text THEN stats ELSE '{}'::jsonb END FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign, srd521.PotionsKey).Scan(&stats); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	live, err := srd521.DecodePotionEffects(stats)
	return slices.DeleteFunc(live, func(e srd521.PotionEffect) bool {
		return e.StartedAt > now || e.ExpiresAt <= now || !e.WornStill(stats)
	}), err
}

// potionWeapon is a weapon an Oil of Sharpness can coat.
type potionWeapon struct {
	ID    uuid.UUID
	Name  string
	Stack bool
}

// preparePotion fills the preview of one potion or oil and names why it can't be
// used, or "". Drinking takes a Bonus Action; an oil takes its own time, which no
// fight leaves.
func preparePotion(sheet *srd521.CharacterSheet, potion srd521.Potion, weapons []potionWeapon, size string, encounter *combat.Encounter, plan *ItemPlan, p *ActionPreview) string {
	plan.Potion = &potion
	p.SourceIDs = potion.SourceIDs()
	fighting := encounter != nil && encounter.Status == "active"
	if potion.Apply == 0 {
		plan.Bonus, plan.Encounter = true, true
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: "item:" + plan.ItemID.String(), Amount: 1}}
		p.Options = []string{fmt.Sprintf("Drink the %s: you get %s. It is used up.", potion.Name, potion.Gives())}
		if potion.ID == srd521.PotionOfSpeedID && !fighting {
			return "Haste is played in an encounter: drink the " + potion.Name + " during one."
		}
		if fighting && potion.Spell == srd521.GaseousFormSpell && encounter.HeldTrue(p.Intent.ActorID) {
			return srd521.MoonbeamHolds
		}
		if potion.ID == srd521.PotionOfSpeedID && encounter.Hasted(p.Intent.ActorID) {
			return "You are already hasted, and equal effects don't add up."
		}
		if potion.Spell == srd521.EnlargeReduceSpell && size == "" || potion.ID == srd521.PotionOfFlyingID && sheet.Speed == nil {
			return "Your character sheet has no size and Speed for the " + potion.Name + " to change."
		}
		return potion.Reason(sheet)
	}
	p.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: potion.Apply / 60}, {ResourceID: "item:" + plan.ItemID.String(), Amount: 1}}
	if potion.ID != srd521.OilOfSharpnessID {
		p.Options = []string{fmt.Sprintf("Apply the %s to yourself and what you wear and carry, which takes %d minutes: you get %s. It is used up.", potion.Name, potion.Apply/60, potion.Gives())}
		if size == "large" || size == "huge" || size == "gargantuan" {
			return "One vial covers a creature no larger than Medium."
		}
		return ""
	}
	p.Options = []string{fmt.Sprintf("Coat a weapon with the %s, which takes 1 minute: %s. It is used up.", potion.Name, potion.Gives())}
	p.Targets = nil
	var stacks []string
	for _, w := range weapons {
		if w.Stack {
			stacks = append(stacks, w.Name)
			continue
		}
		p.Targets = append(p.Targets, ActionTarget{ID: w.ID, Label: w.Name})
	}
	if len(p.Targets) > 0 {
		return ""
	}
	if len(stacks) > 0 {
		return "One vial coats one weapon, and Edda can't take one out of a stack: " + strings.Join(stacks, ", ") + "."
	}
	return "You have no nonmagical Melee weapon that deals Slashing or Piercing damage."
}
