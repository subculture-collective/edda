package srd521

import "testing"

// steedDice rolls the listed faces.
type steedDice []int

func (d *steedDice) Intn(int) int {
	face := (*d)[0]
	*d = (*d)[1:]
	return face - 1
}

// The Otherworldly Steed by slot level (#919): it flies only from a level 4
// slot.
func TestSteedBySlot(t *testing.T) {
	for _, tc := range []struct{ slot, ac, hp, fly int }{{2, 12, 25, 0}, {3, 13, 35, 0}, {4, 14, 45, 60}, {9, 19, 95, 60}} {
		s, m, err := NewSteed("fey", "caster", "cast", tc.slot, 5, 13)
		if err != nil {
			t.Fatal(err)
		}
		if m.AC != tc.ac || m.HP.Average != tc.hp || m.Speeds["walk"] != 60 || m.Speeds["fly"] != tc.fly || s.SteedBonusAction().Name != "Fey Step" {
			t.Fatalf("slot %d: %+v %+v", tc.slot, m, s.SteedBonusAction())
		}
	}
	for _, bad := range []struct {
		kind string
		slot int
	}{{"fey", 1}, {"fey", 10}, {"dragon", 2}} {
		if _, _, err := NewSteed(bad.kind, "caster", "cast", bad.slot, 5, 13); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

// Otherworldly Slam uses the caster's spell attack and deals 1d8 plus the
// slot level of the type the steed's creature type gives (#919).
func TestSteedSlam(t *testing.T) {
	for kind, damage := range map[string]string{"celestial": "radiant", "fey": "psychic", "fiend": "necrotic"} {
		s, _, err := NewSteed(kind, "caster", "cast", 3, 5, 13)
		if err != nil {
			t.Fatal(err)
		}
		r, err := ResolveSummonAttack(s, 12, IncomingAttack{}, &steedDice{15, 4})
		if err != nil {
			t.Fatal(err)
		}
		if r.Outcome != "hit" || r.Damage != 7 || r.DamageType != damage {
			t.Fatalf("%s: %+v", kind, r)
		}
	}
}

// Faithful Steed (#869): a Paladin of level 5 or higher, without a slot, once.
func TestFaithfulSteedAccess(t *testing.T) {
	spell, _ := CohortSpellByID(FindSteedSpell)
	b := &Build{Class: "paladin", Features: &FeatureFixture{}, Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{}}}
	if reason := FaithfulSteedAccessReason(b, 5, spell, 0); reason != "" {
		t.Fatal(reason)
	}
	if FaithfulSteedAccessReason(b, 4, spell, 0) == "" || FaithfulSteedAccessReason(b, 5, spell, 2) == "" {
		t.Fatal("level 4 or a slot was accepted")
	}
	b.Features.FaithfulSteedSpent = 1
	if FaithfulSteedAccessReason(b, 5, spell, 0) == "" {
		t.Fatal("used twice")
	}
}
