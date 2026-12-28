package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// The item grants exactly this cast. It never adds a spell to a build.
func prepareMissileWand(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, a *StoredAction, level int, lock bool) (*StoredAction, error) {
	p, item := a.Preview, a.Item
	p.Reason = "This use needs a held Wand of Magic Missiles."
	if item.Quantity != 1 || !srd521.MissileWandReady(item.Record.ItemFacts, level) {
		return a, nil
	}
	spell, ok := srd521.CohortSpellByID(srd521.MagicMissileSpell)
	if !ok || spell.Casting != srd521.CastingAction || spell.Concentration != 0 || spell.RangeFeet != 120 {
		p.Reason = "Magic Missile is unavailable."
		return a, nil
	}
	conditions, err := casterConditions(ctx, db, campaign, pc)
	if err != nil {
		return nil, err
	}
	plan := &CohortPlan{Spell: spell}
	reason, err := prepareCircle(ctx, db, campaign, pc, plan, nil, level, srd521.CohortRange(spell, 0), a.Clock, lock)
	if err != nil {
		return nil, err
	}
	if reason != "" || conditions.Has(srd521.ConditionBlinded) || len(plan.Targets) == 0 || plan.Strikes == 0 {
		p.Reason = "Magic Missile requires a known creature you can see within 120 feet."
		return a, nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, srd521.MissileWandSource, level, plan})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("missile-wand-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason, p.Modifier = true, "", nil
	p.MaxTargets = plan.MaxTargets
	for _, t := range plan.Targets {
		p.Targets = append(p.Targets, ActionTarget{ID: t.ID, Label: t.Name})
	}
	p.Options = []string{fmt.Sprintf("Cast level %d Magic Missile from the wand. Choose one target for all %d darts or one target per dart. No spell slot or components. Spending the last charge risks destroying the wand.", level, plan.Strikes)}
	p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}, {ResourceID: "wand-charges", Amount: level}}
	p.SourceIDs = []string{srd521.MissileWandSource, srd521.SourceID(spell.ID)}
	if item.FastHands {
		p.Costs[0].ResourceID = "bonus-action"
		p.Options, p.SourceIDs = append(p.Options, fastHandsNote), append(p.SourceIDs, srd521.FastHandsSource)
	}
	p.CostStatus = "fixture-only"
	item.MissileLevel, item.Encounter = level, true
	a.Cohort = plan
	return a, nil
}
