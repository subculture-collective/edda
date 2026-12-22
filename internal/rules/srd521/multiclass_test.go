package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// multiclassAbilities meet every admitted class's primary ability minimum.
func multiclassAbilities() map[string]int {
	return map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 13, "wisdom": 13, "charisma": 13}
}

func multiclassBuild(enter string, classes ...ClassLevel) Build {
	level := 0
	for _, c := range classes {
		level += c.Level
	}
	b := Build{Class: classes[0].Class, Abilities: multiclassAbilities(), Skills: []string{"athletics", "insight"}, Armor: "none", HitDice: level,
		Multiclass: &MulticlassFixture{Profile: MulticlassProfile, Entitled: true, Classes: classes, Enter: MulticlassEntry{Class: enter}}}
	if enter == "fighter" && !b.Multiclass.raising() {
		b.Multiclass.Enter.FighterChoices = &FighterChoices{Style: "defense", Masteries: []string{"Greatsword", "Flail", "Javelin"}}
	}
	if enter == "barbarian" && !b.Multiclass.raising() {
		b.Multiclass.Enter.Masteries = []string{"Greataxe", "Handaxe"}
	}
	if enter == "bard" {
		b.Multiclass.Enter.Skill, b.Multiclass.Enter.Instrument = "perception", "lute"
		b.Multiclass.Enter.BardCantrips = []string{TrueStrikeSpell, ViciousMockerySpell}
		b.Multiclass.Enter.BardSpells = []string{CharmPersonSpell, ComprehendLanguagesSpell, CureWoundsSpell, HealingWordSpell}
	}
	if enter == "ranger" && !b.Multiclass.raising() {
		b.Multiclass.Enter.Masteries = []string{"Longsword", "Longbow"}
		b.Multiclass.Enter.RangerSpells = []string{"cure-wounds", "goodberry"}
	}
	if enter == "druid" && !b.Multiclass.raising() {
		b.Multiclass.Enter.PrimalOrder = PrimalOrderMagician
		b.Multiclass.Enter.DruidSpells = []string{"druidcraft", "guidance", "produce-flame", "cure-wounds", "entangle", "faerie-fire", "goodberry"}
	}
	if enter == "sorcerer" && !b.Multiclass.raising() {
		b.Multiclass.Enter.SorcererCantrips = []string{"fire-bolt", "chill-touch", "acid-splash", "ray-of-frost"}
		b.Multiclass.Enter.SorcererSpells = []string{"burning-hands", "magic-missile"}
	}
	if enter == "wizard" && (!b.Multiclass.raising() || len(classes) > 1) {
		wizardLevel := 1
		if b.Multiclass.raising() {
			wizardLevel += classes[slices.IndexFunc(classes, func(c ClassLevel) bool { return c.Class == "wizard" })].Level
		}
		b.Multiclass.Enter.WizardSpellbook = wizardBook(wizardLevel)
		if wizardLevel >= scholarLevelMin {
			b.Skills = append(b.Skills, "arcana")
			b.Multiclass.Enter.WizardScholar = "arcana"
		}
	}
	if enter == "ranger" || enter == "rogue" {
		b.Multiclass.Enter.Skill = "perception"
	}
	return b
}

func projectMulticlass(b Build, level, maxHP, xp int) (*CharacterSheet, error) {
	data, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		return nil, err
	}
	return Project(data, level, maxHP, maxHP, xp)
}

func resourceMax(sheet *CharacterSheet, id string) int {
	for _, r := range sheet.Resources {
		if r.ID == id {
			return r.Maximum
		}
	}
	return 0
}

func slotsOf(sheet *CharacterSheet) []int {
	var out []int
	for i := 1; i <= 9; i++ {
		if n := resourceMax(sheet, "spell-slot-"+string(rune('0'+i))); n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func capability(sheet *CharacterSheet, id string) (Capability, bool) {
	i := slices.IndexFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id })
	if i < 0 {
		return Capability{}, false
	}
	return sheet.Capabilities[i], true
}

// Entering a later class is the shared level transition into its level 1:
// total-level XP and Proficiency Bonus, the class's own die and fixed HP,
// mixed Hit Dice, reduced proficiencies and combined slots.
func TestMulticlassEntry(t *testing.T) {
	for _, tc := range []struct {
		name, enter, choice     string
		first                   ClassLevel
		hp, roll, gain          int
		dice                    map[int]int
		slotsBefore, slotsAfter []int
		grants                  string
	}{
		{"fighter-monk", "monk", "fixed", ClassLevel{"fighter", 4}, 36, 0, 7, map[int]int{10: 4, 8: 1}, nil, nil, "none"},
		{"fighter-barbarian", "barbarian", "roll", ClassLevel{"fighter", 4}, 36, 11, 14, map[int]int{12: 1, 10: 4}, nil, nil, "martial-weapons, shields"},
		{"barbarian-fighter", "fighter", "fixed", ClassLevel{"barbarian", 4}, 41, 0, 8, map[int]int{12: 4, 10: 1}, nil, nil, "martial-weapons, light-armor, medium-armor, shields"},
		{"fighter-druid", "druid", "fixed", ClassLevel{"fighter", 4}, 36, 0, 7, map[int]int{10: 4, 8: 1}, nil, []int{2}, "light-armor, shields"},
		{"cleric-druid", "druid", "fixed", ClassLevel{"cleric", 3}, 24, 0, 7, map[int]int{8: 4}, []int{4, 2}, []int{4, 3}, "light-armor, shields"},
		{"druid-cleric", "cleric", "roll", ClassLevel{"druid", 2}, 17, 0, 3, map[int]int{8: 3}, []int{3}, []int{4, 2}, "light-armor, medium-armor, shields"},
		{"fighter-bard", "bard", "fixed", ClassLevel{"fighter", 2}, 20, 0, 7, map[int]int{10: 2, 8: 1}, nil, []int{2}, "light-armor, perception skill, lute"},
		{"fighter-sorcerer", "sorcerer", "fixed", ClassLevel{"fighter", 4}, 36, 0, 6, map[int]int{10: 4, 6: 1}, nil, []int{2}, "none"},
		{"fighter-ranger", "ranger", "fixed", ClassLevel{"fighter", 4}, 36, 0, 8, map[int]int{10: 5}, nil, []int{2}, "martial-weapons, perception skill, light-armor, medium-armor, shields"},
		{"cleric-ranger", "ranger", "roll", ClassLevel{"cleric", 3}, 24, 4, 7, map[int]int{8: 3, 10: 1}, []int{4, 2}, []int{4, 3}, "martial-weapons, perception skill, light-armor, medium-armor, shields"},
		{"fighter-rogue", "rogue", "fixed", ClassLevel{"fighter", 4}, 36, 0, 7, map[int]int{10: 4, 8: 1}, nil, nil, "perception skill, thieves-tools, light-armor"},
		{"fighter-rogue-roll", "rogue", "roll", ClassLevel{"fighter", 4}, 36, 0, 3, map[int]int{10: 4, 8: 1}, nil, nil, "perception skill, thieves-tools, light-armor"},
		{"fighter-warlock", "warlock", "fixed", ClassLevel{"fighter", 4}, 36, 0, 7, map[int]int{10: 4, 8: 1}, nil, nil, "light-armor"},
		{"fighter-warlock-roll", "warlock", "roll", ClassLevel{"fighter", 4}, 36, 0, 3, map[int]int{10: 4, 8: 1}, nil, nil, "light-armor"},
		{"fighter-paladin", "paladin", "fixed", ClassLevel{"fighter", 4}, 36, 0, 8, map[int]int{10: 5}, nil, []int{2}, "martial-weapons, light-armor, medium-armor, shields"},
		{"cleric-paladin", "paladin", "roll", ClassLevel{"cleric", 3}, 24, 4, 7, map[int]int{8: 3, 10: 1}, []int{4, 2}, []int{4, 3}, "martial-weapons, light-armor, medium-armor, shields"},
		{"paladin-fighter", "fighter", "fixed", ClassLevel{"paladin", 4}, 36, 0, 8, map[int]int{10: 5}, []int{3}, []int{3}, "martial-weapons, light-armor, medium-armor, shields"},
		{"fighter-wizard", "wizard", "fixed", ClassLevel{"fighter", 4}, 36, 0, 6, map[int]int{10: 4, 6: 1}, nil, []int{2}, "none"},
		{"fighter-wizard-roll", "wizard", "roll", ClassLevel{"fighter", 4}, 36, 5, 8, map[int]int{10: 4, 6: 1}, nil, []int{2}, "none"},
		{"cleric-wizard", "wizard", "fixed", ClassLevel{"cleric", 3}, 24, 0, 6, map[int]int{8: 3, 6: 1}, []int{4, 2}, []int{4, 3}, "none"},
		{"wizard-fighter", "fighter", "fixed", ClassLevel{"wizard", 4}, 26, 0, 8, map[int]int{6: 4, 10: 1}, []int{4, 3}, []int{4, 3}, "martial-weapons, light-armor, medium-armor, shields"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := multiclassBuild(tc.enter, tc.first)
			level := tc.first.Level
			if _, err := projectMulticlass(b, level, tc.hp+1, clericLevelXP[level]); err == nil {
				t.Fatal("wrong maximum HP accepted")
			}
			sheet, err := projectMulticlass(b, level, tc.hp, clericLevelXP[level])
			if err != nil {
				t.Fatal(err)
			}
			if !IsMulticlassFixture(sheet) || IsClassFeatureFixture(sheet) || !slices.Equal(slotsOf(sheet), tc.slotsBefore) {
				t.Fatalf("before=%+v", sheet)
			}
			if _, err := Advance(&b, sheet, level, tc.choice, &lifecycleDice{value: tc.roll}); err == nil {
				t.Fatal("entered without the next level's XP")
			}
			sheet, err = projectMulticlass(b, level, tc.hp, clericLevelXP[level+1])
			if err != nil {
				t.Fatal(err)
			}
			transition, ok := SupportedTransition(&b, sheet, level)
			if !ok || transition.Class != tc.enter || transition.ClassLevel != 1 || !transition.Entry || transition.Raise {
				t.Fatalf("entry transition=%+v available=%v", transition, ok)
			}
			dice := &lifecycleDice{value: tc.roll}
			r, err := Advance(&b, sheet, level, tc.choice, dice)
			if err != nil {
				t.Fatal(err)
			}
			label := multiclassLabel(tc.enter)
			if r.HPGain != tc.gain || r.Entered != tc.enter || r.Class != tc.enter || r.LevelAfter != level+1 || r.Label() != label+" level 1 (character level "+string(rune('0'+level+1))+")" || (tc.choice == "roll") != (dice.calls == 1) {
				t.Fatalf("receipt=%+v label=%q", r, r.Label())
			}
			after, err := projectMulticlass(b, level+1, tc.hp+tc.gain, clericLevelXP[level+1])
			if err != nil {
				t.Fatal(err)
			}
			if after.Proficiency.Value != ProficiencyBonus(level+1) || after.Progression.LevelXP != clericLevelXP[level+1] || !slices.Equal(slotsOf(after), tc.slotsAfter) {
				t.Fatalf("after=%+v", after)
			}
			for die, n := range tc.dice {
				if resourceMax(after, "hit-dice-d"+itoa(die)) != n {
					t.Fatalf("d%d=%d resources=%+v", die, resourceMax(after, "hit-dice-d"+itoa(die)), after.Resources)
				}
			}
			// Saving throws come from the first class only.
			first := multiclassClasses[tc.first.Class].saves
			for _, save := range multiclassClasses[tc.enter].saves {
				if !slices.Contains(first, save) && after.Saves[save].Value != after.Abilities[save].Modifier.Value {
					t.Fatalf("%s save granted by the later class", save)
				}
			}
			if c, ok := capability(after, "multiclass-proficiencies-"+tc.enter); !ok || !strings.Contains(c.Label, ": "+tc.grants+";") || c.Playable {
				t.Fatalf("proficiencies=%+v", c)
			}
			for _, c := range after.Capabilities {
				if c.Playable {
					t.Fatalf("playable multiclass capability %+v", c)
				}
			}
			if tc.enter == "druid" {
				for _, id := range []string{"druidic", PrimalOrderMagician, "prepared-spell-druid-druidcraft", "prepared-spell-druid-goodberry"} {
					if _, ok := capability(after, id); !ok {
						t.Fatalf("level 1 %s: %+v", id, after.Capabilities)
					}
				}
				bonus := max(1, after.Abilities["wisdom"].Modifier.Value)
				if after.Skills["nature"].Value != after.Abilities["intelligence"].Modifier.Value+bonus || !strings.Contains(r.ClassChoices, "Speak with Animals") {
					t.Fatalf("druid entry: %q nature %+v", r.ClassChoices, after.Skills["nature"])
				}
			}
			if tc.enter == "ranger" {
				for _, id := range []string{FeatureFavoredEnemy, FeatureWeaponMastery, "prepared-spell-ranger-cure-wounds", "prepared-spell-ranger-goodberry"} {
					if _, ok := capability(after, id); !ok {
						t.Fatalf("missing level 1 %s: %+v", id, after.Capabilities)
					}
				}
				if resourceMax(after, FeatureFavoredEnemy) != 2 || !strings.Contains(r.ClassChoices, "Longsword, Longbow") {
					t.Fatalf("ranger entry: %q %+v", r.ClassChoices, after.Resources)
				}
			}
			if tc.enter == "bard" && after.Skills["perception"].Value != after.Abilities["wisdom"].Modifier.Value+after.Proficiency.Value {
				t.Fatalf("bard skill=%+v", after.Skills["perception"])
			}
			if tc.enter == "bard" {
				if resourceMax(after, FeatureBardicInspiration) != BardicInspirationUses(after.Abilities["charisma"].Modifier.Value) {
					t.Fatal("incorrect Bardic Inspiration capacity")
				}
				for _, id := range slices.Concat(b.Multiclass.Enter.BardCantrips, b.Multiclass.Enter.BardSpells) {
					if c, ok := capability(after, "prepared-spell-bard-"+id); !ok || c.Playable {
						t.Fatalf("bard preparation %s=%+v", id, c)
					}
				}
				if got := r.BardChoices; !strings.Contains(got, "Vicious Mockery") || !strings.Contains(got, "Healing Word") {
					t.Fatalf("bard summary=%q", got)
				}
			}
			if _, ok := SupportedTransition(&b, after, level+1); ok {
				t.Fatal("entered twice")
			}
			if _, err := Advance(&b, after, level+1, tc.choice, dice); err == nil {
				t.Fatal("advanced twice")
			}
		})
	}
}

func TestMulticlassBardEntryRequiresItsOwnPreparation(t *testing.T) {
	for name, change := range map[string]func(*MulticlassEntry){
		"missing cantrip":   func(e *MulticlassEntry) { e.BardCantrips = e.BardCantrips[:1] },
		"duplicate spell":   func(e *MulticlassEntry) { e.BardSpells[3] = e.BardSpells[0] },
		"off-list spell":    func(e *MulticlassEntry) { e.BardSpells[0] = BlessSpell },
		"wrong spell level": func(e *MulticlassEntry) { e.BardSpells[0] = HeroismSpell; e.BardCantrips[0] = CureWoundsSpell },
	} {
		t.Run(name, func(t *testing.T) {
			b := multiclassBuild("bard", ClassLevel{"fighter", 2})
			change(&b.Multiclass.Enter)
			if _, err := projectMulticlass(b, 2, 20, clericLevelXP[3]); err == nil {
				t.Fatal("invalid Bard preparation projected")
			}
		})
	}
}

func itoa(n int) string {
	data, _ := json.Marshal(n)
	return string(data)
}

// #822's unequal-level witness: Fighter 4 adding Monk 1 is character level 5,
// 6,500 XP and Proficiency Bonus +3, with the Monk's d8 or 5 HP.
func TestMulticlassMonkUsesTotalLevel(t *testing.T) {
	b := multiclassBuild("monk", ClassLevel{"fighter", 4})
	sheet, err := projectMulticlass(b, 4, 36, 6500)
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := SupportedTransition(&b, sheet, 4)
	if !ok || tr.XP() != 6500 || tr.Die != 8 || tr.Fixed != 5 || !tr.Entry {
		t.Fatalf("transition=%+v", tr)
	}
	if _, err := Advance(&b, sheet, 4, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	after, err := projectMulticlass(b, 5, 43, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if after.Proficiency.Value != 3 || after.Progression.NextLevelXP != 14000 {
		t.Fatalf("after=%+v", after)
	}
	if _, ok := capability(after, FeatureMartialArts); !ok {
		t.Fatal("Monk level 1 features missing")
	}
	if _, ok := capability(after, FeatureMonksFocus); ok {
		t.Fatal("Monk level 2 feature from the character level")
	}
}

// Extra Attack and Unarmored Defense count once; with both Unarmored Defense
// sources the fixture's chosen formula applies.
func TestMulticlassNonstackingFeatures(t *testing.T) {
	b := multiclassBuild("cleric", ClassLevel{"fighter", 5}, ClassLevel{"monk", 5})
	sheet, err := projectMulticlass(b, 10, 10+2+4*8+5*7, clericLevelXP[10])
	if err != nil {
		t.Fatal(err)
	}
	extra := 0
	for _, c := range sheet.Capabilities {
		if c.ID == FeatureExtraAttack {
			extra++
			if !strings.Contains(c.Label, "Monk's does not stack") {
				t.Fatalf("label=%q", c.Label)
			}
		}
	}
	if extra != 1 {
		t.Fatalf("Extra Attack listed %d times", extra)
	}
	for _, tc := range []struct {
		choice string
		ac     int
	}{{"barbarian", 14}, {"monk", 13}, {"", 0}} {
		b := multiclassBuild("cleric", ClassLevel{"barbarian", 5}, ClassLevel{"monk", 1})
		b.Multiclass.UnarmoredDefense = tc.choice
		sheet, err := projectMulticlass(b, 6, 12+2+4*9+7, clericLevelXP[6])
		if tc.choice == "" {
			if err == nil {
				t.Fatal("projected two Unarmored Defense formulas without a choice")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if sheet.Defenses["armor-class"].Value != tc.ac || strings.Count(labels(sheet), "Unarmored Defense (") != 1 {
			t.Fatalf("%s ac=%+v", tc.choice, sheet.Defenses["armor-class"])
		}
	}
	// Leaving the Barbarian for the Monk applies the chosen formula only once
	// the Monk level exists.
	b = multiclassBuild("monk", ClassLevel{"barbarian", 4})
	b.Multiclass.UnarmoredDefense = "monk"
	before, err := projectMulticlass(b, 4, 41, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&b, before, 4, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	after, err := projectMulticlass(b, 5, 48, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if before.Defenses["armor-class"].Value != 14 || after.Defenses["armor-class"].Value != 13 {
		t.Fatalf("before=%d after=%d", before.Defenses["armor-class"].Value, after.Defenses["armor-class"].Value)
	}
}

// #854: a Paladin joins with Strength and Charisma 13 and the current classes'
// primary abilities. It gives its own Hit Die, Martial weapons, Light and Medium
// armor and Shields and its level 1 features, never Heavy armor, Simple weapons,
// saving throws, skills or equipment. Its slots add half its level, rounded up,
// and its prepared spells come from its own table.
func TestMulticlassPaladinEntry(t *testing.T) {
	b := multiclassBuild("paladin", ClassLevel{"fighter", 5})
	sheet, err := projectMulticlass(b, 5, 10+2+4*8, clericLevelXP[5+1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&b, sheet, 5, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	after, err := projectMulticlass(b, 6, 10+2+4*8+8, clericLevelXP[6])
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := capability(after, FeatureLayOnHands); !ok || !strings.Contains(c.Label, "Paladin 1") || c.Playable {
		t.Fatalf("Lay On Hands=%+v", c)
	}
	for _, id := range []string{FeatureAuraOfProtection, FeatureRadiantStrikes, FeatureRestoringTouch, FeatureAuraOfCourage} {
		if _, ok := capability(after, id); ok {
			t.Errorf("%s came from the Paladin's level 1", id)
		}
	}
	if c, ok := capability(after, "prepared-spells-paladin"); !ok || !strings.Contains(c.Label, "prepares 2 spells of levels 1 to 1") {
		t.Fatalf("prepared=%+v", c)
	}
	if c, _ := capability(after, "multiclass-proficiencies-paladin"); strings.Contains(c.Label, "heavy-armor") || strings.Contains(c.Label, "simple-weapons") || !strings.Contains(c.Label, "martial-weapons, light-armor, medium-armor, shields") {
		t.Fatalf("proficiencies=%q", c.Label)
	}
	if !slices.Equal(slotsOf(after), []int{2}) {
		t.Fatalf("slots=%v", slotsOf(after))
	}
	// Saving throws come from the first class only.
	if after.Saves["charisma"].Value != after.Abilities["charisma"].Modifier.Value {
		t.Fatalf("Charisma save=%+v", after.Saves["charisma"])
	}
	// Paladin 5 beside Fighter 5: Extra Attack counts once, the slots are the
	// single-caster Paladin 5 table and the Paladin prepares from its own level.
	both := multiclassBuild("cleric", ClassLevel{"fighter", 5}, ClassLevel{"paladin", 5})
	sheet, err = projectMulticlass(both, 10, 10+2+4*8+5*8, clericLevelXP[10])
	if err != nil {
		t.Fatal(err)
	}
	extra := 0
	for _, c := range sheet.Capabilities {
		if c.ID == FeatureExtraAttack {
			extra++
			if !strings.Contains(c.Label, "Paladin's does not stack") {
				t.Errorf("label=%q", c.Label)
			}
		}
	}
	if extra != 1 || !slices.Equal(slotsOf(sheet), []int{4, 2}) {
		t.Fatalf("Extra Attack %d times, slots %v", extra, slotsOf(sheet))
	}
	if c, ok := capability(sheet, "prepared-spells-paladin"); !ok || !strings.Contains(c.Label, "prepares 6 spells of levels 1 to 2") {
		t.Fatalf("prepared=%+v", c)
	}
	// Paladin 3 with Cleric 3 combines half and full levels: 2 + 3 = caster level 5.
	slots, err := MulticlassSpellSlots([]ClassLevel{{"paladin", 3}, {"cleric", 3}})
	if err != nil || !slices.Equal(slots[:], []int{4, 3, 2, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("slots=%v err=%v", slots, err)
	}
}

func labels(sheet *CharacterSheet) string {
	var out []string
	for _, c := range sheet.Capabilities {
		out = append(out, c.Label)
	}
	return strings.Join(out, "|")
}

func TestMulticlassEntryRejections(t *testing.T) {
	low := func(ability string, score int) func(*Build) {
		return func(b *Build) { b.Abilities[ability] = score }
	}
	for _, tc := range []struct {
		name    string
		enter   string
		first   ClassLevel
		change  func(*Build)
		project bool // the fixture itself still projects
	}{
		{"barbarian STR 12", "barbarian", ClassLevel{"fighter", 4}, func(b *Build) { b.Abilities["strength"], b.Abilities["dexterity"] = 12, 13 }, true},
		{"current barbarian STR 12", "monk", ClassLevel{"barbarian", 4}, func(b *Build) { b.Abilities["strength"], b.Multiclass.UnarmoredDefense = 12, "monk" }, true},
		{"monk DEX 12", "monk", ClassLevel{"fighter", 4}, low("dexterity", 12), true},
		{"monk WIS 12", "monk", ClassLevel{"fighter", 4}, low("wisdom", 12), true},
		{"cleric WIS 12", "cleric", ClassLevel{"fighter", 4}, low("wisdom", 12), true},
		{"druid WIS 12", "druid", ClassLevel{"fighter", 4}, low("wisdom", 12), true},
		{"current druid WIS 12", "fighter", ClassLevel{"druid", 2}, low("wisdom", 12), true},
		{"bard CHA 12", "bard", ClassLevel{"fighter", 4}, low("charisma", 12), true},
		{"sorcerer CHA 12", "sorcerer", ClassLevel{"fighter", 4}, low("charisma", 12), true},
		{"wizard INT 12", "wizard", ClassLevel{"fighter", 4}, low("intelligence", 12), true},
		{"current wizard INT 12", "fighter", ClassLevel{"wizard", 4}, low("intelligence", 12), true},
		{"warlock CHA 12", "warlock", ClassLevel{"fighter", 4}, low("charisma", 12), true},
		{"current warlock CHA 12", "fighter", ClassLevel{"warlock", 4}, low("charisma", 12), true},
		{"warlock entry with a skill", "warlock", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "arcana" }, false},
		{"paladin STR 12", "paladin", ClassLevel{"fighter", 4}, low("strength", 12), true},
		{"paladin CHA 12", "paladin", ClassLevel{"fighter", 4}, low("charisma", 12), true},
		{"paladin STR 12 and CHA 12", "paladin", ClassLevel{"fighter", 4}, func(b *Build) { b.Abilities["strength"], b.Abilities["charisma"] = 12, 12 }, true},
		{"current paladin STR 12", "fighter", ClassLevel{"paladin", 4}, low("strength", 12), true},
		{"current paladin CHA 12", "fighter", ClassLevel{"paladin", 4}, low("charisma", 12), true},
		{"raised class with a skill", "rogue", ClassLevel{"rogue", 4}, nil, false},
		{"paladin entry with a skill", "paladin", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "persuasion" }, false},
		{"paladin entry with an instrument", "paladin", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Instrument = "lute" }, false},
		{"raised class with an instrument", "fighter", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Instrument = "lute" }, false},
		{"bard skill already held", "bard", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "athletics" }, false},
		{"bard without instrument", "bard", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Instrument = "" }, false},
		{"ranger skill already held", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "athletics" }, false},
		{"ranger skill off the list", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "arcana" }, false},
		{"ranger without a skill", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "" }, false},
		{"ranger instrument", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Instrument = "lute" }, false},
		{"druid without an order", "druid", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.PrimalOrder = "" }, false},
		{"druid Warden with the extra cantrip", "druid", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.PrimalOrder = PrimalOrderWarden }, false},
		{"druid spell short", "druid", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.DruidSpells = b.Multiclass.Enter.DruidSpells[1:] }, false},
		{"druid Speak with Animals as a choice", "druid", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.DruidSpells[6] = "speak-with-animals" }, false},
		{"druid spell off the list", "druid", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.DruidSpells[6] = "magic-missile" }, false},
		{"ranger one mastery", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Masteries = []string{"Longsword"} }, false},
		{"ranger repeated mastery", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Masteries = []string{"Longsword", "Longsword"} }, false},
		{"ranger one spell", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.RangerSpells = []string{"goodberry"} }, false},
		{"ranger spell off the list", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.RangerSpells = []string{"goodberry", "magic-missile"} }, false},
		{"ranger Hunter's Mark as a choice", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.RangerSpells = []string{"goodberry", "hunters-mark"} }, false},
		{"ranger level 2 spell", "ranger", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.RangerSpells = []string{"goodberry", "pass-without-trace"} }, false},
		{"ranger DEX 12", "ranger", ClassLevel{"fighter", 4}, low("dexterity", 12), true},
		{"ranger WIS 12", "ranger", ClassLevel{"fighter", 4}, low("wisdom", 12), true},
		{"rogue skill already held", "rogue", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "athletics" }, false},
		{"rogue skill off the list", "rogue", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "survival" }, false},
		{"rogue without a skill", "rogue", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "" }, false},
		{"rogue instrument", "rogue", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Instrument = "lute" }, false},
		{"rogue DEX 12", "rogue", ClassLevel{"fighter", 4}, func(b *Build) { b.Abilities["strength"], b.Abilities["dexterity"] = 14, 12 }, true},
		{"current rogue DEX 12", "fighter", ClassLevel{"rogue", 4}, func(b *Build) { b.Abilities["dexterity"] = 12 }, true},
		{"fighter STR 12 DEX 12 entering rogue", "rogue", ClassLevel{"fighter", 4}, func(b *Build) { b.Abilities["strength"], b.Abilities["dexterity"] = 12, 12 }, true},
		{"non-bard skill", "monk", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Enter.Skill = "stealth" }, false},
		{"not entitled", "monk", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Entitled = false }, false},
		{"wrong profile", "monk", ClassLevel{"fighter", 4}, func(b *Build) { b.Multiclass.Profile = "class-features-isolated-v1" }, false},
		{"first class mismatch", "monk", ClassLevel{"fighter", 4}, func(b *Build) { b.Class = "cleric" }, false},
		{"other fixture field", "monk", ClassLevel{"fighter", 4}, func(b *Build) { b.Features = &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true} }, false},
		{"forged saved entry", "monk", ClassLevel{"fighter", 4}, func(b *Build) {
			b.Advancement = &Advancement{Choice: "fixed", Die: 5, HPGain: 7, Level: 4, Entered: "monk"}
		}, false},
		{"forged entered class", "monk", ClassLevel{"fighter", 4}, func(b *Build) {
			b.Advancement = &Advancement{Choice: "fixed", Die: 5, HPGain: 7, Level: 4, Entered: "cleric"}
		}, false},
		{"spent Hit Dice", "monk", ClassLevel{"fighter", 4}, func(b *Build) { b.HitDice = 3 }, false},
		{"armor", "monk", ClassLevel{"fighter", 4}, func(b *Build) { b.Armor = "chain-mail" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := multiclassBuild(tc.enter, tc.first)
			if tc.change != nil {
				tc.change(&b)
			}
			hp := map[string]int{"fighter": 36, "barbarian": 41, "druid": 26, "paladin": 36, "wizard": 26, "rogue": 31, "warlock": 31}[tc.first.Class]
			if tc.first.Class == "druid" {
				hp = 8 + 2 + 7
				b.HitDice = 2
				if tc.first.Level != 2 {
					t.Fatal("bad case")
				}
			}
			level := tc.first.Level
			sheet, err := projectMulticlass(b, level, hp, clericLevelXP[level+1])
			if tc.project != (err == nil) {
				t.Fatalf("project err=%v", err)
			}
			if err != nil {
				return
			}
			before, _ := json.Marshal(b)
			if _, ok := SupportedTransition(&b, sheet, level); ok {
				t.Fatal("ineligible entry offered")
			}
			if MulticlassEntryReason(&b, sheet, level) == "" {
				t.Fatal("no unavailable reason")
			}
			if _, err := Advance(&b, sheet, level, "fixed", nil); err == nil {
				t.Fatal("ineligible entry advanced")
			}
			if after, _ := json.Marshal(b); string(after) != string(before) {
				t.Fatal("rejected entry mutated the build")
			}
		})
	}
}

// Forged class levels fail closed.
func TestMulticlassRejectsForgedLevels(t *testing.T) {
	for name, classes := range map[string][]ClassLevel{
		"sum":      {{"fighter", 4}, {"monk", 2}},
		"repeated": {{"fighter", 2}, {"fighter", 3}},
		"zero":     {{"fighter", 5}, {"monk", 0}},
		"unknown":  {{"fighter", 4}, {"artificer", 1}},
	} {
		t.Run(name, func(t *testing.T) {
			b := multiclassBuild("cleric", classes...)
			if _, err := projectMulticlass(b, 5, 43, 6500); err == nil {
				t.Fatal("forged levels projected")
			}
		})
	}
	// Existing levels in two classes need both prerequisites.
	b := multiclassBuild("cleric", ClassLevel{"fighter", 4}, ClassLevel{"monk", 1})
	b.Abilities["wisdom"] = 12
	if _, err := projectMulticlass(b, 5, 43, 6500); err == nil {
		t.Fatal("ineligible existing class projected")
	}
}

// #1219: the multiclass slot table and per-class preparation.
func TestMulticlassSpellSlotsAndPreparation(t *testing.T) {
	for _, tc := range []struct {
		levels []ClassLevel
		slots  []int
	}{
		{[]ClassLevel{{"ranger", 4}, {"sorcerer", 3}}, []int{4, 3, 2}},
		// Paladin 1 rounds up to 1, so the caster level is 2, not 1.
		{[]ClassLevel{{"paladin", 1}, {"sorcerer", 1}}, []int{3}},
		// Only one class has Spellcasting: its own table.
		{[]ClassLevel{{"fighter", 4}, {"sorcerer", 1}}, []int{2}},
		{[]ClassLevel{{"ranger", 4}}, []int{3}},
		// A Warlock's levels add nothing to the table.
		{[]ClassLevel{{"warlock", 5}, {"sorcerer", 1}}, []int{2}},
		{[]ClassLevel{{"cleric", 3}, {"druid", 1}}, []int{4, 3}},
		{[]ClassLevel{{"fighter", 4}, {"monk", 1}}, nil},
	} {
		slots, err := MulticlassSpellSlots(tc.levels)
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, n := range slots {
			if n > 0 {
				got = append(got, n)
			}
		}
		if !slices.Equal(got, tc.slots) {
			t.Fatalf("%+v slots=%v", tc.levels, got)
		}
	}
	if _, err := MulticlassSpellSlots([]ClassLevel{{"artificer", 1}, {"sorcerer", 1}}); err == nil {
		t.Fatal("unknown class combined")
	}
	for _, tc := range []struct {
		class            string
		level, n, levelN int
	}{{"bard", 1, 4, 1}, {"bard", 9, 14, 5}, {"sorcerer", 3, 6, 2}, {"ranger", 4, 5, 1}, {"sorcerer", 1, 2, 1}} {
		n, highest, err := MulticlassPreparation(tc.class, tc.level)
		if err != nil || n != tc.n || highest != tc.levelN {
			t.Fatalf("%s %d: %d %d %v", tc.class, tc.level, n, highest, err)
		}
	}
	// Combined slots of level 3 never let the Sorcerer 3 prepare level 3 spells.
	if _, highest, _ := MulticlassPreparation("sorcerer", 3); highest >= 3 {
		t.Fatal("prepared from combined slots")
	}
	if _, _, err := MulticlassPreparation("warlock", 5); err == nil {
		t.Fatal("Warlock prepared through the multiclass table")
	}
	// The Sorcerer prerequisite applies only when multiclassing: a first-class
	// Sorcerer with Charisma 10 has no prerequisite.
	if err := MulticlassEligible(map[string]int{"charisma": 10}, "sorcerer"); err == nil {
		t.Fatal("Charisma 10 met the multiclass prerequisite")
	}
	b := multiclassBuild("monk", ClassLevel{"sorcerer", 3})
	b.Abilities["charisma"] = 10
	if _, err := projectMulticlass(b, 3, 6+2+2*6, clericLevelXP[3]); err != nil {
		t.Fatalf("single-class Sorcerer needed Charisma 13: %v", err)
	}
	b = multiclassBuild("sorcerer", ClassLevel{"fighter", 4})
	sheet, err := projectMulticlass(b, 4, 36, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&b, sheet, 4, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	after, err := projectMulticlass(b, 5, 42, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := capability(after, "prepared-spells-sorcerer"); !ok || !strings.Contains(c.Label, "prepares 2 spells of levels 1 to 1") {
		t.Fatalf("preparation=%+v", c)
	}
}

// The primary abilities and later-class proficiencies come from #320's
// catalogue.
func TestMulticlassCatalogueContract(t *testing.T) {
	for class, want := range map[string][]string{"monk": {}, "sorcerer": {}, "druid": {"light-armor", "shields"}, "cleric": {"light-armor", "medium-armor", "shields"}, "barbarian": {"martial-weapons", "shields"}, "bard": {"any-skill", "musical-instrument", "light-armor"}} {
		got, err := MulticlassProficiencies(class)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%s=%v %v", class, got, err)
		}
	}
	if err := MulticlassEligible(map[string]int{"strength": 12, "dexterity": 13}, "fighter"); err != nil {
		t.Fatal(err)
	}
	if err := MulticlassEligible(map[string]int{"dexterity": 13, "wisdom": 12}, "monk"); err == nil {
		t.Fatal("Monk needs both Dexterity and Wisdom")
	}
}

// The Wizard enters as levels, slots and its own Prepared Spells count; its
// spellbook and casting are not part of the multiclass fixture. A Wizard with
// two classes takes the Multiclass Spellcaster slots and prepares from its own
// class level (PDF pp. 25-26, 77-78).
func TestMulticlassWizardLevels(t *testing.T) {
	for _, tc := range []struct {
		name       string
		classes    []ClassLevel
		hp, level  int
		slots      []int
		prepared   int
		highestLvl int
	}{
		{"wizard 1 of 5", []ClassLevel{{"fighter", 4}, {"wizard", 1}}, 36 + 6, 5, []int{2}, 4, 1},
		{"wizard 2 of 6", []ClassLevel{{"fighter", 4}, {"wizard", 2}}, 36 + 2*6, 6, []int{3}, 5, 1},
		{"cleric 3 wizard 2", []ClassLevel{{"cleric", 3}, {"wizard", 2}}, 24 + 2*6, 5, []int{4, 3, 2}, 5, 1},
		{"wizard 5 of 5", []ClassLevel{{"wizard", 5}}, 6 + 2 + 4*6, 5, []int{4, 3, 2}, 9, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := multiclassBuild("monk", tc.classes...)
			if len(tc.classes) == 1 {
				b = multiclassBuild("fighter", tc.classes...)
			}
			sheet, err := projectMulticlass(b, tc.level, tc.hp, clericLevelXP[tc.level])
			if err != nil {
				t.Fatal(err)
			}
			if sheet.Proficiency.Value != ProficiencyBonus(tc.level) || sheet.Progression.LevelXP != clericLevelXP[tc.level] || !slices.Equal(slotsOf(sheet), tc.slots) {
				t.Fatalf("PB %d XP %d slots %v", sheet.Proficiency.Value, sheet.Progression.LevelXP, slotsOf(sheet))
			}
			wizard := tc.classes[len(tc.classes)-1].Level
			count, highest, err := MulticlassPreparation("wizard", wizard)
			if err != nil || count != WizardPreparedCount(wizard) || count != tc.prepared || highest != tc.highestLvl {
				t.Fatalf("preparation %d, %d, %v", count, highest, err)
			}
			c, ok := capability(sheet, "prepared-spells-wizard")
			if !ok || !strings.Contains(c.Label, "Wizard prepares "+itoa(count)+" spells") || c.Playable {
				t.Fatalf("prepared capability %+v", c)
			}
			if c, ok := capability(sheet, "multiclass-proficiencies-wizard"); len(tc.classes) == 2 && (!ok || !strings.Contains(c.Label, ": none;")) {
				t.Fatalf("later Wizard proficiencies %+v", c)
			}
		})
	}
	// A later Wizard needs Intelligence 13, and so does a first Wizard that adds
	// a class; the Wizard's own saves come from the first class only.
	low := multiclassBuild("monk", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 1})
	low.Abilities["intelligence"] = 12
	if _, err := projectMulticlass(low, 5, 42, clericLevelXP[5]); err == nil || !strings.Contains(err.Error(), "Wizard needs Intelligence 13") {
		t.Fatalf("low Intelligence: %v", err)
	}
}
