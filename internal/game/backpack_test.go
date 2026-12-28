package game

import (
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"testing"
)

func TestBackpackMalformedOwnershipFailsClosed(t *testing.T) {
	bag, item := uuid.New(), uuid.New()
	raw := []byte(fmt.Sprintf(`{"srd521_item":%q,"srd521_backpack_contents":[%q]}`, srd521.BackpackIdentity, item))
	g := gearRecord{ID: bag, Quantity: 2, Properties: raw}
	if _, err := packedOwner([]gearRecord{g}, item); err == nil {
		t.Fatal("stacked bag ownership ignored")
	}
	if _, _, reason, err := loadedGearWeight([]gearRecord{g}, g); err == nil && reason == "" {
		t.Fatal("stacked bag counted without contents")
	}
	g.Quantity = 1
	if owner, err := packedOwner([]gearRecord{g}, item); err != nil || owner != bag {
		t.Fatal(owner, err)
	}
	g.Properties = []byte(fmt.Sprintf(`{"srd521_item":%q,"srd521_backpack_contents":null}`, srd521.BackpackIdentity))
	if _, err := g.packContents(); err == nil {
		t.Fatal("null contents accepted")
	}
}

func TestBackpackSelectionScopesCargoToOwnedItems(t *testing.T) {
	bag, ownLoaded, ownFree, unowned, missing := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	gear := []gearRecord{
		{ID: bag, Name: "Backpack", Quantity: 1, Properties: []byte(fmt.Sprintf(`{"srd521_item":%q}`, srd521.BackpackIdentity))},
		{ID: ownLoaded},
		{ID: ownFree},
	}
	set := func(items ...uuid.UUID) []Transport {
		cargo := make([]CargoEntry, 0, len(items))
		for _, id := range items {
			cargo = append(cargo, CargoEntry{ItemID: id})
		}
		return []Transport{{State: TransportState{Arrangement: &Arrangement{Cargo: cargo}}}}
	}
	expect := func(all []Transport, chosen uuid.UUID, items []uuid.UUID, reason string) {
		t.Helper()
		got, why := backpackSelection(gear, all, chosen, items)
		if why != reason || (why == "" && got.ID != bag) || (why != "" && got.ID != uuid.Nil) {
			t.Fatalf("got selected=%t, reason=%q; want reason=%q", got.ID != uuid.Nil, why, reason)
		}
	}
	cargo := set(ownLoaded, unowned)
	expect(cargo, unowned, nil, "Choose one container of your own, not a stack.")
	expect(cargo, missing, nil, "Choose one container of your own, not a stack.")
	expect(cargo, bag, []uuid.UUID{ownLoaded, unowned}, "Only currently owned items can be packed.")
	expect(cargo, bag, []uuid.UUID{ownLoaded, missing}, "Only currently owned items can be packed.")
	expect(cargo, bag, []uuid.UUID{ownLoaded}, "Unload the item from its animal or vehicle before packing.")
	expect(set(bag), bag, nil, "Unload the Backpack before changing its contents.")
	expect(cargo, bag, []uuid.UUID{ownFree}, "")
}
