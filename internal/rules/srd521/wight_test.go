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
	}{{[]byte("{}"), 11, true}, {[]byte("{}"), 10, false}, {aid, 16, true}, {aid, 15, false}} {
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
