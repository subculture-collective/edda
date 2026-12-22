package srd521

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// A test-only procedure for the ledger fixtures (#2114). It is not in
// CraftProcedures, so it grants no production availability.
var testCraftProcedure = CraftProcedure{ID: "test-only", Products: []CraftOffering{{"test:product", "Fixture"}}}

func testDescriptor(days int, costCP int64, participants ...string) CraftDescriptor {
	return CraftDescriptor{Procedure: "test-only", Product: CraftProduct{Identity: "test:product", Name: "Fixture", ItemType: "misc"},
		Participants: participants, Days: days, CostCP: costCP}
}

func TestCraftDescriptorNeedsAQualifiedProcedure(t *testing.T) {
	d := testDescriptor(1, 2500, "a")
	if err := d.Validate(CraftProcedures()); err == nil || !strings.Contains(err.Error(), "doesn’t work for this product") {
		t.Fatalf("unqualified procedure: %v", err)
	}
	qualified := append(CraftProcedures(), testCraftProcedure)
	if err := d.Validate(qualified); err != nil {
		t.Fatal(err)
	}
	// A qualified procedure cannot be borrowed for another one's product.
	borrowed := d
	borrowed.Product.Identity = LongbowIdentity
	if borrowed.Validate(qualified) == nil {
		t.Fatal("borrowed product accepted")
	}
	for name, bad := range map[string]CraftDescriptor{
		"no days": testDescriptor(0, 2500, "a"), "no cost": testDescriptor(1, 0, "a"),
		"nobody": testDescriptor(1, 2500), "twice": testDescriptor(1, 2500, "a", "a"),
		"too long": testDescriptor(MaxCraftDays+1, 2500, "a"),
	} {
		if bad.Validate(qualified) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestCraftWorkdays(t *testing.T) {
	ledger := CraftLedger{Descriptor: testDescriptor(5, 15000, "a"), StartedDay: 1}
	// Days 1-2, unrelated days pass, then days 6-8: only the fifth completes.
	for i, day := range []int{1, 2, 6, 7, 8} {
		if err := ledger.CheckWorkday(day, 8, 9, nil); err != nil {
			t.Fatalf("day %d: %v", day, err)
		}
		if completes := ledger.Completes(); completes != (i == 4) {
			t.Fatalf("day %d completes=%v", day, completes)
		}
		ledger.Workdays = append(ledger.Workdays, day)
	}
	if err := ledger.CheckWorkday(9, 8, 9, nil); err == nil || !strings.Contains(err.Error(), "already complete") {
		t.Fatalf("workday beyond the count: %v", err)
	}
	open := CraftLedger{Descriptor: testDescriptor(5, 15000, "a"), StartedDay: 3}
	for _, tc := range []struct {
		day, hours int
		busy       []string
		reason     string
	}{
		{4, 7, nil, "exactly 8 hours"},
		{4, 9, nil, "exactly 8 hours"},
		{0, 8, nil, "name a campaign day"},
		{11, 8, nil, "has not reached day 11"},
		{2, 8, nil, "started on campaign day 3"},
		{4, 8, []string{"Mira"}, "Mira already recorded a workday on campaign day 4"},
	} {
		if err := open.CheckWorkday(tc.day, tc.hours, 10, tc.busy); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("day %d, %d hours: want %q, got %v", tc.day, tc.hours, tc.reason, err)
		}
	}
	open.Completed = true
	if open.CheckWorkday(4, 8, 10, nil) == nil {
		t.Fatal("completed project took a workday")
	}
}

func TestCraftRulingValues(t *testing.T) {
	good := map[string]string{
		RulingMaterialAvailability: `true`, RulingWorkdayWithoutComponents: `false`, RulingMaterialAmount: `38`,
		RulingDayCount: `3`, RulingExtraAssistants: `1`, RulingAssignedTool: `"` + SmithsToolsIdentity + `"`,
	}
	for kind, raw := range good {
		v, err := ParseCraftRuling(kind, json.RawMessage(raw))
		if err != nil {
			t.Fatalf("%s %s: %v", kind, raw, err)
		}
		if DescribeCraftRuling(kind, v) == kind {
			t.Fatalf("%s has no description", kind)
		}
	}
	for _, bad := range []struct{ kind, raw string }{
		{RulingMaterialAvailability, `"yes"`}, {RulingMaterialAvailability, `null`}, {RulingMaterialAvailability, `true false`},
		{RulingDayCount, `0`}, {RulingDayCount, `2.5`}, {RulingDayCount, `-1`}, {RulingMaterialAmount, `true`},
		{RulingExtraAssistants, `99`}, {RulingAssignedTool, `"` + LongbowIdentity + `"`}, {RulingAssignedTool, `""`},
		{"quality-roll", `1`}, {RulingDayCount, ``},
	} {
		if _, err := ParseCraftRuling(bad.kind, json.RawMessage(bad.raw)); err == nil {
			t.Errorf("%s %q accepted", bad.kind, bad.raw)
		}
	}
}

// The printed Craft entries of Smith's and Woodcarver's Tools (pp. 93-94).
func TestToolCraftEntries(t *testing.T) {
	for _, tc := range []struct {
		tool, product string
		covers        bool
	}{
		{SmithsToolsIdentity, "light-hammer", true},
		{SmithsToolsIdentity, "plate-armor", true},
		{SmithsToolsIdentity, "chain-shirt", true},
		{SmithsToolsIdentity, "hide-armor", false},
		{SmithsToolsIdentity, "leather-armor", false},
		{SmithsToolsIdentity, "club", false},
		{SmithsToolsIdentity, "whip", false},
		{SmithsToolsIdentity, "shield", false},
		{SmithsToolsIdentity, "longbow", false},
		{WoodcarversToolIdentity, "longbow", true},
		{WoodcarversToolIdentity, "club", true},
		{WoodcarversToolIdentity, "musket", false},
		{WoodcarversToolIdentity, "pistol", false},
		{WoodcarversToolIdentity, "sling", false},
		{WoodcarversToolIdentity, "light-hammer", false},
		{WoodcarversToolIdentity, "shield", false},
	} {
		listing, err := EquipmentListingFor(itemIdentityPrefix + tc.product + "/variant/standard")
		if err != nil {
			t.Fatalf("%s: %v", tc.product, err)
		}
		covers, err := ToolCraftCovers(tc.tool, listing)
		if err != nil || covers != tc.covers {
			t.Errorf("%s with %s: %v %v", tc.product, itemSlug(tc.tool), covers, err)
		}
	}
}

func TestNonmagicalCraftingArithmetic(t *testing.T) {
	for _, tc := range []struct {
		name        string
		priceGP     int64
		materialsCP int64
		alone       int64
	}{
		{"Light Hammer", 2, 100, 1},
		{"Longbow", 50, 2500, 5},
		{"Plate Armor", 1500, 75000, 150},
		// The source's own example, checked as arithmetic only.
		{"Heavy Crossbow", 50, 2500, 5},
	} {
		material, whole := CraftMaterialCP(tc.priceGP * GoldValueCP)
		if !whole || material != tc.materialsCP || CraftDaysAlone(tc.priceGP*GoldValueCP) != tc.alone {
			t.Errorf("%s: %d %v %d", tc.name, material, whole, CraftDaysAlone(tc.priceGP*GoldValueCP))
		}
	}
	if _, whole := CraftMaterialCP(75); whole {
		t.Error("37.5 CP needs a ruling")
	}
	if days, whole := CraftSharedDays(150, 2); days != 75 || !whole {
		t.Errorf("shared: %d %v", days, whole)
	}
	if _, whole := CraftSharedDays(5, 2); whole {
		t.Error("2.5 days needs a ruling")
	}
	for _, tc := range []struct {
		alone   int64
		workers int
		want    string
	}{{5, 2, "2.5 days"}, {1, 2, "0.5 days"}, {5, 3, "5/3 days"}, {1, 4, "1/4 days"}} {
		if got := formatShare(tc.alone, tc.workers); got != tc.want {
			t.Errorf("share %d/%d: %s", tc.alone, tc.workers, got)
		}
	}
	// Heavy Crossbow has no qualified project.
	if _, ok := CraftProcedureFor(CraftProcedures(), itemIdentityPrefix+"heavy-crossbow/variant/standard"); ok {
		t.Error("Heavy Crossbow is craftable")
	}
}

func craftWorker(id, tool string) CraftWorker {
	return CraftWorker{ID: id, Name: strings.ToUpper(id), ToolProficiency: tool}
}

func describeCraft(t *testing.T, product string, workers []CraftWorker, owned []string, rulings map[string]CraftRulingValue) (CraftDescriptor, string) {
	t.Helper()
	procedure, ok := CraftProcedureFor(CraftProcedures(), product)
	if !ok {
		return CraftDescriptor{}, CraftRefusalFor(product)
	}
	d, err := procedure.Describe(CraftProposal{Product: product, Workers: workers, Owned: owned, Rulings: rulings})
	var refusal CraftRefusal
	if errors.As(err, &refusal) {
		return d, refusal.Error()
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Validate(CraftProcedures()); err != nil {
		t.Fatal(err)
	}
	return d, ""
}

func TestCalligrapherInkCrafting(t *testing.T) {
	build, err := SupportedBuildForConcept("Human Cleric", "Acolyte")
	if err != nil {
		t.Fatal(err)
	}
	actor := craftWorker("actor", build.Tool)
	available := map[string]CraftRulingValue{RulingMaterialAvailability: {Flag: true}}
	procedure, ok := CraftProcedureFor(CraftProcedures(), InkIdentity)
	if !ok || procedure.ID != ProcedureNonmagicalCrafting {
		t.Fatalf("Ink must use the existing nonmagical procedure: %+v", procedure)
	}
	d, reason := describeCraft(t, InkIdentity, []CraftWorker{actor}, []string{CalligraphersSuppliesIdentity}, available)
	if reason != "" || d.Product != (CraftProduct{Identity: InkIdentity, Name: "Ink", ItemType: "misc"}) ||
		d.CostCP != 500 || d.Days != 1 || d.Tool != CalligraphersSuppliesIdentity ||
		!slices.Equal(d.Rulings, []string{RulingMaterialAvailability}) ||
		!slices.Equal(d.SourceIDs, []string{NonmagicalCraftingSourceID, CalligraphersSuppliesIdentity, InkIdentity}) {
		t.Fatalf("expected one canonical Ink bottle for 5 GP and one workday: %+v (%s)", d, reason)
	}
	for _, tc := range []struct {
		name    string
		workers []CraftWorker
		owned   []string
		rulings map[string]CraftRulingValue
		reason  string
	}{
		{"wrong proficiency", []CraftWorker{craftWorker("actor", "Dice Set")}, []string{CalligraphersSuppliesIdentity}, available, "no recorded proficiency"},
		{"wrong tool", []CraftWorker{actor}, []string{SmithsToolsIdentity}, available, "does not carry"},
		{"missing availability", []CraftWorker{actor}, []string{CalligraphersSuppliesIdentity}, nil, "has not recorded"},
		{"fractional shared day", []CraftWorker{actor, craftWorker("helper", build.Tool)}, []string{CalligraphersSuppliesIdentity}, available, "0.5 days"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, reason := describeCraft(t, InkIdentity, tc.workers, tc.owned, tc.rulings)
			if !strings.Contains(reason, tc.reason) {
				t.Fatalf("refused with %q, want %q", reason, tc.reason)
			}
		})
	}
}

// TestNonmagicalCrafting covers the fixtures of #2115.
func TestNonmagicalCrafting(t *testing.T) {
	smith, carver := craftWorker("a", "Smith's Tools"), craftWorker("a", "Woodcarver's Tools")
	available := map[string]CraftRulingValue{RulingMaterialAvailability: {Flag: true}}
	with := func(extra string, v CraftRulingValue) map[string]CraftRulingValue {
		out := map[string]CraftRulingValue{extra: v}
		for k, v := range available {
			out[k] = v
		}
		return out
	}
	for _, tc := range []struct {
		product, tool string
		worker        CraftWorker
		cost          int64
		days          int
	}{
		{LightHammerIdentity, SmithsToolsIdentity, smith, 100, 1},
		{LongbowIdentity, WoodcarversToolIdentity, carver, 2500, 5},
		{PlateArmorIdentity, SmithsToolsIdentity, smith, 75000, 150},
	} {
		d, reason := describeCraft(t, tc.product, []CraftWorker{tc.worker}, []string{tc.tool}, available)
		if reason != "" || d.CostCP != tc.cost || d.Days != tc.days || d.Tool != tc.tool || !slices.Equal(d.Rulings, []string{RulingMaterialAvailability}) || d.Product.Slug != "" {
			t.Errorf("%s: %+v %q", tc.product, d, reason)
		}
	}
	// One proficient assistant halves Plate Armor; no second tool is required.
	d, reason := describeCraft(t, PlateArmorIdentity, []CraftWorker{smith, craftWorker("b", "Smith’s Tools")}, []string{SmithsToolsIdentity}, available)
	if reason != "" || d.Days != 75 || d.CostCP != 75000 || !slices.Equal(d.Participants, []string{"a", "b"}) {
		t.Errorf("assisted plate: %+v %q", d, reason)
	}
	three := []CraftWorker{smith, craftWorker("b", "Smith's Tools"), craftWorker("c", "Smith's Tools")}
	d, reason = describeCraft(t, PlateArmorIdentity, three, []string{SmithsToolsIdentity}, with(RulingExtraAssistants, CraftRulingValue{Number: 1}))
	if reason != "" || d.Days != 50 || !slices.Contains(d.Rulings, RulingExtraAssistants) {
		t.Errorf("allowed second assistant: %+v %q", d, reason)
	}
	// An unused ruling is not relied on.
	d, _ = describeCraft(t, LongbowIdentity, []CraftWorker{carver}, []string{WoodcarversToolIdentity}, with(RulingDayCount, CraftRulingValue{Number: 2}))
	if d.Days != 5 || slices.Contains(d.Rulings, RulingDayCount) {
		t.Errorf("unneeded day count applied: %+v", d)
	}
	pair := []CraftWorker{carver, craftWorker("b", "Woodcarver's Tools")}
	d, reason = describeCraft(t, LongbowIdentity, pair, []string{WoodcarversToolIdentity}, with(RulingDayCount, CraftRulingValue{Number: 3}))
	if reason != "" || d.Days != 3 || !slices.Contains(d.Rulings, RulingDayCount) {
		t.Errorf("ruled day count: %+v %q", d, reason)
	}

	longbow, carving := LongbowIdentity, []string{WoodcarversToolIdentity}
	for name, tc := range map[string]struct {
		product string
		workers []CraftWorker
		owned   []string
		rulings map[string]CraftRulingValue
		reason  string
	}{
		"no proficiency":       {longbow, []CraftWorker{craftWorker("a", "Dice Set")}, carving, available, "no recorded proficiency with Woodcarver’s Tools"},
		"tool absent":          {longbow, []CraftWorker{carver}, []string{SmithsToolsIdentity}, available, "does not carry Woodcarver’s Tools"},
		"unproficient helper":  {longbow, []CraftWorker{carver, craftWorker("b", "")}, carving, available, "B has no recorded proficiency"},
		"second helper":        {PlateArmorIdentity, three, []string{SmithsToolsIdentity}, available, "Normally only one other character can assist"},
		"no material ruling":   {longbow, []CraftWorker{carver}, carving, nil, "has not recorded that appropriate raw materials"},
		"unavailable material": {longbow, []CraftWorker{carver}, carving, map[string]CraftRulingValue{RulingMaterialAvailability: {}}, "has not recorded that appropriate raw materials"},
		"half a day":           {longbow, pair, carving, available, "shared time is 2.5 days"},
		"hammer with helper":   {LightHammerIdentity, []CraftWorker{smith, craftWorker("b", "Smith's Tools")}, []string{SmithsToolsIdentity}, available, "shared time is 0.5 days"},
		"Hide Armor":           {itemIdentityPrefix + "hide-armor/variant/standard", []CraftWorker{smith}, []string{SmithsToolsIdentity}, available, "Only the products listed here"},
		"Musket":               {itemIdentityPrefix + "musket/variant/standard", []CraftWorker{carver}, carving, available, "Only the products listed here"},
		"Shield":               {ShieldIdentity, []CraftWorker{smith}, []string{SmithsToolsIdentity}, available, "No Craft entry lists the Shield, so the GM would have to name a tool"},
		"another product":      {itemIdentityPrefix + "longsword/variant/standard", []CraftWorker{smith}, []string{SmithsToolsIdentity}, available, "Only the products listed here"},
	} {
		if _, reason := describeCraft(t, tc.product, tc.workers, tc.owned, tc.rulings); !strings.Contains(reason, tc.reason) {
			t.Errorf("%s: want %q, got %q", name, tc.reason, reason)
		}
	}
}

// TestPotionBrewing covers the fixtures of #2116.
func TestPotionBrewing(t *testing.T) {
	brewer, kit := craftWorker("a", "Herbalism Kit"), []string{HerbalismKitIdentity}
	d, reason := describeCraft(t, HealingPotionIdentity, []CraftWorker{brewer}, kit, nil)
	// One day and 25 GP, not 50 GP / 10 = 5 days.
	if reason != "" || d.Days != 1 || d.CostCP != 2500 || len(d.Rulings) != 0 || d.Product != (CraftProduct{Identity: HealingPotionIdentity, Name: "Potion of Healing", ItemType: "consumable", Slug: "potion-of-healing"}) {
		t.Fatalf("brewing: %+v %q", d, reason)
	}
	if EquipmentIdentityForSlug(d.Product.Slug) != HealingPotionIdentity {
		t.Fatal("slug and variant disagree")
	}
	for name, tc := range map[string]struct {
		product string
		workers []CraftWorker
		owned   []string
		reason  string
	}{
		"no proficiency": {HealingPotionIdentity, []CraftWorker{craftWorker("a", "Alchemist's Supplies")}, kit, "no recorded proficiency with Herbalism Kit"},
		"kit absent":     {HealingPotionIdentity, []CraftWorker{brewer}, nil, "does not carry Herbalism Kit"},
		"substitute":     {HealingPotionIdentity, []CraftWorker{brewer}, []string{itemIdentityPrefix + "alchemists-supplies/variant/standard"}, "does not carry Herbalism Kit"},
		"assistant":      {HealingPotionIdentity, []CraftWorker{brewer, craftWorker("b", "Herbalism Kit")}, kit, "takes no assistant"},
		"greater":        {itemIdentityPrefix + "potions-of-healing/variant/greater", []CraftWorker{brewer}, kit, "Only the products listed here"},
	} {
		if _, reason := describeCraft(t, tc.product, tc.workers, tc.owned, nil); !strings.Contains(reason, tc.reason) {
			t.Errorf("%s: want %q, got %q", name, tc.reason, reason)
		}
	}
}
