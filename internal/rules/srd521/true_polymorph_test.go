package srd521

import (
	"slices"
	"strings"
	"testing"
)

// The new creature can't be larger or of a higher Challenge Rating than what it was.
func TestTruePolymorphLimits(t *testing.T) {
	record := func(slug string) CreatureForm {
		t.Helper()
		f, err := ShapeFormRecord(slug)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, x := range []struct{ form, limit, want string }{
		{"owl", "1", ""},
		{"giant-toad", "1", ""},
		{"wight", "2", "Ash can't become a Wight, which has Challenge Rating 3: 2 is the highest for it."},
		{"lich", "20", "21"},
		{"stone-golem", "20", ""},
	} {
		if got := TrueShapeReason(record(x.form), "Ash", x.limit); (got == "") != (x.want == "") || !strings.Contains(got, x.want) {
			t.Errorf("%s at %s: %q, want %q", x.form, x.limit, got, x.want)
		}
	}
	for _, x := range []struct{ form, object, size, want string }{
		{"owl", "tiny", "tiny", ""},
		{"owl", "gargantuan", "tiny", ""},
		{"wight", "tiny", "", "Wight is larger than the object: a Tiny object can become a Tiny creature at most."},
		{"bandit", "small", "small", ""},
		{"bandit", "huge", "medium", ""},
		{"stone-golem", "gargantuan", "", "Stone Golem has Challenge Rating 10, and an object can become a creature of 9 at most."},
		{"clay-golem", "large", "large", ""},
	} {
		size, err := TrueAnimateSize(record(x.form), x.object)
		if size != x.size || (err == nil) != (x.want == "") || err != nil && err.Error() != x.want {
			t.Errorf("a %s object into %s: %q, %v", x.object, x.form, size, err)
		}
	}
	if names := TrueShapeNames(TrueAnimateCR); !slices.Contains(names, "Owl") || !slices.Contains(names, "Clay Golem") || slices.Contains(names, "Stone Golem") {
		t.Errorf("%v", names)
	}
	if HigherLimit("1/4", "1/8") != "1/4" || HigherLimit("1/2", "7") != "7" {
		t.Error("the higher limit")
	}
}

// A creature made of an object obeys its caster for an hour, and has the size that the
// object allows.
func TestTransformedObject(t *testing.T) {
	const caster, cast = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	s, m, err := NewTransformedObject("bandit", "small", caster, cast, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Transformed() || s.Animated() || !s.Controls(caster, 3699) || s.Controls(caster, 3700) || !slices.Equal(m.Sizes, []string{"small"}) || s.Roster() == nil || s.Roster().Slug != "bandit" || CommandFeet(s.Source) != TrueCommandFeet || !SpokenOrder(s.Source) {
		t.Errorf("%+v, %v", s, m.Sizes)
	}
	s.Size = "large"
	if _, err := s.Record(); err == nil {
		t.Error("a Large Bandit")
	}
	if _, _, err := NewTransformedObject("wight", "tiny", caster, cast, 100); err == nil {
		t.Error("a Tiny object becomes a Wight")
	}
}

// Once its caster has concentrated for the whole duration, only True Polymorph lasts.
func TestTruePolymorphLasts(t *testing.T) {
	bottle := &ShapedObject{Name: "glass bottle", Size: "tiny", AC: 13, HP: 2}
	made, came := &Polymorphed{Spell: TruePolymorphSpell, Until: 3600, Object: bottle}, &Polymorphed{Spell: TruePolymorphSpell, Until: 3600, Form: "owl", Object: &ShapedObject{Name: "old boot", Size: "tiny"}}
	if made.Lasting(3599) || !made.Lasting(3600) || (&Polymorphed{Spell: TruePolymorphSpell}).Lasting(3600) || (&Polymorphed{Until: 3600}).Lasting(3600) || (&Polymorphed{Spell: ShapechangeSpell, Until: 3600}).Lasting(3600) {
		t.Error("what lasts")
	}
	if !made.IsObject() || made.WasObject() || came.IsObject() || !came.WasObject() || (*Polymorphed)(nil).IsObject() {
		t.Error("which one is the object")
	}
	if made.Object.Is() != "a glass bottle" || made.Object.Facts() != "Tiny, AC 13, 2 Hit Points" || came.Object.Is() != "an old boot" || came.Object.Facts() != "Tiny" {
		t.Errorf("%s (%s), %s (%s)", made.Object.Is(), made.Object.Facts(), came.Object.Is(), came.Object.Facts())
	}
}
