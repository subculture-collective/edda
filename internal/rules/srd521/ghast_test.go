package srd521

import (
	"slices"
	"testing"
)

// #1699 exact pinned Ghast, not a Ghoul. The same canonical resistance
// reducer is used by actual confirmed damage.
func TestRosterGhastStatistics(t *testing.T) {
	m, _, err := FoeRecord(FoeGhast)
	if err != nil {
		t.Fatal(err)
	}
	if !ghastShape(m) || m.HP.Average != 36 || m.AC != 13 || m.ProficiencyBonus != 2 || m.Abilities["wis"].Save != 2 {
		t.Fatalf("Ghast statistics: %+v", m)
	}
	amount, src := StatBlockDamage(m, "necrotic", 10)
	got, _, err := ApplyResistance(src, DamagePart{Type: "necrotic", Amount: amount})
	if err != nil || amount != 10 || got != 5 {
		t.Fatalf("Necrotic %d -> %d (%v)", amount, got, err)
	}
	if n, _ := StatBlockDamage(m, "poison", 10); n != 0 {
		t.Fatal("Poison immunity")
	}
	if n, src := StatBlockDamage(m, "radiant", 10); n != 10 || len(src) != 0 {
		t.Fatal("radiant is unchanged")
	}
	for name, alter := range map[string]func(*Monster){
		"Ghoul HP":               func(m *Monster) { m.HP = MonsterHP{Average: 22, Dice: 5, Sides: 8} },
		"Necrotic immunity":      func(m *Monster) { m.Immunities = []string{"poison", "necrotic"} },
		"no Necrotic resistance": func(m *Monster) { m.Resistances = nil },
		"AC":                     func(m *Monster) { m.AC = 12 },
		"CR":                     func(m *Monster) { m.CR = "1" },
		"PB":                     func(m *Monster) { m.ProficiencyBonus = 3 },
		"wis save":               func(m *Monster) { m.Abilities["wis"] = MonsterAbility{Score: 10, Modifier: 0, Save: 0} },
		"Speed":                  func(m *Monster) { m.Speeds["walk"] = 25 },
		"Darkvision":             func(m *Monster) { m.Senses.Special["darkvision"] = 30 },
	} {
		drift, _, _ := FoeRecord(FoeGhast)
		alter(&drift)
		if ghastShape(drift) {
			t.Fatal("accepted drift:", name)
		}
	}
}

// #1701 one Bite, not its neighboring Ghoul's Multiattack. Typed damage
// parts are a single hit and double their dice on critical hits. #1702 the
// Claw's second effect is its own DC 10 save.
func TestRosterGhastBite(t *testing.T) {
	p := foeProfile(t, FoeGhast)
	if !slices.Equal(p.Attacks(), []string{"claw", "bite"}) || p.AttackCount("bite") != 1 || p.AttackCount("claw") != 1 {
		t.Fatal("wrong roster action")
	}
	r, err := ResolveFoeAttack(p, "bite", 13, 5, IncomingAttack{}, &attackDice{values: []int{14, 7, 7, 7}})
	if err != nil || r.Outcome != "hit" || r.Total != 20 || r.Damage != 11 || r.DamageType != "piercing" ||
		len(r.FoeExtra) != 1 || r.FoeExtra[0].DamageType != "necrotic" || r.FoeExtra[0].Damage != 16 || r.SaveRider != nil {
		t.Fatalf("Bite %+v %v", r, err)
	}
	r, err = ResolveFoeAttack(p, "bite", 13, 5, IncomingAttack{}, &attackDice{values: []int{19, 7, 7, 7, 7, 7, 7}})
	if err != nil || r.Outcome != "critical-hit" || r.Damage != 19 || r.FoeExtra[0].Damage != 32 {
		t.Fatalf("critical %+v %v", r, err)
	}
	r, err = ResolveFoeAttack(p, "bite", 13, 5, IncomingAttack{}, &attackDice{values: []int{0}})
	if err != nil || r.Outcome != "miss" || len(r.FoeExtra) != 0 || r.Damage != 0 {
		t.Fatalf("miss %+v %v", r, err)
	}
	// Claw +5: 2d6 + 3 Slashing, no second damage part.
	r, err = ResolveFoeAttack(p, "claw", 13, 5, IncomingAttack{}, &attackDice{values: []int{14, 1, 2}})
	if err != nil || r.Outcome != "hit" || r.Total != 20 || r.Damage != 8 || r.DamageType != "slashing" || len(r.FoeExtra) != 0 ||
		r.SaveRider == nil || r.SaveRider.Ability != "constitution" || r.SaveRider.DC != 10 || r.SaveRider.Condition != ConditionParalyzed {
		t.Fatalf("Claw %+v %v", r, err)
	}
	r, err = ResolveFoeAttack(p, "claw", 13, 5, IncomingAttack{}, &attackDice{values: []int{0}})
	if err != nil || r.Outcome != "miss" || r.Damage != 0 {
		t.Fatalf("missed Claw %+v %v", r, err)
	}
	for _, name := range []string{"stench", "multiattack"} {
		if _, _, err = p.FoeAttack(name); err == nil {
			t.Fatal("unqualified attack admitted:", name)
		}
	}
	if _, err = ResolveFoeAttack(p, "bite", 13, 6, IncomingAttack{}, &attackDice{}); err == nil {
		t.Fatal("6 feet")
	}
}
