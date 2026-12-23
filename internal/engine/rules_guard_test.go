package engine

import (
	"context"
	"errors"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type rulesGuardQuerier struct {
	statedb.Querier
	version string
}

func (q rulesGuardQuerier) GetCampaignByID(context.Context, pgtype.UUID) (statedb.Campaign, error) {
	return statedb.Campaign{RulesVersion: q.version}, nil
}

func productionRegistry(t *testing.T, version string) (*tools.Registry, context.Context) {
	t.Helper()
	registry := tools.NewRegistry()
	if err := registerAllTools(registry, rulesGuardQuerier{version: version}, nil, nil); err != nil {
		t.Fatal(err)
	}
	return registry, tools.WithCurrentCampaignID(context.Background(), uuid.New())
}

func TestProductionToolsRefuseUnknownRules(t *testing.T) {
	registry, ctx := productionRegistry(t, "future-version")
	for _, tool := range registry.List() {
		if _, err := registry.Execute(ctx, tool.Name, nil); !errors.Is(err, domain.ErrLegacyRulesMutation) {
			t.Errorf("%s = %v", tool.Name, err)
		}
	}
}

// An SRD 5.2.1 storyteller reaches the story tools and no other: those that
// change Hit Points, items, experience, conditions or a fight stay refused.
func TestSRDCampaignRunsOnlyStoryTools(t *testing.T) {
	registry, ctx := productionRegistry(t, string(domain.RulesVersionSRD521))
	// Reserved arguments stop a story tool before it reads the database, so
	// their refusal shows that the rules guard let the tool through.
	reserved := map[string]any{"properties": map[string]any{"srd521_creature": map[string]any{}}}
	for _, tool := range registry.List() {
		_, err := registry.Execute(ctx, tool.Name, reserved)
		switch {
		case err == nil:
			t.Errorf("%s ran with reserved rules properties", tool.Name)
		case errors.Is(err, domain.ErrLegacyRulesMutation) == tools.SRDStoryTool(tool.Name):
			t.Errorf("%s = %v, story tool %v", tool.Name, err, tools.SRDStoryTool(tool.Name))
		}
	}
	for _, name := range []string{
		"update_player_hp", "update_player_stats", "update_player_status", "add_experience", "level_up", "add_item", "create_item",
		"remove_item", "modify_item", "rest", "roll_dice", "skill_check", "initiate_combat", "combat_round",
		"apply_damage", "apply_condition", "resolve_combat", "grant_feat", "allocate_skill", "add_ability", "remove_ability",
	} {
		if tools.SRDStoryTool(name) {
			t.Errorf("%s changes rules state and must not be a story tool", name)
		}
	}
}

func TestLegacyCampaignCantRequestChecks(t *testing.T) {
	registry, ctx := productionRegistry(t, string(domain.RulesVersionLegacy))
	ctx = tools.WithCurrentPlayerCharacterID(ctx, uuid.New())
	if _, err := registry.Execute(ctx, tools.RequestCheckToolName, map[string]any{"kind": "ability-check", "skill": "stealth", "dc": 10, "reason": "slip past"}); err == nil {
		t.Fatal("a legacy campaign asked for an SRD check")
	}
}
