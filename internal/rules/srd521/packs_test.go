package srd521

import (
	"fmt"
	"slices"
	"testing"
)

func TestEquipmentPackCatalogue(t *testing.T) {
	for slug, want := range map[string][]string{
		"burglars-pack":     {"content.backpack-1-item", "content.ball-bearings-1-item", "content.bell-1-item", "content.candle-10-item", "content.crowbar-1-item", "content.lantern-hooded-1-item", "content.oil-7-flask", "content.rations-5-day", "content.rope-1-item", "content.tinderbox-1-item", "content.waterskin-1-item"},
		"clothes-fine":      {"trait.expensive-fabrics-with-expertly-crafted-details", "trait.required-for-admission-to-some-events-and-locations"},
		"clothes-travelers": {"trait.resilient-garments-for-travel-in-various-environments"},
		"diplomats-pack":    {"content.chest-1-item", "content.clothes-fine-1-item", "content.ink-1-item", "content.ink-pen-5-item", "content.lamp-1-item", "content.case-map-or-scroll-2-item", "content.oil-4-flask", "content.paper-5-sheet", "content.parchment-5-sheet", "content.perfume-1-item", "content.tinderbox-1-item"},
		"dungeoneers-pack":  {"content.backpack-1-item", "content.caltrops-1-item", "content.crowbar-1-item", "content.oil-2-flask", "content.rations-10-day", "content.rope-1-item", "content.tinderbox-1-item", "content.torch-10-item", "content.waterskin-1-item"},
		"entertainers-pack": {"content.backpack-1-item", "content.bedroll-1-item", "content.bell-1-item", "content.lantern-bullseye-1-item", "content.costume-3-item", "content.mirror-1-item", "content.oil-8-flask", "content.rations-9-day", "content.tinderbox-1-item", "content.waterskin-1-item"},
		"explorers-pack":    {"content.backpack-1-item", "content.bedroll-1-item", "content.oil-2-flask", "content.rations-10-day", "content.rope-1-item", "content.tinderbox-1-item", "content.torch-10-item", "content.waterskin-1-item"},
		"priests-pack":      {"content.backpack-1-item", "content.blanket-1-item", "content.holy-water-1-item", "content.lamp-1-item", "content.rations-7-day", "content.robe-1-item", "content.tinderbox-1-item"},
		"robe":              {"trait.vocational-or-ceremonial-significance", "trait.required-colors-or-symbols-for-admission-to-some-events-and-locations"},
		"scholars-pack":     {"content.backpack-1-item", "content.book-1-item", "content.ink-1-item", "content.ink-pen-1-item", "content.lamp-1-item", "content.oil-10-flask", "content.parchment-10-sheet", "content.tinderbox-1-item"},
	} {
		id := EquipmentIdentityForSlug(slug)
		var got []string
		if p := PackFor(id); p != nil {
			for _, part := range p.Contents {
				got = append(got, fmt.Sprintf("content.%s-%d-%s", part.Item, part.Quantity, part.Unit))
			}
		}
		for _, trait := range ClothingTraits(id) {
			got = append(got, "trait."+trait)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v want %v", slug, got, want)
		}
	}
}
