package srd521

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

// AuthoredBackground is GM content, never a player grant or a replacement
// for a printed record. Adapted from SRD 5.2.1 pp. 83, 192–193 (see Attribution).
// Tool and items use exact catalogue variant IDs. Feat subchoices stay with
// the feat owner. No price, proficiency source or ability adjustment is input.
type AuthoredBackground struct {
	Name      string           `json:"name"`
	Abilities []string         `json:"abilities"`
	Feat      string           `json:"feat"`
	Skills    []string         `json:"skills"`
	Tool      string           `json:"tool"`
	Items     []BackgroundItem `json:"items"`
	Gold      int              `json:"gold"`
}
type BackgroundItem struct {
	Identity string `json:"identity"`
	Quantity int    `json:"quantity"`
}

var ErrAuthoredBackground = errors.New("invalid authored background")

func (b AuthoredBackground) Validate() error {
	_, err := b.equipment()
	return err
}

func (b AuthoredBackground) equipment() (EquipmentPackage, error) {
	var empty EquipmentPackage
	if b.Name == "" || strings.TrimSpace(b.Name) != b.Name || strings.IndexFunc(b.Name, unicode.IsControl) >= 0 || len(b.Abilities) != 3 || len(b.Skills) != 2 || b.Skills[0] == b.Skills[1] || !isSkilledSkill(b.Skills[0]) || !isSkilledSkill(b.Skills[1]) || b.Gold < 0 || b.Gold > 50 {
		return empty, ErrAuthoredBackground
	}
	for i, a := range b.Abilities {
		if !slices.Contains(abilityNames, a) || slices.Contains(b.Abilities[:i], a) {
			return empty, ErrAuthoredBackground
		}
	}
	feat, ok := featByID(b.Feat)
	tool, err := EquipmentListingFor(b.Tool)
	if !ok || feat.category != FeatOrigin || err != nil || tool.Category != "tool" {
		return empty, ErrAuthoredBackground
	}
	pack := EquipmentPackage{ID: EquipmentPackageA, Gold: b.Gold}
	remaining := int64(50-b.Gold) * GoldValueCP
	for _, item := range b.Items {
		l, err := EquipmentListingFor(item.Identity)
		if err != nil || l.PriceCP <= 0 || item.Quantity <= 0 || int64(item.Quantity) > remaining/l.PriceCP {
			return empty, ErrAuthoredBackground
		}
		switch l.Category {
		case "weapon":
			if l.proficiency != "simple" {
				return empty, ErrAuthoredBackground
			}
		case "tool", "adventuring-gear":
		default:
			return empty, ErrAuthoredBackground
		}
		remaining -= int64(item.Quantity) * l.PriceCP
		id := strings.TrimSuffix(strings.TrimPrefix(l.Identity, "srd-5.2.1:content/items/"), "/variant/standard")
		pack.Items = append(pack.Items, grant(id, l.Name, l.ItemType(), item.Quantity))
	}
	if remaining != 0 {
		return empty, ErrAuthoredBackground
	}
	return pack, nil
}

// Scores uses the same assignment and cap checks as a printed background.
func (b AuthoredBackground) Scores(a AbilityRecord) (map[string]int, error) {
	if b.Validate() != nil || a.Background != "" {
		return nil, ErrAuthoredBackground
	}
	return a.scoresFor([3]string(b.Abilities))
}
