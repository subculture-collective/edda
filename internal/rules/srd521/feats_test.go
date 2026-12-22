package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// featBuild reads the feat selection fixture and sets its class and level.
func featBuild(t *testing.T, class string, edit func(*Build)) *Build {
	t.Helper()
	data, err := os.ReadFile("testdata/feat_selection.json")
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	b := envelope.Build
	b.Class = class
	if edit != nil {
		edit(&b)
	}
	return &b
}

// featSheet projects b at level with the maximum Hit Points it derives.
func featSheet(t *testing.T, b *Build, level int) (*CharacterSheet, error) {
	t.Helper()
	b.HitDice = level
	maxHP := 1
	if state, err := replayFeats(b, level); err == nil {
		class := featClasses(b.Class)
		if v, err := (classFixture{class: b.Class, label: class.label, hitDie: class.hitDie, perLevel: class.perLevel}).maxHP(b, level, abilityModifier(state.scores["constitution"])); err == nil {
			maxHP = v.Value
		}
	}
	stats, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	return Project(stats, level, maxHP, maxHP, experienceByLevel[level-1])
}

func mustFeatSheet(t *testing.T, b *Build, level int) *CharacterSheet {
	t.Helper()
	sheet, err := featSheet(t, b, level)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

// selectFeat resolves entry and saves it, as the confirmation does.
func selectFeat(t *testing.T, b *Build, level int, entry string) *CreationChoiceReceipt {
	t.Helper()
	receipt, chosen, err := ResolveFeatSelection(b, mustFeatSheet(t, b, level), level, entry)
	if err != nil {
		t.Fatalf("%s: %v", entry, err)
	}
	b.FeatSelection.Feats = append(b.FeatSelection.Feats, *chosen)
	return receipt
}

func entries(sheet *CharacterSheet) []string {
	var out []string
	for _, c := range sheet.CreationChoices {
		if c.Kind != SelectFeat {
			panic(c.Kind)
		}
		out = append(out, c.EntryID)
	}
	return out
}

// Each feat restates its catalogue record: name, category, repeatability,
// level prerequisite and score cap.
func TestFeatsMatchCatalogue(t *testing.T) {
	records := map[string]CharacterRecord{}
	for _, name := range []string{"character-origin-feats.json", "character-general-feats.json", "character-fighting-styles.json", "character-epic-boon-feats.json"} {
		for id, r := range catalogueRecords(t, name) {
			records[id] = r
		}
	}
	count := 0
	for _, r := range records {
		if r.Kind == "feat" {
			count++
		}
	}
	if count != len(feats) || len(feats) != 17 {
		t.Fatalf("catalogue has %d feats, Edda %d", count, len(feats))
	}
	for _, f := range feats {
		r, ok := records[f.SourceID()]
		if !ok || r.Name != f.name || !slices.Contains(r.RequiredMechanics, "srd-5.2.1:mechanic/feats/category/"+f.category) {
			t.Fatalf("%s: %+v", f.id, r)
		}
		once := r.Parameters["srd-5.2.1:mechanic/feats/maximum-times-taken"] == 1 || slices.Contains(r.RequiredMechanics, "srd-5.2.1:mechanic/feats/repeatability/once")
		if once == f.repeatable {
			t.Fatalf("%s repeatability", f.id)
		}
		cap := 0
		for key, value := range r.Parameters {
			if strings.HasSuffix(key, "/maximum-ability-score") {
				cap = value
			}
		}
		if cap != f.cap {
			t.Fatalf("%s cap %d, catalogue %d", f.id, f.cap, cap)
		}
		level := 0
		for _, ref := range r.PrerequisiteRefs {
			if p := records[ref]; p.Requirement != nil && p.Requirement.Key == "srd-5.2.1:mechanic/prerequisite/minimum-character-level" {
				level = p.Requirement.Parameters["minimum-level"]
			}
		}
		if f.category == FeatEpicBoon && level == 0 && r.Level == 0 {
			// Epic Boon levels are on their prerequisite records too.
			for _, ref := range r.PrerequisiteRefs {
				if strings.HasSuffix(ref, "/level") {
					level = records[ref].Requirement.Parameters["minimum-level"]
				}
			}
		}
		if level != f.minLevel {
			t.Fatalf("%s level %d, catalogue %d", f.id, f.minLevel, level)
		}
	}
}

func TestFeatGrantsFollowClassLevels(t *testing.T) {
	ids := func(class string, level int, f *FeatSelectionFixture) []string {
		var out []string
		for _, g := range featGrants(class, level, f) {
			out = append(out, g.ID)
		}
		return out
	}
	full := &FeatSelectionFixture{Background: "soldier", Species: "human"}
	for _, tc := range []struct {
		class string
		level int
		want  []string
	}{
		{"fighter", 19, []string{"background", "versatile", "fighting-style", "level-4", "level-6", "level-8", "level-12", "level-14", "level-16", "level-19"}},
		{"fighter", 5, []string{"background", "versatile", "fighting-style", "level-4"}},
		{"rogue", 10, []string{"background", "versatile", "level-4", "level-8", "level-10"}},
		{"paladin", 1, []string{"background", "versatile"}},
		{"ranger", 2, []string{"background", "versatile", "fighting-style"}},
		{"wizard", 20, []string{"background", "versatile", "level-4", "level-8", "level-12", "level-16", "level-19"}},
	} {
		if got := ids(tc.class, tc.level, full); !slices.Equal(got, tc.want) {
			t.Fatalf("%s %d: %v", tc.class, tc.level, got)
		}
	}
	if got := ids("cleric", 3, &FeatSelectionFixture{}); len(got) != 0 {
		t.Fatalf("no background or species: %v", got)
	}
}

// A level 4 Soldier Human Fighter takes its grants in order: the fixed
// Savage Attacker, an origin feat, a Fighting Style feat, then any feat.
func TestFeatSelectionInGrantOrder(t *testing.T) {
	b := featBuild(t, "fighter", nil)
	sheet := mustFeatSheet(t, b, 4)
	if got := entries(sheet); !slices.Equal(got, []string{"background/savage-attacker"}) {
		t.Fatalf("background options: %v", got)
	}
	if len(sheet.FeatGrants) != 4 || sheet.FeatGrants[1].Unavailable != "Choose the earlier open feat first." {
		t.Fatalf("grants: %+v", sheet.FeatGrants)
	}
	// A later grant's option is not open yet.
	if _, _, err := ResolveFeatSelection(b, sheet, 4, "versatile/alert"); err == nil {
		t.Fatal("took a later grant first")
	}
	r := selectFeat(t, b, 4, "background/savage-attacker")
	if r.Kind != SelectFeat || r.Feat.Feat != "savage-attacker" || r.Feat.Category != FeatOrigin || !slices.Equal(r.SourceIDs, []string{"srd-5.2.1:character/origin/soldier", "srd-5.2.1:character/feat/savage-attacker"}) {
		t.Fatalf("receipt: %+v", r)
	}
	// Savage Attacker is taken once; Magic Initiate and Skilled aren't offered.
	if got := entries(mustFeatSheet(t, b, 4)); !slices.Equal(got, []string{"versatile/alert"}) {
		t.Fatalf("versatile options: %v", got)
	}
	selectFeat(t, b, 4, "versatile/alert")
	if got := entries(mustFeatSheet(t, b, 4)); !slices.Equal(got, []string{"fighting-style/archery", "fighting-style/defense", "fighting-style/great-weapon-fighting", "fighting-style/two-weapon-fighting"}) {
		t.Fatalf("fighting style options: %v", got)
	}
	selectFeat(t, b, 4, "fighting-style/defense")
	got := entries(mustFeatSheet(t, b, 4))
	for _, want := range []string{"level-4/ability-score-improvement/strength+2", "level-4/ability-score-improvement/strength+1,constitution+1", "level-4/grappler/strength+1", "level-4/grappler/dexterity+1", "level-4/archery"} {
		if !slices.Contains(got, want) {
			t.Fatalf("level 4 lacks %s: %v", want, got)
		}
	}
	for _, refused := range []string{"level-4/defense", "level-4/alert", "level-4/savage-attacker", "level-4/boon-of-fate/strength+1", "level-4/magic-initiate", "level-4/skilled"} {
		if slices.ContainsFunc(got, func(e string) bool { return strings.HasPrefix(e, refused) }) {
			t.Fatalf("level 4 offered %s", refused)
		}
	}
	// Twenty-one increase patterns, two Grappler options and three styles.
	if len(got) != 21+2+3 {
		t.Fatalf("level 4 options %d: %v", len(got), got)
	}
	selectFeat(t, b, 4, "level-4/ability-score-improvement/strength+2")
	sheet = mustFeatSheet(t, b, 4)
	if len(sheet.CreationChoices) != 0 || sheet.Abilities["strength"].Score != 18 || sheet.Abilities["strength"].Modifier.Value != 4 || sheet.Saves["strength"].Value != 4+2 || len(sheet.Capabilities) != 4 {
		t.Fatalf("after: %+v %+v", sheet.Abilities["strength"], sheet.Capabilities)
	}
	if g := sheet.FeatGrants[3]; g.Feat != "ability-score-improvement" || g.Increases != "strength+2" || g.Unavailable != "" {
		t.Fatalf("saved grant: %+v", g)
	}
}

func TestAbilityScoreImprovementCapsAndHitPoints(t *testing.T) {
	taken := []SelectedFeat{{Grant: "background", Feat: "savage-attacker"}, {Grant: "versatile", Feat: "alert"}, {Grant: "fighting-style", Feat: "defense"}}
	b := featBuild(t, "fighter", func(b *Build) {
		b.Abilities["strength"], b.Abilities["dexterity"] = 19, 19
		b.FeatSelection.Feats = slices.Clone(taken)
	})
	// 19/19 to 20/20; neither can take +2.
	got := entries(mustFeatSheet(t, b, 4))
	if slices.Contains(got, "level-4/ability-score-improvement/strength+2") || !slices.Contains(got, "level-4/ability-score-improvement/strength+1,dexterity+1") {
		t.Fatalf("options: %v", got)
	}
	r := selectFeat(t, b, 4, "level-4/ability-score-improvement/strength+1,dexterity+1")
	if r.Feat.ScoresAfter["strength"] != 20 || r.Feat.ScoresAfter["dexterity"] != 20 || r.Feat.MaxHPAfter != r.Feat.MaxHPBefore {
		t.Fatalf("receipt: %+v", r.Feat)
	}
	// 20 to 21 by an ordinary increase is refused, offered or forged.
	sheet := mustFeatSheet(t, b, 6)
	for _, e := range entries(sheet) {
		if strings.Contains(e, "strength+") || strings.Contains(e, "dexterity+") {
			t.Fatalf("offered past 20: %s", e)
		}
	}
	for _, forged := range []string{"level-6/ability-score-improvement/strength+1,wisdom+1", "level-6/ability-score-improvement/strength+1,strength+1", "level-6/ability-score-improvement/wisdom+3", "level-6/ability-score-improvement/wisdom+1", "level-6/ability-score-improvement", "level-6/grappler/strength+1", "level-6/ability-score-improvement/luck+2", "level-5/ability-score-improvement/wisdom+2", "level-4/ability-score-improvement/wisdom+2", "level-8/ability-score-improvement/wisdom+2", "level-6/ability-score-improvement/wisdom+2/x"} {
		if _, _, err := ResolveFeatSelection(b, sheet, 6, forged); err == nil {
			t.Fatalf("accepted %s", forged)
		}
	}

	// A Constitution modifier change updates every level's Hit Points once,
	// without healing: 15 to 16 is +1 per level.
	c := featBuild(t, "fighter", func(b *Build) { b.FeatSelection.Feats = slices.Clone(taken) })
	before := mustFeatSheet(t, c, 4).MaxHP.Value
	r = selectFeat(t, c, 4, "level-4/ability-score-improvement/strength+1,constitution+1")
	if r.Feat.MaxHPBefore != before || r.Feat.MaxHPAfter != before+4 || !strings.Contains(r.Reason, "current HP unchanged") {
		t.Fatalf("receipt: %+v", r.Feat)
	}
	if sheet := mustFeatSheet(t, c, 4); sheet.MaxHP.Value != before+4 || sheet.Abilities["constitution"].Score != 16 {
		t.Fatalf("sheet: %+v", sheet.MaxHP)
	}
	// The saved maximum must follow: the old one no longer projects.
	stats, _ := json.Marshal(map[string]any{"srd521": c})
	if _, err := Project(stats, 4, before, before, 2700); err == nil {
		t.Fatal("projected a stale maximum")
	}
}

func TestEpicBoonAndGrapplerIncreases(t *testing.T) {
	// The Epic Boon cap is 30; boon 29 to 30 is allowed and 30 to 31 is not.
	s := featState{class: "fighter", level: 19, scores: map[string]int{"strength": 29, "dexterity": 30, "constitution": 10, "intelligence": 10, "wisdom": 10, "charisma": 10}}
	grants := []FeatGrant{{ID: "level-19"}}
	if _, _, err := s.choose(grants, SelectedFeat{Grant: "level-19", Feat: "boon-of-combat-prowess", Increases: map[string]int{"strength": 1}}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []SelectedFeat{
		{Grant: "level-19", Feat: "boon-of-combat-prowess", Increases: map[string]int{"dexterity": 1}},
		{Grant: "level-19", Feat: "boon-of-irresistible-offense", Increases: map[string]int{"wisdom": 1}},
		{Grant: "level-19", Feat: "boon-of-spell-recall", Increases: map[string]int{"wisdom": 1}},
		{Grant: "level-19", Feat: "boon-of-truesight", Increases: map[string]int{"wisdom": 2}},
		{Grant: "level-19", Feat: "boon-of-truesight"},
	} {
		if _, _, err := s.choose(grants, bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	// A Wizard has Spellcasting, so Spell Recall raises a mental score.
	w := featState{class: "wizard", level: 19, scores: s.scores}
	if _, _, err := w.choose(grants, SelectedFeat{Grant: "level-19", Feat: "boon-of-spell-recall", Increases: map[string]int{"intelligence": 1}}); err != nil {
		t.Fatal(err)
	}
	// The boon is not open below level 19, and it is taken once.
	if _, _, err := (featState{class: "fighter", level: 18, scores: s.scores}).choose([]FeatGrant{{ID: "level-16"}}, SelectedFeat{Grant: "level-16", Feat: "boon-of-fate", Increases: map[string]int{"wisdom": 1}}); err == nil {
		t.Fatal("boon below level 19")
	}
	w.apply(SelectedFeat{Grant: "level-16", Feat: "boon-of-fate", Increases: map[string]int{"wisdom": 1}})
	if _, _, err := w.choose(grants, SelectedFeat{Grant: "level-19", Feat: "boon-of-fate", Increases: map[string]int{"charisma": 1}}); err == nil {
		t.Fatal("boon twice")
	}

	// Grappler needs Strength or Dexterity 13 and is taken once.
	weak := featBuild(t, "wizard", func(b *Build) {
		b.Abilities["strength"], b.Abilities["dexterity"] = 12, 12
		b.FeatSelection.Background, b.FeatSelection.Species = "", ""
	})
	sheet := mustFeatSheet(t, weak, 8)
	if got := entries(sheet); slices.ContainsFunc(got, func(e string) bool { return strings.Contains(e, "grappler") || strings.Contains(e, "archery") }) {
		t.Fatalf("weak wizard offered: %v", got)
	}
	strong := featBuild(t, "fighter", func(b *Build) { b.FeatSelection.Background, b.FeatSelection.Species = "", "" })
	selectFeat(t, strong, 8, "fighting-style/archery")
	selectFeat(t, strong, 8, "level-4/grappler/dexterity+1")
	if got := entries(mustFeatSheet(t, strong, 8)); slices.ContainsFunc(got, func(e string) bool { return strings.Contains(e, "grappler") || strings.Contains(e, "/archery") }) {
		t.Fatalf("offered twice: %v", got)
	}
	selectFeat(t, strong, 8, "level-6/ability-score-improvement/strength+2")
	selectFeat(t, strong, 8, "level-8/ability-score-improvement/strength+2")
	if sheet := mustFeatSheet(t, strong, 8); sheet.Abilities["strength"].Score != 20 || sheet.Abilities["dexterity"].Score != 13 {
		t.Fatalf("scores: %+v", sheet.Abilities)
	}
}

func TestFeatSelectionRefusals(t *testing.T) {
	// The Acolyte's Magic Initiate is composed, not listed: it is the first open
	// grant, so the later grant waits for it.
	b := featBuild(t, "cleric", func(b *Build) { b.FeatSelection.Background = "acolyte" })
	sheet := mustFeatSheet(t, b, 1)
	if len(sheet.FeatGrants[0].Compose) != 1 || !strings.HasPrefix(sheet.FeatGrants[0].Compose[0], "background/magic-initiate/list=") || sheet.FeatGrants[1].Unavailable != "Choose the earlier open feat first." || len(entries(sheet)) != 0 {
		t.Fatalf("acolyte: %+v %v", sheet.FeatGrants, entries(sheet))
	}
	for _, forged := range []string{"background/magic-initiate", "versatile/alert", "versatile/skilled", "versatile/archery", "versatile/unknown", "versatile/ability-score-improvement/wisdom+2", "versatile", "fighting-style/defense", "level-4/alert"} {
		if _, _, err := ResolveFeatSelection(b, sheet, 1, forged); err == nil {
			t.Fatalf("accepted %s", forged)
		}
	}
	// A saved feat that doesn't replay, an unknown background or a missing
	// entitlement does not project.
	for name, edit := range map[string]func(*Build){
		"forged grant": func(b *Build) { b.FeatSelection.Feats = []SelectedFeat{{Grant: "level-8", Feat: "alert"}} },
		"double grant": func(b *Build) {
			b.FeatSelection.Feats = []SelectedFeat{{Grant: "versatile", Feat: "alert"}, {Grant: "versatile", Feat: "savage-attacker"}}
		},
		"past the cap":   func(b *Build) { b.Abilities["wisdom"] = 20 },
		"unknown origin": func(b *Build) { b.FeatSelection.Background = "noble" },
		"not entitled":   func(b *Build) { b.FeatSelection.Entitled = false },
		"other profile":  func(b *Build) { b.FeatSelection.Profile = "creation-choices-isolated-v1" },
		"another fixture": func(b *Build) {
			b.CreationChoices = &CreationChoiceFixture{Profile: CreationChoiceFixtureProfile, Entitled: true}
		},
		"fighting style": func(b *Build) { b.FightingStyle = "defense" },
	} {
		c := featBuild(t, "cleric", func(b *Build) {
			b.FeatSelection.Background = "acolyte"
			edit(b)
			if name == "past the cap" {
				b.FeatSelection.Feats = []SelectedFeat{{Grant: "versatile", Feat: "alert"}, {Grant: "level-4", Feat: "ability-score-improvement", Increases: map[string]int{"wisdom": 2}}}
			}
		})
		if _, err := featSheet(t, c, 4); err == nil {
			t.Fatalf("%s projected", name)
		}
	}
	// Another fixture's build never resolves a feat selection.
	fighter := featBuild(t, "fighter", nil)
	creation, _, err := ResolveFeatSelection(fighter, &CharacterSheet{Scope: "fighter-1-creation-choices-isolated-fixture", CreationChoices: []CreationChoice{{SelectFeat, "background/savage-attacker", "", ""}}}, 1, "background/savage-attacker")
	if err == nil || creation != nil {
		t.Fatal("resolved on another fixture")
	}
}

// #652, #661: a Druid's Ability Score Improvement grants are its class levels
// 4, 8, 12 and 16, and level 19 gives an Epic Boon or another qualified feat.
func TestDruidFeatOffersFollowItsClassLevels(t *testing.T) {
	ids := func(level int) []string {
		var out []string
		for _, g := range featGrants("druid", level, &FeatSelectionFixture{}) {
			out = append(out, g.ID)
		}
		return out
	}
	for level, want := range map[int][]string{
		3:  nil,
		4:  {"level-4"},
		7:  {"level-4"},
		8:  {"level-4", "level-8"},
		12: {"level-4", "level-8", "level-12"},
		16: {"level-4", "level-8", "level-12", "level-16"},
		18: {"level-4", "level-8", "level-12", "level-16"},
		19: {"level-4", "level-8", "level-12", "level-16", "level-19"},
		20: {"level-4", "level-8", "level-12", "level-16", "level-19"},
	} {
		if got := ids(level); !slices.Equal(got, want) {
			t.Errorf("level %d: %v, want %v", level, got, want)
		}
	}
	// A level 19 Druid takes each earlier grant in order, then an Epic Boon
	// that its Spellcasting feature qualifies it for.
	b := featBuild(t, "druid", func(b *Build) { b.FeatSelection.Background, b.FeatSelection.Species = "", "" })
	refuseFeat(t, b, 19, "level-19/boon-of-spell-recall/wisdom+1", "")
	for _, level := range []int{4, 8, 12, 16} {
		selectFeat(t, b, 19, fmt.Sprintf("level-%d/ability-score-improvement/constitution+1,wisdom+1", level))
	}
	// An Epic Boon is refused at an earlier level than 19, an ordinary feat is
	// not offered at level 19 beyond its prerequisites, and a boon that isn't
	// the Druid's to take stays out.
	refuseFeat(t, b, 18, "level-19/boon-of-spell-recall/wisdom+1", "")
	selectFeat(t, b, 19, "level-19/boon-of-spell-recall/wisdom+1")
	sheet := mustFeatSheet(t, b, 19)
	if sheet.Abilities["wisdom"].Score != 10+4+1 || sheet.Abilities["constitution"].Score != 15+4 {
		t.Fatalf("scores: wisdom %d constitution %d", sheet.Abilities["wisdom"].Score, sheet.Abilities["constitution"].Score)
	}
}

// #1193, #1198: a Sorcerer's Ability Score Improvement grants are its class
// levels 4, 8, 12 and 16, each taken on its own, and level 19 gives an Epic
// Boon or another qualified feat. The Sorcerer has Spellcasting, so Boon of
// Spell Recall is offered; Boon of Dimensional Travel is not chosen for it.
func TestSorcererFeatOffersFollowItsClassLevels(t *testing.T) {
	ids := func(level int) []string {
		var out []string
		for _, g := range featGrants("sorcerer", level, &FeatSelectionFixture{}) {
			out = append(out, g.ID)
		}
		return out
	}
	for level, want := range map[int][]string{
		3:  nil,
		4:  {"level-4"},
		5:  {"level-4"},
		8:  {"level-4", "level-8"},
		14: {"level-4", "level-8", "level-12"},
		18: {"level-4", "level-8", "level-12", "level-16"},
		19: {"level-4", "level-8", "level-12", "level-16", "level-19"},
		20: {"level-4", "level-8", "level-12", "level-16", "level-19"},
	} {
		if got := ids(level); !slices.Equal(got, want) {
			t.Errorf("level %d: %v, want %v", level, got, want)
		}
	}
	b := featBuild(t, "sorcerer", func(b *Build) { b.FeatSelection.Background, b.FeatSelection.Species = "", "" })
	// Nothing is chosen for the character, and no grant is open before its level.
	if sheet := mustFeatSheet(t, b, 19); len(sheet.FeatGrants) != 5 || len(sheet.FeatGrants[0].Feat) != 0 {
		t.Fatalf("grants: %+v", sheet.FeatGrants)
	}
	refuseFeat(t, b, 5, "level-8/ability-score-improvement/charisma+2", "")
	// Each grant is its own: the same feat repeats, +2 to one score.
	for _, level := range []int{4, 8, 12, 16} {
		selectFeat(t, b, 19, fmt.Sprintf("level-%d/ability-score-improvement/charisma+2", level))
		refuseFeat(t, b, 19, fmt.Sprintf("level-%d/ability-score-improvement/charisma+2", level), "")
	}
	// Charisma 8 + 4 x 2 = 16. The open Epic Boon grant lists the Sorcerer's
	// qualified boons, Spell Recall and Dimensional Travel alike, and nothing
	// chooses one.
	sheet := mustFeatSheet(t, b, 19)
	offered := strings.Join(entries(sheet), " ")
	if sheet.Abilities["charisma"].Score != 16 || !strings.Contains(offered, "level-19/boon-of-spell-recall/charisma+1") || !strings.Contains(offered, "level-19/boon-of-dimensional-travel/charisma+1") || strings.Contains(offered, "boon-of-irresistible-offense/charisma") {
		t.Fatalf("charisma %d, entries %v", sheet.Abilities["charisma"].Score, entries(sheet))
	}
	// At level 18 the boon is refused; at 19 an unqualified boon is too
	// (Irresistible Offense raises Strength or Dexterity only), and nothing is
	// chosen automatically.
	refuseFeat(t, b, 18, "level-19/boon-of-spell-recall/charisma+1", "")
	refuseFeat(t, b, 19, "level-19/boon-of-irresistible-offense/charisma+1", "")
	// Another qualified feat is as good as a boon.
	alternative := featBuild(t, "sorcerer", func(c *Build) {
		c.FeatSelection.Background, c.FeatSelection.Species = "", ""
		c.FeatSelection.Feats = slices.Clone(b.FeatSelection.Feats)
	})
	selectFeat(t, alternative, 19, "level-19/alert")
	selectFeat(t, b, 19, "level-19/boon-of-spell-recall/charisma+1")
	sheet = mustFeatSheet(t, b, 19)
	if sheet.Abilities["charisma"].Score != 17 || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "feat-boon-of-spell-recall" && c.Playable }) {
		t.Fatalf("sheet: charisma %d", sheet.Abilities["charisma"].Score)
	}
}

// The feat grants each class level gives through the shared selection:
// Barbarian #445/#460, Bard #520/#527, Cleric #568/#576, Fighter #740/#746,
// Monk #799/#815, Paladin #867/#876, Rogue #1110/#1124, Warlock #1492/#1495
// and Wizard #1782. Each Ability Score Improvement level is its own grant;
// level 19 gives an Epic Boon or another qualified feat, never chosen for the
// character; Boon of Spell Recall needs the class's Spellcasting feature
// (Pact Magic doesn't supply it); a score never passes 20 from an ordinary
// feat.
func TestClassFeatGrantsAndEpicBoons(t *testing.T) {
	for _, tc := range []struct {
		class        string
		improvements []int
		spellcasting bool
		ability      string
	}{
		{"barbarian", []int{4, 8, 12, 16}, false, "strength"},
		{"bard", []int{4, 8, 12, 16}, true, "charisma"},
		{"cleric", []int{4, 8, 12, 16}, true, "wisdom"},
		{"fighter", []int{4, 6, 8, 12, 14, 16}, false, "strength"},
		{"monk", []int{4, 8, 12, 16}, false, "dexterity"},
		{"paladin", []int{4, 8, 12, 16}, true, "charisma"},
		{"ranger", []int{4, 8, 12, 16}, true, "dexterity"},
		{"rogue", []int{4, 8, 10, 12, 16}, false, "dexterity"},
		{"warlock", []int{4, 8, 12, 16}, false, "charisma"},
		{"wizard", []int{4, 8, 12, 16}, true, "intelligence"},
	} {
		t.Run(tc.class, func(t *testing.T) {
			var want []string
			for _, l := range tc.improvements {
				want = append(want, fmt.Sprintf("level-%d", l))
			}
			ids := func(level int) []string {
				var out []string
				for _, g := range featGrants(tc.class, level, &FeatSelectionFixture{}) {
					if strings.HasPrefix(g.ID, "level-") {
						out = append(out, g.ID)
					}
				}
				return out
			}
			if got := ids(tc.improvements[0] - 1); len(got) != 0 {
				t.Fatalf("before level %d: %v", tc.improvements[0], got)
			}
			if got := ids(18); !slices.Equal(got, want) {
				t.Fatalf("level 18: %v, want %v", got, want)
			}
			if got := ids(19); !slices.Equal(got, append(slices.Clone(want), "level-19")) {
				t.Fatalf("level 19: %v", got)
			}
			b := featBuild(t, tc.class, func(b *Build) {
				b.FeatSelection.Background, b.FeatSelection.Species = "", ""
				b.Abilities[tc.ability] = 14
			})
			// A grant before its level is refused, and nothing is chosen.
			last := tc.improvements[len(tc.improvements)-1]
			refuseFeat(t, b, last-1, fmt.Sprintf("level-%d/ability-score-improvement/%s+2", last, tc.ability), "")
			style := fightingStyleLevel[tc.class] > 0
			if sheet := mustFeatSheet(t, b, 19); len(sheet.FeatGrants) != len(want)+1+map[bool]int{true: 1}[style] || sheet.FeatGrants[0].Feat != "" {
				t.Fatalf("grants: %+v", sheet.FeatGrants)
			}
			// The Fighter's and Paladin's Fighting Style grant comes first.
			if style {
				selectFeat(t, b, 19, "fighting-style/defense")
			}
			// Each grant is its own: 14 + 2 + 2 + 2 = 20, then +2 would pass
			// 20 and only +1 to another score is left for the rest.
			for i, l := range tc.improvements {
				entry := fmt.Sprintf("level-%d/ability-score-improvement/%s+2", l, tc.ability)
				if i >= 3 {
					refuseFeat(t, b, 19, entry, "")
					entry = fmt.Sprintf("level-%d/ability-score-improvement/constitution+1,%s+1", l, map[bool]string{true: "wisdom", false: "intelligence"}[tc.ability != "wisdom"])
				}
				selectFeat(t, b, 19, entry)
				refuseFeat(t, b, 19, entry, "")
			}
			sheet := mustFeatSheet(t, b, 19)
			offered := strings.Join(entries(sheet), " ")
			if sheet.Abilities[tc.ability].Score != 20 || !strings.Contains(offered, "level-19/boon-of-fate/"+tc.ability+"+1") || strings.Contains(offered, "level-19/boon-of-spell-recall/") != tc.spellcasting {
				t.Fatalf("%s %d, entries %v", tc.ability, sheet.Abilities[tc.ability].Score, entries(sheet))
			}
			if !tc.spellcasting {
				refuseFeat(t, b, 19, "level-19/boon-of-spell-recall/charisma+1", "")
			}
			refuseFeat(t, b, 18, "level-19/boon-of-fate/"+tc.ability+"+1", "")
			// Another qualified feat is as good as a boon.
			alternative := featBuild(t, tc.class, func(c *Build) {
				c.FeatSelection.Background, c.FeatSelection.Species = "", ""
				c.Abilities[tc.ability] = 14
				c.FeatSelection.Feats = slices.Clone(b.FeatSelection.Feats)
			})
			selectFeat(t, alternative, 19, "level-19/alert")
			// The boon takes the score past 20, up to 30.
			selectFeat(t, b, 19, "level-19/boon-of-fate/"+tc.ability+"+1")
			sheet = mustFeatSheet(t, b, 19)
			if current, _ := FateUses(sheet); sheet.Abilities[tc.ability].Score != 21 || current != 1 {
				t.Fatalf("boon: %s %d, Improve Fate %d", tc.ability, sheet.Abilities[tc.ability].Score, current)
			}
		})
	}
}

func TestBackgroundChoiceReplayBoundaries(t *testing.T) {
	newBuild := func() *Build {
		return featBuild(t, "fighter", func(b *Build) {
			f := b.FeatSelection
			f.Background = ""
			f.BackgroundChoice = &BackgroundChoice{Version: "5.2.1"}
		})
	}
	b := newBuild()
	b.FeatSelection.Armor = "invalid"
	if _, err := featSheet(t, b, 1); err == nil {
		t.Fatal("pending background bypassed armor checks")
	}
	b = newBuild()
	if _, err := featSheet(t, b, 2); err == nil {
		t.Fatal("new choice after first level")
	}
	b = newBuild()
	if _, err := b.FeatSelection.SelectBackground("background/soldier/a/dice"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.FeatSelection.SelectBackground("background/sage/b"); err == nil {
		t.Fatal("second choice")
	}
	for _, choice := range mustFeatSheet(t, b, 2).CreationChoices {
		if choice.Kind == ChooseOrigin {
			t.Fatal("reopened")
		}
	}
	for _, edit := range []func(*FeatSelectionFixture){
		func(f *FeatSelectionFixture) { f.BackgroundChoice.Grants[0].ID = "stealth" },
		func(f *FeatSelectionFixture) { f.BackgroundChoice.Grants[2].ID = "gaming-set/variant/dice" },
		func(f *FeatSelectionFixture) { f.BackgroundChoice.Grants[1].SourceID = "other" },
		func(f *FeatSelectionFixture) { f.BackgroundChoice.Version = "legacy" },
		func(f *FeatSelectionFixture) { f.Feats[0].Feat = "alert" },
		func(f *FeatSelectionFixture) { f.Background = "sage" },
		func(f *FeatSelectionFixture) { f.Entitled = false },
	} {
		b := newBuild()
		if _, err := b.FeatSelection.SelectBackground("background/soldier/a/dragonchess"); err != nil {
			t.Fatal(err)
		}
		edit(b.FeatSelection)
		if _, err := featSheet(t, b, 1); err == nil {
			t.Fatal("forged choice")
		}
	}
}
