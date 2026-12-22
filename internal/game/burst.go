package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// BurstPlan is one Burst of Ingenuity use a prepared check or save will spend.
type BurstPlan struct {
	Familiar    uuid.UUID
	Now         int
	Outstanding []int
}

// prepareBurst offers the Sphinx of Wonder familiar's use for the character's
// own roll: it returns the plan, or the reason it can't be used.
func prepareBurst(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter) (*BurstPlan, string, error) {
	const unavailable = "Burst of Ingenuity needs your living Sphinx of Wonder familiar within 30 feet."
	familiar, err := ReadFamiliar(ctx, database, campaign.ID, pc, false)
	if err != nil {
		return nil, "", err
	}
	if familiar == nil || familiar.Summon.Kind != srd521.SphinxForm || !familiar.Present || familiar.Distance > srd521.BurstFeet {
		return nil, unavailable, nil
	}
	conditions, err := srd521.DecodeConditions(familiar.Target.Raw)
	if err != nil || conditions.Incapacitated {
		return nil, "Your familiar can't take a Reaction now.", nil
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(familiar.Target.Raw, &stored); err != nil {
		return nil, unavailable, nil
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, "", err
	}
	outstanding, err := srd521.BurstOutstanding(stored[srd521.BurstKey], stored[srd521.CreatureLongRestKey], now)
	if err != nil {
		return nil, err.Error(), nil
	}
	if len(outstanding) >= srd521.BurstUses {
		return nil, "Your Sphinx of Wonder has used Burst of Ingenuity twice; it comes back when the sphinx completes a Long Rest.", nil
	}
	return &BurstPlan{Familiar: familiar.Target.ID, Now: now, Outstanding: outstanding}, "", nil
}

// addBurst adds the chosen use to an available check or save preview, and ties
// its revision to the familiar's current state.
func addBurst(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction) error {
	p := result.Preview
	if !p.Available {
		return nil
	}
	plan, reason, err := prepareBurst(ctx, database, campaign, pc)
	if err != nil {
		return err
	}
	if plan == nil {
		p.Available, p.Reason, p.Modifier = false, reason, nil
		result.SaveDamage = nil
		return nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, plan})
	if err != nil {
		return err
	}
	p.ExpectedRevision = fmt.Sprintf("burst-v1:%x", sha256.Sum256(encoded))
	p.Options = append(p.Options, fmt.Sprintf("Burst of Ingenuity: your Sphinx of Wonder uses its Reaction to add 2 to this roll (%d of 2 daily uses left). A roll that fails without a die spends none.", srd521.BurstUses-len(plan.Outstanding)))
	result.Burst = plan
	return nil
}

// prepareBurstCheck previews an ability check or saving throw with the use.
func prepareBurstCheck(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	base := intent
	base.EntryID = ""
	result, err := prepareStoredActionBase(ctx, database, campaign, pc, base, lock, false)
	if err != nil {
		return nil, err
	}
	result.Preview.Intent.EntryID = intent.EntryID
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		result.Preview.Available, result.Preview.Reason, result.Preview.Modifier = false, "Burst of Ingenuity on a check or save works outside encounters only.", nil
		return result, nil
	}
	return result, addBurst(ctx, database, campaign, pc, result)
}
