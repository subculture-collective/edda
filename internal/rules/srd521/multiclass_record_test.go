package srd521

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// starting is a class's own level 1 record, as creation confirms it.
func starting(t *testing.T, class, species string) *Build {
	t.Helper()
	catalogue := CreationOptions()
	c, ok := catalogue.Class(class)
	if !ok {
		t.Fatalf("no class %q", class)
	}
	background := catalogue.Backgrounds[0]
	build, err := SupportedBuildForChoices(c.Name, background.Name, firstSpeciesChoices(species, "", c, background.ID))
	if err != nil {
		t.Fatal(err)
	}
	return readBuild(confirmed(t, build))
}

// later1 is a class's level 1 record as a later class has it.
func later1(t *testing.T, class string) *Build {
	b := starting(t, class, "human")
	if class == "bard" {
		b.Features.BardInstruments = b.Features.BardInstruments[:1]
	}
	return b
}

func fixedLevel(class string) Advancement {
	return Advancement{Choice: "fixed", Die: classTraitTable[class].hitDie/2 + 1}
}

// projected is the sheet of a record at full Hit Points.
func projected(t *testing.T, b *Build, level int) *CharacterSheet {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	maximum, err := featHitPoints(b, level, b.Abilities["constitution"])
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(raw, level, maximum, maximum, clericLevelXP[level])
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func TestEveryFieldOfTheClassRecordHasAnOwner(t *testing.T) {
	seen := map[string]bool{}
	featureFields(&FeatureFixture{}, func(name, owner string, _ reflect.Value) {
		seen[name] = true
		if owner == "" {
			t.Errorf("%s has no owner: which class does it belong to?", name)
		}
	})
	for name := range featureOwners {
		if !seen[name] {
			t.Errorf("the class record has no field %s", name)
		}
	}
}

func TestEveryPairOfClasses(t *testing.T) {
	classes := CreationOptions().Classes
	for _, first := range classes {
		for _, later := range classes {
			if first.ID == later.ID {
				continue
			}
			t.Run(first.ID+"/"+later.ID, func(t *testing.T) {
				one, two := starting(t, first.ID, "human"), later1(t, later.ID)
				b, err := one.Join(two, 1, fixedLevel(later.ID), ClassShare{})
				if err != nil {
					t.Fatal(err)
				}
				sheet := projected(t, b, 2)
				if want := fmt.Sprintf("%s-1-%s-1%s", first.ID, later.ID, featureScopeSuffix); sheet.Scope != want {
					t.Errorf("scope %s, want %s", sheet.Scope, want)
				}
				if CharacterLevel(sheet) != 2 || fixtureClassLevel(sheet, first.ID) != 1 || fixtureClassLevel(sheet, later.ID) != 1 {
					t.Errorf("levels: %d, %d and %d", CharacterLevel(sheet), fixtureClassLevel(sheet, first.ID), fixtureClassLevel(sheet, later.ID))
				}
				// The later class gives no saving throw proficiency.
				for _, name := range abilityNames {
					want := sheet.Abilities[name].Modifier.Value
					if slices.Contains(classTraitTable[first.ID].saves, name) {
						want += 2
					}
					if sheet.Saves[name].Value != want {
						t.Errorf("%s save %+d, want %+d", name, sheet.Saves[name].Value, want)
					}
				}
				// Each class's own features are there.
				for _, l := range b.Levels(2) {
					part, level := b.Part(l.Class, 2)
					if level != 1 || part.Class != l.Class {
						t.Fatalf("part %s %d", part.Class, level)
					}
					// A class keeps its own rule for its Spellcasting Focus.
					if own := starting(t, l.Class, "human"); castProfiles[l.Class] != "" && part.Casting.Focus != own.Casting.Focus {
						t.Errorf("%s's focus is %v", l.Class, part.Casting.Focus)
					}
				}
				alone := map[string]*CharacterSheet{first.ID: soloSheet(t, one), later.ID: soloSheet(t, starting(t, later.ID, "human"))}
				for class, solo := range alone {
					for _, c := range solo.Capabilities {
						if class == later.ID && strings.HasPrefix(c.ID, "feat-") {
							continue
						}
						i := slices.IndexFunc(sheet.Capabilities, func(h Capability) bool { return h.ID == c.ID })
						// Only the first class trains its character with Simple weapons.
						if class == later.ID && c.ID == class+"-first-class-training" {
							if i >= 0 && strings.Contains(sheet.Capabilities[i].Label, "Simple") {
								t.Errorf("a later %s has the first class's training", class)
							}
							continue
						}
						if i < 0 {
							t.Errorf("%s's %s is missing", class, c.ID)
						}
					}
				}
				// Taking a class out and putting it back changes nothing.
				before, _ := json.Marshal(b)
				for _, l := range b.Levels(2) {
					part, _ := b.Part(l.Class, 2)
					if err := b.Merge(part); err != nil {
						t.Fatal(err)
					}
				}
				after, _ := json.Marshal(b)
				if string(before) != string(after) {
					t.Errorf("the record changed:\n%s\n%s", before, after)
				}
			})
		}
	}
}

func soloSheet(t *testing.T, b *Build) *CharacterSheet {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	hp := classTraitTable[b.Class].hitDie + abilityModifier(b.Abilities["constitution"])
	sheet, err := Project(raw, 1, hp, hp, 0)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

// nextEntry chooses the first options of a class's next level, and no
// replacements.
func nextEntry(t *testing.T, sheet *CharacterSheet, class string, level int) string {
	t.Helper()
	parts := []string{"fixed"}
	if class == "fighter" {
		parts = append(parts, "keep")
		switch {
		case level == 3:
			parts = append(parts, "champion")
		case level == 7:
			for _, id := range []string{"archery", "defense", "great-weapon-fighting", "two-weapon-fighting"} {
				if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "feat-"+id }) {
					return strings.Join(append(parts, id), "+")
				}
			}
		case len(sheet.FighterMasteryOptions) > 0:
			parts = append(parts, strings.ReplaceAll(sheet.FighterMasteryOptions[0], " ", "_"))
		}
		return strings.Join(parts, "+")
	}
	taken, book := map[string]bool{}, map[string]bool{}
	for _, g := range sheet.LevelChoices() {
		if len(g.Replace) > 0 {
			continue
		}
		fromBook := g.Verb == "prepare-wizard-spell" || g.Verb == "signature-spell" || strings.HasPrefix(g.Verb, "mastery-level-")
		picks := []string{}
		for _, id := range g.Options {
			base, needs, _ := strings.Cut(id, ":")
			held := book[id] || sheet.Spellbook != nil && slices.Contains(sheet.Spellbook.Book, id)
			if len(picks) == g.Count || taken[id] && !fromBook || base == "lifedrinker" && taken[base] || fromBook && (!held || taken["book "+id]) ||
				strings.HasPrefix(id, "lessons") || strings.HasPrefix(needs, "pact-") {
				continue
			}
			picks = append(picks, id)
			if fromBook {
				taken["book "+id] = true
			} else {
				taken[id], taken[base] = true, true
			}
			if strings.HasPrefix(g.Verb, "learn-") {
				book[id] = true
			}
		}
		if len(picks) < g.Count {
			t.Fatalf("%s level %d %s: %d of %d options left of %v", class, level, g.Verb, len(picks), g.Count, g.Options)
		}
		if g.Verb == "prepare-wizard-spell" || g.Verb == "signature-spell" || slices.Contains([]string{"cantrip", "spell", "invocation", "arcanum"}, g.Verb) || strings.HasPrefix(g.Verb, "learn-") && g.Verb != "learn-metamagic" {
			for _, id := range picks {
				parts = append(parts, g.Verb+"/"+id)
			}
			continue
		}
		parts = append(parts, strings.Join(append([]string{g.Verb}, picks...), "/"))
	}
	return strings.Join(parts, "+")
}

// settled makes the first choice of each kind the classes offer between levels.
func settled(t *testing.T, b *Build, level int) *Build {
	t.Helper()
	for range 40 {
		sheet := projected(t, b, level)
		entry, kind := "", ""
		if i := slices.IndexFunc(sheet.CreationChoices, func(c CreationChoice) bool {
			return c.Kind != LongRest && !strings.HasSuffix(c.EntryID, "/skilled") && !strings.HasSuffix(c.EntryID, "/magic-initiate")
		}); i >= 0 {
			kind, entry = sheet.CreationChoices[i].Kind, sheet.CreationChoices[i].EntryID
		} else if part, _ := b.Part("ranger", level); part != nil && len(DeftChoiceOptions(part, sheet.As("ranger"))) > 0 {
			skill := slices.IndexFunc(b.Skills, func(s string) bool { return !slices.Contains(b.Expertise, s) })
			kind, entry = ChooseRangerDeft, "deft-explorer/"+b.Skills[skill]+"/language-elvish/language-giant"
		} else {
			return b
		}
		if kind == SelectFeat {
			_, chosen, err := ResolveFeatSelection(b, sheet, level, entry)
			if err != nil {
				t.Fatalf("level %d %s: %v", level, entry, err)
			}
			next := b.copied()
			if err := SaveClassFeat(next, *chosen); err != nil {
				t.Fatal(err)
			}
			b = readBuild(encoded(t, next))
			continue
		}
		_, next, err := ResolveClassChoice(b, sheet, level, kind, entry)
		if err != nil {
			t.Fatalf("level %d %s %s: %v", level, kind, entry, err)
		}
		b = readBuild(encoded(t, next))
	}
	t.Fatalf("choices stay open: %+v", projected(t, b, level).CreationChoices)
	return nil
}

// raised gives the character its next level in class, by its own first options.
func raised(t *testing.T, b *Build, level int, class string) *CharacterSheet {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"srd521": b})
	maximum, err := b.classesMaxHP(level, abilityModifier(b.Abilities["constitution"]))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(raw, level, maximum.Value, maximum.Value, clericLevelXP[level+1])
	if err != nil {
		t.Fatal(err)
	}
	classLevel := b.LevelIn(class, level)
	r, err := b.RaiseClass(sheet, level, class, nextEntry(t, sheet.As(class), class, classLevel+1), nil)
	if err != nil {
		t.Fatalf("%s %d: %v", class, classLevel+1, err)
	}
	if r.LevelAfter != level+1 || r.ClassLevel != classLevel+1 || r.MaxHPBefore != maximum.Value {
		t.Errorf("receipt %+v", r)
	}
	after := projected(t, readBuild(encoded(t, b)), level+1)
	if after.MaxHP.Value != r.MaxHPAfter || CharacterLevel(after) != level+1 || fixtureClassLevel(after, class) != classLevel+1 {
		t.Errorf("%s %d: %d Hit Points, want %d; levels %d and %d", class, classLevel+1, after.MaxHP.Value, r.MaxHPAfter, CharacterLevel(after), fixtureClassLevel(after, class))
	}
	return after
}

func encoded(t *testing.T, b *Build) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestEveryPairOfClassesGainsLevels(t *testing.T) {
	classes := CreationOptions().Classes
	for _, first := range classes {
		for _, later := range classes {
			if first.ID == later.ID {
				continue
			}
			t.Run(first.ID+"/"+later.ID, func(t *testing.T) {
				t.Parallel()
				b, err := starting(t, first.ID, "human").Join(later1(t, later.ID), 1, fixedLevel(later.ID), ClassShare{})
				if err != nil {
					t.Fatal(err)
				}
				for level := 2; level < 20 && !t.Failed(); level++ {
					b = settled(t, b, level)
					raised(t, b, level, []string{first.ID, later.ID}[level%2])
				}
			})
		}
	}
}

// firstOption takes the first options a class's level offers.
func firstOption(t *testing.T, o ClassOption) string {
	t.Helper()
	entry := o.Class + ":fixed"
	book, picked := []string{}, map[string]bool{}
	for _, g := range o.Choices {
		if len(g.Replace) > 0 {
			continue
		}
		if g.Needs != "" && !strings.Contains(entry, "+"+g.Needs) {
			continue
		}
		options := g.Options
		if g.Verb == "prepared" && len(book) > 0 {
			options = book
		}
		ids := []string{}
		for _, id := range options {
			if len(ids) < g.Count && (g.Verb != "extra-cantrip" || !picked[id]) {
				ids, picked[id] = append(ids, id), true
			}
		}
		if g.Verb == "spellbook" {
			book = ids
		}
		entry += "+" + strings.Join(append([]string{g.Verb}, ids...), "/")
	}
	return entry
}

func TestEnteringEveryClass(t *testing.T) {
	for _, class := range CreationOptions().Classes {
		t.Run(class.ID, func(t *testing.T) {
			b := starting(t, class.ID, "human")
			for _, name := range abilityNames {
				b.Abilities[name] = max(b.Abilities[name], 13)
			}
			raw := encoded(t, b)
			hp := classTraitTable[class.ID].hitDie + 1
			if con := abilityModifier(b.Abilities["constitution"]); con != 1 {
				hp += con - 1
			}
			sheet, err := Project(raw, 1, hp, hp, 300)
			if err != nil {
				t.Fatal(err)
			}
			options := ClassOptions(b, sheet, 1)
			if len(options) != 12 || options[0].Class != class.ID || options[0].Level != 2 {
				t.Fatalf("options %+v", options)
			}
			for _, o := range options {
				if o.Reason != "" {
					t.Errorf("%s: %s", o.Class, o.Reason)
					continue
				}
				entry := nextEntry(t, sheet, class.ID, 2)
				if o.Class != class.ID {
					entry = firstOption(t, o)
				} else if class.ID == "fighter" {
					entry = "fighter:fixed"
				} else {
					entry = class.ID + ":" + entry
				}
				r, next, err := GainClassLevel(b, sheet, 1, entry, nil)
				if err != nil {
					t.Errorf("%s: %v", entry, err)
					continue
				}
				after := projected(t, readBuild(encoded(t, next)), 2)
				if after.MaxHP.Value != r.MaxHPAfter || r.LevelAfter != 2 || r.ClassLevel != o.Level || fixtureClassLevel(after, o.Class) != o.Level {
					t.Errorf("%s: %+v", entry, r)
				}
			}
		})
	}
}

// classed takes a level in each named class after the first, by its first
// options, and then raises them in turn to the wanted levels.
func classed(t *testing.T, want ...ClassLevel) (*Build, *CharacterSheet) {
	t.Helper()
	b := starting(t, want[0].Class, "human")
	for _, name := range abilityNames {
		b.Abilities[name] = max(b.Abilities[name], 13)
	}
	b = readBuild(encoded(t, b))
	level := 1
	for _, l := range want {
		for b.LevelIn(l.Class, level) < l.Level {
			b = settled(t, b, level)
			sheet := earned(t, b, level)
			options := ClassOptions(b, sheet, level)
			o := options[slices.IndexFunc(options, func(o ClassOption) bool { return o.Class == l.Class })]
			entry := ""
			switch {
			case o.Level == 1 || l.Class == "fighter":
				entry = firstOption(t, o)
			default:
				entry = l.Class + ":" + nextEntry(t, sheet.As(l.Class), l.Class, o.Level)
			}
			_, next, err := GainClassLevel(b, sheet, level, entry, nil)
			if err != nil {
				t.Fatalf("%s: %v", entry, err)
			}
			b, level = readBuild(encoded(t, next)), level+1
		}
	}
	b = settled(t, b, level)
	return b, projected(t, b, level)
}

// earned is the sheet once the next level's experience is there.
func earned(t *testing.T, b *Build, level int) *CharacterSheet {
	t.Helper()
	maximum, err := featHitPoints(b, level, b.Abilities["constitution"])
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(encoded(t, b), level, maximum, maximum, clericLevelXP[level+1])
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func uses(sheet *CharacterSheet, id string) [2]int {
	i := slices.IndexFunc(sheet.Resources, func(r Resource) bool { return r.ID == id })
	if i < 0 {
		return [2]int{}
	}
	return [2]int{sheet.Resources[i].Current, sheet.Resources[i].Maximum}
}

// prepared counts the leveled spells the character chose for a class.
func chosenSpells(b *Build, class string) (count, highest int) {
	for _, id := range b.share(class).Spells {
		if s, ok := CohortSpellByID(id); ok && s.Level > 0 {
			count, highest = count+1, max(highest, s.Level)
		}
	}
	return count, highest
}

// SRD 5.2.1 PDF p. 26: a Ranger 4/Sorcerer 3 has the slots of a level 5 caster
// and prepares each class's spells as if it had only that class.
func TestRangerSorcererSharesSlots(t *testing.T) {
	b, sheet := classed(t, ClassLevel{"ranger", 4}, ClassLevel{"sorcerer", 3})
	for id, want := range map[string]int{"spell-slot-1": 4, "spell-slot-2": 3, "spell-slot-3": 2, "spell-slot-4": 0} {
		if got := uses(sheet, id); got != [2]int{want, want} {
			t.Errorf("%s: %v, want %d", id, got, want)
		}
	}
	if n, highest := chosenSpells(b, "ranger"); n != 5 || highest != 1 {
		t.Errorf("Ranger: %d spells up to level %d", n, highest)
	}
	if n, highest := chosenSpells(b, "sorcerer"); n != 6 || highest > 2 {
		t.Errorf("Sorcerer: %d spells up to level %d", n, highest)
	}
	if sheet.Proficiency.Value != 3 || sheet.Scope != "ranger-4-sorcerer-3"+featureScopeSuffix {
		t.Errorf("%s with Proficiency Bonus %d", sheet.Scope, sheet.Proficiency.Value)
	}
	if got := [2][2]int{uses(sheet, "hit-dice"), uses(sheet, "hit-dice-d6")}; got != [2][2]int{{4, 4}, {3, 3}} {
		t.Errorf("Hit Dice %v", got)
	}
}

func TestHalfCastersRoundUp(t *testing.T) {
	_, sheet := classed(t, ClassLevel{"paladin", 1}, ClassLevel{"sorcerer", 1})
	if got := uses(sheet, "spell-slot-1"); got != [2]int{3, 3} {
		t.Errorf("Paladin 1/Sorcerer 1: %v level 1 slots", got)
	}
	// One spellcasting class keeps its own table.
	_, sheet = classed(t, ClassLevel{"fighter", 4}, ClassLevel{"sorcerer", 1})
	if got := uses(sheet, "spell-slot-1"); got != [2]int{2, 2} || sheet.Proficiency.Value != 3 || sheet.Progression.LevelXP != 6500 {
		t.Errorf("Fighter 4/Sorcerer 1: %v level 1 slots, Proficiency Bonus %d, %d XP", got, sheet.Proficiency.Value, sheet.Progression.LevelXP)
	}
}

// Pact Magic keeps its own slots, and each class's spells can use the other's.
func TestPactSlotsStaySeparate(t *testing.T) {
	_, sheet := classed(t, ClassLevel{"wizard", 1}, ClassLevel{"warlock", 1})
	if slots, pact := uses(sheet, "spell-slot-1"), uses(sheet, "pact-slot-1"); slots != [2]int{2, 2} || pact != [2]int{1, 1} {
		t.Errorf("%v spell slots and %v Pact Magic slots", slots, pact)
	}
	for _, c := range sheet.Classes {
		if want := map[string]string{"wizard": "intelligence", "warlock": "charisma"}[c.Class]; c.Ability != want {
			t.Errorf("%s casts with %s", c.Label, c.Ability)
		}
	}
	// A Wizard 1/Warlock 3 has level 2 Pact Magic slots, which a level 1 Wizard
	// spell can use.
	_, sheet = classed(t, ClassLevel{"wizard", 1}, ClassLevel{"warlock", 3})
	for _, spell := range sheet.Spellcasting.Spells {
		if spell.Class == "wizard" && spell.Prepared && len(spell.SlotLevels) > 0 && !slices.Equal(spell.SlotLevels, []int{1, 2}) {
			t.Errorf("%s uses slots of levels %v", spell.ID, spell.SlotLevels)
		}
	}
}

func TestEnteringAClassIsRefused(t *testing.T) {
	b := starting(t, "fighter", "human")
	b.Abilities["charisma"] = 12
	sheet := earned(t, b, 1)
	entry := func(class string) string {
		for _, o := range ClassOptions(b, sheet, 1) {
			if o.Class == class {
				return firstOption(t, o)
			}
		}
		return ""
	}
	refused := func(why, entry, want string) {
		t.Helper()
		if _, _, err := GainClassLevel(b, sheet, 1, entry, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", why, err, want)
		}
	}
	refused("low score of the new class", "sorcerer:fixed", "Sorcerer needs Charisma 13")
	refused("unknown class", "artificer:fixed", "twelve classes")
	refused("no Hit Points choice", "rogue:average", "fixed or rolled")
	for _, name := range abilityNames {
		b.Abilities[name] = 13
	}
	refused("missing choices", "wizard:fixed", "choose 3 for")
	refused("a choice the class doesn’t ask for", entry("monk")+"+order/protector", "no such choice")
	refused("a spell outside the book", strings.Replace(entry("wizard"), "+prepared/"+strings.Split(strings.SplitAfter(entry("wizard"), "+spellbook/")[1], "/")[0], "+prepared/xanathar", 1), "can’t be chosen")
	b.Abilities["strength"], b.Abilities["dexterity"] = 12, 12
	refused("low score of the class the character has", "wizard:fixed", "Fighter needs Strength or Dexterity 13")
	b = starting(t, "fighter", "human")
	if _, _, err := GainClassLevel(b, projected(t, b, 1), 1, "fighter:fixed", nil); err == nil || !strings.Contains(err.Error(), "needs 300 XP") {
		t.Errorf("without experience: %v", err)
	}
}

// A Fighting Style feat can be taken once, whichever class gives it.
func TestFightingStylesDontRepeat(t *testing.T) {
	b, _ := classed(t, ClassLevel{"fighter", 1}, ClassLevel{"paladin", 1})
	style := b.Features.FighterChoices.Style
	sheet := earned(t, b, 2)
	_, next, err := GainClassLevel(b, sheet, 2, "paladin:fixed", nil)
	if err != nil {
		t.Fatal(err)
	}
	sheet = projected(t, next, 3)
	if slices.ContainsFunc(sheet.CreationChoices, func(c CreationChoice) bool { return c.EntryID == "paladin-style/"+style }) {
		t.Errorf("%s is offered twice", style)
	}
	if _, _, err := ResolveClassChoice(next, sheet, 3, ChoosePaladinStyle, "paladin-style/"+style); err == nil || !strings.Contains(err.Error(), "only once") {
		t.Errorf("%s twice: %v", style, err)
	}
}
