package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// #1703 the pinned Wight of PDF p. 341 and its Sunlight Sensitivity.
func TestRosterWightStatistics(t *testing.T) {
	m, _, err := FoeRecord(FoeWight)
	if err != nil {
		t.Fatal(err)
	}
	if !wightShape(m) || m.HP.Average != 82 || m.AC != 14 || m.ProficiencyBonus != 2 || m.XP != 700 || m.Speeds["walk"] != 30 || m.Senses.Special["darkvision"] != 60 {
		t.Fatalf("Wight statistics: %+v", m)
	}
	if n, _ := StatBlockDamage(m, "poison", 10); n != 0 {
		t.Fatalf("Poison immunity: %d", n)
	}
	amount, src := StatBlockDamage(m, "necrotic", 10)
	if got, _, err := ApplyResistance(src, DamagePart{Type: "necrotic", Amount: amount}); err != nil || got != 5 {
		t.Fatalf("Necrotic 10 -> %d (%v)", got, err)
	}
	if !foeProfile(t, FoeWight).SunlightSensitive() || foeProfile(t, FoeZombie).SunlightSensitive() || foeProfile(t, FoeMummy).SunlightSensitive() {
		t.Fatal("only the Wight has Sunlight Sensitivity")
	}
	for name, alter := range map[string]func(*Monster){
		"AC":                   func(m *Monster) { m.AC = 15 },
		"HP":                   func(m *Monster) { m.HP.Average = 45 },
		"XP":                   func(m *Monster) { m.XP = 450 },
		"no sunlight trait":    func(m *Monster) { m.Traits = nil },
		"no armor":             func(m *Monster) { m.Gear = nil },
		"Necrotic immunity":    func(m *Monster) { m.Immunities = []string{"poison", "necrotic"} },
		"two Life Drains":      func(m *Monster) { m.Actions = append(m.Actions, m.Actions[3]) },
		"Life Drain DC":        func(m *Monster) { s := *m.Actions[3].Save; s.DC = 12; m.Actions[3].Save = &s },
		"bow range":            func(m *Monster) { a := *m.Actions[2].Attack; a.Range = 600; m.Actions[2].Attack = &a },
		"sword necrotic extra": func(m *Monster) { m.Actions[1].Effects = m.Actions[1].Effects[:1] },
	} {
		drift, _, _ := FoeRecord(FoeWight)
		alter(&drift)
		if wightShape(drift) {
			t.Fatal("accepted drift:", name)
		}
	}
}

// #1704 two attacks with Sword or Bow, never a third, and Life Drain at most
// once in place of one of them.
func TestRosterWightMultiattack(t *testing.T) {
	p := foeProfile(t, FoeWight)
	if !slices.Equal(p.Attacks(), []string{WightSword, WightBow}) || p.AttackCount(WightSword) != 2 || p.AttackCount(WightBow) != 2 {
		t.Fatalf("attacks %v", p.Attacks())
	}
	for _, tc := range []struct {
		id    string
		drain bool
		want  []string
	}{
		{WightSword, false, []string{WightSword, WightSword}},
		{WightSword, true, []string{WightSword, WightLifeDrain}},
		{WightBow, false, []string{WightBow, WightBow}},
	} {
		if got := p.ActionSequence(tc.id, tc.drain); !slices.Equal(got, tc.want) {
			t.Fatalf("%s drain %t = %v", tc.id, tc.drain, got)
		}
	}
	// No other foe has a Life Drain to put in its Multiattack.
	if got := foeProfile(t, FoeZombie).ActionSequence("slam", true); !slices.Equal(got, []string{"slam"}) {
		t.Fatalf("Zombie %v", got)
	}

	// Sword +4: 1d8 + 2 Slashing and 1d8 Necrotic. The test dice are zero-based.
	r, err := ResolveFoeAttack(p, WightSword, 11, 5, IncomingAttack{}, &attackDice{values: []int{11, 3, 4}})
	if err != nil || r.Outcome != "hit" || r.Total != 16 || r.Damage != 6 || r.DamageType != "slashing" || len(r.FoeExtra) != 1 || r.FoeExtra[0].DamageType != "necrotic" || r.FoeExtra[0].Damage != 5 || r.SaveRider != nil {
		t.Fatalf("Sword %+v %v", r, err)
	}
	// Bow to its normal range of 150 feet: 1d8 + 2 Piercing and 1d8 Necrotic.
	r, err = ResolveFoeAttack(p, WightBow, 11, 150, IncomingAttack{}, &attackDice{values: []int{11, 3, 4}})
	if err != nil || r.Damage != 6 || r.DamageType != "piercing" || len(r.FoeExtra) != 1 || r.FoeExtra[0].Damage != 5 {
		t.Fatalf("Bow %+v %v", r, err)
	}
	for name, at := range map[string]int{"beyond normal range": 151, "beyond long range": 601, "beside the target": 5} {
		if _, err := ResolveFoeAttack(p, WightBow, 11, at, IncomingAttack{}, &attackDice{}); err == nil {
			t.Fatal("Bow admitted", name)
		}
	}
	if _, err := ResolveFoeAttack(p, WightSword, 11, 6, IncomingAttack{}, &attackDice{}); err == nil {
		t.Fatal("Sword at 6 feet")
	}
	// Life Drain is a saving throw, never an attack roll.
	if _, err := ResolveFoeAttack(p, WightLifeDrain, 11, 5, IncomingAttack{}, &attackDice{}); err == nil {
		t.Fatal("Life Drain admitted as an attack")
	}
}

// #1705 a DC 13 Constitution save: a failure rolls 1d8 + 2 Necrotic damage,
// and a success rolls nothing.
func TestRosterWightLifeDrain(t *testing.T) {
	p := foeProfile(t, FoeWight)
	r, err := ResolveLifeDrain(p, SaveRoll{DC: 13, Die: 4, Total: 4}, &attackDice{values: []int{7}})
	if err != nil || r.Outcome != "failure" || !slices.Equal(r.Dice, []int{8}) || r.Rolled != 10 || r.Damage != 0 || r.Reduction != 0 || len(r.SourceIDs) != 1 {
		t.Fatalf("failure %+v %v", r, err)
	}
	r, err = ResolveLifeDrain(p, SaveRoll{DC: 13, Die: 13, Total: 13, Success: true}, &attackDice{})
	if err != nil || r.Outcome != "success" || r.Rolled != 0 || r.Dice != nil {
		t.Fatalf("success %+v %v", r, err)
	}
	if _, err := ResolveLifeDrain(p, SaveRoll{DC: 10}, &attackDice{}); err == nil {
		t.Fatal("a wrong DC")
	}
	if _, err := ResolveLifeDrain(foeProfile(t, FoeGhoul), SaveRoll{DC: 13}, &attackDice{}); err == nil {
		t.Fatal("a Ghoul drains no life")
	}

	aid, err := json.Marshal(map[string]any{AidKey: AidEffect{CastID: "c", CasterID: "m", Bonus: 5, ExpiresAt: 28800}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		stats []byte
		max   int
		want  bool
	}{{[]byte("{}"), 11, true}, {[]byte("{}"), 1, true}, {aid, 16, true}, {aid, 15, false}} {
		if got, err := LifeDrainFits(tc.stats, tc.max); err != nil || got != tc.want {
			t.Fatalf("maximum %d = %t %v", tc.max, got, err)
		}
	}
}

// #1698 and #1702 whom each Claw's save never touches. Poison Immunity is not
// immunity to the Paralyzed condition, and the record names elves only for the
// Ghoul.
func TestRosterClawSaveExemptions(t *testing.T) {
	ghoul, ghast := foeProfile(t, FoeGhoul), foeProfile(t, FoeGhast)
	for _, tc := range []struct {
		foe                   FoeStatBlock
		creatureType, species string
		spared                bool
	}{
		{ghoul, "humanoid", "human", false},
		{ghoul, "humanoid", "Elf", true},
		{ghoul, "undead", "", true},
		{ghoul, "construct", "", false},
		{ghast, "humanoid", "human", false},
		{ghast, "humanoid", "elf", false},
		{ghast, "Undead", "", true},
		{ghast, "fiend", "", false},
	} {
		if got, err := tc.foe.RiderSpares("claw", tc.creatureType, tc.species); err != nil || got != tc.spared {
			t.Fatalf("%s spares %s %s = %t %v", tc.foe.Slug, tc.creatureType, tc.species, got, err)
		}
	}
	if spared, err := ghoul.RiderSpares("bite", "undead", ""); err != nil || spared {
		t.Fatal("the Bite has no requirement", err)
	}
}

// #1706 a Humanoid slain by Life Drain rises as the Wight's Zombie: the mark on its body,
// and the bond of a Zombie whose Wight obeys a caster.
func TestWightZombies(t *testing.T) {
	for mark, want := range map[string]bool{
		`{"wight":"w","at":86400,"feet":5}`:                               true,
		`{"caster_id":"a","cast_id":"c","feet":5}`:                        true,
		`{"wight":"w","feet":5}`:                                          false,
		`{"wight":"w","at":86400,"feet":-1}`:                              false,
		`{"wight":"w","at":86400,"caster_id":"a","cast_id":"c","feet":5}`: false,
		`{"caster_id":"a","cast_id":"c","at":9,"feet":5}`:                 false,
		`{"at":86400,"feet":5}`:                                           false,
	} {
		if got := ReadRises([]byte(`{"srd521_rises":` + mark + `}`)); (got != nil) != want {
			t.Errorf("%s: %+v", mark, got)
		}
	}

	corpse := AnimateRemains{Profile: AnimateRemainsProfile, Remains: "corpse", Type: "humanoid", Size: "medium"}
	wight, _, err := NewCreateUndeadSummon(corpse, FoeWight, "wizard", "cast", 100)
	if err != nil {
		t.Fatal(err)
	}
	zombie, m, err := NewWightZombie(wight, "ada")
	if err != nil || m.Name != "Zombie" || m.HP.Average != 15 || zombie.Wight != "ada" || zombie.ControlledUntil != wight.ControlledUntil || !zombie.Controls("wizard", 101) || zombie.Roster() != nil {
		t.Fatalf("%+v %+v %v", zombie, m, err)
	}
	if _, err := zombie.Reassert("wizard", 101, 101); err == nil {
		t.Error("the spell reasserts its hold on a Zombie it didn't make")
	}
	if got := SummonDamage(zombie, "poison", 5); got != 0 {
		t.Errorf("a Zombie takes %d Poison damage", got)
	}
	ghoul, _, err := NewCreateUndeadSummon(corpse, FoeGhoul, "wizard", "cast", 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewWightZombie(ghoul, "bo"); err == nil {
		t.Error("a Ghoul raised a Zombie")
	}
	ghoul.Wight = "ada"
	if ghoul.Validate() == nil {
		t.Error("a Ghoul obeys a Wight")
	}
	zombie.Wight = ""
	if zombie.Validate() == nil {
		t.Error("Create Undead raised a Zombie")
	}

	p := foeProfile(t, FoeWight)
	acolyte, _, err := FoeRecord(FoePriestAcolyte)
	if err != nil {
		t.Fatal(err)
	}
	if !p.DrainsLife(acolyte) || foeProfile(t, FoeGhoul).DrainsLife(acolyte) {
		t.Error("only a Wight drains life")
	}
	acolyte.Immunities = []string{"necrotic"}
	if p.DrainsLife(acolyte) {
		t.Error("a Wight drains what Necrotic damage can't hurt")
	}
}
