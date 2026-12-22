package srd521

import (
	"encoding/json"
	"testing"
)

func TestHandItemReadsWeaponsFociAndBoughtItems(t *testing.T) {
	bought := func(slug string) string { return `{"srd521_item":"` + EquipmentIdentityForSlug(slug) + `"}` }
	for name, tc := range map[string]struct {
		record, weapon, focus string
		ok                    bool
	}{
		"weapon":                  {`{"srd521_id":"mace"}`, "mace", "", true},
		"bought weapon":           {bought("shortbow"), "shortbow", "", true},
		"enhanced weapon":         {`{"srd521_id":"mace","srd521_item":"` + EquipmentIdentityForSlug("mace") + `"}`, "mace", "", true},
		"orb":                     {`{"srd521_id":"arcane-focus-orb"}`, "", FocusArcane, true},
		"bought orb":              {`{"srd521_item":"srd-5.2.1:content/items/arcane-focus/variant/orb"}`, "", FocusArcane, true},
		"arcane staff":            {`{"srd521_id":"arcane-focus-quarterstaff"}`, "quarterstaff", FocusArcane, true},
		"bought arcane staff":     {`{"srd521_item":"srd-5.2.1:content/items/arcane-focus/variant/staff"}`, "quarterstaff", FocusArcane, true},
		"druid staff":             {`{"srd521_id":"druidic-focus-quarterstaff"}`, "quarterstaff", FocusDruidic, true},
		"bought druid staff":      {`{"srd521_item":"srd-5.2.1:content/items/druidic-focus/variant/wooden-staff"}`, "quarterstaff", FocusDruidic, true},
		"mistletoe":               {`{"srd521_id":"druidic-focus-sprig-of-mistletoe"}`, "", FocusDruidic, true},
		"spellbook":               {`{"srd521_id":"spellbook","srd521_wizard_owner":"w"}`, "", FocusBook, true},
		"orb with two identities": {`{"srd521_id":"arcane-focus-orb","srd521_item":"srd-5.2.1:content/items/arcane-focus/variant/orb"}`, "", "", false},
		"holy symbol":             {`{"srd521_id":"holy-symbol"}`, "", "", false},
		"rope":                    {bought("rope"), "", "", false},
		"armor":                   {`{"srd521_id":"chain-mail"}`, "", "", false},
		"unidentified":            {`{"name":"orb"}`, "", "", false},
		"malformed":               {`[]`, "", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			item, ok := ReadHandItem(json.RawMessage(tc.record))
			if ok != tc.ok || item.Weapon != tc.weapon || item.Focus != tc.focus {
				t.Fatalf("%+v, %v", item, ok)
			}
			if ok && (item.Name == "" || item.SourceID == "") {
				t.Fatalf("no name or source: %+v", item)
			}
			weapon, isWeapon := HandWeapon(json.RawMessage(tc.record))
			if isWeapon != (tc.weapon != "") || weapon.ID != tc.weapon {
				t.Fatalf("weapon %+v, %v", weapon, isWeapon)
			}
		})
	}
}

// Every focus and weapon in a starting package must be something the class can
// hold, and every class's training must cover weapon attacks.
func TestStartingHandItemsServeTheirClass(t *testing.T) {
	for _, class := range CreationOptions().Classes {
		build, err := SupportedBuildForChoices(class.Name, "Soldier", firstChoices(&class, "soldier"))
		if err != nil {
			t.Fatal(err)
		}
		hp := build.StartingHP()
		sheet, err := Project(confirmed(t, build), 1, hp, hp, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := WeaponAttackerClass(sheet); got != class.ID {
			t.Errorf("%s: weapon training of %q", class.ID, got)
		}
		for _, item := range classStartingEquipment[class.ID].items {
			record, _ := json.Marshal(map[string]string{"srd521_id": item.ID})
			hand, ok := ReadHandItem(record)
			if ok && hand.Focus != "" && !CastsThrough(class.ID, hand.Focus) {
				t.Errorf("%s starts with a focus it can't use: %+v", class.ID, hand)
			}
		}
	}
}
