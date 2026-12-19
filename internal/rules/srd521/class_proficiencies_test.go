package srd521

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func barbarianOrigin(edit func(*BarbarianOrigin)) BarbarianOrigin {
	o := BarbarianOrigin{Species: "human", Background: "soldier", SpeciesSkill: "insight", SkilledFeat: []string{"history", "medicine", "stealth"}, ClassSkills: []string{"perception", "survival"}}
	if edit != nil {
		edit(&o)
	}
	return o
}

func TestBarbarianOriginProvenance(t *testing.T) {
	p, err := PreviewBarbarianOrigin(barbarianOrigin(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := []SkillProvenance{
		{"athletics", SkillFromBackground, prefix + "backgrounds/soldier"},
		{"intimidation", SkillFromBackground, prefix + "backgrounds/soldier"},
		{"insight", SkillFromSpecies, prefix + "species/human"},
		{"history", SkillFromFeat, prefix + "feats/skilled"},
		{"medicine", SkillFromFeat, prefix + "feats/skilled"},
		{"stealth", SkillFromFeat, prefix + "feats/skilled"},
		{"perception", SkillFromClass, prefix + "barbarian/core-traits"},
		{"survival", SkillFromClass, prefix + "barbarian/core-traits"},
	}
	if !slices.Equal(p.Skills, want) || p.OriginFeat != "savage-attacker" || p.Tool != "" {
		t.Fatalf("%+v", p)
	}
	// Without Skilled, an Acolyte keeps its own skills, tool and feat apart.
	p, err = PreviewBarbarianOrigin(barbarianOrigin(func(o *BarbarianOrigin) {
		o.Background, o.SpeciesSkill, o.SkilledFeat, o.ClassSkills = "acolyte", "stealth", nil, []string{"athletics", "animal-handling"}
	}))
	if err != nil || len(p.Skills) != 5 || p.Tool != "calligraphers-supplies" || p.OriginFeat != "magic-initiate/cleric" || p.Skills[0] != (SkillProvenance{"insight", SkillFromBackground, prefix + "backgrounds/acolyte"}) {
		t.Fatalf("%v %+v", err, p)
	}
}

func TestBarbarianOriginRejectsDuplicatesAndUnsupported(t *testing.T) {
	for name, edit := range map[string]func(*BarbarianOrigin){
		"class skill repeats a background skill": func(o *BarbarianOrigin) { o.ClassSkills = []string{"athletics", "survival"} },
		"class skill repeats the species skill":  func(o *BarbarianOrigin) { o.SpeciesSkill = "perception" },
		"class skill repeats a Skilled skill":    func(o *BarbarianOrigin) { o.SkilledFeat = []string{"history", "medicine", "survival"} },
		"the same class skill twice":             func(o *BarbarianOrigin) { o.ClassSkills = []string{"survival", "survival"} },
		"species skill repeats the background":   func(o *BarbarianOrigin) { o.SpeciesSkill = "intimidation" },
		"Skilled repeats a skill":                func(o *BarbarianOrigin) { o.SkilledFeat = []string{"history", "history", "medicine"} },
		"one class skill":                        func(o *BarbarianOrigin) { o.ClassSkills = []string{"survival"} },
		"three class skills":                     func(o *BarbarianOrigin) { o.ClassSkills = []string{"perception", "survival", "nature"} },
		"skill outside the class list":           func(o *BarbarianOrigin) { o.ClassSkills = []string{"perception", "stealth"} },
		"two Skilled skills":                     func(o *BarbarianOrigin) { o.SkilledFeat = []string{"history", "medicine"} },
		"unknown skill":                          func(o *BarbarianOrigin) { o.SpeciesSkill = "cooking" },
		"no species skill":                       func(o *BarbarianOrigin) { o.SpeciesSkill = "" },
		"unsupported species":                    func(o *BarbarianOrigin) { o.Species = "dwarf" },
		"unknown background":                     func(o *BarbarianOrigin) { o.Background = "noble" },
	} {
		if p, err := PreviewBarbarianOrigin(barbarianOrigin(edit)); err == nil {
			t.Errorf("%s: accepted %+v", name, p)
		}
	}
}

// The background table matches the pinned catalogue's origin records.
func TestOriginBackgroundsMatchCatalogue(t *testing.T) {
	records := map[string][]string{}
	for _, r := range backgroundsCatalogue(t).Records {
		if r.Kind == "origin" {
			records[r.ID] = r.RequiredMechanics
		}
	}
	for name, bg := range originBackgrounds {
		mechanics := records[backgroundID+"origin/"+name]
		want := []string{backgroundKey + "feats/" + bg.feat, backgroundKey + "skills/" + bg.skills[0], backgroundKey + "skills/" + bg.skills[1]}
		if bg.tool != "" {
			want = append(want, backgroundKey+"tools/"+bg.tool)
		}
		for _, key := range want {
			if !slices.Contains(mechanics, key) {
				t.Errorf("%s: %s missing from %v", name, key, mechanics)
			}
		}
	}
}

func classOrigin(class string, edit func(*ClassOrigin)) ClassOrigin {
	o := map[string]ClassOrigin{
		"fighter": {Class: "fighter", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"acrobatics", "perception"}},
		"cleric":  {Class: "cleric", Species: "human", Background: "acolyte", SpeciesSkill: "perception", ClassSkills: []string{"history", "medicine"}, Order: "protector"},
		"druid":   {Class: "druid", Species: "human", Background: "sage", SpeciesSkill: "stealth", ClassSkills: []string{"nature", "survival"}, Order: "warden"},
		"monk":    {Class: "monk", Species: "human", Background: "criminal", SpeciesSkill: "perception", ClassSkills: []string{"acrobatics", "insight"}, Tool: "flute"},
	}[class]
	if edit != nil {
		edit(&o)
	}
	return o
}

func TestClassOriginTraitsAndProvenance(t *testing.T) {
	core := func(class string) string { return prefix + class + "/core-traits" }
	for _, tc := range []struct {
		class  string
		edit   func(*ClassOrigin)
		hitDie int
		skills []string
		want   []Proficiency
		effect *OrderEffect
	}{
		{"fighter", nil, 10, []string{"acrobatics", "perception"}, []Proficiency{
			{"save", "strength", SkillFromClass, core("fighter")}, {"save", "constitution", SkillFromClass, core("fighter")},
			{"weapon", "simple", SkillFromClass, core("fighter")}, {"weapon", "martial", SkillFromClass, core("fighter")},
			{"armor", "light", SkillFromClass, core("fighter")}, {"armor", "medium", SkillFromClass, core("fighter")}, {"armor", "heavy", SkillFromClass, core("fighter")}, {"armor", "shields", SkillFromClass, core("fighter")},
		}, nil},
		{"cleric", nil, 8, []string{"history", "medicine"}, []Proficiency{
			{"save", "wisdom", SkillFromClass, core("cleric")}, {"save", "charisma", SkillFromClass, core("cleric")},
			{"weapon", "simple", SkillFromClass, core("cleric")},
			{"armor", "light", SkillFromClass, core("cleric")}, {"armor", "medium", SkillFromClass, core("cleric")}, {"armor", "shields", SkillFromClass, core("cleric")},
			{"weapon", "martial", FromOrder, prefix + "cleric/divine-order"}, {"armor", "heavy", FromOrder, prefix + "cleric/divine-order"},
		}, nil},
		{"cleric", func(o *ClassOrigin) { o.Order = "thaumaturge" }, 8, []string{"history", "medicine"}, []Proficiency{
			{"save", "wisdom", SkillFromClass, core("cleric")}, {"save", "charisma", SkillFromClass, core("cleric")},
			{"weapon", "simple", SkillFromClass, core("cleric")},
			{"armor", "light", SkillFromClass, core("cleric")}, {"armor", "medium", SkillFromClass, core("cleric")}, {"armor", "shields", SkillFromClass, core("cleric")},
		}, &OrderEffect{1, []string{"arcana", "religion"}, prefix + "cleric/divine-order"}},
		{"druid", nil, 8, []string{"nature", "survival"}, []Proficiency{
			{"save", "intelligence", SkillFromClass, core("druid")}, {"save", "wisdom", SkillFromClass, core("druid")},
			{"weapon", "simple", SkillFromClass, core("druid")},
			{"armor", "light", SkillFromClass, core("druid")}, {"armor", "shields", SkillFromClass, core("druid")},
			{"tool", "herbalism-kit", SkillFromClass, core("druid")},
			{"weapon", "martial", FromOrder, prefix + "druid/primal-order"}, {"armor", "medium", FromOrder, prefix + "druid/primal-order"},
		}, nil},
		{"druid", func(o *ClassOrigin) { o.Order = "magician" }, 8, []string{"nature", "survival"}, []Proficiency{
			{"save", "intelligence", SkillFromClass, core("druid")}, {"save", "wisdom", SkillFromClass, core("druid")},
			{"weapon", "simple", SkillFromClass, core("druid")},
			{"armor", "light", SkillFromClass, core("druid")}, {"armor", "shields", SkillFromClass, core("druid")},
			{"tool", "herbalism-kit", SkillFromClass, core("druid")},
		}, &OrderEffect{1, []string{"arcana", "nature"}, prefix + "druid/primal-order"}},
		{"monk", nil, 8, []string{"acrobatics", "insight"}, []Proficiency{
			{"save", "strength", SkillFromClass, core("monk")}, {"save", "dexterity", SkillFromClass, core("monk")},
			{"weapon", "simple", SkillFromClass, core("monk")}, {"weapon", "martial-light", SkillFromClass, core("monk")},
			{"tool", "flute", SkillFromClass, core("monk")},
		}, nil},
	} {
		o := classOrigin(tc.class, tc.edit)
		p, err := PreviewClassOrigin(o)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.class, o.Order, err)
		}
		var classSkills []string
		for _, s := range p.Skills {
			if s.Source == SkillFromClass {
				classSkills = append(classSkills, s.Skill)
				if s.SourceID != core(tc.class) {
					t.Errorf("%s: %+v", tc.class, s)
				}
			}
		}
		if p.HitDie != tc.hitDie || !slices.Equal(classSkills, tc.skills) || !slices.Equal(p.Proficiencies, tc.want) || len(p.Skills) != 5 || (tc.effect == nil) != (p.OrderEffect == nil) || (tc.effect != nil && !reflect.DeepEqual(*tc.effect, *p.OrderEffect)) {
			t.Fatalf("%s %s: %+v effect=%+v", tc.class, o.Order, p, p.OrderEffect)
		}
	}
	// The Barbarian keeps its traits through the same shape.
	p, err := PreviewBarbarianOrigin(barbarianOrigin(nil))
	if err != nil || p.Class != "barbarian" || p.HitDie != 12 || len(p.Proficiencies) != 7 || p.Order != "" || p.OrderEffect != nil {
		t.Fatalf("%v %+v", err, p)
	}
}

func TestClassOriginRejectsInvalidChoices(t *testing.T) {
	for name, tc := range map[string]struct {
		class string
		edit  func(*ClassOrigin)
	}{
		"Monk duplicate skill":              {"monk", func(o *ClassOrigin) { o.ClassSkills = []string{"acrobatics", "acrobatics"} }},
		"Monk third skill":                  {"monk", func(o *ClassOrigin) { o.ClassSkills = []string{"acrobatics", "insight", "history"} }},
		"Monk skill off the list":           {"monk", func(o *ClassOrigin) { o.ClassSkills = []string{"acrobatics", "perception"} }},
		"Monk class skill repeats Criminal": {"monk", func(o *ClassOrigin) { o.ClassSkills = []string{"acrobatics", "stealth"} }},
		"Monk without a tool":               {"monk", func(o *ClassOrigin) { o.Tool = "" }},
		"Monk with a gaming set":            {"monk", func(o *ClassOrigin) { o.Tool = "dice-set" }},
		"Monk tool repeats the background": {"monk", func(o *ClassOrigin) {
			o.Background, o.Tool, o.ClassSkills = "acolyte", "calligraphers-supplies", []string{"acrobatics", "history"}
		}},
		"Monk with an order":                 {"monk", func(o *ClassOrigin) { o.Order = "warden" }},
		"Fighter with a tool":                {"fighter", func(o *ClassOrigin) { o.Tool = "flute" }},
		"Fighter skill off the list":         {"fighter", func(o *ClassOrigin) { o.ClassSkills = []string{"acrobatics", "stealth"} }},
		"Fighter skill repeats Soldier":      {"fighter", func(o *ClassOrigin) { o.ClassSkills = []string{"athletics", "perception"} }},
		"Fighter one skill":                  {"fighter", func(o *ClassOrigin) { o.ClassSkills = []string{"history"} }},
		"Fighter with an order":              {"fighter", func(o *ClassOrigin) { o.Order = "protector" }},
		"Cleric without an order":            {"cleric", func(o *ClassOrigin) { o.Order = "" }},
		"Cleric with the Druid's order":      {"cleric", func(o *ClassOrigin) { o.Order = "warden" }},
		"Cleric skill repeats Acolyte":       {"cleric", func(o *ClassOrigin) { o.ClassSkills = []string{"insight", "medicine"} }},
		"Cleric skill off the list":          {"cleric", func(o *ClassOrigin) { o.ClassSkills = []string{"history", "arcana"} }},
		"Druid without an order":             {"druid", func(o *ClassOrigin) { o.Order = "" }},
		"Druid unknown order":                {"druid", func(o *ClassOrigin) { o.Order = "guardian" }},
		"Druid with the Cleric's order":      {"druid", func(o *ClassOrigin) { o.Order = "thaumaturge" }},
		"Druid skill repeats Sage":           {"druid", func(o *ClassOrigin) { o.ClassSkills = []string{"arcana", "nature"} }},
		"Druid three skills":                 {"druid", func(o *ClassOrigin) { o.ClassSkills = []string{"nature", "survival", "medicine"} }},
		"Druid with a tool choice":           {"druid", func(o *ClassOrigin) { o.Tool = "flute" }},
		"unsupported class":                  {"druid", func(o *ClassOrigin) { o.Class = "unknown" }},
		"unsupported species":                {"cleric", func(o *ClassOrigin) { o.Species = "dwarf" }},
		"species skill repeats a background": {"fighter", func(o *ClassOrigin) { o.SpeciesSkill = "athletics" }},
	} {
		if p, err := PreviewClassOrigin(classOrigin(tc.class, tc.edit)); err == nil {
			t.Errorf("%s: accepted %+v", name, p)
		}
	}
}

// The trait table matches the pinned class catalogues' skill and order choices.
func TestClassTraitsMatchCatalogue(t *testing.T) {
	for class, traits := range classTraitTable {
		raw, err := os.ReadFile("testdata/character-" + class + ".json")
		if err != nil {
			t.Fatal(err)
		}
		c, err := DecodeCharacterCatalogue(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		choices := map[string]CharacterRecord{}
		var root CharacterRecord
		for _, r := range c.Records {
			choices[r.ID] = r
			if r.ID == "srd-5.2.1:character/class/"+class {
				root = r
			}
		}
		skills := choices["srd-5.2.1:character/choice/"+class+"/skills"]
		var want []string
		for _, skill := range traits.skills {
			want = append(want, backgroundKey+"skills/"+skill)
		}
		if skills.Select != traits.classSkillCount() || !slices.Equal(skills.OptionKeys, want) {
			t.Errorf("%s skills: %d %v", class, skills.Select, skills.OptionKeys)
		}
		for _, tool := range traits.tools {
			if !slices.Contains(root.RequiredMechanics, backgroundKey+"tools/"+tool) && !slices.Contains(root.RequiredMechanics, backgroundKey+class+"/tools/"+tool) {
				t.Errorf("%s tools: %v", class, root.RequiredMechanics)
			}
		}
		if traits.toolChoice {
			tools := choices["srd-5.2.1:character/choice/monk/tools"]
			if tools.Select != 1 || !slices.Equal(tools.OptionKeys, []string{backgroundKey + "tools/any-artisans-tools", backgroundKey + "tools/any-musical-instrument"}) {
				t.Errorf("monk tools: %+v", tools)
			}
		}
		if traits.order != "" {
			order := choices["srd-5.2.1:character/choice/"+traits.order]
			if order.Select != 1 || len(order.OptionKeys) != len(traits.orders) {
				t.Errorf("%s order: %+v", class, order)
			}
			for name, o := range traits.orders {
				option := choices["srd-5.2.1:character/choice/"+class+"/"+name]
				for _, key := range append(prefixed("weapons/", o.weapons), prefixed("armor/", o.armor)...) {
					if !slices.Contains(option.RequiredMechanics, backgroundKey+key) {
						t.Errorf("%s %s: %s missing from %v", class, name, key, option.RequiredMechanics)
					}
				}
				if o.extraCantrips > 0 && !slices.ContainsFunc(option.RequiredMechanics, func(k string) bool { return strings.HasSuffix(k, "extra-cantrip") }) {
					t.Errorf("%s %s: %v", class, name, option.RequiredMechanics)
				}
			}
		}
	}
}

func prefixed(prefix string, ids []string) []string {
	out := []string{}
	for _, id := range ids {
		out = append(out, prefix+id)
	}
	return out
}
