package game

import "testing"

func TestOnlyMonkWeaponsKeepMartialArts(t *testing.T) {
	held := func(name, id string) HeldItem {
		return HeldItem{Name: name, weapon: true, properties: []byte(`{"srd521_id":"` + id + `"}`)}
	}
	for name, tc := range map[string]struct {
		items []HeldItem
		want  string
	}{
		"empty hands":                {nil, ""},
		"a staff":                    {[]HeldItem{held("Staff", "quarterstaff")}, ""},
		"two light blades":           {[]HeldItem{held("Blade", "shortsword"), held("Knife", "dagger")}, ""},
		"a longsword":                {[]HeldItem{held("Sword", "longsword")}, "Sword"},
		"a longsword beside a knife": {[]HeldItem{held("Knife", "dagger"), held("Sword", "longsword")}, "Sword"},
		"a Shield":                   {[]HeldItem{{Name: "Shield", Shield: true}}, "Shield"},
		"a weapon Edda can't read":   {[]HeldItem{held("Relic", "")}, "Relic"},
		"a held torch isn't wielded": {[]HeldItem{{Name: "Torch"}}, ""},
	} {
		got := ""
		if item := (HeldObjects{Drop: tc.items}).notMonkWeapon(); item != nil {
			got = item.Name
		}
		if got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
