package srd521

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The qualified crafting procedures: Crafting Nonmagical Items (#2115) and
// Brewing Potions of Healing (#2116), SRD 5.2.1 p. 103. Each only describes a
// project for the ledger; it keeps no record and takes no payment of its own.

const (
	ProcedureNonmagicalCrafting = "nonmagical-crafting"
	ProcedurePotionBrewing      = "potion-brewing"
)

const (
	NonmagicalCraftingSourceID = "srd-5.2.1:content/equipment/crafting-nonmagical-items"
	PotionBrewingSourceID      = "srd-5.2.1:content/equipment/brewing-potions-of-healing"
)

const itemIdentityPrefix = "srd-5.2.1:content/items/"

const (
	LightHammerIdentity     = itemIdentityPrefix + "light-hammer/variant/standard"
	LongbowIdentity         = itemIdentityPrefix + "longbow/variant/standard"
	PlateArmorIdentity      = itemIdentityPrefix + "plate-armor/variant/standard"
	ShieldIdentity          = itemIdentityPrefix + "shield/variant/standard"
	HealingPotionIdentity   = itemIdentityPrefix + healingPotionSlug + "/variant/basic"
	SmithsToolsIdentity     = itemIdentityPrefix + "smiths-tools/variant/standard"
	WoodcarversToolIdentity = itemIdentityPrefix + "woodcarvers-tools/variant/standard"
	HerbalismKitIdentity    = itemIdentityPrefix + "herbalism-kit/variant/standard"
)

const (
	InkIdentity                   = itemIdentityPrefix + "ink/variant/standard"
	CalligraphersSuppliesIdentity = itemIdentityPrefix + "calligraphers-supplies/variant/standard"
)

// Brewing one Potion of Healing takes 1 day and 25 GP of raw material. The
// specific clause replaces the general time formula.
const (
	PotionBrewingDays   = 1
	PotionBrewingCostCP = 25 * GoldValueCP
)

// nonmagicalCraftTools are the tools this procedure reads. Their catalogue
// Craft entries (pp. 93-94) say what each makes.
var nonmagicalCraftTools = []string{SmithsToolsIdentity, WoodcarversToolIdentity, CalligraphersSuppliesIdentity}

// toolCraftEntries indexes the printed Craft line of every catalogued tool.
var toolCraftEntries = sync.OnceValues(func() (map[string][]ItemToolCraft, error) {
	index := map[string][]ItemToolCraft{}
	a, err := LoadItems253()
	if err != nil {
		return nil, err
	}
	for _, f := range a.Families {
		for _, v := range f.Variants {
			if v.Details.Tool != nil {
				index[v.ID] = v.Details.Tool.Craft
			}
		}
	}
	b, err := LoadItems254()
	if err != nil {
		return nil, err
	}
	for _, f := range b.Families {
		for _, v := range f.Variants {
			if v.Details.Tool != nil {
				index[v.ID] = v.Details.Tool.Craft
			}
		}
	}
	c, err := LoadItems255()
	if err != nil {
		return nil, err
	}
	for _, f := range c.Families {
		for _, v := range f.Variants {
			if v.Details.Tool != nil {
				index[v.ID] = v.Details.Tool.Craft
			}
		}
	}
	return index, nil
})

// itemSlug is the family part of a catalogue variant ID.
func itemSlug(identity string) string {
	slug, _, _ := strings.Cut(strings.TrimPrefix(identity, itemIdentityPrefix), "/")
	return slug
}

// ToolCraftCovers reports whether the tool's printed Craft entry lists the
// Equipment row, by name or by one of its weapon and armor groups, and does not
// except it.
func ToolCraftCovers(tool string, listing EquipmentListing) (bool, error) {
	index, err := toolCraftEntries()
	if err != nil {
		return false, err
	}
	slug := itemSlug(listing.Identity)
	for _, entry := range index[tool] {
		var covered bool
		switch entry.Item {
		case "any-melee-weapon":
			covered = listing.Category == "weapon" && listing.attack == "melee"
		case "ranged-weapons":
			covered = listing.Category == "weapon" && listing.attack == "ranged"
		case "medium-armor":
			covered = listing.armor == "medium"
		case "heavy-armor":
			covered = listing.armor == "heavy"
		default:
			covered = entry.Item == slug
		}
		// Armor exceptions print without "Armor": "Medium armor (except Hide)".
		if covered && !slices.Contains(entry.Except, slug) && !slices.Contains(entry.Except, strings.TrimSuffix(slug, "-armor")) {
			return true, nil
		}
	}
	return false, nil
}

// CraftMaterialCP is half the purchase cost. whole is false when the half is not
// a whole number of Copper Pieces: the source rounds down without naming a unit,
// so only a GM ruling gives the amount.
func CraftMaterialCP(priceCP int64) (cp int64, whole bool) {
	return priceCP / 2, priceCP%2 == 0
}

// CraftDaysAlone is the purchase cost in GP divided by 10, a fraction rounded up
// to a day.
func CraftDaysAlone(priceCP int64) int64 {
	const perDay = 10 * GoldValueCP
	return (priceCP + perDay - 1) / perDay
}

// CraftSharedDays divides the time by the number of characters working. whole is
// false when the share is not a whole day: the source gives no rounding.
func CraftSharedDays(alone int64, workers int) (days int64, whole bool) {
	n := int64(max(workers, 1))
	return alone / n, alone%n == 0
}

// formatShare writes the exact shared time, such as "2.5" or "5/3".
func formatShare(alone int64, workers int) string {
	n := int64(workers)
	if alone*10%n == 0 {
		return fmt.Sprintf("%d.%d days", alone/n, alone*10/n%10)
	}
	return fmt.Sprintf("%d/%d days", alone, n)
}

func describeNonmagical(p CraftProposal) (CraftDescriptor, error) {
	var out CraftDescriptor
	listing, err := EquipmentListingFor(p.Product)
	if err != nil {
		return out, err
	}
	tool := ""
	for _, candidate := range nonmagicalCraftTools {
		covers, err := ToolCraftCovers(candidate, listing)
		if err != nil {
			return out, err
		}
		if covers {
			tool = candidate
			break
		}
	}
	if tool == "" || len(p.Workers) == 0 {
		return out, refuseCraft("No supported tool Craft entry lists the %s.", listing.Name)
	}
	toolListing, err := EquipmentListingFor(tool)
	if err != nil {
		return out, err
	}
	out = CraftDescriptor{Procedure: ProcedureNonmagicalCrafting, Product: CraftProduct{Identity: p.Product, Name: listing.Name, ItemType: listing.ItemType()},
		Tool: tool, ToolName: toolListing.Name, SourceIDs: []string{NonmagicalCraftingSourceID, tool, p.Product}}
	for _, w := range p.Workers {
		out.Participants = append(out.Participants, w.ID)
	}
	if err := out.CheckRequirements(p.Workers, p.Owned); err != nil {
		return out, refuseCraft("Unavailable: %s.", err)
	}
	if assistants, allowed := len(p.Workers)-1, 1+int(p.Rulings[RulingExtraAssistants].Number); assistants > allowed {
		return out, refuseCraft("Normally only one other character can assist. More assistants need a recorded GM allowance; %d are allowed.", allowed)
	} else if assistants > 1 {
		out.Rulings = append(out.Rulings, RulingExtraAssistants)
	}
	if available, ok := p.Rulings[RulingMaterialAvailability]; !ok || !available.Flag {
		return out, refuseCraft("The GM has not recorded that appropriate raw materials are available.")
	}
	out.Rulings = append(out.Rulings, RulingMaterialAvailability)
	cost, whole := CraftMaterialCP(listing.PriceCP)
	if !whole {
		ruled, ok := p.Rulings[RulingMaterialAmount]
		if !ok {
			return out, refuseCraft("Half the purchase cost is not a whole number of Copper Pieces and the source names no rounding unit; the GM must record the raw-material amount.")
		}
		cost = ruled.Number
		out.Rulings = append(out.Rulings, RulingMaterialAmount)
	}
	alone := CraftDaysAlone(listing.PriceCP)
	days, whole := CraftSharedDays(alone, len(p.Workers))
	if !whole {
		ruled, ok := p.Rulings[RulingDayCount]
		if !ok {
			return out, refuseCraft("The shared time is %s and the source gives no rounding; the GM must record the day count.", formatShare(alone, len(p.Workers)))
		}
		days = ruled.Number
		out.Rulings = append(out.Rulings, RulingDayCount)
	}
	out.CostCP, out.Days = cost, int(days)
	return out, nil
}

func describeBrewing(p CraftProposal) (CraftDescriptor, error) {
	var out CraftDescriptor
	if len(p.Workers) != 1 {
		return out, refuseCraft("Brewing a Potion of Healing takes no assistant.")
	}
	kit, err := EquipmentListingFor(HerbalismKitIdentity)
	if err != nil {
		return out, err
	}
	out = CraftDescriptor{Procedure: ProcedurePotionBrewing,
		Product:      CraftProduct{Identity: HealingPotionIdentity, Name: "Potion of Healing", ItemType: "consumable", Slug: healingPotionSlug},
		Participants: []string{p.Workers[0].ID}, Days: PotionBrewingDays, CostCP: PotionBrewingCostCP,
		Tool: HerbalismKitIdentity, ToolName: kit.Name, SourceIDs: []string{PotionBrewingSourceID, HerbalismKitIdentity, HealingPotionIdentity}}
	if err := out.CheckRequirements(p.Workers, p.Owned); err != nil {
		return out, refuseCraft("Unavailable: %s.", err)
	}
	return out, nil
}

// CraftProcedures are the qualified procedures. A catalogue record or a tool's
// Craft entry makes nothing else craftable.
func CraftProcedures() []CraftProcedure {
	return []CraftProcedure{
		{ID: ProcedureNonmagicalCrafting, Products: []CraftOffering{{LightHammerIdentity, "Light Hammer"}, {LongbowIdentity, "Longbow"}, {PlateArmorIdentity, "Plate Armor"}, {InkIdentity, "Ink"}},
			Tools: nonmagicalCraftTools, Assistants: true,
			RulingKinds: []string{RulingMaterialAvailability, RulingMaterialAmount, RulingDayCount, RulingExtraAssistants}, Describe: describeNonmagical},
		{ID: ProcedurePotionBrewing, Products: []CraftOffering{{HealingPotionIdentity, "Potion of Healing"}}, Tools: []string{HerbalismKitIdentity}, Describe: describeBrewing},
		magicCraftProcedure(),
		scrollScribingProcedure(),
	}
}

// CraftRefusalFor names why a product no procedure makes is refused.
func CraftRefusalFor(product string) string {
	if product == ShieldIdentity {
		return "No Craft entry lists the Shield, so it needs a GM tool assignment, and no Shield project is qualified. " + UnqualifiedCraftReason
	}
	if reason, ok := scribingRefusal(product); ok {
		return reason
	}
	return UnqualifiedCraftReason
}
