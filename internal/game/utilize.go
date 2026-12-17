package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// Creation records use compact IDs, including specific gaming sets, while
// purchases use the full variant. Never infer a tool from its display name.
func ownedTool(raw []byte, kind, rarity string) string {
	if kind != "misc" || rarity != "common" || ReadItemIdentity(raw).Unreadable {
		return ""
	}
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) != nil {
		return ""
	}
	for k := range props {
		if k != "srd521_item" && k != "srd521_id" && k != "srd521_acquisition" {
			return ""
		}
	}
	var id string
	if props["srd521_id"] != nil {
		if props["srd521_item"] != nil || json.Unmarshal(props["srd521_id"], &id) != nil {
			return ""
		}
	} else {
		id = ReadItemIdentity(raw).Identity
	}
	return id
}

// ToolHints checks the common availability gate once per tool. Every
// printed task of a tool uses the same ability and availability rules.
func ToolHints(ctx context.Context, db statedb.DBTX, c statedb.Campaign, pc statedb.PlayerCharacter, item statedb.Item) []string {
	if db == nil || c.RulesVersion != string(domain.RulesVersionSRD521) || item.CampaignID != c.ID || item.PlayerCharacterID != pc.ID || item.Quantity < 1 {
		return nil
	}
	labels := srd521.ToolTasks(ownedTool(item.Properties, item.ItemType, item.Rarity))
	if len(labels) == 0 {
		return nil
	}
	a, err := PrepareStoredAction(ctx, db, campaignToDomain(c), playerCharacterToDomain(pc), ActionIntent{ActorID: dbutil.FromPgtype(pc.ID), Kind: srd521.ItemUse, EntryID: dbutil.FromPgtype(item.ID).String() + ":utilize-1"}, false)
	if err != nil || a == nil || a.Preview == nil || !a.Preview.Available {
		return nil
	}
	return labels
}

func previewTool(p *ActionPreview, roll *srd521.ToolRoll, sheet *srd521.CharacterSheet) {
	modifier, sources, err := srd521.CheckModifier(sheet, roll.Check)
	if err != nil {
		return
	}
	p.Available, p.Reason, p.Modifier = true, "", &modifier
	p.Options = []string{fmt.Sprintf("%s: %s (%s %+d vs DC %d). Roll only. Resolve consequences separately.", roll.Name, strings.ReplaceAll(roll.Task, "-", " "), roll.Check.Ability, modifier.Value, roll.DC)}
	p.SourceIDs = append(sources, roll.Identity)
	p.CostStatus = "none"
	p.Costs = nil
	p.Targets = nil
}
