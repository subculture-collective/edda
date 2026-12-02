package srd521

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// #1478: a first-class Warlock gets the d8, Wisdom and Charisma saves, Simple
// weapons and Light armor, and nothing else; a later Warlock only Light armor.
func TestWarlockCoreTraits(t *testing.T) {
	p, err := PreviewClassOrigin(ClassOrigin{Class: "warlock", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "religion"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, q := range p.Proficiencies {
		if q.Source != SkillFromClass || q.SourceID != prefix+"warlock/core-traits" {
			t.Fatalf("proficiency %+v", q)
		}
		got = append(got, q.Kind+":"+q.ID)
	}
	if p.HitDie != 8 || !slices.Equal(got, []string{"save:wisdom", "save:charisma", "weapon:simple", "armor:light"}) {
		t.Fatalf("hit die %d, proficiencies %v", p.HitDie, got)
	}
	later, err := MulticlassProficiencies("warlock")
	if err != nil || !slices.Equal(later, []string{"light-armor"}) {
		t.Fatalf("later entry %v %v", later, err)
	}
}

// #1479: a first-class Warlock chooses two different Warlock skills; each
// adds the Proficiency Bonus once.
func TestWarlockSkills(t *testing.T) {
	origin := func(skills ...string) ClassOrigin {
		return ClassOrigin{Class: "warlock", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: skills}
	}
	p, err := PreviewClassOrigin(origin("arcana", "religion"))
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range []string{"arcana", "religion"} {
		i := slices.IndexFunc(p.Skills, func(s SkillProvenance) bool { return s.Skill == skill })
		if i < 0 || p.Skills[i].Source != SkillFromClass {
			t.Fatalf("%s: %+v", skill, p.Skills)
		}
	}
	for name, bad := range map[string]ClassOrigin{
		"three skills":         origin("arcana", "religion", "history"),
		"one skill":            origin("arcana"),
		"duplicate":            origin("arcana", "arcana"),
		"perception":           origin("arcana", "perception"),
		"background's already": {Class: "warlock", Species: "human", Background: "sage", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "religion"}},
	} {
		if _, err := PreviewClassOrigin(bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// Intelligence 14 (+2) and Proficiency Bonus 2: Arcana and Religion are +4.
	g := resourceBuild(t, "warlock", 1, 16)
	g.build.Abilities["intelligence"] = 14
	g.build.Skills = []string{"arcana", "religion"}
	sheet := g.sheet()
	for _, skill := range []string{"arcana", "religion"} {
		if sheet.Skills[skill].Value != 4 {
			t.Fatalf("%s %+v", skill, sheet.Skills[skill])
		}
	}
	if sheet.Skills["history"].Value != 2 {
		t.Fatalf("history %+v", sheet.Skills["history"])
	}
}

// #1485: Fighter 4 enters the Warlock at total level 5 (6,500 XP, Proficiency
// Bonus 3); a Fighter 20 can't enter at all.
func TestWarlockLaterEntryLevels(t *testing.T) {
	b := multiclassBuild("warlock", ClassLevel{"fighter", 4})
	sheet, err := projectMulticlass(b, 4, 36, clericLevelXP[5])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&b, sheet, 4, "fixed", &lifecycleDice{}); err != nil {
		t.Fatal(err)
	}
	after, err := projectMulticlass(b, 5, 43, clericLevelXP[5])
	if err != nil || clericLevelXP[5] != 6500 || after.Proficiency.Value != 3 {
		t.Fatalf("%v %+v", err, after)
	}
	if c, ok := capability(after, FeaturePactMagic); !ok || c.Playable || !strings.Contains(c.Label, "Warlock 1") {
		t.Fatalf("pact magic %+v", c)
	}
	top := multiclassBuild("warlock", ClassLevel{"fighter", 20})
	if sheet, err := projectMulticlass(top, 20, 164, clericLevelXP[20]); err == nil {
		if _, ok := SupportedTransition(&top, sheet, 20); ok {
			t.Fatal("entered the Warlock past level 20")
		}
	}
}

// #1491: the Warlock chooses the Fiend Patron at Warlock level 3, never before,
// and the catalogue's predicate reads the Warlock level alone.
func TestWarlockSubclassAtLevelThree(t *testing.T) {
	b := creationBuild("warlock")
	for level, v := range map[int]creationVitals{1: creationFixtureVitals("warlock", 1), 2: {2, 8 + 2 + 7, 300}} {
		if sheet, err := projectCreation(b, v); err == nil {
			if _, err := ResolveCreationChoice(sheet, "warlock", level, ChooseSubclass, FiendPatron); err == nil {
				t.Fatalf("Warlock %d chose the Fiend Patron", level)
			}
		}
	}
	data, err := os.ReadFile("testdata/character-fiend.json")
	if err != nil {
		t.Fatal(err)
	}
	catalogue, err := DecodeCharacterCatalogue(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(catalogue.Records, func(r CharacterRecord) bool {
		return r.ID == "srd-5.2.1:character/prerequisite/warlock/fiend-patron/identity-level"
	})
	if i < 0 || catalogue.Records[i].Requirement == nil {
		t.Fatal("no Fiend Patron identity predicate")
	}
	req := catalogue.Records[i].Requirement
	for _, tc := range []struct {
		standing ClassStanding
		want     bool
	}{{ClassStanding{"warlock", 3}, true}, {ClassStanding{"warlock", 2}, false}, {ClassStanding{"warlock", 1}, false}, {ClassStanding{"fighter", 3}, false}} {
		// Another class's standing fails closed with an error.
		if got, err := ExecuteRequirement(req, tc.standing); got != tc.want || (err != nil) != (tc.standing.Class != "warlock") {
			t.Fatalf("%+v: %v %v", tc.standing, got, err)
		}
	}
	// The class feature fixture refuses the Fiend Patron below Warlock 3.
	low := resourceBuild(t, "warlock", 2, 16)
	low.build.Features.Subclass = FiendPatron
	if _, err := low.project(); err == nil {
		t.Fatal("Warlock 2 projected a subclass")
	}
}

// #1500: a finished Short or Long Rest sets one damage type other than Force;
// the Resistance lasts until a different type is chosen.
func TestFiendishResilience(t *testing.T) {
	g := resourceBuild(t, "warlock", FiendishResilienceLevel, 16)
	g.build.Features.Subclass = FiendPatron
	resists := func() []string {
		var out []string
		for _, r := range g.sheet().Resistances {
			if r.Origin == fiendishResilienceSource {
				out = append(out, r.DamageType)
			}
		}
		return out
	}
	if got := resists(); len(got) != 0 {
		t.Fatalf("resistance before a choice: %v", got)
	}
	for _, bad := range []struct {
		damage   string
		finished bool
	}{{"force", true}, {"fire,cold", true}, {"", true}, {"radiance", true}, {"fire", false}} {
		if err := ChooseFiendishResilience(&g.build, g.level, bad.damage, bad.finished); err == nil || g.build.Features.Resilience != "" {
			t.Fatalf("%+v accepted", bad)
		}
	}
	if err := ChooseFiendishResilience(&g.build, g.level, "fire", true); err != nil {
		t.Fatal(err)
	}
	if got := resists(); !slices.Equal(got, []string{"fire"}) {
		t.Fatalf("fire: %v", got)
	}
	if c, ok := capability(g.sheet(), FeatureFiendishResilience); !ok || !c.Playable || !strings.Contains(c.Label, "fire") {
		t.Fatalf("capability %+v", c)
	}
	// A Long Rest without a new choice keeps Fire.
	sheet := g.sheet()
	if _, err := FeatureLongRest(&g.build, sheet, "", "rest-1", 100000); err != nil {
		t.Fatal(err)
	}
	if got := resists(); !slices.Equal(got, []string{"fire"}) {
		t.Fatalf("after a rest: %v", got)
	}
	if err := ChooseFiendishResilience(&g.build, g.level, "cold", true); err != nil {
		t.Fatal(err)
	}
	if got := resists(); !slices.Equal(got, []string{"cold"}) {
		t.Fatalf("cold: %v", got)
	}
	// Below level 10, without the Fiend Patron or saved as Force, it fails.
	low := resourceBuild(t, "warlock", FiendishResilienceLevel-1, 16)
	low.build.Features.Subclass = FiendPatron
	if err := ChooseFiendishResilience(&low.build, low.level, "fire", true); err == nil {
		t.Fatal("Warlock 9 chose")
	}
	low.build.Features.Resilience = "fire"
	if _, err := low.project(); err == nil {
		t.Fatal("Warlock 9 projected a resistance")
	}
	plain := resourceBuild(t, "warlock", FiendishResilienceLevel, 16)
	if err := ChooseFiendishResilience(&plain.build, plain.level, "fire", true); err == nil {
		t.Fatal("a Warlock without the Fiend Patron chose")
	}
	g.build.Features.Resilience = "force"
	if _, err := g.project(); err == nil {
		t.Fatal("Force projected")
	}
}

// #1482: Pact Magic and Spellcasting slots cast each other's prepared spells.
func TestPactCrossCasting(t *testing.T) {
	both := []ClassLevel{{"wizard", 1}, {"warlock", 1}}
	missile := MulticlassSpell{ID: "magic-missile", Level: 1, Class: "wizard", Source: SpellFromPreparation, Prepared: true}
	hex := MulticlassSpell{ID: "hex", Level: 1, Class: "warlock", Source: SpellFromPreparation, Prepared: true}

	cast, err := MulticlassSlotCast(both, missile, PoolPactMagic, 0)
	if err != nil || cast.SlotLevel != 1 || cast.Ability != "intelligence" || !slices.Contains(cast.SourceIDs, pactMagicSource) || !slices.Contains(cast.SourceIDs, multiclassSource) {
		t.Fatalf("magic missile with a pact slot: %+v %v", cast, err)
	}
	cast, err = MulticlassSlotCast(both, hex, PoolSpellcasting, 1)
	if err != nil || cast.SlotLevel != 1 || cast.Ability != "charisma" || !slices.Contains(cast.SourceIDs, multiclassSource) {
		t.Fatalf("hex with a Wizard slot: %+v %v", cast, err)
	}
	// Each feature's own slots stay ordinary castings.
	if cast, err := MulticlassSlotCast(both, hex, PoolPactMagic, 0); err != nil || slices.Contains(cast.SourceIDs, multiclassSource) {
		t.Fatalf("hex with a pact slot: %+v %v", cast, err)
	}
	// The Warlock's levels are not in the shared sum: Wizard 1 has two level 1
	// slots whatever the Warlock level.
	for _, w := range []int{1, 5, 19} {
		slots, err := MulticlassSpellSlots([]ClassLevel{{"wizard", 1}, {"warlock", w}})
		if err != nil || slots != FullCasterSlots(1) {
			t.Fatalf("Warlock %d slots %v %v", w, slots, err)
		}
	}
	// A level 3 pact slot casts a level 2 Wizard spell; a level 1 pact slot
	// can't cast it.
	web := MulticlassSpell{ID: "web", Level: 2, Class: "wizard", Source: SpellFromPreparation, Prepared: true}
	if cast, err := MulticlassSlotCast([]ClassLevel{{"wizard", 3}, {"warlock", 5}}, web, PoolPactMagic, 0); err != nil || cast.SlotLevel != 3 {
		t.Fatalf("web with a level 3 pact slot: %+v %v", cast, err)
	}
	for name, tc := range map[string]struct {
		levels []ClassLevel
		spell  MulticlassSpell
		pool   string
		slot   int
	}{
		"magic initiate only":   {[]ClassLevel{{"fighter", 4}, {"warlock", 1}}, MulticlassSpell{ID: "magic-missile", Level: 1, Class: "wizard", Source: SpellFromFeat, Prepared: true}, PoolPactMagic, 0},
		"no spellcasting class": {[]ClassLevel{{"fighter", 4}, {"warlock", 1}}, missile, PoolPactMagic, 0},
		"pure warlock slot":     {[]ClassLevel{{"warlock", 5}}, hex, PoolSpellcasting, 1},
		"no pact magic":         {[]ClassLevel{{"wizard", 3}}, missile, PoolPactMagic, 0},
		"unprepared":            {both, MulticlassSpell{ID: "magic-missile", Level: 1, Class: "wizard", Source: SpellFromPreparation}, PoolPactMagic, 0},
		"arcanum as prepared":   {[]ClassLevel{{"wizard", 1}, {"warlock", 11}}, MulticlassSpell{ID: "mass-suggestion", Level: 6, Class: "warlock", Source: SpellFromArcanum, Prepared: true}, PoolPactMagic, 0},
		"pact slot too low":     {both, web, PoolPactMagic, 0},
		"spell slot too low":    {[]ClassLevel{{"wizard", 1}, {"warlock", 5}}, MulticlassSpell{ID: "hold-person", Level: 2, Class: "warlock", Source: SpellFromPreparation, Prepared: true}, PoolSpellcasting, 1},
		"missing slot level":    {both, hex, PoolSpellcasting, 2},
		"another resource":      {both, hex, "sorcery-points", 1},
		"cantrip":               {both, MulticlassSpell{ID: "fire-bolt", Level: 0, Class: "wizard", Source: SpellFromPreparation, Prepared: true}, PoolPactMagic, 0},
		"over level 20":         {[]ClassLevel{{"wizard", 18}, {"warlock", 3}}, missile, PoolPactMagic, 0},
		"repeated class":        {[]ClassLevel{{"wizard", 1}, {"wizard", 1}, {"warlock", 1}}, missile, PoolPactMagic, 0},
	} {
		if cast, err := MulticlassSlotCast(tc.levels, tc.spell, tc.pool, tc.slot); err == nil {
			t.Errorf("%s admitted %+v", name, cast)
		}
	}
}

// #1500: Fiendish Resilience is chosen through a finished Short or Long Rest's
// entry; Force, two types and a Warlock without the feature are refused and
// the rest changes nothing.
func TestFiendishResilienceOnARest(t *testing.T) {
	for _, c := range []struct {
		entry, rest, damage string
		ok                  bool
	}{{"", "", "", true}, {"hit-dice-1+resilience=fire", "hit-dice-1", "fire", true}, {"+resilience=cold", "", "cold", true}, {"+resilience=", "", "", false}, {"+resilience=fire,cold", "", "", false}, {"+resilience=fire+resilience=cold", "", "", false}} {
		rest, damage, ok := SplitRestResilience(c.entry)
		if ok != c.ok || (ok && (rest != c.rest || damage != c.damage)) {
			t.Errorf("%q: %q %q %v", c.entry, rest, damage, ok)
		}
	}
	if RestResilienceEntry("hit-dice-1", "fire") != "hit-dice-1+resilience=fire" || RestResilienceEntry("x", "") != "x" {
		t.Fatal("entry")
	}
	g := resourceBuild(t, "warlock", FiendishResilienceLevel, 16)
	g.build.Features.Subclass = FiendPatron
	r, err := FeatureShortRest(&g.build, g.sheet(), "+resilience=fire", "short-1", 100, nil)
	if err != nil || r.Resilience != "fire" || r.ResilienceBefore != "" || g.build.Features.Resilience != "fire" || !slices.Contains(r.SourceIDs, fiendishResilienceSource) {
		t.Fatalf("short rest %+v %v", r, err)
	}
	// A Long Rest's choice replaces Fire with Cold.
	r, err = FeatureLongRest(&g.build, g.sheet(), "+resilience=cold", "long-1", 200000)
	if err != nil || r.Resilience != "cold" || r.ResilienceBefore != "fire" || g.build.Features.Resilience != "cold" || !strings.Contains(r.Reason, "replacing fire") {
		t.Fatalf("long rest %+v %v", r, err)
	}
	// Force and two types refuse the whole rest.
	before := g.build.Features.Resilience
	for _, entry := range []string{"+resilience=force", "+resilience=fire,cold", "hit-dice-1+resilience=radiance"} {
		if RestResilienceReason(&g.build, g.sheet(), entry) == "" {
			t.Errorf("%q has no reason", entry)
		}
		if _, err := FeatureShortRest(&g.build, g.sheet(), entry, "short-x", 300000, nil); err == nil || g.build.Features.Resilience != before {
			t.Errorf("%q: %v %q", entry, err, g.build.Features.Resilience)
		}
	}
	// A rest without a choice keeps Cold.
	if _, err := FeatureShortRest(&g.build, g.sheet(), "", "short-2", 300000, nil); err != nil || g.build.Features.Resilience != "cold" {
		t.Fatalf("plain rest %v %q", err, g.build.Features.Resilience)
	}
	// A Warlock 9 can't choose on a rest.
	low := resourceBuild(t, "warlock", FiendishResilienceLevel-1, 16)
	low.build.Features.Subclass = FiendPatron
	if _, err := FeatureShortRest(&low.build, low.sheet(), "+resilience=fire", "short-3", 100, nil); err == nil || low.build.Features.Resilience != "" {
		t.Fatalf("Warlock 9 chose on a rest: %v", err)
	}
}
