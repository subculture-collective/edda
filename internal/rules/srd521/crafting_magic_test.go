package srd521

import "testing"

func TestMagicCraftingRules(t *testing.T) {
	cases := []struct {
		product, tool, name string
		prep                bool
		days                int
		cost                int64
	}{
		{PlusOnePlateIdentity, SmithsToolsIdentity, "Smith’s Tools", false, 50, 3500 * GoldValueCP},
		{ResistancePotionIdentity, HerbalismKitIdentity, "Herbalism Kit", false, 5, 100 * GoldValueCP},
		{ResistancePotionIdentity, AlchemistsSuppliesIdentity, "Alchemist’s Supplies", false, 5, 100 * GoldValueCP},
		{MagicDetectionWandIdentity, WoodcarversToolIdentity, "Woodcarver’s Tools", true, 10, 200 * GoldValueCP},
	}
	for _, tc := range cases {
		proc, ok := CraftProcedureFor(CraftProcedures(), tc.product)
		if !ok {
			t.Fatal(tc.product)
		}
		p := CraftProposal{Product: tc.product, Workers: []CraftWorker{{ID: "w", Name: "Mira", ToolProficiency: tc.name, Arcana: true, PreparedDetectMagic: tc.prep}}, Owned: []string{tc.tool}, Rulings: map[string]CraftRulingValue{RulingMaterialAvailability: {Flag: true}}}
		d, err := proc.Describe(p)
		if err != nil || d.Days != tc.days || d.CostCP != tc.cost {
			t.Fatalf("%s: %+v %v", tc.product, d, err)
		}
		p.Workers[0].Arcana = false
		if _, err := proc.Describe(p); err == nil {
			t.Fatal("missing Arcana accepted")
		}
		p.Workers[0].Arcana = true
		p.Owned = nil
		if _, err := proc.Describe(p); err == nil {
			t.Fatal("missing tool accepted")
		}
		p.Owned = []string{tc.tool}
		if tc.prep {
			p.Workers[0].PreparedDetectMagic = false
			if err := d.CheckRequirements(p.Workers, p.Owned); err == nil {
				t.Fatal("unprepared workday accepted")
			}
		}
	}
	if len(magicCraftCategoryTools) != 9 || len(magicCraftTimeCosts) != 5 {
		t.Fatal("missing source table entries")
	}
}

func TestMagicMaterialAvailability(t *testing.T) {
	for _, tc := range []struct {
		settlement         string
		roll               int
		available, invalid bool
	}{
		{"city", 75, true, false}, {"city", 76, false, false}, {"town", 25, true, false}, {"town", 26, false, false}, {"village", 25, true, false}, {"village", 26, false, false}, {"city", 0, false, true}, {"city", 101, false, true}, {"", 1, false, true}, {"wild", 1, false, true},
	} {
		available, err := MagicMaterialAvailability(tc.settlement, tc.roll)
		if available != tc.available || (err != nil) != tc.invalid {
			t.Fatalf("%+v got %v %v", tc, available, err)
		}
	}
}
