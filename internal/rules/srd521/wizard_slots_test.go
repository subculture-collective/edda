package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The Wizard's slot capacity comes from its own class level, in all nine
// columns of the printed table (#1775; SRD 5.2.1 PDF pp. 77-78).
func TestWizardSlotCapacityFollowsTheWizardLevel(t *testing.T) {
	// The named positive: Wizard 3 has four level 1 and two level 2 slots.
	got := resourceMap(resourceBuild(t, "wizard", 3, 10).sheet())
	if got["spell-slot-1"] != "4/4" || got["spell-slot-2"] != "2/2" || got["spell-slot-3"] != "" {
		t.Fatalf("Wizard 3: %v", got)
	}
	for level := 1; level <= 20; level++ {
		sheet := resourceBuild(t, "wizard", level, 10).sheet()
		for i, n := range fullCasterRows[level-1] {
			id := fmt.Sprintf("spell-slot-%d", i+1)
			want := ""
			if n > 0 {
				want = fmt.Sprintf("%d/%d", n, n)
			}
			if resourceMap(sheet)[id] != want {
				t.Errorf("Wizard %d %s = %q, want %q", level, id, resourceMap(sheet)[id], want)
			}
		}
		if resourceMap(sheet)["spell-slot-10"] != "" {
			t.Errorf("Wizard %d has a tenth slot level", level)
		}
		// Every row is the Wizard's own Spellcasting source.
		for _, r := range sheet.Resources {
			if strings.HasPrefix(r.ID, "spell-slot") && r.SourceID != wizardSpellcastingSource {
				t.Errorf("Wizard %d %s source %s", level, r.ID, r.SourceID)
			}
		}
	}
}

// Slots never come from the total character level, an impossible column or a
// ledger the table does not allow (#1775).
func TestWizardSlotNegatives(t *testing.T) {
	// The named positive: a Wizard 1 with total level 5 has two level 1 slots
	// and Proficiency Bonus 3. The total-level row (4 and 2 slots) is wrong.
	b := multiclassBuild("monk", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 1})
	sheet, err := projectMulticlass(b, 5, 42, clericLevelXP[5])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slotsOf(sheet), []int{2}) || sheet.Proficiency.Value != 3 || slices.Equal(slotsOf(sheet), []int{4, 2}) {
		t.Fatalf("Wizard 1 of 5: slots %v PB %d", slotsOf(sheet), sheet.Proficiency.Value)
	}
	slots, err := MulticlassSpellSlots([]ClassLevel{{"fighter", 4}, {"wizard", 1}})
	if err != nil || slots != FullCasterSlots(1) || slots == FullCasterSlots(5) {
		t.Fatalf("one caster: %v %v", slots, err)
	}
	// Levels outside the table fail closed, never to another row.
	for _, levels := range [][]ClassLevel{{{"wizard", 21}}, {{"wizard", 0}}, {{"wizard", -1}}, {{"fighter", 4}, {"wizard", 17}, {"cleric", 10}}} {
		if got, err := MulticlassSpellSlots(levels); err == nil {
			t.Errorf("%+v gave %v", levels, got)
		}
	}
	// The saved ledger refuses a tenth slot level, a column the level lacks and
	// more spent than the table has.
	for reason, spent := range map[string][]int{"slot 10": make([]int, 10), "level 3 slots at Wizard 3": {0, 0, 1}, "over capacity": {5}, "negative": {-1}} {
		f := resourceBuild(t, "wizard", 3, 10)
		f.build.Features.SlotsSpent = spent
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
}

// A completed Long Rest restores every expended Wizard slot once; a Short Rest,
// an interrupted rest, a previewed rest and a repeated event restore none
// (#1775).
func TestWizardSlotRecovery(t *testing.T) {
	f := resourceBuild(t, "wizard", 5, 10)
	f.build.Features.SlotsSpent = []int{4, 2, 1}
	sheet := f.sheet()
	if got := resourceMap(sheet); got["spell-slot-1"] != "0/4" || got["spell-slot-2"] != "1/3" || got["spell-slot-3"] != "1/2" {
		t.Fatalf("spent: %v", got)
	}
	slotChange := func(c ResourceChange) bool { return strings.HasPrefix(c.ID, "spell-slot") }
	if r, err := FeatureShortRest(&f.build, sheet, "", "short", 0, nil); err != nil || slices.ContainsFunc(r.Recovered, slotChange) || !slices.Equal(f.build.Features.SlotsSpent, []int{4, 2, 1}) {
		t.Fatalf("short rest: %+v %v %v", r, err, f.build.Features.SlotsSpent)
	}
	r, err := FeatureLongRest(&f.build, sheet, "", "long", 0)
	if err != nil || f.build.Features.SlotsSpent != nil {
		t.Fatalf("long rest: %+v %v %+v", r, err, f.build.Features)
	}
	var ids []string
	for _, c := range r.Recovered {
		ids = append(ids, c.ID)
	}
	for _, want := range []string{"spell-slot-1", "spell-slot-2", "spell-slot-3"} {
		if !slices.Contains(ids, want) {
			t.Errorf("did not recover %s: %v", want, ids)
		}
	}
	if again := RecoverClassResources(&f.build, sheet, r.Recharge); len(again) != 0 {
		t.Fatalf("recovered twice: %+v", again)
	}
	f.build.Features.SlotsSpent = []int{1}
	for _, event := range []*RechargeEvent{nil, {Event: "rest-interrupted"}, {Event: "rest-previewed"}, {Event: "time-elapsed"}} {
		if got := RecoverClassResources(&f.build, sheet, event); got != nil || !slices.Equal(f.build.Features.SlotsSpent, []int{1}) {
			t.Errorf("event %+v recovered %+v", event, got)
		}
	}
}

// The Wizard's levels count in full in the combined Spellcaster table, with the
// exact rounding of each other class, and its preparation stays on its own
// class level (#1776; PDF pp. 24-26).
func TestMulticlassWizardSlotsUseTheCombinedTable(t *testing.T) {
	for _, tc := range []struct {
		name   string
		levels []ClassLevel
		slots  []int
	}{
		// Full casters add their whole levels: 2 + 4 = 6.
		{"wizard 2 and cleric 4", []ClassLevel{{"wizard", 2}, {"cleric", 4}}, []int{4, 3, 3}},
		// A half caster adds half its level, rounded up: 3 + 3/2 = 3 + 2.
		{"wizard 3 and paladin 3", []ClassLevel{{"wizard", 3}, {"paladin", 3}}, []int{4, 3, 2}},
		{"wizard 3 and ranger 1", []ClassLevel{{"wizard", 3}, {"ranger", 1}}, []int{4, 3}},
		{"wizard 4 and ranger 4", []ClassLevel{{"wizard", 4}, {"ranger", 4}}, []int{4, 3, 3}},
		// A Warlock adds nothing; the Wizard is then the only caster and uses
		// its own table at its own level.
		{"wizard 5 and warlock 5", []ClassLevel{{"wizard", 5}, {"warlock", 5}}, []int{4, 3, 2}},
		{"wizard 1 and fighter 4", []ClassLevel{{"wizard", 1}, {"fighter", 4}}, []int{2}},
		{"wizard 2 and sorcerer 2 and bard 2", []ClassLevel{{"wizard", 2}, {"sorcerer", 2}, {"bard", 2}}, []int{4, 3, 3}},
	} {
		slots, err := MulticlassSpellSlots(tc.levels)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got []int
		for _, n := range slots {
			if n > 0 {
				got = append(got, n)
			}
		}
		if !slices.Equal(got, tc.slots) {
			t.Errorf("%s: slots %v, want %v", tc.name, got, tc.slots)
		}
	}
	// Wizard 5 with Warlock 5 is the Wizard's own level 5 row, not the combined
	// row for level 10 (4, 3, 3, 3, 2): Pact Magic never joins the pool.
	pool, err := MulticlassSpellSlots([]ClassLevel{{"wizard", 5}, {"warlock", 5}})
	if err != nil || pool != FullCasterSlots(5) || pool == FullCasterSlots(10) {
		t.Fatalf("pool: %v %v", pool, err)
	}
	// And the projected sheet adds no Pact slot row to it.
	b := multiclassBuild("monk", ClassLevel{"warlock", 5}, ClassLevel{"wizard", 5})
	sheet, err := projectMulticlass(b, 10, 38+5*6, clericLevelXP[10])
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range sheet.Resources {
		if strings.Contains(r.ID, "pact") {
			t.Errorf("a Pact resource joined the sheet: %+v", r)
		}
	}
	if !slices.Equal(slotsOf(sheet), []int{4, 3, 2}) {
		t.Fatalf("Warlock 5 Wizard 5 slots %v", slotsOf(sheet))
	}
}

// A Wizard 2 in a level 6 character learns and prepares as a single-class Wizard
// 2 does, though the combined slots reach level 3 (#1776).
func TestMulticlassWizardPreparesFromItsOwnClassLevel(t *testing.T) {
	// Wizard 2 and Cleric 4: the combined level 6 reaches level 3 slots, the
	// Wizard's own level 2 reaches level 1 only.
	slots, err := MulticlassSpellSlots([]ClassLevel{{"wizard", 2}, {"cleric", 4}})
	if err != nil || slots != FullCasterSlots(6) {
		t.Fatalf("combined: %v %v", slots, err)
	}
	count, highest, err := MulticlassPreparation("wizard", 2)
	if err != nil || count != WizardPreparedCount(2) || highest != 1 {
		t.Fatalf("own table: %d %d %v", count, highest, err)
	}
	// The total level's table would give more and is never used.
	total, totalHighest, _ := MulticlassPreparation("wizard", 6)
	if total == count || totalHighest == highest {
		t.Fatalf("total-level preparation %d/%d equals the Wizard's own %d/%d", total, totalHighest, count, highest)
	}
	for _, class := range []string{"warlock", "fighter", "monk", "barbarian", "rogue"} {
		if _, _, err := MulticlassPreparation(class, 5); err == nil {
			t.Errorf("%s prepared through the multiclass table", class)
		}
	}
	for _, level := range []int{0, -1, 21} {
		if _, _, err := MulticlassPreparation("wizard", level); err == nil {
			t.Errorf("Wizard level %d prepared", level)
		}
	}
	// The sheet lists the Wizard's preparation from its own level, never the
	// Cleric's or the total's.
	b := multiclassBuild("monk", ClassLevel{"cleric", 4}, ClassLevel{"wizard", 2})
	sheet, err := projectMulticlass(b, 6, (8+2+3*(5+2))+2*(4+2), clericLevelXP[6])
	if err != nil {
		t.Fatal(err)
	}
	c, ok := capability(sheet, "prepared-spells-wizard")
	if !ok || !strings.Contains(c.Label, fmt.Sprintf("Wizard prepares %d spells of levels 1 to 1", WizardPreparedCount(2))) || c.Playable {
		t.Fatalf("Wizard preparation: %+v", c)
	}
	if !slices.Equal(slotsOf(sheet), []int{4, 3, 3}) {
		t.Fatalf("combined slots %v", slotsOf(sheet))
	}
}

// A multiclass Wizard whose levels are not whole numbers that add up to the
// character level is refused (#1776).
func TestMulticlassWizardRejectsForgedLevels(t *testing.T) {
	good := multiclassBuild("monk", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 1})
	if _, err := projectMulticlass(good, 5, 42, clericLevelXP[5]); err != nil {
		t.Fatal(err)
	}
	// A class level above the total (Wizard 6 of 5), the total above 20 and a
	// total that is not the sum.
	over := multiclassBuild("monk", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 6})
	if _, err := projectMulticlass(over, 5, 42, clericLevelXP[5]); err == nil {
		t.Error("a class level above the total projected")
	}
	if _, err := projectMulticlass(good, 4, 36, clericLevelXP[4]); err == nil {
		t.Error("levels that do not add up projected")
	}
	if _, err := projectMulticlass(good, 21, 42, clericLevelXP[20]); err == nil {
		t.Error("a total level of 21 projected")
	}
	tooHigh := multiclassBuild("monk", ClassLevel{"fighter", 10}, ClassLevel{"wizard", 11})
	if _, err := projectMulticlass(tooHigh, 21, 126, clericLevelXP[20]); err == nil {
		t.Error("Fighter 10 and Wizard 11 projected")
	}
	// A level that is a bool, a fraction or a string is not a level.
	raw, err := json.Marshal(map[string]any{"srd521": good})
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{`"level":true`, `"level":1.5`, `"level":"1"`, `"level":null`} {
		forged := strings.Replace(string(raw), `{"class":"wizard","level":1}`, `{"class":"wizard",`+replacement+`}`, 1)
		if forged == string(raw) {
			t.Fatalf("no Wizard entry in %s", raw)
		}
		if _, err := Project([]byte(forged), 5, 42, 42, clericLevelXP[5]); err == nil {
			t.Errorf("%s projected", replacement)
		}
	}
}

// Each Signature Spell has its own free cast, and either a Short Rest or a Long
// Rest restores it (#1789; PDF p. 79).
func TestWizardSignatureRecoveryIsPerSpellAndRestOnly(t *testing.T) {
	book := wizardBook(20)
	book.Book = append(book.Book, FireballSpell, LightningBoltSpell)
	book.Signature = []string{FireballSpell, LightningBoltSpell}
	g := arcaneWizard(t, 20, book)
	sheet := g.sheet()
	if got := resourceMap(sheet); got[ResourceSignatureFirst] != "1/1" || got[ResourceSignatureSecond] != "1/1" {
		t.Fatalf("Signature resources: %v", got)
	}
	signature := func(changes []ResourceChange) []string {
		var ids []string
		for _, c := range changes {
			if c.ID == ResourceSignatureFirst || c.ID == ResourceSignatureSecond {
				ids = append(ids, c.ID)
			}
		}
		return ids
	}

	// The named positive: with only the first spent, a rest restores the first
	// and the second stays at 1.
	for name, event := range map[string]string{"short": RestCompleted, "long": LongRestCompleted} {
		b := g.fresh()
		b.Features.SignatureFirstSpent = 1
		changes := RecoverClassResources(&b, sheet, &RechargeEvent{Event: event})
		if b.Features.SignatureFirstSpent != 0 || b.Features.SignatureSecondSpent != 0 || !slices.Equal(signature(changes), []string{ResourceSignatureFirst}) {
			t.Errorf("%s rest: %+v %+v", name, changes, b.Features)
		}
		// Only the second spent: the first is untouched, and the other way round.
		b = g.fresh()
		b.Features.SignatureSecondSpent = 1
		changes = RecoverClassResources(&b, sheet, &RechargeEvent{Event: event})
		if b.Features.SignatureFirstSpent != 0 || b.Features.SignatureSecondSpent != 0 || !slices.Equal(signature(changes), []string{ResourceSignatureSecond}) {
			t.Errorf("%s rest, second: %+v %+v", name, changes, b.Features)
		}
		// Both spent: both come back, as separate changes.
		b = g.fresh()
		b.Features.SignatureFirstSpent, b.Features.SignatureSecondSpent = 1, 1
		if changes = RecoverClassResources(&b, sheet, &RechargeEvent{Event: event}); len(signature(changes)) != 2 || b.Features.SignatureFirstSpent != 0 || b.Features.SignatureSecondSpent != 0 {
			t.Errorf("%s rest, both: %+v %+v", name, changes, b.Features)
		}
		// The same event again recovers nothing: no duplicate recharge.
		if again := RecoverClassResources(&b, sheet, &RechargeEvent{Event: event}); len(signature(again)) != 0 {
			t.Errorf("%s rest recharged twice: %+v", name, again)
		}
	}

	// A Short Rest never restores a slot with them.
	b := g.fresh()
	b.Features.SignatureFirstSpent, b.Features.SlotsSpent = 1, []int{4, 2}
	changes := RecoverClassResources(&b, sheet, &RechargeEvent{Event: RestCompleted})
	if !slices.Equal(b.Features.SlotsSpent, []int{4, 2}) || slices.ContainsFunc(changes, func(c ResourceChange) bool { return strings.HasPrefix(c.ID, "spell-slot") }) {
		t.Errorf("a Short Rest restored slots: %+v %v", changes, b.Features.SlotsSpent)
	}

	// Nothing but a completed rest recharges: elapsed time, an interrupted or
	// previewed rest, a missing event and a made-up one restore nothing.
	for _, event := range []*RechargeEvent{nil, {}, {Event: "time-elapsed"}, {Event: "dawn"}, {Event: "hour-passed"}, {Event: "rest-interrupted"}, {Event: "rest-previewed"}} {
		b := g.fresh()
		b.Features.SignatureFirstSpent, b.Features.SignatureSecondSpent = 1, 1
		if got := RecoverClassResources(&b, sheet, event); len(got) != 0 || b.Features.SignatureFirstSpent != 1 || b.Features.SignatureSecondSpent != 1 {
			t.Errorf("event %+v recovered %+v", event, got)
		}
	}

	// The two uses are separate counters: spending one never spends the other,
	// and a ledger past one use each does not project.
	for reason, edit := range map[string]func(*FeatureFixture){
		"a shared count of 2":      func(f *FeatureFixture) { f.SignatureFirstSpent = 2 },
		"a second use of 2":        func(f *FeatureFixture) { f.SignatureSecondSpent = 2 },
		"a negative first use":     func(f *FeatureFixture) { f.SignatureFirstSpent = -1 },
		"a negative second use":    func(f *FeatureFixture) { f.SignatureSecondSpent = -1 },
		"uses without a Signature": func(f *FeatureFixture) { f.Spellbook.Signature = nil; f.SignatureFirstSpent = 1 },
	} {
		h := arcaneWizard(t, 20, wizardBookWithSignature())
		edit(h.build.Features)
		if _, err := h.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	h := arcaneWizard(t, 20, wizardBookWithSignature())
	h.build.Features.SignatureFirstSpent = 1
	if got := resourceMap(h.sheet()); got[ResourceSignatureFirst] != "0/1" || got[ResourceSignatureSecond] != "1/1" {
		t.Errorf("one use spent: %v", got)
	}
}

func wizardBookWithSignature() *WizardSpellbook {
	book := wizardBook(20)
	book.Book = append(book.Book, FireballSpell, LightningBoltSpell)
	book.Signature = []string{FireballSpell, LightningBoltSpell}
	return book
}
