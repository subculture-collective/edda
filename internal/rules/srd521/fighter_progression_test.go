package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

func fighterAdvancer(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "fighter", level, 10)
	f.xp = clericLevelXP[level+1]
	f.build.Armor = "chain-mail"
	f.build.HitDice--
	features := f.build.Features
	features.ArmorClass = 0
	features.SecondWindSpent = 1
	weapons := []string{"Dagger", "Longsword", "Sickle", "Warhammer", "Greataxe", "Rapier"}
	c := &FighterChoices{Masteries: slices.Clone(weapons[:fighterMasteryCount(level)]), Style: "defense", Replacement: "archery", Champion: level == 2}
	if level >= 3 {
		features.Subclass = "champion"
	}
	if level >= 6 {
		c.AdditionalStyle = "two-weapon-fighting"
	}
	if level == 3 || level == 9 || level == 15 {
		c.NextMastery = weapons[len(c.Masteries)]
	}
	features.FighterChoices = c
	return f
}

func TestFighterProgressionSourceRows(t *testing.T) {
	rows := map[string]CharacterRecord{}
	for _, row := range fighterCatalogue(t).Records {
		rows[row.ID] = row
	}
	for level := 2; level <= 20; level++ {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			f := fighterAdvancer(t, level-1)
			f.xp--
			if _, err := Advance(&f.build, f.sheet(), level-1, "fixed", nil); err == nil || f.build.Advancement != nil {
				t.Fatal("advanced before earning XP")
			}
			f.xp++
			before := f.sheet()
			if before.Defenses["armor-class"].Value != 17 || HasFeat(before, "archery") || HasFeat(before, "two-weapon-fighting") != (level > 7) {
				t.Fatal("staged style applied before confirmation")
			}
			tr, ok := SupportedTransition(&f.build, before, level-1)
			if !ok || tr.ClassLevel != level || tr.XP() != f.xp {
				t.Fatal("invalid transition", tr)
			}
			r, err := Advance(&f.build, before, level-1, "fixed", nil)
			row := rows[fmt.Sprintf("%slevel/fighter/%d", subclassCatalogue, level)]
			if err != nil || r.HPGain != 8 || !slices.Equal(r.SourceIDs, tr.SourceIDs()) || !slices.Contains(r.SourceIDs, row.ID) {
				t.Fatalf("receipt %+v %v", r, err)
			}
			for _, ref := range row.Progression.FeatureRefs {
				if !slices.Contains(r.SourceIDs, ref) {
					t.Errorf("missing source %s", ref)
				}
			}
			f.level, f.hp = level, r.MaxHPAfter
			after := f.sheet()
			if after.Defenses["armor-class"].Value != 16 || !HasFeat(after, "archery") || HasFeat(after, "defense") || HasFeat(after, "two-weapon-fighting") != (level >= 7) {
				t.Fatal("style grants after replacement")
			}
			if HasRemarkableAthlete(after) != (level >= 3) || HasHeroicWarrior(after) != (level >= 10) || HasDefyDeath(after) != (level >= 18) || HasHeroicRally(after) != (level >= 18) {
				t.Fatal("wrong Champion gates")
			}
			crit, attacks := 20, 1
			if level >= 3 {
				crit--
			}
			if level >= 15 {
				crit--
			}
			for _, l := range []int{5, 11, 20} {
				if level >= l {
					attacks++
				}
			}
			if ChampionCriticalMinimum(after) != crit || after.AttacksPerAction() != attacks {
				t.Fatal("wrong critical threshold or attacks")
			}
			for _, key := range []string{FeatureSecondWind, ActionSurge, FeatureIndomitable} {
				want := 0
				for _, r := range rows[subclassCatalogue+"resource/fighter/"+key].ValuesByLevel {
					if r.Level == level {
						want = r.Value
					}
				}
				if resourceMax(after, key) != want {
					t.Errorf("%s capacity %d, want %d", key, resourceMax(after, key), want)
				}
			}
			kinds := rows[FighterMasterySource].ValuesByLevel[level-1].Value
			selected, err := MasteryChoices(f.stats(nil))
			if err != nil || len(selected) != kinds || f.build.HitDice != level-1 || f.build.Features.SecondWindSpent != 1 {
				t.Fatal("masteries or spent resources lost")
			}
			if _, err := Advance(&f.build, after, level, "fixed", nil); err == nil {
				t.Fatal("advanced again without the next level's XP")
			}
		})
	}
}

func TestFighterProgressionRefusesIncompleteRows(t *testing.T) {
	for _, l := range []int{2, 3, 6, 9, 15} {
		f := fighterAdvancer(t, l)
		c := f.build.Features.FighterChoices
		c.NextMastery = ""
		c.Champion = false
		if l == 6 {
			c.AdditionalStyle = ""
		}
		dice := &lifecycleDice{}
		if _, err := Advance(&f.build, f.sheet(), l, "roll", dice); err == nil || f.build.Advancement != nil {
			t.Fatalf("advanced from %d without a choice", l)
		}
	}
	for _, forge := range []func(*Build){
		func(b *Build) { b.Class = "rogue" },
		func(b *Build) { b.Features.Entitled = false },
		func(b *Build) { b.Features.Subclass = "" },
		func(b *Build) { b.Features.FighterChoices.Champion = true },
		func(b *Build) { b.Features.FighterChoices.AdditionalStyle = "defense" },
		func(b *Build) { b.Features.FighterChoices.NextMastery = "Dagger" },
		func(b *Build) { b.Features.FighterChoices.Masteries[0] = "Longsword" },
	} {
		f := fighterAdvancer(t, 9)
		forge(&f.build)
		if _, err := f.project(); err == nil {
			t.Fatal("accepted forged Fighter row")
		}
	}
}

func TestFighterLaterClassEntryChoices(t *testing.T) {
	b := multiclassBuild("fighter", ClassLevel{"wizard", 4})
	b.Abilities["strength"] = 12
	sheet, err := projectMulticlass(b, 4, 26, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := SupportedTransition(&b, sheet, 4); !ok {
		t.Fatal("Dexterity qualifies")
	}
	for _, mutate := range []func(*Build){
		func(b *Build) { b.Multiclass.Enter.FighterChoices = nil },
		func(b *Build) { b.Multiclass.Enter.FighterChoices.Style = "" },
		func(b *Build) { b.Multiclass.Enter.FighterChoices.Masteries = nil },
		func(b *Build) { b.Multiclass.Enter.FighterChoices.Champion = true },
		func(b *Build) { b.Abilities["strength"], b.Abilities["dexterity"] = 12, 12 },
		func(b *Build) { b.Abilities["intelligence"] = 12 },
	} {
		b = multiclassBuild("fighter", ClassLevel{"wizard", 4})
		mutate(&b)
		if _, ok := SupportedTransition(&b, sheet, 4); ok {
			t.Fatal("invalid Fighter entry")
		}
	}
}

func TestFighterEntryActivatesOnlySelectedWeaponBenefits(t *testing.T) {
	b := multiclassBuild("fighter", ClassLevel{"wizard", 4})
	b.Multiclass.Enter.FighterChoices.Style = "archery"
	sheet, err := projectMulticlass(b, 4, 26, 6500)
	if err != nil || HasFeat(sheet, "archery") {
		t.Fatal(err, "early Fighting Style")
	}
	receipt, err := Advance(&b, sheet, 4, "fixed", nil)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	after, err := Project(stats, 5, 26, receipt.MaxHPAfter, 6500)
	if err != nil || !HasFeat(after, "archery") || HasFeat(after, "defense") || resourceMax(after, FeatureSecondWind) != 2 {
		t.Fatal(err, "wrong Fighter entry benefits")
	}
	if property, err := WeaponMastery(after, stats, "greatsword"); err != nil || property != MasteryGraze {
		t.Fatalf("missing Fighter mastery: %s %v", property, err)
	}
	if property, err := WeaponMastery(after, stats, "dagger"); err != nil || property != "" {
		t.Fatal("unselected mastery")
	}
}
