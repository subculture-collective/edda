package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// prepareHeroicInspiration previews using or declining Heroic Inspiration on
// the die the character's last confirmed roll just made. It needs the held
// flag, an open window for an adapter-qualified die role, and no action since:
// every confirmed action adds a history turn, which ends the window. It rolls
// and writes nothing.
func prepareHeroicInspiration(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	// A neutral base: Wisdom checks stay open in untrained armor.
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available = false
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Reason = "Heroic Inspiration needs one you hold and the roll you just made."
	if pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || (intent.EntryID != srd521.HeroicUse && intent.EntryID != srd521.HeroicDecline) {
		return result, nil
	}
	held, err := srd521.DecodeHeroicInspiration(pc.Stats)
	if err != nil || !held {
		return result, nil
	}
	w, err := srd521.DecodeHeroicWindow(pc.Stats)
	if err != nil || w == nil {
		return result, nil
	}
	// Confirmation holds the campaign's turn exclusion, so no action can add a
	// turn between this read and the commit.
	var turn int
	if err := database.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1`, campaign.ID).Scan(&turn); err != nil {
		return nil, err
	}
	if turn != w.Turn {
		p.Reason = "The chance has passed: Heroic Inspiration is used immediately after the roll, before anything else happens."
		return result, nil
	}
	// A die role without an adapter has no window; DecodeHeroicWindow refuses it.
	encoded, err := json.Marshal([]any{p.ExpectedRevision, w, intent, turn})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("heroic-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason = true, ""
	p.Costs = []ActionCost{}
	die := w.Receipt.Dice[0].Value
	if intent.EntryID == srd521.HeroicUse {
		p.Costs = []ActionCost{{ResourceID: "heroic-inspiration", Amount: 1}}
		p.Options = []string{fmt.Sprintf("Reroll the d20 you just rolled (%d) and keep the new face, even if it is lower. Heroic Inspiration is spent. Your modifier and any Bless die stay in the new total.", die)}
	} else {
		p.Options = []string{fmt.Sprintf("Keep your roll (%d on the d20). Nothing is rolled or spent, and the chance ends.", die)}
	}
	p.CostStatus = "once"
	p.SourceIDs = []string{"srd-5.2.1:content/rules-glossary/heroic-inspiration"}
	result.Heroic = w
	return result, nil
}
