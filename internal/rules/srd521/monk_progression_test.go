package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Compare the actual transition with two independent pinned inputs. A fighter
// level shifts the XP and proficiency thresholds but never the Monk row.
func TestMonkAdvancementMatchesSourceRows(t *testing.T) {
	var totals [21]CharacterRecord
	for _, row := range advancementCatalogue(t).Records {
		totals[row.Level] = row
	}
	for _, row := range monkCatalogue(t).Records {
		if row.Kind != "level" || row.Level < 3 {
			continue
		}
		for fighter := 0; fighter+row.Level <= 20; fighter++ {
			total := fighter + row.Level
			t.Run(fmt.Sprintf("fighter-%d-monk-%d", fighter, row.Level), func(t *testing.T) {
				f := classAdvancer(t, "monk", row.Level-1)
				if fighter > 0 {
					f.build = multiclassBuild("monk", ClassLevel{"fighter", fighter}, ClassLevel{"monk", row.Level - 1})
					f.hp = 12 + 8*(fighter-1) + 7*(row.Level-1)
					f.level = total - 1
				}
				want := totals[total].Advancement
				f.xp = *want.ExperiencePoints - 1
				if _, err := Advance(&f.build, f.sheet(), f.level, "fixed", nil); err == nil || f.build.Advancement != nil {
					t.Fatal("advanced below the character XP threshold")
				}
				f.xp++
				before := f.sheet()
				tr, ok := SupportedTransition(&f.build, before, f.level)
				if !ok || tr.ClassLevel != row.Level || tr.XP() != f.xp || !slices.Contains(tr.SourceIDs(), row.ID) {
					t.Fatalf("transition %+v", tr)
				}
				var got, expected []string
				for _, gain := range tr.MonkGains(&f.build) {
					got = append(got, gain.ID)
				}
				for _, ref := range row.Progression.FeatureRefs {
					id := strings.TrimPrefix(ref, "srd-5.2.1:character/feature/monk/")
					if id == "ability-score-improvement" {
						id += fmt.Sprintf("-%d", row.Level)
					}
					expected = append(expected, id)
				}
				slices.Sort(got)
				slices.Sort(expected)
				if !slices.Equal(got, expected) {
					t.Fatalf("grants %v, want %v", got, expected)
				}
				r, err := Advance(&f.build, before, f.level, "fixed", nil)
				if err != nil || r.ClassLevel != row.Level || r.LevelAfter != total || !slices.Equal(r.SourceIDs, tr.SourceIDs()) {
					t.Fatalf("receipt %+v, %v", r, err)
				}
				f.hp, f.level = r.MaxHPAfter, total
				after := f.sheet()
				const table = "srd-5.2.1:mechanic/monk/table/"
				if after.Progression.LevelXP != f.xp || after.Proficiency.Value != *want.ProficiencyBonus ||
					after.MonkLevel != row.Level || MartialArtsDie(after.MonkLevel) != row.Parameters[table+"martial-arts-die-sides"] ||
					resourceMax(after, FeatureMonksFocus) != row.Parameters[table+"focus-points"] ||
					after.WalkingSpeed() != 30+row.Parameters[table+"unarmored-movement-feet"] ||
					after.FocusSaveDC.Value != 8+after.Abilities["wisdom"].Modifier.Value+*want.ProficiencyBonus {
					t.Fatalf("wrong Monk row at character level %d", total)
				}
				seen := map[string]bool{}
				for _, c := range after.Capabilities {
					if seen[c.ID] || strings.Contains(c.SourceID, "/warrior-of-the-open-hand/") || fighter > 0 && c.Playable {
						t.Fatalf("duplicate or ineligible grant %+v", c)
					}
					if c.ID == FeatureAcrobaticMovement && row.Level == 9 && (!slices.Contains(row.Progression.FeatureRefs, c.SourceID) || !slices.Contains(r.SourceIDs, c.SourceID)) {
						t.Errorf("Acrobatic Movement grant and receipt must cite the level 9 source: %s", c.SourceID)
					}
					seen[c.ID] = true
				}
				for _, id := range expected {
					if !seen[id] {
						t.Errorf("missing %s", id)
					}
				}
				if _, err := Advance(&f.build, after, total, "fixed", nil); err == nil {
					t.Fatal("advanced again without the next level's XP")
				}
			})
		}
	}
}

func TestMonkAdvancementOpenHand(t *testing.T) {
	for level, id := range map[int]string{6: FeatureWholenessOfBody, 11: FeatureFleetStep, 17: FeatureQuiveringPalm} {
		f := classAdvancer(t, "monk", level-1)
		f.build.Monk.Subclass = OpenHand
		before := f.sheet()
		tr, ok := SupportedTransition(&f.build, before, f.level)
		if !ok || HasFeature(before, id) || !HasFeature(before, FeatureOpenHandTechnique) {
			t.Fatalf("level %d before transition", level)
		}
		r, err := Advance(&f.build, before, f.level, "fixed", nil)
		if err != nil {
			t.Fatal(err)
		}
		f.hp, f.level = r.MaxHPAfter, level
		after := f.sheet()
		if !HasFeature(after, id) || !slices.ContainsFunc(tr.MonkGains(&f.build), func(g MonkGrant) bool {
			return g.ID == id && slices.Contains(r.SourceIDs, g.SourceID)
		}) {
			t.Fatalf("missing %s at level %d", id, level)
		}
	}
}

func TestMonkAdvancementRejectsInconsistentState(t *testing.T) {
	for name, corrupt := range map[string]func(*Build, *CharacterSheet){
		"skip": func(_ *Build, s *CharacterSheet) { s.MonkLevel-- },
		"duplicate": func(_ *Build, s *CharacterSheet) {
			s.Capabilities = append(s.Capabilities, Capability{ID: FeatureAcrobaticMovement})
		},
		"unknown origin":       func(b *Build, _ *CharacterSheet) { b.Monk.Profile = "unknown" },
		"missing entitlement":  func(b *Build, _ *CharacterSheet) { b.Monk.Entitled = false },
		"unsupported subclass": func(b *Build, _ *CharacterSheet) { b.Monk.Subclass = "unknown" },
	} {
		f := classAdvancer(t, "monk", 8)
		s := f.sheet()
		corrupt(&f.build, s)
		dice := &lifecycleDice{value: 3}
		if _, err := Advance(&f.build, s, 8, "roll", dice); err == nil || dice.calls != 0 || f.build.Advancement != nil || f.build.HitDice != 8 {
			t.Errorf("accepted %s or mutated before rejection", name)
		}
	}
}

func TestMonkRaiseRefusesUnqualifiedCombination(t *testing.T) {
	for name, change := range map[string]func(*Build){
		"unknown first class": func(b *Build) { b.Multiclass.Classes[0].Class = "unknown" },
		"unknown feat":        func(b *Build) { b.FeatSelection = &FeatSelectionFixture{Profile: "unknown"} },
		"missing Wisdom":      func(b *Build) { b.Abilities["wisdom"] = 12 },
		"missing Dexterity":   func(b *Build) { b.Abilities["dexterity"] = 12 },
		"wrong total":         func(b *Build) { b.Multiclass.Classes[1].Level++ },
	} {
		b := multiclassBuild("monk", ClassLevel{"fighter", 1}, ClassLevel{"monk", 3})
		change(&b)
		if _, err := projectMulticlass(b, 4, 33, 6500); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
