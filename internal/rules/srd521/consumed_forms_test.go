package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// mutateForm applies one change to a copy of the pinned record.
func mutateForm(t *testing.T, form string, change func(*Monster)) error {
	t.Helper()
	m, _, err := FormRecord(form)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(m)
	var c Monster
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	change(&c)
	return consumedForms[form].matches(c)
}

// #1999 and #2001: the printed statistics are pinned; each deviation is
// refused on its own.
func TestConsumedFormStatistics(t *testing.T) {
	horse, _, err := FormRecord(RidingHorseForm)
	if err != nil {
		t.Fatal(err)
	}
	if horse.Sizes[0] != "large" || horse.Type != "beast" || horse.Alignment != "Unaligned" || horse.AC != 11 || horse.Initiative.Modifier != 1 || horse.HP != (MonsterHP{13, 2, 10, 2}) || horse.Speeds["walk"] != 60 || len(horse.Speeds) != 1 ||
		horse.Abilities["str"].Score != 16 || horse.Abilities["cha"].Modifier != -2 || horse.Senses.PassivePerception != 10 || len(horse.Languages) != 0 || horse.CR != "1/4" || horse.ProficiencyBonus != 2 {
		t.Fatalf("Riding Horse %+v", horse)
	}
	commoner, _, err := FormRecord(CommonerForm)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(commoner.Sizes, []string{"medium", "small"}) || commoner.Type != "humanoid" || commoner.Alignment != "Neutral" || commoner.AC != 10 || commoner.HP != (MonsterHP{4, 1, 8, 0}) || commoner.Speeds["walk"] != 30 ||
		!slices.Equal(commoner.Gear, []string{"Club"}) || !slices.Equal(commoner.Languages, []string{"Common"}) || commoner.CR != "0" || commoner.ProficiencyBonus != 2 {
		t.Fatalf("Commoner %+v", commoner)
	}
	for _, a := range commoner.Abilities {
		if a != (MonsterAbility{10, 0, 0}) {
			t.Fatalf("Commoner ability %+v", a)
		}
	}
	// A bounded form grants no catalogue support to the rest of the record.
	if horse.Available() || commoner.Available() {
		t.Fatal("form promoted catalogue support")
	}

	for name, tc := range map[string]struct {
		form   string
		change func(*Monster)
	}{
		"horse familiar Celestial type": {RidingHorseForm, func(m *Monster) { m.Type = "celestial" }},
		"horse Phantom Steed speed":     {RidingHorseForm, func(m *Monster) { m.Speeds["walk"] = 100 }},
		"horse extra fly speed":         {RidingHorseForm, func(m *Monster) { m.Speeds["fly"] = 60 }},
		"horse proficiency":             {RidingHorseForm, func(m *Monster) { m.ProficiencyBonus = 3 }},
		"horse skill proficiency":       {RidingHorseForm, func(m *Monster) { m.Skills = map[string]int{"perception": 2} }},
		"horse Hit Points":              {RidingHorseForm, func(m *Monster) { m.HP.Average = 14 }},
		"horse Strength":                {RidingHorseForm, func(m *Monster) { m.Abilities["str"] = MonsterAbility{18, 4, 4} }},
		"horse size":                    {RidingHorseForm, func(m *Monster) { m.Sizes = []string{"huge"} }},
		"horse language":                {RidingHorseForm, func(m *Monster) { m.Languages = []string{"Common"} }},
		"commoner Beast type":           {CommonerForm, func(m *Monster) { m.Type = "beast" }},
		"commoner Hit Points 13":        {CommonerForm, func(m *Monster) { m.HP = MonsterHP{13, 2, 10, 2} }},
		"commoner class feature": {CommonerForm, func(m *Monster) {
			m.Traits = append(m.Traits, MonsterMechanic{Key: "trait/second-wind", Name: "Second Wind"})
		}},
		"commoner bonus action": {CommonerForm, func(m *Monster) { m.BonusActions = []MonsterAction{{ID: "second-wind"}} }},
		"commoner speed":        {CommonerForm, func(m *Monster) { m.Speeds["walk"] = 40 }},
		"commoner no Training":  {CommonerForm, func(m *Monster) { m.Traits = nil }},
		"commoner only Medium":  {CommonerForm, func(m *Monster) { m.Sizes = []string{"medium"} }},
	} {
		if err := mutateForm(t, tc.form, tc.change); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, _, err := FormRecord("wolf"); err == nil {
		t.Error("unknown form accepted")
	}
}

// #2001: a snapshot is the pinned revision at a listed size with the printed
// average Hit Points.
func TestConsumedFormSnapshot(t *testing.T) {
	_, revision, _ := FormRecord(CommonerForm)
	for _, size := range []string{"medium", "small"} {
		s, err := NewFormSnapshot(CommonerForm, revision, size)
		if err != nil || s.Type != "humanoid" || s.HP != 4 || s.AC != 10 || s.Speed != 30 || s.Size != size {
			t.Fatalf("snapshot %+v %v", s, err)
		}
	}
	_, horseRevision, _ := FormRecord(RidingHorseForm)
	if s, err := NewFormSnapshot(RidingHorseForm, horseRevision, "large"); err != nil || s.Type != "beast" || s.HP != 13 || s.Speed != 60 {
		t.Fatalf("horse snapshot %+v %v", s, err)
	}
	for name, args := range map[string][3]string{
		"stale revision":     {CommonerForm, "commoner-v1:stale", "medium"},
		"other form's pin":   {CommonerForm, horseRevision, "medium"},
		"unlisted size":      {CommonerForm, revision, "large"},
		"horse small":        {RidingHorseForm, horseRevision, "small"},
		"unknown form":       {"skeleton", revision, "medium"},
		"empty revision":     {CommonerForm, "", "medium"},
		"revision of a size": {CommonerForm, revision, ""},
	} {
		if _, err := NewFormSnapshot(args[0], args[1], args[2]); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// #2000 and #2003: the one attack rolls the printed bonus, 5-foot reach and
// damage from the injected dice, and nothing without an actual target.
func TestConsumedFormAttacks(t *testing.T) {
	for _, tc := range []struct {
		form, action, weapon string
		bonus, damageRoll    int
		damage               int
	}{
		{RidingHorseForm, "hooves", "Hooves", 5, 7, 11}, // injected 8, +3
		{CommonerForm, "club", "Club", 2, 3, 4},         // injected 4, no Strength bonus
	} {
		t.Run(tc.form, func(t *testing.T) {
			m, version, err := FormRecord(tc.form)
			if err != nil {
				t.Fatal(err)
			}
			if a := m.Actions[0]; len(m.Actions) != 1 || a.Attack.Reach != 5 || a.Attack.Kind != "melee" {
				t.Fatalf("actions %+v", m.Actions)
			}
			p := FormProfile{tc.form, version, tc.action}
			r, err := ResolveFormAttack(p, 12, IncomingAttack{}, &banditTestDice{values: []int{14, tc.damageRoll}})
			if err != nil || r.Outcome != "hit" || r.Weapon != tc.weapon || r.Modifier.Value != tc.bonus || r.Damage != tc.damage || r.DamageType != "bludgeoning" || len(r.DamageDice) != 1 || r.DamageDice[0] != tc.damageRoll+1 || r.SourceIDs[0] != m.ID {
				t.Fatalf("hit %+v %v", r, err)
			}
			// A natural 20 doubles the die and adds the fixed modifier once.
			crit, err := ResolveFormAttack(p, 30, IncomingAttack{}, &banditTestDice{values: []int{19, tc.damageRoll, 0}})
			if err != nil || crit.Outcome != "critical-hit" || len(crit.DamageDice) != 2 || crit.Damage != tc.damage+1 {
				t.Fatalf("critical %+v %v", crit, err)
			}
			if miss, err := ResolveFormAttack(p, 30, IncomingAttack{}, &banditTestDice{values: []int{0}}); err != nil || miss.Outcome != "miss" || miss.Damage != 0 {
				t.Fatalf("miss %+v %v", miss, err)
			}
			// Nothing rolls without an actual target, dice, revision or action.
			for name, bad := range map[string]struct {
				p  FormProfile
				ac int
			}{
				"no target":       {p, 0},
				"stale revision":  {FormProfile{tc.form, "stale", tc.action}, 12},
				"other action":    {FormProfile{tc.form, version, "multiattack"}, 12},
				"no action":       {FormProfile{tc.form, version, ""}, 12},
				"unknown form":    {FormProfile{"wolf", version, tc.action}, 12},
				"negative target": {p, -1},
			} {
				d := &banditTestDice{}
				if _, err := ResolveFormAttack(bad.p, bad.ac, IncomingAttack{}, d); err == nil || d.calls != 0 {
					t.Errorf("%s rolled: %v", name, err)
				}
			}
			if _, err := ResolveFormAttack(p, 12, IncomingAttack{}, nil); err == nil {
				t.Error("rolled without dice")
			}
			if _, err := ResolveFormAttack(p, 12, IncomingAttack{}, &banditTestDice{values: []int{14, 20}}); err == nil {
				t.Error("out-of-range damage die accepted")
			}
		})
	}
	// Each altered attack is refused on its own.
	for name, tc := range map[string]struct {
		form   string
		change func(*MonsterAttack)
	}{
		"horse reach 10":   {RidingHorseForm, func(a *MonsterAttack) { a.Reach = 10 }},
		"horse bonus":      {RidingHorseForm, func(a *MonsterAttack) { a.Bonus = 6 }},
		"horse damage 9":   {RidingHorseForm, func(a *MonsterAttack) { a.Damage.Modifier, a.Damage.Average = 4, 8 }},
		"horse ranged":     {RidingHorseForm, func(a *MonsterAttack) { a.Kind = "ranged" }},
		"commoner reach":   {CommonerForm, func(a *MonsterAttack) { a.Reach = 10 }},
		"commoner Str +":   {CommonerForm, func(a *MonsterAttack) { a.Damage.Modifier = 3 }},
		"commoner d6":      {CommonerForm, func(a *MonsterAttack) { a.Damage.Sides = 6 }},
		"commoner slashes": {CommonerForm, func(a *MonsterAttack) { a.DamageType = "slashing" }},
	} {
		if err := mutateForm(t, tc.form, func(m *Monster) { tc.change(m.Actions[0].Attack) }); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for name, tc := range map[string]struct {
		form   string
		change func(*Monster)
	}{
		"horse two attacks":    {RidingHorseForm, func(m *Monster) { m.Actions = append(m.Actions, m.Actions[0]) }},
		"commoner two attacks": {CommonerForm, func(m *Monster) { m.Actions = append(m.Actions, m.Actions[0]) }},
	} {
		if err := mutateForm(t, tc.form, tc.change); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// #2002: Training is the GM's one skill, never a player's, a second skill or
// an inferred default.
func TestCommonerTraining(t *testing.T) {
	training, err := ResolveCommonerTraining([]string{"athletics"}, true)
	if err != nil {
		t.Fatal(err)
	}
	mod, advantage, err := training.Check("athletics")
	if err != nil || !advantage || mod.Value != 2 || len(mod.Derivation) != 2 {
		t.Fatalf("trained check %+v %v %v", mod, advantage, err)
	}
	// Every other check has the ability modifier alone and no Advantage.
	for _, skill := range []string{"stealth", "perception", "arcana", "persuasion"} {
		mod, advantage, err := training.Check(skill)
		if err != nil || advantage || mod.Value != 0 || len(mod.Derivation) != 1 {
			t.Errorf("%s: %+v %v %v", skill, mod, advantage, err)
		}
	}
	for name, tc := range map[string]struct {
		skills []string
		gm     bool
	}{
		"player choice":  {[]string{"athletics"}, false},
		"second skill":   {[]string{"athletics", "stealth"}, true},
		"no choice":      {nil, true},
		"empty choice":   {[]string{""}, true},
		"unknown skill":  {[]string{"strength"}, true},
		"repeated skill": {[]string{"athletics", "athletics"}, true},
	} {
		if _, err := ResolveCommonerTraining(tc.skills, tc.gm); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, _, err := training.Check("strength"); err == nil || !strings.Contains(err.Error(), "unknown skill") {
		t.Errorf("ability name as a skill: %v", err)
	}
	if _, _, err := (CommonerTraining{}).Check("athletics"); err == nil {
		t.Error("untrained value produced a check")
	}
}

// The stat block of a trained Commoner lists the skill, and so does that of its copy.
// Nothing else has a Training.
func TestTrainedCommonerStatBlock(t *testing.T) {
	_, version, err := FoeRecord(CommonerForm)
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]FoeStatBlock{
		"commoner":       {Slug: CommonerForm, Version: version, Training: "animal-handling"},
		"its simulacrum": {Slug: CommonerForm, Version: version, Training: "animal-handling", Copy: 2},
	} {
		m, err := p.Record()
		if err != nil || len(m.Skills) != 1 || m.Skills["animal-handling"] != 2 {
			t.Errorf("%s: %v, %v", name, m.Skills, err)
		}
	}
	if m, _, _ := FoeRecord(CommonerForm); len(m.Skills) != 0 {
		t.Errorf("the training stayed on the source record: %v", m.Skills)
	}
	_, wight, err := FoeRecord(FoeWight)
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]FoeStatBlock{
		"a wight":       {Slug: FoeWight, Version: wight, Training: "stealth"},
		"unknown skill": {Slug: CommonerForm, Version: version, Training: "strength"},
	} {
		if _, err := p.Record(); err == nil {
			t.Errorf("%s was trained", name)
		}
	}
	if m, trained, err := (CommonerTraining{"stealth"}).Trained(Monster{Name: "Frog"}); err != nil || trained || m.Skills != nil {
		t.Errorf("a commoner that is a frog now: %+v, %v, %v", m, trained, err)
	}
}
