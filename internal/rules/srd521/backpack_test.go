package srd521

import (
	"strings"
	"testing"
)

func TestBackpackExactDualCapacity(t *testing.T) {
	listing, err := EquipmentListingFor(BackpackIdentity)
	if err != nil || listing.Name != "Backpack" {
		t.Fatal(listing, err)
	}
	got, vol, err := BackpackCapacity([]BackpackContentMeasure{{WholePounds(20), 500}, {WholePounds(10), 500}})
	if err != nil || got != WholePounds(30) || vol != 1000 {
		t.Fatal(got, vol, err)
	}
	for _, v := range []struct {
		items []BackpackContentMeasure
		want  string
	}{
		{[]BackpackContentMeasure{{WholePounds(31), 1000}}, "30 lb"},
		{[]BackpackContentMeasure{{WholePounds(1), 1100}}, "1 cubic foot"},
		{[]BackpackContentMeasure{{Pounds{}, 1}}, "Unknown"},
		{[]BackpackContentMeasure{{WholePounds(1), 0}}, "Unknown"},
	} {
		if _, _, err := BackpackCapacity(v.items); err == nil || !strings.Contains(err.Error(), v.want) {
			t.Fatal(v, err)
		}
	}
}
