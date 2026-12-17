package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// PackContent is one inventory stack. The printed unit distinguishes days,
// sheets and flasks from individual items.
type PackContent struct {
	ItemGearContent
	Name string `json:"name"`
}

type EquipmentPack struct {
	Identity string        `json:"identity"`
	Name     string        `json:"name"`
	Contents []PackContent `json:"contents"`
}

// PackFor resolves the seven equipment packs of pp. 96, 97 and 99. An
// unknown child invalidates the entire grant.
func PackFor(identity string) *EquipmentPack {
	l, err := EquipmentListingFor(identity)
	if err != nil || l.gear == nil || len(l.gear.Contents) == 0 {
		return nil
	}
	switch identity {
	case EquipmentIdentityForSlug("burglars-pack"), EquipmentIdentityForSlug("diplomats-pack"), EquipmentIdentityForSlug("dungeoneers-pack"), EquipmentIdentityForSlug("entertainers-pack"), EquipmentIdentityForSlug("explorers-pack"), EquipmentIdentityForSlug("priests-pack"), EquipmentIdentityForSlug("scholars-pack"):
	default:
		return nil
	}
	p := &EquipmentPack{Identity: identity, Name: l.Name}
	for _, part := range l.gear.Contents {
		child, err := EquipmentListingFor(EquipmentIdentityForSlug(part.Item))
		if err != nil || child.gear == nil || len(child.gear.Contents) > 0 || part.Quantity < 1 {
			return nil
		}
		p.Contents = append(p.Contents, PackContent{ItemGearContent: part, Name: child.Name})
	}
	return p
}

func (p EquipmentPack) Summary() string {
	var parts []string
	for _, c := range p.Contents {
		unit := ""
		if c.Unit != "item" {
			unit = " (" + c.Unit + ")"
		}
		parts = append(parts, fmt.Sprintf("%d × %s%s", c.Quantity, c.Name, unit))
	}
	return strings.Join(parts, ", ")
}

// ClothingTraits describes the clothes. A trait never authorizes entry.
func ClothingTraits(identity string) []string {
	switch identity {
	case EquipmentIdentityForSlug("clothes-fine"), EquipmentIdentityForSlug("clothes-travelers"), EquipmentIdentityForSlug("robe"):
		if l, err := EquipmentListingFor(identity); err == nil && l.gear != nil {
			return slices.Clone(l.gear.Traits)
		}
	}
	return nil
}
