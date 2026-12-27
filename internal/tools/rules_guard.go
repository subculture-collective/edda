package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type campaignRulesReader interface {
	GetCampaignByID(context.Context, pgtype.UUID) (statedb.Campaign, error)
}

// srdStoryTools are the tools the storyteller may use in an SRD 5.2.1
// campaign: they tell the story and shape the world. The rules engine owns
// everything else, so a tool that would change Hit Points, items or conditions,
// or play a fight, is refused.
var srdStoryTools = map[string]bool{
	RequestCheckToolName: true,

	// Fights, experience, coins and items, within the limits of the rules engine.
	domain.StageFightTool: true, domain.AwardExperienceTool: true, domain.GiveCoinsTool: true,
	domain.AskPaymentTool: true, domain.OfferGoodsTool: true, domain.GiveItemTool: true, domain.TakeItemTool: true,
	domain.EndMagicTool: true, domain.SpringWardTool: true, domain.HarmWallTool: true,
	domain.PlaceObjectTool: true,

	// The scene and its people.
	"describe_scene": true, "present_choices": true, "generate_name": true,
	"create_npc": true, "update_npc": true, "establish_relationship": true,

	// What is true, and what has been told.
	"establish_fact": true, "revise_fact": true, "create_lore": true, "search_memory": true,

	// Places, and moving between them.
	"create_location": true, "create_city": true, "reveal_location": true,
	"move_player": true, "advance_time": true,

	// Peoples.
	"create_faction": true, "create_language": true, "create_culture": true,
	"create_belief_system": true, "create_economic_system": true,

	// Quests.
	"create_quest": true, "create_subquest": true, "update_quest": true,
	"complete_objective": true, "branch_quest": true, "link_quest_entity": true,
}

// SRDOnlyTools are the story tools that a legacy campaign doesn't have.
var SRDOnlyTools = []string{
	domain.RequestCheckTool, domain.StageFightTool, domain.AwardExperienceTool, domain.GiveCoinsTool,
	domain.AskPaymentTool, domain.OfferGoodsTool, domain.GiveItemTool, domain.TakeItemTool, domain.EndMagicTool,
	domain.SpringWardTool, domain.HarmWallTool, domain.PlaceObjectTool,
}

// SRDStoryTool says whether the storyteller may use the named tool in an
// SRD 5.2.1 campaign.
func SRDStoryTool(name string) bool { return srdStoryTools[name] }

// GuardCampaignRules checks every execution against persisted campaign
// metadata, even if tool filtering or engine gathering is bypassed. A legacy
// campaign may use every tool but SRDOnlyTools, an SRD 5.2.1 campaign only the
// story tools, and any other rules version none.
// Call it before sharing the registry with any concurrent callers.
func (r *Registry) GuardCampaignRules(q campaignRulesReader) {
	r.beforeExecute = func(ctx context.Context, name string, args map[string]any) error {
		id, ok := CurrentCampaignIDFromContext(ctx)
		if !ok {
			return errors.New("current campaign is required for tool execution")
		}
		campaign, err := q.GetCampaignByID(ctx, dbutil.ToPgtype(id))
		if err != nil {
			return fmt.Errorf("load tool campaign rules: %w", err)
		}
		version := domain.RulesVersion(campaign.RulesVersion)
		if version == domain.RulesVersionSRD521 && SRDStoryTool(name) {
			return storyArguments(name, args)
		}
		if err := domain.RequireLegacyRules(version); err != nil {
			return err
		}
		if slices.Contains(SRDOnlyTools, name) {
			return fmt.Errorf("%s needs an SRD 5.2.1 campaign", name)
		}
		return nil
	}
}

// storyArguments refuses the arguments of a story tool that would write rules
// state: the server's own srd521 records, and an NPC's death.
func storyArguments(name string, args map[string]any) error {
	if holdsRulesKey(args) {
		return errors.New("srd521 properties are reserved for the rules engine")
	}
	if _, set := args["alive"]; set && name == "update_npc" {
		return errors.New("the rules engine decides whether an NPC lives; leave out alive")
	}
	return nil
}

func holdsRulesKey(value any) bool {
	switch value := value.(type) {
	case map[string]any:
		for key, inner := range value {
			if strings.HasPrefix(strings.ToLower(key), "srd521_") || holdsRulesKey(inner) {
				return true
			}
		}
	case []any:
		for _, inner := range value {
			if holdsRulesKey(inner) {
				return true
			}
		}
	}
	return false
}
