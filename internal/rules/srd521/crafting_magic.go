package srd521

import (
	"fmt"
	"slices"
)

const (
	ProcedureMagicCrafting     = "magic-item-crafting"
	MagicCraftSourceID         = "srd-5.2.1:content/equipment/crafting-magic-items"
	PlusOnePlateIdentity       = itemIdentityPrefix + "armor-1-2-or-3/variant/plus-1"
	ResistancePotionIdentity   = itemIdentityPrefix + "potion-of-resistance/variant/standard"
	MagicDetectionWandIdentity = itemIdentityPrefix + "wand-of-magic-detection/variant/standard"
	AlchemistsSuppliesIdentity = itemIdentityPrefix + "alchemists-supplies/variant/standard"
	MagicPlateMaterialsCP      = 2000 * GoldValueCP
	// The printed example adds the entire ordinary Plate Armor purchase cost.
	MagicPlatePurchaseCP = 1500 * GoldValueCP
)

// SRD p.207, Crafting Time and Cost table (Spell Scrolls are excluded).
var magicCraftTimeCosts = map[string]struct {
	Days int64
	GP   int64
}{
	"common": {5, 50}, "uncommon": {10, 200}, "rare": {50, 2000}, "very-rare": {125, 20000}, "legendary": {250, 100000},
}

// SRD p.206-207, Magic Item Tools table. Only the three named fixtures execute.
var magicCraftCategoryTools = map[string][]string{
	"armor":  {"Leatherworker’s Tools", "Smith’s Tools", "Weaver’s Tools"},
	"potion": {"Alchemist’s Supplies", "Herbalism Kit"},
	"ring":   {"Jeweler’s Tools"}, "rod": {"Woodcarver’s Tools"},
	"scroll": {"Calligrapher’s Supplies"}, "staff": {"Woodcarver’s Tools"},
	"wand": {"Woodcarver’s Tools"}, "weapon": {"Leatherworker’s Tools", "Smith’s Tools", "Woodcarver’s Tools"},
	"wondrous item": {"Tinker’s Tools", "tool required to make the nonmagical item on which the magic item is based"},
}

func magicCraftProcedure() CraftProcedure {
	return CraftProcedure{ID: ProcedureMagicCrafting, Products: []CraftOffering{
		{PlusOnePlateIdentity, "Armor, +1 (Plate Armor)"}, {ResistancePotionIdentity, "Potion of Resistance"}, {MagicDetectionWandIdentity, "Wand of Magic Detection"},
	}, Tools: []string{SmithsToolsIdentity, HerbalismKitIdentity, AlchemistsSuppliesIdentity, WoodcarversToolIdentity}, Assistants: true,
		RulingKinds: []string{RulingMaterialAvailability, RulingDayCount, RulingExtraAssistants}, Describe: describeMagicCraft}
}

func describeMagicCraft(p CraftProposal) (CraftDescriptor, error) {
	var out CraftDescriptor
	if len(p.Workers) == 0 {
		return out, refuseCraft("The project needs a crafter.")
	}
	if avail, ok := p.Rulings[RulingMaterialAvailability]; !ok || !avail.Flag {
		return out, refuseCraft("The GM has not recorded that appropriate raw materials are available.")
	}
	base := ""
	var tools []string
	switch p.Product {
	case PlusOnePlateIdentity:
		base = PlateArmorIdentity
		tools = []string{SmithsToolsIdentity}
	case ResistancePotionIdentity:
		tools = []string{AlchemistsSuppliesIdentity, HerbalismKitIdentity}
	case MagicDetectionWandIdentity:
		tools = []string{WoodcarversToolIdentity}
	default:
		return out, refuseCraft("Unqualified magic item; see the magic-item coverage spike (#2123).")
	}
	listing, err := MagicListingFor(p.Product)
	if err != nil {
		return out, err
	}
	incorporated, err := listing.Incorporated(base)
	if err != nil {
		return out, err
	}
	if incorporated != nil && incorporated.PriceCP != MagicPlatePurchaseCP {
		return out, fmt.Errorf("Plate Armor purchase cost drift")
	}
	out = CraftDescriptor{Procedure: ProcedureMagicCrafting, Product: CraftProduct{Identity: p.Product, Name: listing.TradeName(incorporated), ItemType: listing.ItemType(), Rarity: listing.Rarity, Base: base}, Rulings: []string{RulingMaterialAvailability}, SourceIDs: []string{MagicCraftSourceID, p.Product}}
	for _, w := range p.Workers {
		out.Participants = append(out.Participants, w.ID)
	}
	for _, tool := range tools {
		listing, err := EquipmentListingFor(tool)
		if err != nil {
			return out, err
		}
		if p.Workers[0].ProficientWith(listing.Name) && slices.Contains(p.Owned, tool) {
			out.Tool, out.ToolName = tool, listing.Name
			break
		}
	}
	if out.Tool == "" {
		return out, refuseCraft("The crafter must carry and be proficient with a tool for this item’s category.")
	}
	out.SourceIDs = append(out.SourceIDs, out.Tool)
	if base != "" {
		out.SourceIDs = append(out.SourceIDs, base)
	}
	if err := out.CheckRequirements(p.Workers, p.Owned); err != nil {
		return out, refuseCraft("Unavailable: %s.", err)
	}
	if assistants, allowed := len(p.Workers)-1, 1+int(p.Rulings[RulingExtraAssistants].Number); assistants > allowed {
		return out, refuseCraft("Normally only one other character can assist. More assistants need a recorded GM allowance; %d are allowed.", allowed)
	} else if assistants > 1 {
		out.Rulings = append(out.Rulings, RulingExtraAssistants)
	}
	row, ok := magicCraftTimeCosts[listing.Rarity]
	if !ok {
		return out, refuseCraft("This item has no crafting time and cost.")
	}
	if listing.Consumable {
		row.Days /= 2
		row.GP /= 2
	}
	days, whole := CraftSharedDays(row.Days, len(p.Workers))
	if !whole {
		ruled, ok := p.Rulings[RulingDayCount]
		if !ok {
			return out, refuseCraft("The shared time is %s and the source gives no rounding; the GM must record the day count.", formatShare(row.Days, len(p.Workers)))
		}
		days = ruled.Number
		out.Rulings = append(out.Rulings, RulingDayCount)
	}
	out.Days, out.CostCP = int(days), row.GP*GoldValueCP
	if base != "" {
		out.CostCP += MagicPlatePurchaseCP
	}
	return out, nil
}

// MagicMaterialAvailability implements the p.207 settlement chances. No
// settlement or invalid percentile is adjudicated rather than inferred.
func MagicMaterialAvailability(settlement string, percentile int) (bool, error) {
	if percentile < 1 || percentile > 100 {
		return false, fmt.Errorf("Invalid percentile.")
	}
	switch settlement {
	case "city":
		return percentile <= 75, nil
	case "town", "village":
		return percentile <= 25, nil
	default:
		return false, fmt.Errorf("The GM must record a settlement at the crafter’s location.")
	}
}
