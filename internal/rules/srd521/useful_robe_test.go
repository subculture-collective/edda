package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

// The robe's patches are those of its catalogue record, and each becomes something that
// Edda can record.
func TestRobeOfUsefulItems(t *testing.T) {
	var printed struct {
		Fixed  []string                 `json:"fixed_patches"`
		Copies int                      `json:"copies_of_each_fixed_patch"`
		Table  []struct{ Min, Max int } `json:"patch_table"`
		Others ItemDice                 `json:"other_patches"`
	}
	raw := catalogue(t)[RobeOfUsefulItemsID]
	if err := json.Unmarshal(raw.Details["useful_items"], &printed); err != nil {
		t.Fatal(err)
	}
	fixed, last := 0, 0
	for _, p := range robePatches {
		if p.most == 0 {
			fixed++
			continue
		}
		if row := printed.Table[0]; row.Min != last+1 || row.Max != p.most {
			t.Error(p, row)
		}
		last, printed.Table = p.most, printed.Table[1:]
	}
	if fixed != len(printed.Fixed) || len(printed.Table) != 0 || last != 100 || printed.Copies != 2 || printed.Others.Dice != 4 || printed.Others.Sides != 4 {
		t.Error(fixed, last, printed)
	}
	m, _ := ReadMagicItem([]byte(`{"srd521_item":"` + EquipmentIdentityForSlug(RobeOfUsefulItemsID) + `"}`))
	if raw.Attunement.Mode != "none" || Attunable(RobeOfUsefulItemsID) || raw.Equip.Mode != "wear" || !m.Playable() {
		t.Fatal(raw)
	}
}

func TestRobePatches(t *testing.T) {
	// Four d4 of 2 are eight rolls on the table.
	got, err := robePatchesFound(&seqDice{faces: []int{2, 2, 2, 2, 1, 8, 9, 22, 83, 84, 97, 100}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"Dagger patch": 2, "Sack patch": 2, "bag of coins patch": 2, "silver coffer patch": 1, "iron door patch": 1, "Spell Scroll patch": 1, "Mastiffs patch": 1, "Portable Ram patch": 2, "pit patch": 0}
	for part, n := range want {
		if got[part] != n {
			t.Errorf("%s: %d, want %d", part, got[part], n)
		}
	}
	last := 0
	for _, p := range robePatches {
		if p.most > 0 && p.most <= last {
			t.Error("the table", p)
		}
		last = max(last, p.most)
		for _, y := range p.yields {
			switch {
			case y.Gear != "":
				if name, kind, props, err := y.Item(60); err != nil || name == "" || kind == "" || len(props) == 0 {
					t.Error(y, name, kind, props, err)
				}
			case y.Animal != "":
				if _, _, err := TransportRow(TransportAnimal, y.Animal); err != nil {
					t.Error(err)
				}
			case y.Vessel != "":
				if _, _, err := TransportRow(TransportVessel, y.Vessel); err != nil {
					t.Error(err)
				}
			}
		}
	}
	if last != 100 {
		t.Error("the table ends at", last)
	}
	for what, want := range map[string]string{
		"Fireball": "", "Spell Scroll of Bless": "", "“scroll of Misty Step”.": "",
		"Wish": "has level 9", "Fire Bolt": "has level 0", "Something": "Name one spell", "": "Name one spell",
	} {
		gift, err := PowerScroll("robe-patch-scroll", what)
		if want == "" && (err != nil || gift.Item.Scroll == nil) || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Error(what, gift, err)
		}
	}
	if gift, err := PowerScroll("robe-patch-dagger", "x"); gift != nil || err != nil {
		t.Error(gift, err)
	}
}
