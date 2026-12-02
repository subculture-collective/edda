package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestRosterGhoulBiteAndClaw(t *testing.T) {
	ghoul := foeProfile(t, FoeGhoul)
	if !slices.Equal(ghoul.Attacks(), []string{"claw", "bite"}) || ghoul.AttackCount("bite") != 2 || ghoul.AttackCount("claw") != 1 {
		t.Fatalf("attacks %v, bites %d", ghoul.Attacks(), ghoul.AttackCount("bite"))
	}
	// Bite +4: d20 12 = 16 hits Armor Class 11 for 1d6 + 2 Piercing (4 + 2)
	// plus 1d6 Necrotic (5). The test dice are zero-based.
	r, err := ResolveFoeAttack(ghoul, "bite", 11, 5, IncomingAttack{}, &attackDice{values: []int{11, 3, 4}})
	if err != nil || r.Outcome != "hit" || r.Damage != 6 || r.DamageType != "piercing" || len(r.FoeExtra) != 1 || r.FoeExtra[0].DamageType != "necrotic" || r.FoeExtra[0].Damage != 5 || r.SaveRider != nil {
		t.Fatalf("Bite = %+v, %v", r, err)
	}
	// A Critical Hit doubles the dice of both parts: 2d6 + 2 and 2d6.
	r, err = ResolveFoeAttack(ghoul, "bite", 11, 5, IncomingAttack{}, &attackDice{values: []int{19, 1, 1, 2, 2, 3, 3}})
	if err != nil || r.Outcome != "critical-hit" || len(r.DamageDice) != 2 || r.Damage != 6 || len(r.FoeExtra[0].Dice) != 2 || r.FoeExtra[0].Damage != 6 {
		t.Fatalf("critical Bite = %+v, %v", r, err)
	}
	// A miss rolls no further damage.
	r, err = ResolveFoeAttack(ghoul, "bite", 11, 5, IncomingAttack{}, &attackDice{values: []int{1}})
	if err != nil || r.Outcome != "miss" || len(r.FoeExtra) != 0 {
		t.Fatalf("missed Bite = %+v, %v", r, err)
	}
	// The Claw's second effect is a save, not a second damage part.
	r, err = ResolveFoeAttack(ghoul, "claw", 11, 5, IncomingAttack{}, &attackDice{values: []int{11, 1}})
	if err != nil || r.Damage != 4 || r.DamageType != "slashing" || len(r.FoeExtra) != 0 || r.SaveRider == nil || r.SaveRider.Ability != "constitution" || r.SaveRider.DC != 10 || r.SaveRider.Condition != ConditionParalyzed {
		t.Fatalf("Claw = %+v, %v", r, err)
	}
	if rider, _ := ghoul.Rider("bite"); rider != nil {
		t.Fatal("the Bite forces no save")
	}
}

func TestRosterFoeHitsWithTwoDamageTypes(t *testing.T) {
	for _, tc := range []struct {
		slug, attack, extra string
		dice                []int
		first, second       int
	}{
		// Imp Sting +5: 1d6 + 3 Piercing and 2d6 Poison.
		{FoeImp, "sting", "poison", []int{11, 2, 3, 4}, 6, 9},
		// Cultist Pact Blade +4: 1d8 + 2 Slashing and 2d6 Necrotic.
		{FoeCultistFanatic, "pact-blade", "necrotic", []int{11, 3, 3, 4}, 6, 9},
	} {
		p := foeProfile(t, tc.slug)
		r, err := ResolveFoeAttack(p, tc.attack, 10, 5, IncomingAttack{}, &attackDice{values: tc.dice})
		if err != nil || r.Outcome != "hit" || r.Damage != tc.first || len(r.FoeExtra) != 1 || r.FoeExtra[0].DamageType != tc.extra || r.FoeExtra[0].Damage != tc.second {
			t.Fatalf("%s %s = %+v, %v", tc.slug, tc.attack, r, err)
		}
	}
	// A foe with one damage type rolls only that.
	r, err := ResolveFoeAttack(foeProfile(t, FoeZombie), "slam", 8, 5, IncomingAttack{}, &attackDice{values: []int{11, 3}})
	if err != nil || len(r.FoeExtra) != 0 || r.SaveRider != nil {
		t.Fatalf("Slam = %+v, %v", r, err)
	}
}

func TestRosterAnimatedArmorIsAConstruct(t *testing.T) {
	armor := foeProfile(t, FoeAnimatedArmor)
	m, _ := armor.Record()
	if CreatureTypeOf(m.Type) != "construct" || armor.AttackCount("slam") != 2 || !slices.Equal(m.Immunities, []string{"poison", "psychic"}) {
		t.Fatalf("armor %q, %d", m.Type, armor.AttackCount("slam"))
	}
	if n, _ := StatBlockDamage(m, "psychic", 9); n != 0 {
		t.Fatal("psychic immunity")
	}
	if MagicResistant(m) {
		t.Fatal("the armor has no Magic Resistance")
	}
}

func TestRosterImpHasMagicResistance(t *testing.T) {
	m, _, err := FoeRecord(FoeImp)
	if err != nil || !MagicResistant(m) {
		t.Fatalf("imp: %v", err)
	}
	for _, slug := range []string{FoeGhoul, FoeZombie, FoeLemure, FoeCultistFanatic} {
		if m, _, _ := FoeRecord(slug); MagicResistant(m) {
			t.Fatalf("%s has no Magic Resistance", slug)
		}
	}
}

func TestRosterRecordsRefuseDrift(t *testing.T) {
	g, _, _ := FoeRecord(FoeGhoul)
	for i := range g.Actions {
		if g.Actions[i].ID == "claw" {
			g.Actions[i].Save.DC = 12
		}
	}
	if ghoulClaw(g) {
		t.Fatal("a drifted Claw DC is refused")
	}
	c, _, _ := FoeRecord(FoeCultistFanatic)
	c.Actions[1].Spellcasting.SaveDC = 13
	if cultistFanaticShape(c) {
		t.Fatal("a drifted spell save DC is refused")
	}
	c, _, _ = FoeRecord(FoeCultistFanatic)
	c.HP.Average = 40
	if cultistFanaticShape(c) {
		t.Fatal("drifted Hit Points are refused")
	}
	a, _, _ := FoeRecord(FoeAnimatedArmor)
	a.AC = 16
	if animatedArmorSpec.matches(a) == nil {
		t.Fatal("a drifted Armor Class is refused")
	}
}

func TestFoeHoldPerson(t *testing.T) {
	cultist := foeProfile(t, FoeCultistFanatic)
	if dc, err := cultist.FoeSpellSaveDC(); err != nil || dc != 12 {
		t.Fatalf("DC %d, %v", dc, err)
	}
	if !FoeCastsHoldPerson(cultist, false, true, false) || FoeCastsHoldPerson(cultist, true, true, false) || FoeCastsHoldPerson(cultist, false, false, false) ||
		FoeCastsHoldPerson(cultist, false, true, true) || FoeCastsHoldPerson(foeProfile(t, FoePriestAcolyte), false, true, false) {
		t.Fatal("Hold Person is cast by an unspent Cultist at a Humanoid that is not held")
	}
	// Countered: Constitution save d20 5 + 1 = 6 against 13 fails.
	r, err := ResolveFoeHoldPerson(cultist, "Cultist", "id", 13, &attackDice{values: []int{4}})
	if err != nil || !r.Countered || r.Kind != FoeHoldPersonKind || r.Save.Total != 6 || !strings.Contains(r.Note(), "its Action is wasted") {
		t.Fatalf("countered = %+v, %v", r, err)
	}
	// Not countered: nothing is rolled here.
	r, err = ResolveFoeHoldPerson(cultist, "Cultist", "id", 0, &attackDice{})
	if err != nil || r.Countered || r.Save != nil {
		t.Fatalf("uncountered = %+v, %v", r, err)
	}
	r.Target, r.TargetSave, r.Held = "Mira", &SaveRoll{Dice: []int{4}, Die: 4, Total: 8, DC: 12}, true
	if note := r.Note(); !strings.Contains(note, "casts Hold Person on Mira") || !strings.Contains(note, "fails the Wisdom saving throw") || !strings.Contains(note, "Paralyzed") {
		t.Fatal(note)
	}
	if _, err := ResolveFoeHoldPerson(foeProfile(t, FoeGhoul), "Ghoul", "id", 0, &attackDice{}); err == nil {
		t.Fatal("a Ghoul casts nothing")
	}
}

func TestAreaSaveRollKeepsItsDice(t *testing.T) {
	r, err := AreaSave{DC: 12, Modifier: 2, Advantage: true}.Roll(&attackDice{values: []int{3, 14}})
	if err != nil || len(r.Dice) != 2 || r.Die != 15 || r.Total != 17 || !r.Success {
		t.Fatalf("advantage = %+v, %v", r, err)
	}
	r, _ = AreaSave{DC: 12, Modifier: 2, Advantage: true, Disadvantage: true}.Roll(&attackDice{values: []int{3}})
	if len(r.Dice) != 1 || r.Success {
		t.Fatalf("both cancel = %+v", r)
	}
	if r, _ = (AreaSave{DC: 12, AutoFail: true}).Roll(&attackDice{}); !r.Auto || r.Success {
		t.Fatalf("auto fail = %+v", r)
	}
}

func TestUndeadFortitudeNote(t *testing.T) {
	zombie := ZombieProfile{Version: foeProfile(t, FoeZombie).Version, ActionID: "slam"}
	r, err := ResolveUndeadFortitude(zombie, 8, 9, "fire", false, &attackDice{values: []int{11}})
	if err != nil || !r.Survived || r.HPAfter != 1 || !strings.Contains(r.Note(), "drops to 1 Hit Point") {
		t.Fatalf("saved = %+v, %v", r, err)
	}
	r, _ = ResolveUndeadFortitude(zombie, 8, 9, "radiant", false, &attackDice{})
	if r.Survived || !strings.Contains(r.Note(), "Radiant") {
		t.Fatalf("radiant = %+v", r)
	}
}

// #882: Holy Ward gives Advantage on a save a Fiend or an Undead forces, only
// while the nimbus shines and the Paladin isn't Incapacitated.
func TestHolyWardAppliesToFiendAndUndeadSaves(t *testing.T) {
	clear := Conditions{}
	down := Conditions{}
	down.Incapacitated = true
	for _, tc := range []struct {
		name       string
		nimbus     bool
		conditions *Conditions
		kind       string
		want       bool
	}{
		{"fiend", true, &clear, "fiend", true},
		{"undead", true, &clear, "Undead", true},
		{"typed with a tag", true, &clear, "Fiend (Devil)", true},
		{"humanoid", true, &clear, "humanoid", false},
		{"construct", true, &clear, "construct", false},
		{"unknown type", true, &clear, "", false},
		{"expired nimbus", false, &clear, "undead", false},
		{"incapacitated", true, &down, "undead", false},
		{"unknown conditions", true, nil, "undead", false},
	} {
		if got := HolyWardApplies(tc.nimbus, tc.conditions, tc.kind); got != tc.want {
			t.Errorf("%s = %t", tc.name, got)
		}
	}
}

// #1696: the Ghoul's pinned statistics. Poison damage does nothing; a record
// that gained Necrotic immunity or changed type is refused.
func TestRosterGhoulStatistics(t *testing.T) {
	m, _, err := FoeRecord(FoeGhoul)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := StatBlockDamage(m, "poison", 10); n != 0 {
		t.Fatalf("poison 10 -> %d", n)
	}
	if n, _ := StatBlockDamage(m, "necrotic", 10); n != 10 {
		t.Fatalf("necrotic 10 -> %d", n)
	}
	if m.AC != 12 || m.HP.Average != 22 || m.Speeds["walk"] != 30 || m.Senses.Special["darkvision"] != 60 || m.Senses.PassivePerception != 10 || CreatureTypeOf(m.Type) != "undead" {
		t.Fatalf("statistics: %+v", m)
	}
	immune := m
	immune.Immunities = []string{"poison", "necrotic"}
	if ghoulSpec.matches(immune) == nil {
		t.Fatal("Necrotic immunity is refused")
	}
	elf := m
	elf.Type = "humanoid"
	if ghoulSpec.matches(elf) == nil {
		t.Fatal("a changed type is refused")
	}
}

// #1697: both d6 showing 6 deal 8 Piercing and 6 Necrotic, 14 per hit, and the
// Multiattack is two Bites, never the Claw.
func TestRosterGhoulBiteMultiattack(t *testing.T) {
	ghoul := foeProfile(t, FoeGhoul)
	r, err := ResolveFoeAttack(ghoul, "bite", 11, 5, IncomingAttack{}, &attackDice{values: []int{11, 5, 5}})
	if err != nil || r.Damage+r.FoeExtra[0].Damage != 14 || r.Damage != 8 || r.FoeExtra[0].Damage != 6 {
		t.Fatalf("Bite = %+v, %v", r, err)
	}
	if ghoul.AttackCount("bite") != 2 || ghoul.AttackCount("claw") != 1 {
		t.Fatal("two Bites, one Claw")
	}
	m, _, _ := FoeRecord(FoeGhoul)
	if m.Actions[0].ID != "multiattack" || !strings.Contains(m.Actions[0].Text, "two Bite attacks") {
		t.Fatalf("Multiattack: %q", m.Actions[0].Text)
	}
}
