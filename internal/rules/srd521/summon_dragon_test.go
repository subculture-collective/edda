package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func draconicSpirit(t *testing.T, slot int) Summon {
	t.Helper()
	s, _, err := NewDraconicSpirit(DragonCast{Resistance: "cold", Breath: "fire"}, SpiritCaster{ID: "caster", Cast: "cast", Slot: slot, AttackBonus: 9, SaveDC: 17, ProficiencyBonus: 5}, 3600)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The stat block grows with the slot, and its Proficiency Bonus is the caster's (#1438, #1439).
func TestDraconicSpiritStatBlock(t *testing.T) {
	for slot := 5; slot <= 9; slot++ {
		m, err := draconicSpirit(t, slot).Record()
		if err != nil || m.AC != 14+slot || m.HP.Average != 50+10*(slot-5) || m.ProficiencyBonus != 5 {
			t.Fatalf("slot %d: AC %d, HP %d, %v", slot, m.AC, m.HP.Average, err)
		}
	}
	m, _ := draconicSpirit(t, 5).Record()
	got := fmt.Sprintf("%s: %v %s, %s, %v; resists %v, immune to %v and %v; %v, Passive Perception %d; %v", m.Name, m.Sizes, m.Type, m.Alignment, m.Speeds, m.Resistances, m.Immunities, m.ConditionImmunities, m.Senses.Special, m.Senses.PassivePerception, m.Languages)
	if want := "Draconic Spirit: [large] dragon, neutral, map[fly:60 swim:30 walk:30]; resists [acid cold fire lightning poison], immune to [] and [charmed frightened poisoned]; map[blindsight:30 darkvision:60], Passive Perception 12; [draconic understands-languages-caster-knows]"; got != want {
		t.Fatal(got)
	}
	for ability, score := range map[string]int{"str": 19, "dex": 14, "con": 17, "int": 10, "wis": 14, "cha": 14} {
		if a := m.Abilities[ability]; a.Score != score || a.Modifier != (score-10)/2 || a.Save != a.Modifier {
			t.Errorf("%s: %+v", ability, a)
		}
	}
}

func TestDraconicSpiritRefusesBadBonds(t *testing.T) {
	for name, change := range map[string]func(*Summon){
		"slot 4":           func(s *Summon) { s.Slot = 4 },
		"slot 10":          func(s *Summon) { s.Slot = 10 },
		"no save DC":       func(s *Summon) { s.SaveDC = 0 },
		"no bonus":         func(s *Summon) { s.ProficiencyBonus = 0 },
		"force breath":     func(s *Summon) { s.Breath = "force" },
		"another revision": func(s *Summon) { s.Version = "draconic-spirit-2" },
		"another kind":     func(s *Summon) { s.Kind = "wasp" },
	} {
		s := draconicSpirit(t, 5)
		change(&s)
		if s.Validate() == nil {
			t.Errorf("%s is valid", name)
		}
	}
	insect, _, err := NewGiantInsect(InsectWasp, "caster", "cast", 4, 7, 15, 0)
	if err != nil {
		t.Fatal(err)
	}
	insect.Breath = "fire"
	if insect.Validate() == nil {
		t.Error("a wasp breathes fire")
	}
}

// Half the spell's level in Rends, rounded down, each with the caster's spell attack; and one
// roll for the breath (#1440, #1442).
func TestDraconicSpiritAttacks(t *testing.T) {
	for slot, rends := range map[int]int{5: 2, 6: 3, 7: 3, 8: 4, 9: 4} {
		if got := draconicSpirit(t, slot).Rends(); len(got) != rends {
			t.Errorf("slot %d: %d Rends", slot, len(got))
		}
	}
	hit, err := ResolveSummonAttack(draconicSpirit(t, 5), 15, IncomingAttack{}, &zeroFaces{10, 3})
	if err != nil || hit.Outcome != "hit" || hit.Total != 19 || hit.Damage != 12 || hit.DamageType != "piercing" || hit.Weapon != "Rend" {
		t.Fatalf("%+v %v", hit, err)
	}
	crit, err := ResolveSummonAttack(draconicSpirit(t, 9), 15, IncomingAttack{}, &zeroFaces{20, 3, 4})
	if err != nil || crit.Outcome != "critical-hit" || crit.Damage != 20 {
		t.Fatalf("%+v %v", crit, err)
	}
	breath, err := RollDraconicBreath(draconicSpirit(t, 9), &zeroFaces{4, 5})
	if err != nil || breath.Total != 9 || breath.Type != "fire" {
		t.Fatalf("%+v %v", breath, err)
	}
	insect, _, _ := NewGiantInsect(InsectWasp, "caster", "cast", 4, 7, 15, 0)
	if _, err := RollDraconicBreath(insect, &zeroFaces{4, 5}); err == nil {
		t.Error("a wasp breathed")
	}
}

// Any two of the five types go together, and the spell can't be cast without them (#1437).
func TestSummonDragonChoices(t *testing.T) {
	choices := SummonDragonChoices()
	if len(choices) != 25 {
		t.Fatalf("%d choices", len(choices))
	}
	for _, c := range choices {
		if _, _, ok := SummonDragonChoice(c.ID); !ok {
			t.Errorf("%s isn't read", c.ID)
		}
	}
	for _, bad := range []string{"", "cold", "cold-force", "force-cold", "cold-fire-acid"} {
		if _, _, ok := SummonDragonChoice(bad); ok {
			t.Errorf("%q is read", bad)
		}
	}
	spell, _ := CohortSpellByID(SummonDragonSpell)
	if !spell.ChoiceRequired() || !slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == "poison-poison" }) {
		t.Errorf("%+v", spell)
	}
}

// The caster resists the chosen type for as long as the spell lasts, whatever became of the
// spirit (#1443).
func TestDragonResistances(t *testing.T) {
	stats := func(concentration *Concentration, companions map[string]DragonCompanion) []byte {
		raw, err := json.Marshal(map[string]any{"srd521": map[string]any{"casting": map[string]any{"concentration": concentration}}, DragonCompanionsKey: companions})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	long := &Concentration{ID: "long", Spell: SummonDragonSpell, Choice: "cold-fire", ExpiresAt: 3600}
	brief := map[string]DragonCompanion{"b": {Choice: "brief-acid-fire", ExpiresAt: 60}, "a": {Choice: "free-brief-poison-fire", ExpiresAt: 90}}
	for _, c := range []struct {
		stats []byte
		now   int
		want  string
	}{
		{[]byte(`{}`), 0, ""},
		{stats(long, nil), 3599, "cold"},
		{stats(long, nil), 3600, ""},
		{stats(&Concentration{ID: "x", Spell: BlessSpell, ExpiresAt: 60}, nil), 0, ""},
		{stats(long, brief), 0, "cold poison acid"},
		{stats(long, brief), 60, "cold poison"},
		{stats(nil, brief), 90, ""},
	} {
		found, err := DragonResistances(c.stats, c.now)
		var types []string
		for _, r := range found {
			types = append(types, r.DamageType)
		}
		if got := strings.Join(types, " "); err != nil || got != c.want {
			t.Errorf("at %d: %q, want %q, %v", c.now, got, c.want, err)
		}
	}
	for _, bad := range [][]byte{stats(&Concentration{ID: "x", Spell: SummonDragonSpell, ExpiresAt: 60}, nil), stats(nil, map[string]DragonCompanion{"": {Choice: "brief-acid-fire", ExpiresAt: 60}}), []byte(`{`)} {
		if _, err := DragonResistances(bad, 0); err == nil {
			t.Errorf("read %s", bad)
		}
	}
}
