package srd521

import (
	"strings"
	"testing"
)

// zombieDice returns the queued zero-based values in order, then 0.
type zombieDice struct {
	values []int
	calls  int
}

func (d *zombieDice) Intn(int) int {
	d.calls++
	if len(d.values) == 0 {
		return 0
	}
	v := d.values[0]
	d.values = d.values[1:]
	return v
}

func zombieProfile(t *testing.T) ZombieProfile {
	t.Helper()
	_, version, err := ZombieRecord()
	if err != nil {
		t.Fatal(err)
	}
	return ZombieProfile{Version: version, ActionID: "slam"}
}

// The exact stat block of PDF pp. 343-344, and Slam: a d8 of 4 deals 5.
func TestZombieStatBlockAndSlam(t *testing.T) {
	m, _, err := ZombieRecord()
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Zombie" || m.AC != 8 || m.HP.Average != 15 || m.Speeds["walk"] != 20 || m.Initiative.Modifier != -2 || m.Abilities["wis"].Save != 0 || m.Senses.PassivePerception != 8 || m.CR != "1/4" || m.ProficiencyBonus != 2 {
		t.Fatalf("record: %+v", m)
	}
	// Slam hits AC 12 with a d20 of 9 (9 + 3), and 1d8 + 1 with a face of 4 is 5.
	r, err := ResolveZombieSlam(zombieProfile(t), 12, IncomingAttack{}, &zombieDice{values: []int{8, 3}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Outcome != "hit" || r.Die != 9 || r.Modifier.Value != 3 || r.Total != 12 || r.Damage != 5 || r.DamageType != "bludgeoning" || len(r.DamageDice) != 1 || r.DamageDice[0] != 4 || r.DamageModifier != 1 {
		t.Fatalf("slam: %+v", r)
	}
	// A d20 of 8 (total 11) misses AC 12 and rolls no damage.
	miss, err := ResolveZombieSlam(zombieProfile(t), 12, IncomingAttack{}, &zombieDice{values: []int{7}})
	if err != nil || miss.Outcome != "miss" || miss.Damage != 0 || len(miss.DamageDice) != 0 {
		t.Fatalf("miss: %+v %v", miss, err)
	}
	// A Critical Hit rolls the die twice.
	crit, err := ResolveZombieSlam(zombieProfile(t), 30, IncomingAttack{}, &zombieDice{values: []int{19, 1, 5}})
	if err != nil || crit.Outcome != "critical-hit" || len(crit.DamageDice) != 2 || crit.Damage != 2+6+1 {
		t.Fatalf("critical: %+v %v", crit, err)
	}
}

func TestZombieNegatives(t *testing.T) {
	p := zombieProfile(t)
	dice := &zombieDice{values: []int{15, 3}}
	for reason, bad := range map[string]ZombieProfile{
		"another revision": {Version: "zombie-v1:00", ActionID: "slam"},
		"the Ogre Zombie":  {Version: "ogre-zombie-v1:00", ActionID: "slam"},
		"a Wyvern's sting": {Version: p.Version, ActionID: "sting"},
		"no action":        {Version: p.Version},
		"a spell attack":   {Version: p.Version, ActionID: "spell-attack"},
	} {
		if r, err := ResolveZombieSlam(bad, 12, IncomingAttack{}, dice); err == nil {
			t.Errorf("%s: %+v", reason, r)
		}
	}
	if _, err := ResolveZombieSlam(p, 0, IncomingAttack{}, dice); err == nil {
		t.Error("an Armor Class of 0 rolled")
	}
	if _, err := ResolveZombieSlam(p, 12, IncomingAttack{}, nil); err == nil {
		t.Error("rolled without dice")
	}
	// The Slam's +3 is the record's, whatever Charisma a caster has.
	r, _ := ResolveZombieSlam(p, 12, IncomingAttack{}, &zombieDice{values: []int{9, 0}})
	if r.Modifier.Value != 3 || len(r.Modifier.Derivation) != 1 {
		t.Fatalf("modifier: %+v", r.Modifier)
	}
	// Immunities, and a Zombie that can't speak.
	for _, effect := range []string{"poison", "Exhaustion", "poisoned"} {
		if !ZombieImmuneTo(effect) {
			t.Errorf("not immune to %s", effect)
		}
	}
	for _, effect := range []string{"necrotic", "charmed", "frightened", "radiant"} {
		if ZombieImmuneTo(effect) {
			t.Errorf("immune to %s", effect)
		}
	}
	if ZombieCanSpeak() {
		t.Error("the Zombie can speak")
	}
	// A drifted record fails closed.
	for _, change := range []struct{ from, to string }{{`"ac": 8`, `"ac": 9`}, {`"bonus": 3`, `"bonus": 4`}} {
		if !strings.Contains(string(monsters178JSON), change.from) {
			continue
		}
		saved := monsters178JSON
		monsters178JSON = []byte(strings.Replace(string(saved), change.from, change.to, -1))
		_, _, err := ZombieRecord()
		monsters178JSON = saved
		if err == nil {
			t.Errorf("a drifted record (%s) loaded", change.to)
		}
	}
}

// Undead Fortitude: damage that would drop the Zombie to 0 makes a Constitution
// save against DC 5 plus the damage; success leaves 1 Hit Point.
func TestUndeadFortitude(t *testing.T) {
	p := zombieProfile(t)
	// 7 damage at 7 HP: DC 12, +3 Constitution save, d20 9 totals 12 and holds.
	r, err := ResolveUndeadFortitude(p, 7, 7, "bludgeoning", false, &zombieDice{values: []int{8}})
	if err != nil || !r.Triggered || r.DC != 12 || r.Total != 12 || !r.Survived || r.HPAfter != 1 {
		t.Fatalf("success: %+v %v", r, err)
	}
	// A d20 of 8 totals 11 and fails: the Zombie is at 0.
	r, _ = ResolveUndeadFortitude(p, 7, 7, "bludgeoning", false, &zombieDice{values: []int{7}})
	if !r.Triggered || r.Survived || r.HPAfter != 0 || r.DC != 12 {
		t.Fatalf("failure: %+v", r)
	}
	// Excess damage raises the DC; the save is not DC 5 alone.
	r, _ = ResolveUndeadFortitude(p, 5, 20, "slashing", false, &zombieDice{values: []int{10}})
	if r.DC != 25 || r.Survived {
		t.Fatalf("overkill: %+v", r)
	}
	// Radiant damage and a Critical Hit skip the save: no die is rolled.
	for reason, c := range map[string]struct {
		kind     string
		critical bool
	}{"Radiant damage": {"Radiant", false}, "Critical Hit": {"slashing", true}} {
		dice := &zombieDice{values: []int{19}}
		r, err := ResolveUndeadFortitude(p, 7, 9, c.kind, c.critical, dice)
		if err != nil || r.Triggered || r.Exception != reason || r.Survived || r.HPAfter != 0 || dice.calls != 0 {
			t.Fatalf("%s: %+v %v calls %d", reason, r, err, dice.calls)
		}
	}
	// Damage that leaves it standing rolls nothing.
	dice := &zombieDice{values: []int{19}}
	if r, _ := ResolveUndeadFortitude(p, 15, 5, "bludgeoning", false, dice); r.Triggered || !r.Survived || r.HPAfter != 10 || dice.calls != 0 {
		t.Fatalf("standing: %+v", r)
	}
	// One save per damage event: the receipt is the only roll, so a retry of
	// the same event reads it. A new damage event at 1 HP is a new event with
	// its own DC.
	r, _ = ResolveUndeadFortitude(p, 1, 4, "bludgeoning", false, &zombieDice{values: []int{14}})
	if r.DC != 9 || !r.Survived || r.HPAfter != 1 {
		t.Fatalf("second event: %+v", r)
	}
	// Other creatures, bad profiles and impossible events are refused.
	if _, err := ResolveUndeadFortitude(ZombieProfile{Version: "x", ActionID: "slam"}, 7, 7, "bludgeoning", false, &zombieDice{values: []int{1}}); err == nil {
		t.Error("another record ran Undead Fortitude")
	}
	for _, c := range [][2]int{{0, 3}, {40, 3}, {7, -1}} {
		if _, err := ResolveUndeadFortitude(p, c[0], c[1], "bludgeoning", false, &zombieDice{values: []int{1}}); err == nil {
			t.Errorf("hp %d damage %d ran", c[0], c[1])
		}
	}
}
