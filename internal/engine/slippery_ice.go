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

const slipperyIceSource = "srd-5.2.1:content/gameplay-toolbox/slippery-ice"

type slipperyIceReceipt struct {
	Trigger string              `json:"trigger"`
	Check   srd521.CheckReceipt `json:"check"`
	Prone   bool                `json:"prone"`
}

func resolveSlipperyIce(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, trigger string, dice srd521.Dice) (slipperyIceReceipt, error) {
	a := e.Active()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, a.ID, uuid.Nil, true)
	if err != nil {
		return slipperyIceReceipt{}, err
	}
	if !a.Player || e.Ice == nil || pc.CurrentLocationID == nil || e.Ice.Location != *pc.CurrentLocationID || e.Ice.Actor != a.ID {
		return slipperyIceReceipt{}, ErrActionRefresh
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return slipperyIceReceipt{}, err
	}
	now, err := damageClock(ctx, tx, campaign, e)
	if err != nil {
		return slipperyIceReceipt{}, err
	}
	if err := game.ApplyWardingBond(ctx, tx, campaign, a.ID, now, sheet); err != nil {
		return slipperyIceReceipt{}, err
	}
	if sheet.Wards, err = game.ReadWards(ctx, tx, campaign, a.ID, now, e); err != nil {
		return slipperyIceReceipt{}, err
	}
	bless, err := rollBlessCast(ctx, tx, campaign, a.ID, e)
	if err != nil {
		return slipperyIceReceipt{}, err
	}
	// The legacy encounter does not have a general Bane/Slow save-modifier
	// owner for environmental hazards. Do not silently omit either.
	if e.BaneOn(a.ID) != "" || e.ArmorPenalty(a.ID) != 0 {
		return slipperyIceReceipt{}, fmt.Errorf("Unsupported live modifier on the slippery ice save.")
	}
	// Smite of Protection's Half Cover adds to this Dexterity save too.
	if save, ok := sheet.Saves["dexterity"]; ok {
		save.Value += srd521.CoverSaveBonus("dexterity", e.CoverOf(a.ID, "none"))
		sheet.Saves["dexterity"] = save
	}
	conditions := a.SaveConditions()
	advantage := e.Hasted(a.ID) || a.Dodging && !a.IsIncapacitated() && !a.Effects().SpeedZero && e.BaseSpeed() > 0
	resolution, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.SavingThrow, Ability: "dexterity", Conditions: &conditions, Bless: bless, Advantage: advantage, Saver: a.ID.String(), SaveAgainst: "the slippery ice"}, srd521.Difficulty{Value: 10, PlayerKnown: true, OutcomeKnown: true}, dice)
	if err != nil {
		return slipperyIceReceipt{}, err
	}
	r := resolution.PlayerReceipt()
	r.SourceIDs = append(r.SourceIDs, slipperyIceSource)
	if r.Outcome == "failure" && !a.IsProne() {
		after, err := a.Conditions.WithInstance(srd521.ConditionInstance{ID: "slippery-ice:" + a.ID.String(), Condition: srd521.ConditionProne, Source: slipperyIceSource})
		if err != nil {
			return slipperyIceReceipt{}, err
		}
		a.Conditions = after
	}
	return slipperyIceReceipt{Trigger: trigger, Check: r, Prone: a.IsProne()}, nil
}
