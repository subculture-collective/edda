package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// preparePactBlade previews the isolated Warlock's Pact of the Blade: conjure
// the weapon the entry names and bond with it, or "end" to dismiss the bond.
// The conjuring is a Bonus Action, which an encounter's turn would have to
// spend; it is played outside an encounter only. It rolls and writes nothing.
func preparePactBlade(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "charisma"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "Pact of the Blade needs the isolated Warlock with that invocation."
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || envelope.Build == nil {
		return result, nil
	}
	if reason := srd521.PactBladeReason(envelope.Build, intent.EntryID); reason != "" {
		p.Reason = reason
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		p.Reason = "Conjuring a pact weapon takes a Bonus Action, which Edda plays only outside an encounter; conjure it before the encounter starts."
		return result, nil
	}
	old := envelope.Build.Features.PactWeapon
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/invocations/pact-of-the-blade"}
	if intent.EntryID == srd521.PactBladeEnd {
		w, _ := srd521.LookupWeapon(old)
		p.Options = []string{"Dismiss your pact weapon: the bond with your " + w.Name + " ends and the weapon disappears."}
	} else {
		w, _ := srd521.LookupWeapon(intent.EntryID)
		option := "Conjure a " + w.Name + " in your hand and bond with it: you are proficient with it, it is a Spellcasting Focus, and its attack and damage rolls can use your Charisma modifier."
		if old != "" {
			prior, _ := srd521.LookupWeapon(old)
			option += " The bond with your " + prior.Name + " ends and that weapon disappears."
		}
		p.Options = []string{option}
		p.SourceIDs = append(p.SourceIDs, w.SourceID)
	}
	p.Available, p.Reason = true, ""
	return result, nil
}
