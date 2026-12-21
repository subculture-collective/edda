package game

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestAccessibleCraftToolsUsesCommittedCustody(t *testing.T) {
	toolID, anotherID, bagID := uuid.New(), uuid.New(), uuid.New()
	record := func(id uuid.UUID, identity string, extra map[string]any) gearRecord {
		t.Helper()
		facts := map[string]any{"srd521_item": identity}
		for k, value := range extra {
			facts[k] = value
		}
		raw, err := json.Marshal(facts)
		if err != nil {
			t.Fatal(err)
		}
		return gearRecord{ID: id, Quantity: 1, Properties: raw}
	}
	tool := record(toolID, srd521.SmithsToolsIdentity, nil)
	spare := record(anotherID, srd521.SmithsToolsIdentity, nil)
	other := record(uuid.New(), srd521.WoodcarversToolIdentity, nil)
	bag := record(bagID, srd521.BackpackIdentity, map[string]any{srd521.BackpackContentsKey: []uuid.UUID{toolID}})
	cargo := func(entry CargoEntry) []Transport {
		return []Transport{{ID: uuid.New(), Kind: srd521.TransportAnimal, State: TransportState{
			Arrangement: &Arrangement{Cargo: []CargoEntry{entry}},
		}}}
	}
	for _, tc := range []struct {
		name       string
		transports []Transport
		gear       []gearRecord
		want       []string
	}{
		{"owned exact unpacked", nil, []gearRecord{tool, other}, []string{srd521.SmithsToolsIdentity}},
		{"packed", nil, []gearRecord{tool, bag, other}, nil},
		{"direct cargo", cargo(CargoEntry{ItemID: toolID}), []gearRecord{tool}, nil},
		{"cargo contents", cargo(CargoEntry{ItemID: bagID, Contents: []uuid.UUID{toolID}}), []gearRecord{tool, bag}, nil},
		{"unpacked exact spare", nil, []gearRecord{tool, bag, spare}, []string{srd521.SmithsToolsIdentity}},
		{"wrong identity despite equipment name", nil, []gearRecord{other}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := accessibleCraftTools(tc.transports, tc.gear, []string{srd521.SmithsToolsIdentity})
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("tool projection = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
	broken := record(bagID, srd521.BackpackIdentity, map[string]any{srd521.BackpackContentsKey: nil})
	if _, err := accessibleCraftTools(nil, []gearRecord{tool, broken}, []string{srd521.SmithsToolsIdentity}); err == nil {
		t.Fatal("ambiguous saved packing granted access to a tool")
	}
}
