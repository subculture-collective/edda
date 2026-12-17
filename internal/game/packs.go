package game

import (
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// OwnedPack recognizes catalogue identities saved by starting equipment and
// the trade owner. Labels and client-provided manifests are never grants.
func OwnedPack(raw []byte, kind, rarity string, quantity int, equipped bool) *srd521.EquipmentPack {
	if kind != "misc" || rarity != "common" || quantity < 1 || equipped {
		return nil
	}
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) != nil {
		return nil
	}
	for k := range props {
		switch k {
		case "srd521_id", "srd521_item", "srd521_acquisition":
		default:
			return nil
		}
	}
	if props["srd521_id"] != nil && props["srd521_item"] != nil {
		return nil
	}
	id := ReadItemIdentity(raw)
	if id.Unreadable {
		return nil
	}
	return srd521.PackFor(id.Identity)
}
