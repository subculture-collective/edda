package srd521

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// chooseFeat saves entry on b as the preview and confirmation do.
func chooseFeat(t *testing.T, b *Build, level int, entry string) {
	t.Helper()
	selectFeat(t, b, level, entry)
}

func refuseFeat(t *testing.T, b *Build, level int, entry, want string) {
	t.Helper()
	_, _, err := ResolveFeatSelection(b, mustFeatSheet(t, b, level), level, entry)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: error %v, want %q", entry, err, want)
	}
}

// skillTotal is the check modifier of skill.
func skillTotal(sheet *CharacterSheet, skill string) int { return sheet.Skills[skill].Value }

func TestSkilledGrantsThreeProficienciesOnce(t *testing.T) {
	// A level 4 Soldier Human Fighter is proficient in Athletics and
	// Intimidation; Proficiency Bonus is 2.
	b := featBuild(t, "fighter", nil)
	base := mustFeatSheet(t, b, 4)
	// The Soldier's background feat comes first, then Versatile takes Skilled.
	chooseFeat(t, b, 4, "background/savage-attacker")
	chooseFeat(t, b, 4, "versatile/skilled/stealth+perception+thieves-tools")
	sheet := mustFeatSheet(t, b, 4)
	for _, skill := range []string{"stealth", "perception"} {
		diff := skillTotal(sheet, skill) - skillTotal(base, skill)
		if diff != 2 || !hasTerm(sheet.Skills[skill], skilledSource) {
			t.Fatalf("%s: %+v, difference %d", skill, sheet.Skills[skill], diff)
		}
	}
	// Skills it did not name, and ones already held, are untouched.
	for _, skill := range []string{"athletics", "acrobatics", "history"} {
		if skillTotal(sheet, skill) != skillTotal(base, skill) || hasTerm(sheet.Skills[skill], skilledSource) {
			t.Fatalf("%s changed: %+v", skill, sheet.Skills[skill])
		}
	}
	if sheet.PassivePerception.Value.Value != base.PassivePerception.Value.Value+2 {
		t.Fatalf("passive perception %+v", sheet.PassivePerception)
	}
	grant := sheet.FeatGrants[1]
	if grant.Feat != "skilled" || grant.Detail != "proficiency in Stealth, Perception, Thieves Tools" {
		t.Fatalf("grant: %+v", grant)
	}
	// A replay of the saved feats gives the same sheet: nothing stacks.
	again := mustFeatSheet(t, b, 4)
	if !slices.Equal(again.Skills["stealth"].Derivation, sheet.Skills["stealth"].Derivation) {
		t.Fatal("replay stacked")
	}
	// Skilled repeats: a second selection adds three more, none a repeat.
	chooseFeat(t, b, 4, "fighting-style/archery")
	chooseFeat(t, b, 4, "level-4/skilled/acrobatics+history+smiths-tools")
	if got := mustFeatSheet(t, b, 4); skillTotal(got, "acrobatics") != skillTotal(base, "acrobatics")+2 || skillTotal(got, "stealth") != skillTotal(sheet, "stealth") {
		t.Fatalf("repeat: %+v", got.Skills["acrobatics"])
	}
}

func TestSkilledRefusals(t *testing.T) {
	b := featBuild(t, "fighter", nil)
	chooseFeat(t, b, 4, "background/savage-attacker")
	for entry, want := range map[string]string{
		"versatile/skilled/stealth+perception":                   "exactly 3",
		"versatile/skilled/stealth+perception+arcana+history":    "exactly 3",
		"versatile/skilled/stealth+perception+juggling":          "not a skill or tool",
		"versatile/skilled/stealth+stealth+arcana":               "already proficient",
		"versatile/skilled/athletics+arcana+history":             "already proficient in athletics",
		"versatile/skilled/gaming-set+arcana+history":            "already proficient in gaming-set",
		"versatile/skilled/stealth+perception+arcana+":           "exactly 3",
		"versatile/skilled":                                      "needs its choices",
		"versatile/alert/stealth+perception+arcana":              "unavailable",
		"versatile/ability-score-improvement/strength+2/stealth": "unavailable",
		"versatile/skilled/stealth+perception+arcana/strength+1": "unavailable",
	} {
		refuseFeat(t, b, 4, entry, want)
	}
	// A forged saved feat fails closed.
	for name, saved := range map[string]SelectedFeat{
		"short":     {Grant: "versatile", Feat: "skilled", Proficiencies: []string{"stealth", "arcana"}},
		"held":      {Grant: "versatile", Feat: "skilled", Proficiencies: []string{"athletics", "arcana", "history"}},
		"expertise": {Grant: "versatile", Feat: "skilled", Proficiencies: []string{"stealth", "stealth", "history"}},
		"foreign":   {Grant: "versatile", Feat: "alert", Proficiencies: []string{"stealth"}},
	} {
		c := featBuild(t, "fighter", func(c *Build) {
			c.FeatSelection.Feats = []SelectedFeat{{Grant: "background", Feat: "savage-attacker"}, saved}
		})
		if _, err := featSheet(t, c, 4); err == nil {
			t.Fatalf("%s projected", name)
		}
	}
}

func TestMagicInitiateSelections(t *testing.T) {
	// A Sage's background grant is Magic Initiate (Wizard); Versatile may take
	// it again only with another list.
	b := featBuild(t, "wizard", func(b *Build) { b.FeatSelection.Background = "sage" })
	sheet := mustFeatSheet(t, b, 4)
	if len(sheet.FeatGrants[0].Compose) != 1 || sheet.FeatGrants[1].Unavailable == "" {
		t.Fatalf("grants: %+v", sheet.FeatGrants)
	}
	receipt := selectFeat(t, b, 4, "background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,mage-hand+spell=shield")
	if receipt.Feat.Spells == nil || !strings.Contains(receipt.Reason, "Wizard list, Intelligence; cantrips Fire Bolt and Mage Hand; level 1 Shield; always prepared") {
		t.Fatalf("receipt: %+v", receipt)
	}
	// The second selection needs another list.
	refuseFeat(t, b, 4, "versatile/magic-initiate/list=wizard+ability=wisdom+cantrips=light,message+spell=sleep", "different spell list")
	selectFeat(t, b, 4, "versatile/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,sacred-flame+spell=cure-wounds")
	sheet = mustFeatSheet(t, b, 4)
	if g := sheet.FeatGrants[1]; g.Feat != "magic-initiate" || g.Detail != "Cleric list, Wisdom; cantrips Guidance and Sacred Flame; level 1 Cure Wounds; always prepared" {
		t.Fatalf("second: %+v", g)
	}
	// Both grants are used: only the level 4 grant is open, and Magic Initiate
	// is never listed in a menu.
	for _, e := range entries(sheet) {
		if !strings.HasPrefix(e, "level-4/") || strings.Contains(e, "magic-initiate") {
			t.Fatalf("choices: %v", entries(sheet))
		}
	}
	// The spells stay recorded and unplayable: no spellcasting appears.
	if sheet.Spellcasting != nil {
		t.Fatal("magic initiate gave spellcasting")
	}
}

func TestMagicInitiateRefusals(t *testing.T) {
	b := featBuild(t, "wizard", func(b *Build) { b.FeatSelection.Background = "sage" })
	const ok = "list=wizard+ability=intelligence+cantrips=fire-bolt,mage-hand+spell=shield"
	for entry, want := range map[string]string{
		"background/magic-initiate/list=bard+ability=charisma+cantrips=message,vicious-mockery+spell=bane":        "Cleric, Druid or Wizard",
		"background/magic-initiate/list=wizard+ability=strength+cantrips=fire-bolt,mage-hand+spell=shield":        "Intelligence, Wisdom or Charisma",
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt+spell=shield":              "two different cantrips",
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,fire-bolt+spell=shield":    "two different cantrips",
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,guidance+spell=shield":     "not a wizard cantrip",
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,mage-hand+spell=bless":     "not a level 1 wizard spell",
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,mage-hand+spell=fire-bolt": "not a level 1 wizard spell",
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=shield,mage-hand+spell=shield":       "not a wizard cantrip",
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,mage-hand":                 "Magic Initiate needs",
		"background/magic-initiate/list=wizard+list=cleric+ability=wisdom+cantrips=a,b+spell=c":                   "invalid Magic Initiate choice",
		"background/magic-initiate/" + ok + "+free=1":                                                             "invalid Magic Initiate choice",
		"background/magic-initiate":            "needs its choices",
		"background/magic-initiate/strength+1": "invalid Magic Initiate choice",
		"background/skilled/" + ok:             "one fixed feat",
	} {
		refuseFeat(t, b, 4, entry, want)
	}
	// A level 1 spell is no cantrip and a cantrip is no level 1 spell on
	// either list; each list knows its own.
	for _, list := range magicInitiateLists {
		for _, s := range magicInitiateLevel(t, list, 0) {
			if _, ok := magicInitiateSpell(list, 1, s.ID); ok {
				t.Fatalf("%s %s is both", list, s.ID)
			}
		}
	}
	// A forged saved feat that repeats a list fails closed.
	c := featBuild(t, "wizard", func(c *Build) {
		c.FeatSelection.Background = "sage"
		m := &MagicInitiateChoice{List: "wizard", Ability: "intelligence", Cantrips: []string{"fire-bolt", "mage-hand"}, Spell: "shield"}
		c.FeatSelection.Feats = []SelectedFeat{{Grant: "background", Feat: "magic-initiate", Spells: m}, {Grant: "versatile", Feat: "magic-initiate", Spells: m}}
	})
	if _, err := featSheet(t, c, 4); err == nil {
		t.Fatal("repeated list projected")
	}
}

func magicInitiateLevel(t *testing.T, list string, level int) []initiateSpell {
	t.Helper()
	lists, err := magicInitiateSpells()
	if err != nil {
		t.Fatal(err)
	}
	return lists[list][string(rune('0'+level))]
}

// The embedded lists agree with the pinned spell records and the Wizard list.
func TestMagicInitiateListsMatchSpellRecords(t *testing.T) {
	want := map[string][]string{}
	files, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), "spells_") {
			continue
		}
		data, err := os.ReadFile("testdata/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Records []struct {
				ID    string   `json:"id"`
				Level int      `json:"level"`
				Lists []string `json:"lists"`
			} `json:"records"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		for _, r := range doc.Records {
			for _, list := range r.Lists {
				if slices.Contains(magicInitiateLists, list) && r.Level <= 1 {
					want[list+string(rune('0'+r.Level))] = append(want[list+string(rune('0'+r.Level))], strings.TrimPrefix(r.ID, prefix+"spells/"))
				}
			}
		}
	}
	for _, list := range magicInitiateLists {
		for level := 0; level <= 1; level++ {
			var got []string
			for _, s := range magicInitiateLevel(t, list, level) {
				got = append(got, s.ID)
			}
			expected := want[list+string(rune('0'+level))]
			slices.Sort(expected)
			if !slices.Equal(got, expected) || len(got) == 0 {
				t.Fatalf("%s level %d: %v, records %v", list, level, got, expected)
			}
		}
	}
	for level := 0; level <= 1; level++ {
		var printed []string
		for _, s := range WizardSpellList() {
			if s.Level == level {
				printed = append(printed, s.ID)
			}
		}
		var got []string
		for _, s := range magicInitiateLevel(t, "wizard", level) {
			got = append(got, s.ID)
		}
		if !slices.Equal(got, printed) {
			t.Fatalf("wizard level %d differs from the printed list", level)
		}
	}
}

// Every Skilled tool is a tool row of the pinned item batches, and the table
// has no other.
func TestSkilledToolsMatchToolRows(t *testing.T) {
	var rows []string
	b253, err := LoadItems253()
	if err != nil {
		t.Fatal(err)
	}
	b254, err := LoadItems254()
	if err != nil {
		t.Fatal(err)
	}
	b255, err := LoadItems255()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range b253.Families {
		if len(f.Variants) > 0 && f.Variants[0].Details != nil && f.Variants[0].Details.Tool != nil {
			rows = append(rows, strings.TrimPrefix(f.ID, prefix+"items/"))
		}
	}
	for _, f := range b254.Families {
		if len(f.Variants) > 0 && f.Variants[0].Details != nil && f.Variants[0].Details.Tool != nil {
			rows = append(rows, strings.TrimPrefix(f.ID, prefix+"items/"))
		}
	}
	for _, f := range b255.Families {
		if len(f.Variants) > 0 && f.Variants[0].Details != nil && f.Variants[0].Details.Tool != nil {
			rows = append(rows, strings.TrimPrefix(f.ID, prefix+"items/"))
		}
	}
	slices.Sort(rows)
	want := slices.Clone(skilledTools)
	slices.Sort(want)
	if !slices.Equal(rows, want) {
		t.Fatalf("tool rows %v, Skilled tools %v", rows, want)
	}
}

func TestAlertAddsProficiencyBonusToInitiative(t *testing.T) {
	// The Criminal's background feat is Alert. Level 4: Proficiency Bonus 2,
	// Dexterity 12 (+1).
	b := featBuild(t, "fighter", func(b *Build) { b.FeatSelection.Background = "criminal" })
	before := mustFeatSheet(t, b, 4)
	chooseFeat(t, b, 4, "background/alert")
	after := mustFeatSheet(t, b, 4)
	if before.Defenses["initiative"].Value != 1 || after.Defenses["initiative"].Value != 3 || !hasTerm(after.Defenses["initiative"], alertSource) {
		t.Fatalf("initiative %+v then %+v", before.Defenses["initiative"], after.Defenses["initiative"])
	}
	// The bonus follows the Proficiency Bonus: level 5 adds 3.
	b5 := featBuild(t, "fighter", func(b *Build) {
		b.FeatSelection.Background = "criminal"
		b.FeatSelection.Feats = []SelectedFeat{{Grant: "background", Feat: "alert"}}
	})
	if got := mustFeatSheet(t, b5, 5).Defenses["initiative"].Value; got != 1+3 {
		t.Fatalf("level 5 initiative %d", got)
	}
	// Alert is once only, and a sheet without it has no term.
	refuseFeat(t, b, 4, "versatile/alert", "unavailable")
	if hasTerm(before.Defenses["initiative"], alertSource) {
		t.Fatal("initiative before Alert")
	}
}

func TestDefenseAddsToArmorClassOnlyWhileArmored(t *testing.T) {
	// Dexterity 12 (+1); Proficiency does not touch Armor Class.
	cases := []struct {
		armor  string
		shield bool
		base   int
	}{
		{"", false, 11},
		{"leather-armor", false, 12},
		{"chain-shirt", false, 14},
		{"chain-mail", false, 16},
		{"chain-mail", true, 18},
		{"", true, 13},
	}
	for _, c := range cases {
		build := func(defense bool) *CharacterSheet {
			b := featBuild(t, "fighter", func(b *Build) {
				b.FeatSelection.Armor, b.FeatSelection.Shield = c.armor, c.shield
				if defense {
					b.FeatSelection.Feats = []SelectedFeat{{Grant: "background", Feat: "savage-attacker"}, {Grant: "fighting-style", Feat: "defense"}}
				}
			})
			if defense {
				b.FeatSelection.Species = "human"
			}
			return mustFeatSheet(t, b, 4)
		}
		plain, defended := build(false), build(true)
		wantBonus := 0
		if c.armor != "" {
			wantBonus = 1
		}
		if plain.Defenses["armor-class"].Value != c.base || defended.Defenses["armor-class"].Value != c.base+wantBonus {
			t.Fatalf("%s shield=%v: AC %d then %d, want %d and %d", c.armor, c.shield, plain.Defenses["armor-class"].Value, defended.Defenses["armor-class"].Value, c.base, c.base+wantBonus)
		}
		if got := hasTerm(defended.Defenses["armor-class"], defenseSource); got != (wantBonus == 1) {
			t.Fatalf("%s shield=%v: Defense term %v", c.armor, c.shield, got)
		}
		// Reloading the same saved feats never stacks it.
		if again := build(true); again.Defenses["armor-class"].Value != defended.Defenses["armor-class"].Value {
			t.Fatal("replay stacked Defense")
		}
	}
	// Armor the class is untrained in still gives its Armor Class.
	wizard := featBuild(t, "wizard", func(b *Build) { b.FeatSelection.Armor = "chain-mail" })
	if sheet, err := featSheet(t, wizard, 4); err != nil || sheet.Defenses["armor-class"].Value != 16 || sheet.ArmorCastReason() == "" {
		t.Fatalf("untrained armor: %v", err)
	}
	unknown := featBuild(t, "fighter", func(b *Build) { b.FeatSelection.Armor = "shield" })
	if _, err := featSheet(t, unknown, 4); err == nil {
		t.Fatal("a Shield projected as armor")
	}
}

func TestArcheryAddsToRangedWeaponAttackRollsOnly(t *testing.T) {
	withArchery := featBuild(t, "fighter", func(b *Build) {
		b.FeatSelection.Feats = []SelectedFeat{{Grant: "background", Feat: "savage-attacker"}, {Grant: "fighting-style", Feat: "archery"}}
	})
	without := featBuild(t, "fighter", nil)
	styled, plain := mustFeatSheet(t, withArchery, 4), mustFeatSheet(t, without, 4)
	for _, c := range []struct {
		weapon string
		bonus  int
	}{{"longbow", 2}, {"shortbow", 2}, {"light-crossbow", 2}, {"longsword", 0}, {"dagger", 0}, {"javelin", 0}} {
		w, ok := LookupWeapon(c.weapon)
		if !ok {
			t.Fatal(c.weapon)
		}
		got, err := WeaponModifier(styled, w)
		if err != nil {
			t.Fatal(err)
		}
		base, err := WeaponModifier(plain, w)
		if err != nil {
			t.Fatal(err)
		}
		if got.Value-base.Value != c.bonus || hasTerm(got, archerySource) != (c.bonus != 0) {
			t.Fatalf("%s: %+v against %+v", c.weapon, got, base)
		}
	}
	// A hit resolves with the bonus in the roll and no extra damage.
	w, _ := LookupWeapon("longbow")
	r, err := ResolveWeaponAttack(styled, w, 15, IncomingAttack{}, &attackDice{values: []int{9, 3}})
	if err != nil {
		t.Fatal(err)
	}
	// d20 10, Dexterity 12 (+1), proficiency 2, Archery 2 = 15.
	if r.Total != 15 || r.Outcome != "hit" || r.DamageModifier != 1 || !hasTerm(r.Modifier, archerySource) {
		t.Fatalf("receipt: %+v", r)
	}
	// Archery is shown only after it is saved.
	if HasFeat(plain, "archery") || !HasFeat(styled, "archery") {
		t.Fatal("HasFeat")
	}
}

func TestTwoWeaponFightingAddsModifierToLightExtraAttack(t *testing.T) {
	build := func(twf bool, edit func(*Build)) *CharacterSheet {
		b := featBuild(t, "fighter", func(b *Build) {
			b.Abilities["dexterity"] = 16
			if twf {
				b.FeatSelection.Feats = []SelectedFeat{{Grant: "background", Feat: "savage-attacker"}, {Grant: "fighting-style", Feat: "two-weapon-fighting"}}
			}
			if edit != nil {
				edit(b)
			}
		})
		return mustFeatSheet(t, b, 4)
	}
	dagger, _ := LookupWeapon("dagger")
	hit := func(sheet *CharacterSheet) *AttackReceipt {
		// d20 15, then one d4 showing 2.
		r, err := ResolveLightAttack(sheet, dagger, 10, IncomingAttack{}, &attackDice{values: []int{14, 1}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// Without the feat the Light attack adds no positive modifier; with it, +3.
	if r := hit(build(false, nil)); r.DamageModifier != 0 || r.Damage != 2 {
		t.Fatalf("plain: %+v", r)
	}
	r := hit(build(true, nil))
	if r.DamageModifier != 3 || r.Damage != 5 || !slices.Contains(r.SourceIDs, twfSource) {
		t.Fatalf("styled: %+v", r)
	}
	// A negative modifier stays negative either way.
	negative := func(twf bool) *AttackReceipt {
		return hit(build(twf, func(b *Build) { b.Abilities["dexterity"], b.Abilities["strength"] = 8, 8 }))
	}
	if a, b := negative(false), negative(true); a.DamageModifier != -1 || b.DamageModifier != -1 {
		t.Fatalf("negative: %d %d", a.DamageModifier, b.DamageModifier)
	}
	// A non-Light weapon is no Light attack, with or without the feat.
	sword, _ := LookupWeapon("longsword")
	if _, err := ResolveLightAttack(build(true, nil), sword, 10, IncomingAttack{}, &attackDice{values: []int{14, 1}}); err == nil {
		t.Fatal("Light attack with a non-Light weapon")
	}
	// An ordinary attack with the same weapon is unchanged by the feat.
	ordinary := func(twf bool) *AttackReceipt {
		r, err := ResolveWeaponAttack(build(twf, nil), dagger, 10, IncomingAttack{}, &attackDice{values: []int{14, 1}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if a, b := ordinary(false), ordinary(true); a.Damage != b.Damage || a.DamageModifier != 3 {
		t.Fatalf("ordinary: %+v %+v", a, b)
	}
}

// #401: Boon of Truesight gives a 60-foot Truesight sense, which the
// encounter's sight reads; without the boon there is none.
func TestBoonOfTruesightAddsTruesight(t *testing.T) {
	b := featBuild(t, "fighter", nil)
	b.FeatSelection.Feats = append(b.FeatSelection.Feats, SelectedFeat{Grant: "level-19", Feat: FeatBoonOfTruesight, Increases: map[string]int{"wisdom": 1}})
	sheet := mustFeatSheet(t, b, 19)
	i := slices.IndexFunc(sheet.Senses, func(s SheetSense) bool { return s.ID == TruesightSense })
	if i < 0 || sheet.Senses[i].Feet != 60 || !HasFeat(sheet, FeatBoonOfTruesight) {
		t.Fatalf("senses %+v", sheet.Senses)
	}
	plain := featBuild(t, "fighter", nil)
	if s := mustFeatSheet(t, plain, 19); slices.ContainsFunc(s.Senses, func(s SheetSense) bool { return s.ID == TruesightSense }) {
		t.Fatalf("Truesight without the boon: %+v", s.Senses)
	}
}
