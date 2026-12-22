package srd521

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// featTaker holds a class record that takes the feats its sheet offers.
type featTaker struct{ *featureBuild }

func (f featTaker) take(entry string) *CreationChoiceReceipt {
	f.t.Helper()
	sheet := f.sheet()
	receipt, chosen, err := ResolveFeatSelection(&f.build, sheet, f.level, entry)
	if err != nil {
		f.t.Fatalf("%s: %v", entry, err)
	}
	if err := SaveClassFeat(&f.build, *chosen); err != nil {
		f.t.Fatal(err)
	}
	f.hp += receipt.Feat.MaxHPAfter - receipt.Feat.MaxHPBefore
	return receipt
}

func (f featTaker) refuses(entry, reason string) {
	f.t.Helper()
	if _, _, err := ResolveFeatSelection(&f.build, f.sheet(), f.level, entry); err == nil || !strings.Contains(err.Error(), reason) {
		f.t.Fatalf("%s: %v, want %q", entry, err, reason)
	}
}

// untrained lists skills the record has no proficiency in.
func (f featTaker) untrained(n int) []string {
	f.t.Helper()
	var out []string
	for _, name := range slices.Sorted(maps.Keys(f.sheet().Skills)) {
		if !slices.Contains(f.build.Skills, name) {
			out = append(out, name)
		}
	}
	return out[:n]
}

func (f featTaker) offered() []string {
	f.t.Helper()
	var out []string
	for _, c := range f.sheet().CreationChoices {
		if c.Kind == SelectFeat {
			out = append(out, c.EntryID)
		}
	}
	return out
}

// Every option a class record is offered can be saved, and its scores, Hit
// Points and effects project again.
func TestClassRecordsTakeEveryOfferedFeat(t *testing.T) {
	for _, level := range []int{4, 12, 19} {
		for turn := range 12 {
			f := featTaker{fighterAdvancer(t, level)}
			f.build.HitDice = level
			f.build.Features.FighterChoices.Replacement = ""
			f.build.Features.FighterChoices.NextMastery = ""
			want := len(classLevelFeatGrants("fighter", level))
			for i := range want {
				options := f.offered()
				if len(options) == 0 {
					t.Fatalf("level %d, turn %d: grant %d has no option", level, turn, i)
				}
				entry := options[(turn*31+i*17)%len(options)]
				if strings.HasSuffix(entry, "/"+skilledFeat) {
					entry += "/" + strings.Join(f.untrained(3), "+")
				}
				if strings.HasSuffix(entry, "/"+magicInitiateFeat) {
					grant := f.sheet().FeatGrants[i]
					offer := grant.InitiateSpells[turn%len(grant.InitiateSpells)]
					entry += "/list=" + offer.List + "+ability=wisdom+cantrips=" + offer.Cantrips[0].ID + "," + offer.Cantrips[1].ID + "+spell=" + offer.Spells[0].ID
				}
				f.take(entry)
			}
			sheet := f.sheet()
			if len(f.offered()) != 0 || len(sheet.FeatGrants) != want {
				t.Fatalf("level %d: %v still open of %+v", level, f.offered(), sheet.FeatGrants)
			}
			for name, a := range sheet.Abilities {
				if a.Score > scoreLimit(&f.build) {
					t.Errorf("%s %d", name, a.Score)
				}
			}
		}
	}
}

func TestClassRecordFeatRules(t *testing.T) {
	f := featTaker{fighterAdvancer(t, 6)}
	f.build.HitDice = 6
	f.build.Features.FighterChoices.Replacement = ""
	before := f.sheet()
	grants := classLevelFeatGrants("fighter", 6)
	first, second := grants[0].ID, grants[1].ID
	f.refuses(second+"/"+"ability-score-improvement/constitution+2", "unavailable feat selection")
	f.refuses(first+"/archery", "unavailable feat selection")
	f.refuses(first+"/"+skilledFeat, "Skilled needs its choices")
	// Two more Constitution raise the modifier for every level already held.
	r := f.take(first + "/ability-score-improvement/constitution+2")
	after := f.sheet()
	if r.Feat.MaxHPAfter-r.Feat.MaxHPBefore != 6 || after.MaxHP.Value != before.MaxHP.Value+6 || f.build.Abilities["constitution"] != before.Abilities["constitution"].Score+2 {
		t.Fatalf("%+v, HP %d to %d", r.Feat, before.MaxHP.Value, after.MaxHP.Value)
	}
	skills := f.untrained(3)
	was := f.sheet().Skills[skills[0]].Value
	f.take(second + "/" + skilledFeat + "/" + strings.Join(skills, "+"))
	if sheet := f.sheet(); !slices.Contains(f.build.Skills, skills[0]) || sheet.Skills[skills[0]].Value != was+3 || len(f.offered()) != 0 {
		t.Fatalf("Skilled: %v %+v", f.build.Skills, sheet.Skills[skills[0]])
	}
	// A record whose skill was removed is refused.
	f.build.Skills = slices.DeleteFunc(f.build.Skills, func(s string) bool { return s == skills[0] })
	if _, err := f.project(); err == nil {
		t.Fatal("projected a feat without its skill")
	}
}

// A boon's Improve Fate and Night Spirit read the class record, and a boon
// raises the score limit.
func TestClassRecordEpicBoons(t *testing.T) {
	f := featTaker{newFeatureBuild(t, "barbarian2")}
	f.level, f.hp, f.xp = 19, 14+18*9, clericLevelXP[19]
	f.build.HitDice = 19
	f.build.Features.Subclass = Berserker
	f.build.Features.BarbarianChoices = &BarbarianChoices{Masteries: []string{"Greataxe", "Handaxe", "Spear", "Maul"}, PrimalSkill: "perception"}
	f.build.Skills = append(f.build.Skills, "perception")
	for _, grant := range classLevelFeatGrants("barbarian", 19)[:4] {
		ability := "wisdom"
		if f.build.Abilities[ability] > 18 {
			ability = "charisma"
		}
		f.take(grant.ID + "/ability-score-improvement/" + ability + "+2")
	}
	boon := classLevelFeatGrants("barbarian", 19)[4].ID
	i := slices.IndexFunc(f.offered(), func(e string) bool { return strings.HasPrefix(e, boon+"/boon-of-fate/") })
	if i < 0 {
		t.Fatalf("no boon offered: %v", f.offered())
	}
	f.take(f.offered()[i])
	if scoreLimit(&f.build) != 30 || FateSpent(&f.build) {
		t.Fatal("boon not saved")
	}
	fate := func() int {
		for _, r := range f.sheet().Resources {
			if r.ID == "improve-fate" {
				return r.Current
			}
		}
		return -1
	}
	if fate() != 1 {
		t.Fatalf("Improve Fate %d", fate())
	}
	*fateSpent(&f.build) = true
	if fate() != 0 {
		t.Fatalf("spent Improve Fate %d", fate())
	}
}
