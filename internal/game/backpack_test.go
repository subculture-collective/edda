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
