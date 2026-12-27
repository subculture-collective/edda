package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

// polymorphedInto is a supported character's sheet, in its own shape and in form.
func polymorphedInto(t *testing.T, concept, background, form string) (own, shaped *CharacterSheet, stats []byte) {
	t.Helper()
	return shapedInto(t, concept, background, "", form)
}

// shapedInto is polymorphedInto for the shape that a spell gives.
func shapedInto(t *testing.T, concept, background, spell, form string) (own, shaped *CharacterSheet, stats []byte) {
	t.Helper()
	creation, err := SupportedBuildForConcept(concept, background)
	if err != nil {
		t.Fatal(err)
	}
	if stats, err = creation.Stats(); err != nil {
		t.Fatal(err)
	}
	if own, err = Project(stats, 1, 8, 10, 0); err != nil {
		t.Fatal(err)
	}
	f, err := ShapeFormRecord(form)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]map[string]any
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	envelope["srd521"]["polymorph"] = Polymorphed{Spell: spell, Cast: "cast", Caster: "caster", Form: f.Slug, Revision: f.Revision, Until: 32400}
	if stats, err = json.Marshal(envelope); err != nil {
		t.Fatal(err)
	}
	if shaped, err = Project(stats, 1, 8, 10, 0); err != nil {
		t.Fatal(err)
	}
	return own, shaped, stats
}

func TestPolymorphReplacesTheStatistics(t *testing.T) {
	own, wolf, stats := polymorphedInto(t, "Human Cleric", "Acolyte", "wolf")
	f, _ := BeastFormRecord("wolf")
	for name, a := range wolf.Abilities {
		want := f.Monster.Abilities[abilityKey(name)]
		if a.Score != want.Score || a.Modifier.Value != want.Modifier || wolf.Saves[name].Value != want.Save {
			t.Errorf("%s: %+v, save %d", name, a, wolf.Saves[name].Value)
		}
	}
	if wolf.Skills["perception"].Value != f.Monster.Skills["perception"] || wolf.Skills["arcana"].Value != f.Monster.Abilities["int"].Modifier {
		t.Errorf("skills: Perception %d, Arcana %d", wolf.Skills["perception"].Value, wolf.Skills["arcana"].Value)
	}
	if wolf.Defenses["armor-class"].Value != f.Monster.AC || wolf.WalkingSpeed() != 40 || wolf.Proficiency.Value != 2 || wolf.PassivePerception.Value.Value != f.Monster.Senses.PassivePerception {
		t.Errorf("AC %d, Speed %d", wolf.Defenses["armor-class"].Value, wolf.WalkingSpeed())
	}
	// It keeps its Hit Points and Hit Point Dice, and casts nothing.
	if wolf.HP.Value != own.HP.Value || wolf.Spellcasting == nil || len(wolf.Spellcasting.Spells) != 0 || len(own.Spellcasting.Spells) == 0 {
		t.Errorf("HP %+v, spells %+v", wolf.HP, wolf.Spellcasting)
	}
	if len(wolf.Resources) != len(own.Resources) {
		t.Errorf("%d resources, %d in its own shape", len(wolf.Resources), len(own.Resources))
	}
	if CharacterSize(stats) != "medium" {
		t.Errorf("size %q", CharacterSize(stats))
	}
	plays := []string{}
	for _, c := range wolf.Capabilities {
		if c.Playable {
			plays = append(plays, c.ID)
		}
	}
	if strings.Join(plays, " ") != "form-attack:bite" {
		t.Errorf("a wolf can use %v", plays)
	}
	// The spell slots and features come back with its own shape.
	if HasFeat(wolf, "magic-initiate-cleric") || HasSpeciesTrait(wolf, "resourceful") {
		t.Error("a wolf has the character's feats or species traits")
	}
}

func TestPolymorphedCharacterIsShifted(t *testing.T) {
	_, _, stats := polymorphedInto(t, "Human Cleric", "Acolyte", "giant-ape")
	b := readBuild(stats)
	if !Shifted(b, 0) || PolymorphShape(b) == nil || PolymorphShape(b).Slug != "giant-ape" || CharacterSize(stats) != "huge" {
		t.Errorf("shape %+v", PolymorphShape(b))
	}
	b.Features = &FeatureFixture{WildShape: &WildShapeState{Form: "wolf", Revision: beastRevision(t, "wolf"), StartedAt: 0, Until: 10}}
	if ActiveWildShape(b, 5) != nil {
		t.Error("a Wild Shape shows under Polymorph")
	}
	b.Polymorph = nil
	if ActiveWildShape(b, 5) == nil || !Shifted(b, 5) || Shifted(b, 20) {
		t.Error("Wild Shape doesn't come back")
	}
}

func TestPolymorphLimits(t *testing.T) {
	for _, x := range []struct {
		form, limit string
		ok          bool
	}{
		{"tyrannosaurus-rex", "8", true},
		{"tyrannosaurus-rex", "7", false},
		{"wolf", "1/4", true},
		{"wolf", "1/8", false},
		{"rat", "0", true},
		{"brown-bear", PolymorphLimit(1), true},
		{"polar-bear", PolymorphLimit(1), false},
		{"swarm-of-bats", "30", false},
		{"dragon", "30", false},
	} {
		if reason := PolymorphReason(x.form, "Foe", x.limit); (reason == "") != x.ok {
			t.Errorf("%s up to %s: %q", x.form, x.limit, reason)
		}
	}
	s := polymorphChoices(PolymorphSpell)
	if len(s) != 84 || s[0].ID != "tyrannosaurus-rex" || s[0].Label != "Tyrannosaurus Rex (CR 8, 136 Hit Points)" {
		t.Errorf("%d choices, the first %+v", len(s), s[0])
	}
	if polymorphChoices(FlySpell) != nil {
		t.Error("another spell offers shapes")
	}
}

func TestPolymorphedCreatureKeepsTypeAndHitPoints(t *testing.T) {
	own, _, err := FoeRecord(FoeWight)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := BeastFormRecord("frog")
	p := &Polymorphed{Form: "frog", Revision: f.Revision}
	block, err := p.Block(own)
	if err != nil {
		t.Fatal(err)
	}
	m, err := block.Record()
	if err != nil || m.Type != "undead" || m.HP.Average != 82 || m.AC != f.Monster.AC || len(m.Resistances) != 0 {
		t.Errorf("%s, %d HP, AC %d, %v", m.Type, m.HP.Average, m.AC, err)
	}
	p.Revision = "frog-form-v1:old"
	if _, err := p.Block(own); err == nil {
		t.Error("an old revision still has a shape")
	}
	if _, err := (*Polymorphed)(nil).Shape(); err == nil {
		t.Error("no spell has a shape")
	}
}

func TestParseFormAttack(t *testing.T) {
	for _, x := range []struct {
		entry, action string
		knock, ok     bool
	}{{"bite", "bite", false, true}, {"multiattack+knock-out", "multiattack", true, true}, {"", "", false, false}, {"bite+other", "bite", true, false}} {
		action, _, knock, ok := ParseFormAttack(x.entry)
		if ok != x.ok || ok && (action != x.action || knock != x.knock) {
			t.Errorf("%q: %q %v %v", x.entry, action, knock, ok)
		}
	}
}
