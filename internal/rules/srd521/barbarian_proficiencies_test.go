package srd521

import (
	"slices"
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
