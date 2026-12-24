package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// statsWith adds keys to the stats of f wearing the items.
func (f *featureBuild) statsWith(keys map[string]any, items ...[]byte) []byte {
	f.t.Helper()
	var stats map[string]any
	if err := json.Unmarshal(f.wearingStats(items...), &stats); err != nil {
		f.t.Fatal(err)
	}
	for k, v := range keys {
		stats[k] = v
	}
	raw, err := json.Marshal(stats)
	if err != nil {
		f.t.Fatal(err)
	}
	return raw
}

// #2357 I16: a Constitution that magic raises moves the Hit Point maximum of
// every level, and gives it back.
func TestItemHitPoints(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	settle := func(want string, hp, maxHP int, stats []byte) int {
		t.Helper()
		gives, changed, err := SettleItemMaximum(stats, f.level, hp, maxHP, f.xp, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if changed != nil {
			got = fmt.Sprintf("%s, hp %d", changed.Change(), changed.HPAfter)
		}
		if got != want {
			t.Fatalf("%q, want %q", got, want)
		}
		return gives
	}
	amulet := magicRecord(t, AmuletOfHealthID, "standard", "", true)
	idle := magicRecord(t, AmuletOfHealthID, "standard", "", false)
	stone := magicRecord(t, IounStoneID, "fortitude", "", true)
	up := func(n int) string { return fmt.Sprintf("rises from %d to %d, hp %d", f.hp, f.hp+n, f.hp-3) }
	settle("", f.hp-3, f.hp, f.stats(nil))
	settle("", f.hp-3, f.hp, f.wearingStats(idle))
	// Constitution 14 becomes 16 or 19: 1 or 2 more for each of five levels.
	settle(up(5), f.hp-3, f.hp, f.wearingStats(stone))
	if gives := settle(up(10), f.hp-3, f.hp, f.wearingStats(amulet)); gives != 10 {
		t.Fatalf("the amulet gives %d", gives)
	}
	saved := map[string]any{ItemHitPointsKey: 10}
	worn := f.statsWith(saved, amulet)
	settle("", f.hp-3, f.hp+10, worn)
	sheet, err := Project(worn, f.level, f.hp-3, f.hp+10, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.MaxHP.Value != f.hp+10 || sheet.Abilities["constitution"].Score != 19 || sheet.Saves["constitution"].Value != f.sheet().Saves["constitution"].Value+2 {
		t.Fatalf("maximum %+v, constitution %+v", sheet.MaxHP, sheet.Abilities["constitution"])
	}
	if bonus, err := MaximumBonus(worn); err != nil || bonus != 10 {
		t.Fatalf("bonus %d, %v", bonus, err)
	}
	// Without it the maximum falls and takes the Hit Points above it.
	settle(fmt.Sprintf("falls from %d to %d, hp %d", f.hp+10, f.hp, f.hp), f.hp+4, f.hp+10, f.statsWith(saved))
	// A Hit Point maximum some effect left at 6 keeps its last point.
	drained := f.statsWith(map[string]any{ItemHitPointsKey: 10, HPMaxReductionsKey: []HPMaxReduction{{ID: "8a3f0b6e-6b0e-4b0e-9b0e-0a0b0c0d0e0f", Source: "srd-5.2.1:content/spells/harm", Amount: f.hp + 4}}})
	if gives := settle("falls from 6 to 1, hp 1", 6, 6, drained); gives != 5 {
		t.Fatalf("%d kept", gives)
	}
	if _, err := Project(f.statsWith(map[string]any{ItemHitPointsKey: -1}), f.level, f.hp, f.hp, f.xp); err == nil {
		t.Error("read negative Hit Points from items")
	}
}

// A new level earns the build's own Constitution, and the item adds its part
// after.
func TestLevelUnderAmuletOfHealth(t *testing.T) {
	f := classAdvancer(t, "monk", 4)
	stats := f.statsWith(map[string]any{ItemHitPointsKey: 8}, magicRecord(t, AmuletOfHealthID, "standard", "", true))
	sheet, err := Project(stats, f.level, f.hp, f.hp+8, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Advance(&f.build, sheet, f.level, "fixed", nil)
	if err != nil || r.HPGain != 7 || r.MaxHPAfter != f.hp+15 {
		t.Fatalf("%+v, %v", r, err)
	}
	stats = f.statsWith(map[string]any{ItemHitPointsKey: 8}, magicRecord(t, AmuletOfHealthID, "standard", "", true))
	if gives, changed, err := SettleItemMaximum(stats, f.level+1, f.hp, r.MaxHPAfter, f.xp, 0); err != nil || gives != 10 || changed == nil || changed.MaxHPAfter != f.hp+17 {
		t.Fatalf("%d, %+v, %v", gives, changed, err)
	}
}

// #2357 I16: the belt raises its wearer's Constitution, and gives one who is no
// dwarf a dwarf's eyes and stomach.
func TestBeltOfDwarvenkind(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	belt := magicRecord(t, BeltOfDwarvenkindID, "standard", "", true)
	amulet := magicRecord(t, AmuletOfHealthID, "standard", "", true)
	goggles := magicRecord(t, GogglesOfNightID, "standard", "", false)
	project := func(stats []byte) *CharacterSheet {
		t.Helper()
		sheet, err := Project(stats, f.level, f.hp, f.hp, f.xp)
		if err != nil {
			t.Fatal(err)
		}
		return sheet
	}
	facts := func(sheet *CharacterSheet) string {
		trait, _ := SpeciesSaveAdvantage(sheet, "constitution", ConditionPoisoned)
		other, _ := SpeciesSaveAdvantage(sheet, "constitution", ConditionCharmed)
		feet, poison := 0, 0
		for _, s := range sheet.Senses {
			feet += s.Feet
		}
		for _, r := range sheet.Resistances {
			if r.DamageType == "poison" {
				poison++
			}
		}
		knows := slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.Label == "You know Dwarvish (Belt of Dwarvenkind)" })
		return fmt.Sprintf("con %d, %d feet, %d poison, %q %q, %v", sheet.Abilities["constitution"].Score, feet, poison, trait, other, knows)
	}
	for name, tc := range map[string]struct {
		stats []byte
		want  string
		sight int
	}{
		"nobody's": {f.stats(nil), `con 14, 0 feet, 0 poison, "" "", false`, 0},
		"belt":     {f.wearingStats(belt), `con 16, 60 feet, 1 poison, "Belt of Dwarvenkind" "", true`, 60},
		"goggles":  {f.wearingStats(goggles, belt), `con 16, 120 feet, 1 poison, "Belt of Dwarvenkind" "", true`, 120},
		// The amulet sets a score the belt can't add to, whichever is put on first.
		"amulet first": {f.wearingStats(amulet, belt), `con 19, 60 feet, 1 poison, "Belt of Dwarvenkind" "", true`, 60},
		"belt first":   {f.wearingStats(belt, amulet), `con 19, 60 feet, 1 poison, "Belt of Dwarvenkind" "", true`, 60},
	} {
		if got := facts(project(tc.stats)); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
		if feet := WornDarkvision(tc.stats, 0); feet != tc.sight {
			t.Errorf("%s: sees %d feet in the dark, want %d", name, feet, tc.sight)
		}
	}
	if feet := WornDarkvision(f.wearingStats(belt), 120); feet != 120 {
		t.Errorf("the belt gives a drow %d feet", feet)
	}
	items, err := readWornItems(f.statsWith(map[string]any{"species": "Dwarf"}, belt))
	if err != nil || len(items) != 1 {
		t.Fatalf("%v, %v", items, err)
	}
	if e := items[0].effect; SpeciesNamed(f.statsWith(map[string]any{"species": "Dwarf"})) == "dwarf" && (e.sight != 0 || e.damage != "" || e.saveAgainst != "") {
		t.Errorf("a dwarf gets %+v", e)
	}
}

// #2357 I16: 48 hours within six days raise a score for good, to 30 at most, and
// spend the book for a century.
func TestAbilityBooks(t *testing.T) {
	const reader, other = "reader", "other"
	f := resourceBuild(t, "fighter", 5, 10)
	const session = BookSessionHours * 3600
	for family, ability := range abilityBooks {
		raw := magicRecord(t, family, "standard", "", false)
		item, _ := ReadMagicItem(raw)
		book, ok := ReadAbilityBook(raw)
		if !ok || book.Ability != ability || !item.Usable() || !item.Playable() || item.WornGear() || !strings.Contains(item.Gives(), abilityLabels[ability]) {
			t.Errorf("%s: %+v, gives %q", family, book, item.Gives())
		}
	}
	if _, ok := ReadAbilityBook(magicRecord(t, AmuletOfHealthID, "standard", "", false)); ok {
		t.Error("an amulet is a book")
	}
	book, _ := ReadAbilityBook(magicRecord(t, "manual-of-bodily-health", "standard", "", false))
	study := func(b *AbilityBook, by string, now int) *StudyReceipt {
		t.Helper()
		s, err := b.Study(f.sheet(), f.level, by, now)
		if err != nil {
			t.Fatal(err)
		}
		b.Sessions = s.Sessions
		return s
	}
	// One session a day: the sixth ends within the six days of the first.
	for day := range 5 {
		if s := study(&book, reader, day*86400); s.Finished() || s.Hours != 8*(day+1) || s.ScoreAfter != 14 {
			t.Fatalf("day %d: %+v", day, s)
		}
	}
	study(&book, other, 4*86400+session)
	late := book
	if s := study(&late, reader, 6*86400-session+1); s.Finished() || s.Hours != 40 {
		t.Fatalf("a session out of the six days counts: %+v", s)
	}
	done := study(&book, reader, 6*86400-session)
	if !done.Finished() || done.Hours != 48 || done.ScoreBefore != 14 || done.ScoreAfter != 16 || len(book.Sessions) != 0 || *done.Studied != (Studied{"manual-of-bodily-health", 2, 6 * 86400, 5}) {
		t.Fatalf("%+v, %+v", done, done.Studied)
	}
	stats, err := WithStudied(f.stats(nil), *done.Studied)
	if err != nil {
		t.Fatal(err)
	}
	gives, changed, err := SettleItemMaximum(stats, f.level, f.hp, f.hp, f.xp, 0)
	if err != nil || gives != 5 || changed == nil || changed.HPAfter != f.hp {
		t.Fatalf("%d, %+v, %v", gives, changed, err)
	}
	sheet, err := Project(stats, f.level, f.hp, f.hp, f.xp)
	if err != nil || sheet.Abilities["constitution"].Score != 16 || sheet.ownScore("constitution") != 16 {
		t.Fatalf("%+v, %v", sheet, err)
	}
	spent := done.Studied.At
	book.SpentAt = &spent
	if _, err := book.Study(sheet, f.level, reader, spent+bookCentury-1); err == nil || !strings.Contains(err.Error(), "magic is spent") {
		t.Errorf("studied a spent book: %v", err)
	}
	if s := study(&book, reader, spent+bookCentury); s.Hours != 8 {
		t.Errorf("%+v", s)
	}
	f.build.Abilities["strength"] = 20
	studied := []Studied{}
	for range 5 {
		studied = append(studied, Studied{Item: "manual-of-gainful-exercise", Raised: 2})
	}
	sheet, err = Project(f.stats(map[string]any{StudiedKey: studied}), f.level, f.hp, f.hp, f.xp)
	strength, _ := ReadAbilityBook(magicRecord(t, "manual-of-gainful-exercise", "standard", "", false))
	if err != nil || sheet.Abilities["strength"].Score != 30 || !strings.Contains(strength.StudyReason(sheet, 0), "already 30") {
		t.Fatalf("%v, %q", err, strength.StudyReason(sheet, 0))
	}
	for _, bad := range []Studied{{Item: "amulet-of-health", Raised: 2}, {Item: "tome-of-understanding", Raised: 3}, {Item: "tome-of-understanding"}} {
		if _, err := Project(f.stats(map[string]any{StudiedKey: []Studied{bad}}), f.level, f.hp, f.hp, f.xp); err == nil {
			t.Errorf("read %+v", bad)
		}
	}
}

// Primal Champion raises a score to 25 at most, with what an earlier book gave; a
// later book goes on from there.
func TestAbilityBookAndPrimalChampion(t *testing.T) {
	for level, want := range map[int]int{19: 25, 20: 26} {
		sheet := &CharacterSheet{Scope: featureScopeSuffix, Abilities: map[string]Ability{"strength": {Score: 24}, "dexterity": {Score: 24}}, Saves: map[string]Value{}, Skills: map[string]Value{}, Capabilities: []Capability{{ID: FeaturePrimalChampion, Playable: true}}}
		applyStudied(sheet, []Studied{{Item: "manual-of-gainful-exercise", Raised: 2, Level: level}, {Item: "manual-of-quickness-of-action", Raised: 2, Level: level}})
		if sheet.Abilities["strength"].Score != want || sheet.Abilities["dexterity"].Score != 26 {
			t.Errorf("studied at level %d: %+v", level, sheet.Abilities)
		}
	}
}

// A feat reads the score with what a book added: 18 and 2 is the 20 it may give.
func TestFeatAfterAbilityBook(t *testing.T) {
	f := featTaker{fighterAdvancer(t, 6)}
	f.build.HitDice = 6
	f.build.Features.FighterChoices.Replacement = ""
	con := f.build.Abilities["constitution"]
	keys := map[string]any{StudiedKey: []Studied{{Item: "manual-of-bodily-health", Raised: 2}}, ItemHitPointsKey: 6}
	entry := classLevelFeatGrants("fighter", 6)[0].ID + "/ability-score-improvement/constitution+2"
	sheet, err := Project(f.stats(keys), f.level, f.hp, f.hp+6, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := ResolveFeatSelection(&f.build, sheet, f.level, entry)
	if err != nil || r.Feat.MaxHPBefore != f.hp+6 || r.Feat.MaxHPAfter != f.hp+12 {
		t.Fatalf("from %d: %+v, %v", con, r, err)
	}
	sheet.studied["constitution"] = 20 - con
	if _, _, err := ResolveFeatSelection(&f.build, sheet, f.level, entry); err == nil || !strings.Contains(err.Error(), "Constitution at 20 already") {
		t.Fatal(err)
	}
}

// A foe that repeats a saving throw has no sheet to look an item up on.
func TestSaveAdvantageWithoutSheet(t *testing.T) {
	for _, against := range []string{"", ConditionPoisoned, ConditionStunned} {
		if name, source := SpeciesSaveAdvantage(nil, "constitution", against); name != "" || source != "" {
			t.Fatalf("%q: %q %q", against, name, source)
		}
	}
}
