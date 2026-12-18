package srd521

import "testing"

func TestAmmunitionUnits(t *testing.T) {
	for slug, n := range map[string]int{"arrows": 20, "bolts": 20, "bullets-firearm": 10, "bullets-sling": 20, "needles": 50} {
		got, count := AmmunitionBundle("srd-5.2.1:content/items/ammunition/variant/" + slug)
		if got != slug || count != n {
			t.Errorf("%s: %s %d", slug, got, count)
		}
		for store, kind := range map[string]string{"quiver": "arrows", "case-crossbow-bolt": "bolts", "pouch": ""} {
			want := 0
			if kind == slug {
				want = 20
			}
			if capacity := AmmunitionCapacity(EquipmentIdentityForSlug(store), slug); capacity != want {
				t.Errorf("%s %s: %d", store, slug, capacity)
			}
		}
	}
}
