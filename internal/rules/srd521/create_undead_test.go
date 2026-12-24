package srd521

import (
	"encoding/json"
	"testing"
)

// Create Undead (#1586, #1588, #1589): the slot sets which undead rise and how
// many, only the corpse of a Medium or Small Humanoid rises, and control lasts 24
// hours unless a later casting renews it before it ends.
func TestCreateUndeadSummons(t *testing.T) {
	for kind, want := range map[string][6]int{FoeGhoul: {0, 3, 4, 5, 6, 0}, FoeGhast: {0, 0, 0, 2, 3, 0}, FoeWight: {0, 0, 0, 2, 3, 0}, FoeMummy: {0, 0, 0, 0, 2, 0}, FoeSkeleton: {}} {
		for i, n := range want {
			if got := CreateUndeadCount(kind, i+5); got != n {
				t.Errorf("a level %d slot raises %d of %s, not %d", i+5, got, kind, n)
			}
		}
	}
	for choice, kind := range map[string]string{"": FoeGhoul, RaiseGhasts: FoeGhast, RaiseWights: FoeWight, RaiseMummies: FoeMummy} {
		if UndeadKind(choice) != kind {
			t.Errorf("%q raises %s", choice, UndeadKind(choice))
		}
	}

	corpse := AnimateRemains{Profile: AnimateRemainsProfile, Remains: "corpse", Type: "humanoid", Size: "small"}
	for kind, hp := range map[string]int{FoeGhoul: 22, FoeGhast: 36, FoeWight: 82, FoeMummy: 58} {
		s, m, err := NewCreateUndeadSummon(corpse, kind, "wizard", "cast", 100)
		if err != nil || m.HP.Average != hp || s.ControlledUntil != 100+AnimateDeadControlSeconds || !s.Raised() || !s.Controls("wizard", 200) {
			t.Fatalf("%s: %+v %d %v", kind, s, m.HP.Average, err)
		}
		block := s.Roster()
		if _, err := block.Record(); err != nil || block.Slug != kind {
			t.Fatalf("%s stat block: %+v %v", kind, block, err)
		}
		raw, _ := json.Marshal(s)
		if got, err := DecodeSummon(raw); err != nil || *got != s {
			t.Fatalf("decode: %+v %v", got, err)
		}
		stale := s
		stale.Version = "stale"
		raw, _ = json.Marshal(stale)
		if _, err := DecodeSummon(raw); err == nil {
			t.Fatalf("accepted a stale %s", kind)
		}
		// The Skeleton of Animate Dead has its own record.
		wrong := s
		wrong.Source = AnimateDeadSpell
		if wrong.Validate() == nil {
			t.Fatalf("Animate Dead made a %s", kind)
		}
	}
	for name, change := range map[string]func(*AnimateRemains){
		"bones":  func(r *AnimateRemains) { r.Remains = "bones" },
		"large":  func(r *AnimateRemains) { r.Size = "large" },
		"beast":  func(r *AnimateRemains) { r.Type = "beast" },
		"undead": func(r *AnimateRemains) { r.Type = "undead" },
	} {
		r := corpse
		change(&r)
		if _, _, err := NewCreateUndeadSummon(r, FoeGhoul, "wizard", "cast", 100); err == nil {
			t.Errorf("raised %s", name)
		}
	}
	if _, _, err := NewCreateUndeadSummon(corpse, FoeSkeleton, "wizard", "cast", 100); err == nil {
		t.Error("raised a Skeleton")
	}
	skeleton, _, err := NewAnimateDeadSummon(corpse, "wizard", "cast", 100)
	if err != nil || skeleton.Roster() != nil {
		t.Errorf("Animate Dead's creature has a roster stat block: %v", err)
	}
}

// Reasserting control names up to three creatures of any kind, or as many Ghouls
// as the slot raises.
func TestCreateUndeadReassertion(t *testing.T) {
	kinds := func(kind string, n int, more ...string) []string {
		for range n {
			more = append(more, kind)
		}
		return more
	}
	for _, c := range []struct {
		kinds []string
		slot  int
		want  bool
	}{
		{kinds(FoeGhoul, 1), 5, false},
		{kinds(FoeGhoul, 3), 6, true},
		{kinds(FoeGhoul, 4), 6, false},
		{kinds(FoeMummy, 2, FoeGhoul), 6, true},
		{kinds(FoeGhoul, 6), 9, true},
		{kinds(FoeGhoul, 7), 9, false},
		{kinds(FoeGhoul, 3, FoeWight), 9, false},
	} {
		if got := CreateUndeadReasserts(c.kinds, c.slot); got != c.want {
			t.Errorf("a level %d slot over %v: %t", c.slot, c.kinds, got)
		}
	}
}

func TestNight(t *testing.T) {
	for clock, want := range map[int]bool{0: true, 6*3600 - 1: true, 6 * 3600: false, 18*3600 - 1: false, 18 * 3600: true, 24*3600 + 12*3600: false, 24*3600 + 23*3600: true} {
		if Night(clock) != want {
			t.Errorf("second %d is night: %t", clock, !want)
		}
	}
}

func TestUndeadCommand(t *testing.T) {
	for entry, want := range map[string]struct {
		spell, command string
		ok             bool
	}{
		"attack":                 {AnimateDeadSpell, "attack", true},
		"dodge":                  {AnimateDeadSpell, "dodge", true},
		"create-undead:attack":   {CreateUndeadSpell, "attack", true},
		"create-undead:dodge":    {CreateUndeadSpell, "dodge", true},
		"animate-objects:attack": {AnimateObjectsSpell, "attack", true},
		"animate-objects:dodge":  {AnimateObjectsSpell, "dodge", true},
		"animate-objects":        {},
		"animate-dead:attack":    {},
		"create-undead":          {},
		"create-undead:guard":    {},
		"fireball:attack":        {},
		"":                       {},
	} {
		spell, command, ok := UndeadCommand(entry)
		if ok != want.ok || ok && (spell != want.spell || command != want.command) {
			t.Errorf("%q: %s %s %t", entry, spell, command, ok)
		}
	}
	if CommandFeet(AnimateDeadSpell) != 60 || CommandFeet(CreateUndeadSpell) != 120 || CommandFeet("fireball") != 0 {
		t.Error("command distances")
	}
}
