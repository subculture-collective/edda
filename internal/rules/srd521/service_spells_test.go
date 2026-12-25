package srd521

import (
	"slices"
	"strings"
	"testing"
)

// A jewel worth 1,000 GP and ruby worth 1,500 GP are consumed. The slot decides how long a
// Planar Binding lasts, and Simulacrum lasts until it is dispelled.
func TestServiceSpellContracts(t *testing.T) {
	const day = 24 * 60 * 60
	binding, ok := StorySpellByID(PlanarBindingSpell)
	if !ok || !binding.Serves || !binding.Lasts() || binding.Dispelled || binding.Once {
		t.Fatalf("%+v", binding)
	}
	for slot, days := range map[int]int{5: 1, 6: 10, 7: 30, 8: 180, 9: 366} {
		if got := binding.Span("", slot, false); got != days*day {
			t.Errorf("level %d lasts %d seconds, want %d days", slot, got, days)
		}
	}
	copied, ok := StorySpellByID(SimulacrumSpell)
	if !ok || !copied.Serves || !copied.Dispelled || !copied.Once || copied.Span("", 9, false) != 0 {
		t.Fatalf("%+v", copied)
	}
	for id, want := range map[string]int{PlanarBindingSpell: 1000, SimulacrumSpell: 1500} {
		if needs := spellComponentNeeds[id]; len(needs) != 1 || needs[0].gp != want || needs[0].count != 1 {
			t.Errorf("%s needs %+v", id, needs)
		}
		if ContingencyHolds(id) {
			t.Errorf("Contingency holds %s", id)
		}
	}
	ids := func(s StorySpell) (out []string) {
		for _, c := range s.Uses(false) {
			out = append(out, c.ID)
			if !c.Slotless || !StoryUse(c.ID) {
				t.Errorf("%s: %+v", s.ID, c)
			}
		}
		return out
	}
	if got := ids(binding); !slices.Equal(got, []string{StoryOrder, StoryEnd}) {
		t.Errorf("Planar Binding offers %v", got)
	}
	if got := ids(copied); !slices.Equal(got, []string{StoryOrder, StoryRepair}) {
		t.Errorf("Simulacrum offers %v", got)
	}
}

// Planar Binding takes a Celestial, an Elemental, a Fey or a Fiend, and Simulacrum a Beast
// or a Humanoid. Neither takes a swarm.
func TestServesReason(t *testing.T) {
	for _, x := range []struct{ slug, binding, simulacrum string }{
		{"sprite", "", "Sprite is no Beast or Humanoid"},
		{"imp", "", "no Beast or Humanoid"},
		{"cat", "Cat is no Celestial, Elemental, Fey or Fiend", ""},
		{"commoner", "no Celestial, Elemental, Fey or Fiend", ""},
		{"skeleton", "no Celestial", "no Beast"},
		{"stone-golem", "no Celestial", "no Beast"},
		{"swarm-of-rats", "Planar Binding takes one", "Simulacrum takes one"},
	} {
		own, _, err := FoeRecord(x.slug)
		if err != nil {
			t.Fatal(err)
		}
		for spell, want := range map[string]string{PlanarBindingSpell: x.binding, SimulacrumSpell: x.simulacrum} {
			if got := ServesReason(spell, own.Name, own); (got == "") != (want == "") || !strings.Contains(got, want) {
				t.Errorf("%s on a %s: %q, want %q", spell, x.slug, got, want)
			}
		}
	}
}

// A simulacrum has the statistics of the original with half its Hit Point maximum, and is
// a Construct. Its attacks are the original's.
func TestSimulacrumOfACreature(t *testing.T) {
	const caster, cast = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	for _, x := range []struct {
		slug, size string
		from, hp   int
	}{{"commoner", "medium", 4, 2}, {"commoner", "small", 5, 2}, {"cat", "tiny", 2, 1}, {"cat", "tiny", 1, 1}, {"brown-bear", "large", 22, 11}} {
		s, m, err := NewSimulacrum(x.slug, x.size, x.from, caster, cast)
		if err != nil {
			t.Fatal(err)
		}
		own, _, _ := FoeRecord(x.slug)
		if m.Type != "construct" || m.HP.Average != x.hp || s.MaxHP != x.hp || m.AC != own.AC || !slices.Equal(m.Sizes, []string{x.size}) || len(m.Actions) != len(own.Actions) {
			t.Errorf("a copy of a %s of %d: %+v", x.slug, x.from, m)
		}
		if !s.Serves() || !s.Copied() || !s.SharesInitiative() || !s.Commanded() || s.Attacks() || s.Released() || !s.Controls(caster, 1<<30) || s.Controls(cast, 0) || !SpokenOrder(s.Source) || CommandFeet(s.Source) != ServantCommandFeet {
			t.Errorf("%+v", s)
		}
		if roster, err := s.Roster().Record(); err != nil || roster.Type != "construct" || roster.HP.Average != x.hp {
			t.Errorf("%+v, %v", roster, err)
		}
	}
	m, _ := FoeStatBlock{Slug: "commoner", Version: foeVersion(t, "commoner"), Copy: 2}.Record()
	if len(m.Actions) == 0 || m.Actions[0].Name != "Club" {
		t.Errorf("%+v", m.Actions)
	}
	for _, bad := range []struct{ slug, size string }{{"skeleton", "medium"}, {"sprite", "tiny"}, {"cat", "large"}, {"swarm-of-rats", "medium"}, {"", "medium"}} {
		if s, _, err := NewSimulacrum(bad.slug, bad.size, 10, caster, cast); err == nil {
			t.Errorf("%+v", s)
		}
	}
}

// A bound creature keeps its own statistics and is under control until its time is up. One
// that was freed in a fight takes no more orders.
func TestBoundCreature(t *testing.T) {
	const caster, cast = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	s, err := NewBoundCreature("sprite", caster, cast, 100)
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.Record()
	own, _, _ := FoeRecord("sprite")
	if err != nil || m.Type != own.Type || m.HP != own.HP || !s.Bound() || s.SharesInitiative() || !s.Controls(caster, 99) || s.Controls(caster, 100) || !SpokenOrder(s.Source) {
		t.Fatalf("%+v, %+v, %v", s, m, err)
	}
	s.Command = SummonCommandAttack
	if !s.Attacks() || s.Validate() != nil {
		t.Fatalf("%+v", s)
	}
	s.Release()
	if s.Attacks() || !s.Released() || s.Validate() != nil {
		t.Fatalf("%+v", s)
	}
	if s, err := NewBoundCreature("sprite", caster, cast, 0); err == nil {
		t.Errorf("%+v", s)
	}
	for _, bad := range []Summon{
		{Profile: SummonProfile, Kind: s.Kind, Version: s.Version, Source: PlanarBindingSpell, CasterID: caster, CastID: cast, ControlledUntil: 5, MaxHP: 3},
		{Profile: SummonProfile, Kind: s.Kind, Version: s.Version, Source: AnimateDeadSpell, CasterID: caster, CastID: cast, ControlledUntil: 5, Stays: true},
	} {
		if bad.Validate() == nil {
			t.Errorf("%+v", bad)
		}
	}
}

func foeVersion(t *testing.T, slug string) string {
	t.Helper()
	_, version, err := FoeRecord(slug)
	if err != nil {
		t.Fatal(err)
	}
	return version
}
