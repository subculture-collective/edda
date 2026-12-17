package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestToolUtilizeCatalogue(t *testing.T) {
	sheet := checkSheet(t, "athletics")
	count := 0
	for _, batch := range []int{253, 254, 255} {
		data, err := os.ReadFile(fmt.Sprintf("testdata/items_%d.json", batch))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Families []struct {
				Variants []struct {
					ID      string
					Details struct{ Tool ItemTool }
				}
			}
		}
		if err = json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		for _, family := range doc.Families {
			for _, v := range family.Variants {
				count++
				tool := v.Details.Tool
				if len(tool.Utilize) == 0 || len(ToolTasks(v.ID)) != len(tool.Utilize) {
					t.Fatal(v.ID)
				}
				for i, task := range tool.Utilize {
					u := PrepareToolRoll(v.ID, i+1, []byte(`{"srd521":{}}`), sheet)
					if u == nil || u.Check.Ability != tool.Ability || u.Task != task.Task || u.DC != task.DC {
						t.Fatal(v.ID, u)
					}
					res, err := ResolveCheck(sheet, u.Check, Difficulty{u.DC, true, true}, &sequenceDice{values: []int{9}})
					if err != nil || res.PlayerReceipt().Total != 10+sheet.Abilities[tool.Ability].Modifier.Value || *res.PlayerReceipt().DC != task.DC {
						t.Fatal(v.ID, res, err)
					}
				}
			}
		}
	}
	if count != 37 {
		t.Fatal(count)
	}
}
func TestToolUtilizeGrants(t *testing.T) {
	sheet := checkSheet(t, "athletics")
	stats := []byte(`{"srd521":{"creation_choices":{"tool":"lute","grants":[{"kind":"tool","id":"gaming-set/variant/dice"}]}},"srd521_creation":{"tool":"Lute"}}`)
	for id, want := range map[string]bool{"lute": true, "musical-instrument/variant/lute": true, "flute": false, "gaming-set/variant/dice": true, "gaming-set/variant/playing-cards": false} {
		u := PrepareToolRoll(id, 1, stats, sheet)
		if u == nil {
			t.Fatal(id)
		}
		mod, _, err := CheckModifier(sheet, u.Check)
		expected := sheet.Abilities[u.Check.Ability].Modifier.Value
		if want {
			expected += sheet.Proficiency.Value
		}
		if err != nil || mod.Value != expected {
			t.Fatal(id, mod, err)
		}
	}
}

func TestToolUtilizeExactSource(t *testing.T) {
	sheet := checkSheet(t, "athletics")
	for _, tc := range []struct {
		stats, id string
		trained   bool
	}{
		{`{"srd521":{"class":"fighter"},"srd521_creation":{"tool":"Dice Set"}}`, "gaming-set/variant/dice", true},
		{`{"srd521":{"class":"fighter"},"srd521_creation":{"tool":"Dice Set"}}`, "gaming-set/variant/dragonchess", false},
		{`{"srd521":{"class":"druid"}}`, "herbalism-kit", true},
		{`{"srd521":{"class":"fighter","expertise":["athletics"]}}`, "smiths-tools", false},
		{`{"srd521":{"class":"fighter","creation_choices":{"pending_grants":[{"kind":"tool","id":"smiths-tools"}]}}}`, "smiths-tools", false},
	} {
		u := PrepareToolRoll(tc.id, 1, []byte(tc.stats), sheet)
		if u == nil || u.Check.trainedTool != tc.trained {
			t.Fatal(tc, u)
		}
	}
}
