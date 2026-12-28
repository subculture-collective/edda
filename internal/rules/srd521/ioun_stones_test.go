package srd521

import (
	"slices"
	"strings"
	"testing"
)

func iounStone(t *testing.T, variant string) []byte {
	t.Helper()
	return magicRecord(t, IounStoneID, variant, "", true)
}

// #2357 I48: an Ioun Stone of Mastery adds 1 to the Proficiency Bonus and to every number
// with it, twice where Expertise counts it twice, and to nothing else.
func TestIounStoneOfMastery(t *testing.T) {
	builds := map[string]*featureBuild{"rogue": rogueBuild(t, 9), "monk": newFeatureBuild(t, "monk7")}
	for _, class := range []string{"bard", "wizard", "cleric", "fighter"} {
		builds[class] = resourceBuild(t, class, 9, 16)
	}
	for class, f := range builds {
		plain, raised := f.sheet(), f.wornSheet(iounStone(t, "mastery"))
		if raised.Proficiency.Value != plain.Proficiency.Value+1 {
			t.Errorf("%s: Proficiency Bonus %+v", class, raised.Proficiency)
		}
		counts := func(v Value) int {
			n := 0
			for _, term := range v.Derivation {
				switch {
				case strings.Contains(term.Label, "Expertise"):
					n++
				case strings.Contains(term.Label, "roficien") && !strings.HasSuffix(term.Label, raisedProficiency):
					n++
				}
			}
			return n
		}
		for name, skill := range plain.Skills {
			gained := raised.Skills[name].Value - skill.Value
			if want := counts(skill); gained < min(want, 1) || gained > 2 || want == 0 && gained != 0 {
				t.Errorf("%s: %s gains %d: %+v", class, name, gained, raised.Skills[name])
			}
		}
		for name, save := range plain.Saves {
			gained := raised.Saves[name].Value - save.Value
			if proficient := counts(save) > 0; proficient != (gained == 1) {
				t.Errorf("%s: %s save gains %d: %+v", class, name, gained, raised.Saves[name])
			}
		}
		for name, score := range plain.Abilities {
			if raised.Abilities[name].Modifier.Value != score.Modifier.Value {
				t.Errorf("%s: %s changed", class, name)
			}
		}
		if plain.Spellcasting != nil && (SpellSaveDC(raised) != SpellSaveDC(plain)+1 || SpellAttackModifier(raised).Value != SpellAttackModifier(plain).Value+1) {
			t.Errorf("%s: DC %d and %+d, from %d and %+d", class, SpellSaveDC(raised), SpellAttackModifier(raised).Value, SpellSaveDC(plain), SpellAttackModifier(plain).Value)
		}
		if plain.FocusSaveDC != nil && raised.FocusSaveDC.Value != plain.FocusSaveDC.Value+1 {
			t.Errorf("%s: Focus DC %+v", class, raised.FocusSaveDC)
		}
		if raised.Defenses["armor-class"].Value != plain.Defenses["armor-class"].Value {
			t.Errorf("%s: Armor Class changed", class)
		}
	}
	// Without the Attunement it is a pretty stone.
	f := rogueBuild(t, 9)
	if s := f.wornSheet(magicRecord(t, IounStoneID, "mastery", "", false)); s.Proficiency.Value != f.sheet().Proficiency.Value {
		t.Errorf("not attuned: %+v", s.Proficiency)
	}
}

func TestIounStoneOfSustenance(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	if Nourished(f.sheet()) || Sustenance(f.sheet()) != "" {
		t.Fatal("a Fighter needs food")
	}
	if s := f.wornSheet(iounStone(t, "sustenance")); !Nourished(s) || Sustenance(s) != "Ioun Stone of Sustenance" {
		t.Fatalf("%q", Sustenance(s))
	}
}

// A lesser stone goes first, and neither answers a spell beyond it.
func TestAbsorbingStone(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	both := f.wearingStats(iounStone(t, "greater-absorption"), iounStone(t, "absorption"))
	greater := f.wearingStats(iounStone(t, "greater-absorption"))
	for level, want := range []string{"", "Ioun Stone of Absorption", "Ioun Stone of Absorption", "Ioun Stone of Absorption", "Ioun Stone of Absorption", "Ioun Stone of Greater Absorption", "Ioun Stone of Greater Absorption", "Ioun Stone of Greater Absorption", "Ioun Stone of Greater Absorption", ""} {
		if _, name := AbsorbingStone(both, level, 0); name != want {
			t.Errorf("level %d: %q", level, name)
		}
	}
	if _, name := AbsorbingStone(greater, 1, 0); name != "Ioun Stone of Greater Absorption" {
		t.Errorf("alone: %q", name)
	}
	if _, name := AbsorbingStone(f.stats(nil), 1, 0); name != "" {
		t.Errorf("no stone: %q", name)
	}
	for before, spent := range map[int]bool{0: false, 15: false, 16: true, 19: true} {
		r, err := AbsorbSpell("a", "Ioun Stone of Absorption", before, &FoeSpellReceipt{Kind: FoeMissiles, Caster: "Hag", Target: "Mira"}, 4)
		if err != nil || r.Spent != spent || r.After != before+4 || !r.Spell.Countered || strings.Contains(r.Note(), "burns out") != spent {
			t.Errorf("%d levels before: %+v %v", before, r, err)
		}
	}
	for _, bad := range []struct{ before, level int }{{20, 1}, {-1, 1}, {0, 0}, {0, 9}} {
		if _, err := AbsorbSpell("a", "Stone", bad.before, &FoeSpellReceipt{}, bad.level); err == nil {
			t.Errorf("%+v", bad)
		}
	}
	m, _ := ReadMagicItem([]byte(`{"srd521_item":"` + itemIdentityPrefix + `ioun-stone/variant/absorption","srd521_attuned":true,"srd521_absorbed":7}`))
	if !strings.HasSuffix(m.Gives(), "it has canceled 7 of its 20 levels") {
		t.Error(m.Gives())
	}
}

// The traits used as often as the Proficiency Bonus gain a use, and one used once a day
// doesn't.
func TestMasteryAndSpeciesUses(t *testing.T) {
	r := SpeciesRecord{raised: 1}
	if got := []int{r.most(func(int) int { return 1 }, 5), r.most(func(int) int { return 3 }, 5)}; !slices.Equal(got, []int{1, 4}) {
		t.Error(got)
	}
}
