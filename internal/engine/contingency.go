package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// releaseHeld puts the spell that the Contingency m holds into effect on its caster,
// which ends Contingency. It returns what the spell did and what the caster
// concentrates on afterwards.
func releaseHeld(ctx context.Context, tx pgx.Tx, campaignID, actor uuid.UUID, m game.StoryMagic, encounter *combat.Encounter, dice srd521.Dice) (*srd521.CohortCastReceipt, error) {
	campaign, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, actor, uuid.Nil, true)
	if err != nil {
		return nil, fmt.Errorf("read the caster: %w", err)
	}
	held, err := game.PrepareHeld(ctx, tx, campaign, pc, m, true)
	if err != nil {
		return nil, err
	}
	r := &srd521.CohortCastReceipt{}
	switch {
	case held.Fades:
		r.Results = []srd521.CohortResult{{Target: held.Name, Outcome: "ends at once, because you can't concentrate while Incapacitated"}}
	case held.Blocked != "":
		return nil, errors.New(held.Name + " can't take effect now: " + held.Blocked)
	default:
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return nil, err
		}
		targets, ok := held.Action.Cohort.Select(pc.ID, nil)
		if !ok {
			return nil, ErrActionRefresh
		}
		request := PreparedAction{ActionID: uuid.New(), Intent: held.Action.Preview.Intent, TargetID: pc.ID}
		if r, err = confirmSpellCohort(ctx, tx, campaignID, pc, held.Action, sheet, targets, encounter, request, dice); err != nil {
			return nil, err
		}
	}
	return r, game.EndContingency(ctx, tx, campaignID, actor, m.Cast)
}

// holdInFight sets off a Contingency in a fight.
func holdInFight(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, m game.StoryMagic, spring *game.WardSpring, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if spring == nil || !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	held, err := releaseHeld(ctx, tx, campaign, caster, m, encounter, dice)
	if err != nil {
		return err
	}
	r.Results = append(append(r.Results, srd521.CohortResult{Target: m.Contract().Label, Outcome: m.GoesOff(spring.What) + ". " + m.TakesHold()}), held.Results...)
	r.SourceIDs = append(r.SourceIDs, held.SourceIDs...)
	if held.Spell != "" {
		r.After = held.After
	}
	return nil
}

// holdInStory sets off a Contingency for the storyteller. It returns what it did.
func holdInStory(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, m game.StoryMagic, dice srd521.Dice) ([]srd521.CohortResult, error) {
	held, err := releaseHeld(ctx, tx, campaign, caster, m, nil, dice)
	if err != nil {
		return nil, err
	}
	return append([]srd521.CohortResult{{Target: "Contingency", Outcome: "goes off: " + m.TakesHold()}}, held.Results...), nil
}

// settleContingency ends a Contingency whose statuette a story tool took off its
// caster, and says so in the tool's result.
func settleContingency(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, result *tools.ToolResult) error {
	told, err := game.SettleContingency(ctx, tx, campaign)
	if err != nil || told == "" {
		return err
	}
	if result.Data == nil {
		result.Data = map[string]any{}
	}
	result.Data["contingency"] = strings.TrimSpace(told)
	return nil
}
