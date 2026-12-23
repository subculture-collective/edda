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

// flameCast is one resolved Sacred Flame. Damaged says the save failed; Taken
// is what the creature lost after its Resistances.
type flameCast struct {
	Damaged, Potent bool
	Dice            []int
	Total, Taken    int
	Outcome         string
}

// castSacredFlame rolls the creature's Dexterity save against dc and applies
// the Radiant damage. dc and the plan's caster level come from whoever or
// whatever casts: the caster's sheet or a scroll.
func castSacredFlame(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, plan *game.CohortPlan, target game.CohortTarget, dc, now int, encounter *combat.Encounter, dice srd521.Dice) (*flameCast, error) {
	bless, err := game.BlessCastID(ctx, tx, campaignID, target.ID, now)
	if err != nil {
		return nil, err
	}
	save, err := srd521.ResolveSacredFlame(plan.Level, dc, target.DexSave, bless, encounter.BaneOn(target.ID), dice)
	if err != nil {
		return nil, err
	}
	if save.Success {
		return &flameCast{Outcome: "succeeds on the Dexterity save: no damage"}, nil
	}
	// Potent Spellcasting adds the Cleric's Wisdom modifier once to a Cleric
	// cantrip's damage; a save that stops the damage stops it.
	potent := srd521.ClericPotentBonus(sheet, plan.Spell)
	out := &flameCast{Damaged: true, Potent: potent != 0, Dice: save.Dice, Total: max(0, save.Damage+potent)}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: "radiant", Amount: out.Total}, encounter)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		encounter.SetHP(target.ID, hp)
	}
	out.Taken = taken
	out.Outcome = fmt.Sprintf("fails the Dexterity save: takes %d radiant damage", taken) + srd521.ResistanceNote(resisted)
	if out.Potent {
		out.Outcome += fmt.Sprintf(" (Potent Spellcasting adds your Wisdom modifier, %+d, to the damage)", potent)
	}
	return out, nil
}
