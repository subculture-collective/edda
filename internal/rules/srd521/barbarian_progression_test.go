package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func barbarianAdvancer(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := newFeatureBuild(t, "barbarian2")
	f.level, f.hp, f.xp = level, 14+(level-1)*9, clericLevelXP[level+1]
	f.build.HitDice = level - 1
	f.build.Features.RageSpent = 1
	c := &BarbarianChoices{Masteries: []string{"Greataxe", "Handaxe", "Spear", "Maul"}[:BarbarianMasteryKinds(level+1)]}
	if level >= 2 {
		c.PrimalSkill = "perception"
	}
	if level == 2 {
		c.Berserker = true
	}
	if level >= 3 {
		f.build.Features.Subclass = Berserker
		f.build.Skills = append(f.build.Skills, c.PrimalSkill)
	}
	f.build.Features.BarbarianChoices = c
	return f
}

// Compare the live projection, earned XP, and receipt with the independent
// source tables, including rows where only a subclass feature changes.
func TestBarbarianProgressionSourceRows(t *testing.T) {
	rows := map[string]CharacterRecord{}
	for _, row := range barbarianCatalogue(t).Records {
		rows[row.ID] = row
	}
	totals := map[int]CharacterRecord{}
	for _, row := range advancementCatalogue(t).Records {
		totals[row.Level] = row
	}
	for level := 2; level <= 20; level++ {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			f := barbarianAdvancer(t, level-1)
			row := rows[fmt.Sprintf("%slevel/barbarian/%d", barbarianID, level)]
			total := totals[level].Advancement
			f.xp = *total.ExperiencePoints - 1
			if _, err := Advance(&f.build, f.sheet(), f.level, "fixed", nil); err == nil || f.build.Advancement != nil {
				t.Fatal("advanced before enough XP")
			}
			f.xp++
			before := f.sheet()
			tr, ok := SupportedTransition(&f.build, before, f.level)
			if !ok || tr.ClassLevel != level || tr.XP() != f.xp {
				t.Fatalf("invalid transition %+v", tr)
			}
			r, err := Advance(&f.build, before, f.level, "fixed", nil)
			if err != nil || !slices.Equal(r.SourceIDs, tr.SourceIDs()) || !slices.Contains(r.SourceIDs, row.ID) {
				t.Fatalf("receipt %+v err %v", r, err)
			}
			for _, ref := range row.Progression.FeatureRefs {
				if !slices.Contains(r.SourceIDs, ref) {
					t.Errorf("no receipt source %s", ref)
				}
			}
			f.level, f.hp = level, r.MaxHPAfter
			after := f.sheet()
			expectedUses := rows[barbarianID+"resource/barbarian/rage"].ValuesByLevel[level-1].Value
			expectedKinds := rows[barbarianID+"choice/barbarian/weapon-mastery"].ValuesByLevel[level-1].Value
			if after.Proficiency.Value != *total.ProficiencyBonus || after.RageDamage != row.Parameters[barbarianKey+"barbarian/rage/damage-bonus"] || resourceMax(after, FeatureRage) != expectedUses || len(f.build.Features.BarbarianChoices.Masteries) != expectedKinds || f.build.HitDice != level-1 {
				t.Fatal("class or total-level row mismatch")
			}
			seen := map[string]bool{}
			for _, c := range after.Capabilities {
				if seen[c.ID] {
					t.Errorf("duplicated grant %s", c.ID)
				}
				seen[c.ID] = true
				if c.ID == "weapon-mastery" && !strings.Contains(c.Label, strings.Join(f.build.Features.BarbarianChoices.Masteries, ", ")) {
					t.Errorf("mastery choices missing from %s", c.Label)
				}
			}
			for _, ref := range row.Progression.FeatureRefs {
				id := strings.TrimPrefix(ref, barbarianID+"feature/barbarian/")
				switch id {
				case "improved-brutal-strike-13":
					id = FeatureImprovedBrutalStrike
				case "ability-score-improvement":
					id += fmt.Sprintf("-%d", level)
				}
				if !seen[id] {
					t.Errorf("missing grant %s", id)
				}
			}
			for at, id := range map[int]string{3: FeatureFrenzy, 6: FeatureMindlessRage, 10: FeatureRetaliation, 14: FeatureIntimidatingPresence} {
				if HasFeature(after, id) != (level >= at) {
					t.Errorf("incorrect Berserker grant %s", id)
				}
			}
			if level == 3 && (f.build.Features.Subclass != Berserker || after.Skills["perception"].Value != before.Skills["perception"].Value+2) {
				t.Fatal("subclass and extra proficiency must apply together")
			}
			speed, attacks := 30, 1
			if level >= 5 {
				speed, attacks = 40, 2
			}
			if after.WalkingSpeed() != speed || BarbarianAttacks(after) != attacks {
				t.Fatal("incorrect speed or Attack count")
			}
			if _, err := Advance(&f.build, after, level, "fixed", nil); err == nil {
				t.Fatal("advanced again without the next level's XP")
			}
		})
	}
}

func TestBarbarianProgressionIncompleteChoices(t *testing.T) {
	for _, tc := range []struct {
		name  string
		level int
		edit  func(*BarbarianChoices)
	}{
		{"missing path", 2, func(c *BarbarianChoices) { c.Berserker = false }},
		{"duplicate skill", 2, func(c *BarbarianChoices) { c.PrimalSkill = "athletics" }},
		{"other skill", 2, func(c *BarbarianChoices) { c.PrimalSkill = "arcana" }},
		{"missing mastery", 3, func(c *BarbarianChoices) { c.Masteries = c.Masteries[:2] }},
		{"duplicate mastery", 9, func(c *BarbarianChoices) { c.Masteries[3] = c.Masteries[1] }},
		{"wrong type", 9, func(c *BarbarianChoices) { c.Masteries[3] = "Longbow" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := barbarianAdvancer(t, tc.level)
			sheet := f.sheet()
			tc.edit(f.build.Features.BarbarianChoices)
			if _, err := Advance(&f.build, sheet, tc.level, "fixed", nil); err == nil || f.build.Advancement != nil {
				t.Fatal("accepted incomplete choice")
			}
		})
	}
}

// A Barbarian whose background and feats already gave every class skill still
// takes level 3: Primal Knowledge then has no skill to add.
func TestPrimalKnowledgeWithEverySkillKnown(t *testing.T) {
	f := barbarianAdvancer(t, 2)
	f.build.Features.BarbarianChoices.Berserker, f.build.Features.BarbarianChoices.PrimalSkill = false, ""
	if err := bindBarbarianStep(&f.build, 2, []string{"subclass/" + Berserker}); err == nil {
		t.Fatal("a skill is still open, but none was needed")
	}
	f.build.Skills = slices.Clone(BarbarianClassSkills)
	groups := barbarianLevelChoices(&f.build, 3)
	if slices.ContainsFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == "primal-skill" }) {
		t.Fatalf("offered a skill: %+v", groups)
	}
	if err := bindBarbarianStep(&f.build, 2, []string{"subclass/" + Berserker}); err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&f.build, f.sheet(), 2, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	f.level, f.hp = 3, f.hp+9
	if !slices.Equal(f.build.Skills, BarbarianClassSkills) || !f.build.Features.BarbarianChoices.valid(&f.build, 3) || f.sheet().Scope == "" {
		t.Fatalf("level 3: %+v", f.build)
	}
}

func TestPrimalChampionRecalculatesOnce(t *testing.T) {
	if primalChampion("constitution", 23) != 25 || primalChampion("strength", 21) != 25 || primalChampion("dexterity", 17) != 17 {
		t.Fatal("wrong ability or cap")
	}
	f := barbarianAdvancer(t, 19)
	before := f.sheet()
	r, err := Advance(&f.build, before, 19, "fixed", nil)
	if err != nil || r.HPGain != 49 || r.MaxHPAfter != 225 {
		t.Fatalf("HP %+v %v", r, err)
	}
	f.level, f.hp = 20, r.MaxHPAfter
	for range 2 {
		s := f.sheet()
		if s.Abilities["strength"].Score != 20 || s.Abilities["constitution"].Score != 18 || s.Saves["constitution"].Value != 10 || s.Defenses["armor-class"].Value != 16 || f.build.Abilities["constitution"] != 14 {
			t.Fatal("Primal Champion must derive both increases once")
		}
	}
}

// A legacy sheet with no saved weapon choices still loads. It cannot authorize
// a new entry into Barbarian without two valid melee weapons.
func TestBarbarianEntryRequiresMasteries(t *testing.T) {
	b := multiclassBuild("barbarian", ClassLevel{"fighter", 4})
	b.Multiclass.Enter.Masteries = nil
	sheet, err := projectMulticlass(b, 4, 36, 6500)
	if err != nil {
		t.Fatal(err)
	}
	for _, weapons := range [][]string{nil, {"Greataxe"}, {"Greataxe", "Greataxe"}, {"Spear", "Longbow"}} {
		b.Multiclass.Enter.Masteries = weapons
		if _, err := Advance(&b, sheet, 4, "fixed", nil); err == nil || b.Advancement != nil {
			t.Fatalf("admitted with incomplete mastery choices %v", weapons)
		}
	}
}
