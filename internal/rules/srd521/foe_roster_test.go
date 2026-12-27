package srd521

import (
	"strings"
	"testing"
)

func foeProfile(t *testing.T, slug string) FoeStatBlock {
	t.Helper()
	_, version, err := FoeRecord(slug)
	if err != nil {
		t.Fatal(err)
	}
	p := FoeStatBlock{Slug: slug, Version: version}
	if slug == FoeMummy {
		p.Size = "medium"
	}
	return p
}

func TestFoeRosterRecordsArePinned(t *testing.T) {
	types := map[string]string{FoeSkeleton: "undead", FoeLemure: "fiend", FoePriestAcolyte: "humanoid", FoeZombie: "undead", FoeGhoul: "undead", FoeGhast: "undead", FoeImp: "fiend", FoeQuasit: "fiend", FoeVenomousSnake: "beast", FoeCultistFanatic: "humanoid", FoeAnimatedArmor: "construct", FoeMummy: "undead", FoeSprite: "fey", FoeWight: "undead", FoePseudodragon: "dragon"}
	for _, slug := range FoeRosterSlugs() {
		p := foeProfile(t, slug)
		m, err := p.Record()
		if err != nil {
			t.Fatal(slug, err)
		}
		if CreatureTypeOf(m.Type) != types[slug] {
			t.Fatalf("%s type = %q", slug, m.Type)
		}
		if _, err := (FoeStatBlock{Slug: slug, Version: p.Version + "x"}).Record(); err == nil {
			t.Fatalf("%s accepted a stale revision", slug)
		}
	}
	if _, _, err := FoeRecord("goblin"); err == nil {
		t.Fatal("an unknown stat block was found")
	}
}

func TestFoeRosterRefusesDriftedRecords(t *testing.T) {
	m, _, _ := FoeRecord(FoePriestAcolyte)
	m.AC = 14
	if priestAcolyteShape(m) {
		t.Fatal("a drifted Armor Class is refused")
	}
	l, _, _ := FoeRecord(FoeLemure)
	l.Immunities = []string{"fire"}
	if lemureSpec.matches(l) == nil {
		t.Fatal("a drifted Lemure is refused")
	}
}

func TestFoeAttacks(t *testing.T) {
	lemure := foeProfile(t, FoeLemure)
	r, err := ResolveFoeAttack(lemure, "vile-slime", 10, 5, IncomingAttack{}, &attackDice{values: []int{14, 2}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 17 || r.Outcome != "hit" || r.Damage != 3 || r.DamageType != "poison" {
		t.Fatalf("Vile Slime = %+v", r)
	}
	if _, err := ResolveFoeAttack(lemure, "vile-slime", 10, 10, IncomingAttack{}, &attackDice{values: []int{14, 2}}); err == nil {
		t.Fatal("Vile Slime reaches 5 feet")
	}
	priest := foeProfile(t, FoePriestAcolyte)
	if _, err := ResolveFoeAttack(priest, "mace", 10, 5, IncomingAttack{}, &attackDice{values: []int{14, 2}}); err == nil {
		t.Fatal("the Mace is retained, not played")
	}
	if _, err := ResolveFoeAttack(priest, "radiant-flame", 10, 5, IncomingAttack{}, &attackDice{values: []int{14, 2}}); err == nil {
		t.Fatal("Radiant Flame within 5 feet needs a ruling")
	}
	r, err = ResolveFoeAttack(priest, "radiant-flame", 10, 60, IncomingAttack{}, &attackDice{values: []int{9, 2, 3}})
	if err != nil || r.Total != 14 || r.Damage != 7 || r.DamageType != "radiant" {
		t.Fatalf("Radiant Flame = %+v, %v", r, err)
	}
	if reach, _ := priest.FoeReach(); reach != 60 {
		t.Fatalf("priest reach = %d", reach)
	}
	if reach, _ := foeProfile(t, FoeSkeleton).FoeReach(); reach != 80 {
		t.Fatalf("skeleton reach = %d", reach)
	}
	if !FoeStrengthAttack(lemure, "vile-slime") || FoeStrengthAttack(priest, "radiant-flame") {
		t.Fatal("Strength explains Vile Slime's +2 only")
	}
}

func TestStatBlockDamage(t *testing.T) {
	skeleton, _, _ := FoeRecord(FoeSkeleton)
	lemure, _, _ := FoeRecord(FoeLemure)
	if n, _ := StatBlockDamage(skeleton, "bludgeoning", 4); n != 8 {
		t.Fatal("Skeleton vulnerability")
	}
	if n, _ := StatBlockDamage(lemure, "fire", 9); n != 0 {
		t.Fatal("Lemure fire immunity")
	}
	n, sources := StatBlockDamage(lemure, "cold", 9)
	got, _, err := ApplyResistance(sources, DamagePart{Type: "cold", Amount: n})
	if err != nil || got != 4 {
		t.Fatalf("Lemure cold resistance = %d, %v", got, err)
	}
	if n, s := StatBlockDamage(lemure, "radiant", 9); n != 9 || s != nil {
		t.Fatal("radiant is unchanged")
	}
}

func TestFoeHealingWord(t *testing.T) {
	priest := foeProfile(t, FoePriestAcolyte)
	if !FoeCastsHealingWord(priest, 5, 11, false) || FoeCastsHealingWord(priest, 11, 11, false) || FoeCastsHealingWord(priest, 5, 11, true) || FoeCastsHealingWord(foeProfile(t, FoeLemure), 5, 9, false) {
		t.Fatal("Healing Word is cast only by a wounded Acolyte with Divine Aid unspent")
	}
	r, err := ResolveFoeHealingWord(priest, "Acolyte", "id", 5, 11, 0, &attackDice{values: []int{2, 3}})
	if err != nil || r.Countered || r.Healing != 6 || r.HPAfter != 11 || r.Save != nil {
		t.Fatalf("uncountered = %+v, %v", r, err)
	}
	// Countered: Constitution save d20 5 + 1 = 6 against 13 fails.
	r, err = ResolveFoeHealingWord(priest, "Acolyte", "id", 5, 11, 13, &attackDice{values: []int{4}})
	if err != nil || !r.Countered || r.Healing != 0 || r.HPAfter != 5 || r.Save.Total != 6 || r.Save.Success {
		t.Fatalf("countered = %+v, %v", r, err)
	}
	if !strings.Contains(r.Note(), "dissipates") {
		t.Fatal(r.Note())
	}
	// The save succeeds: d20 12 + 1 = 13; the spell resolves once.
	r, err = ResolveFoeHealingWord(priest, "Acolyte", "id", 5, 11, 13, &attackDice{values: []int{11, 0, 0}})
	if err != nil || r.Countered || !r.Save.Success || r.Healing != 4 {
		t.Fatalf("saved = %+v, %v", r, err)
	}
}

// A companion's Divine Aid is Healing Word on anyone: 2d4 + 2, never above the maximum.
func TestDivineAidOnAnother(t *testing.T) {
	priest := foeProfile(t, FoePriestAcolyte)
	r, err := ResolveDivineAid(priest, "Sister Ode", "id", "Mira", "pc", 0, 40, &attackDice{values: []int{2, 3}})
	if err != nil || r.Healing != 9 || r.HPBefore != 0 || r.HPAfter != 9 || r.Target != "Mira" || r.TargetID != "pc" || r.Countered || r.Save != nil {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := ResolveDivineAid(priest, "Sister Ode", "id", "Mira", "pc", 0, 5, &attackDice{values: []int{2, 3}}); err != nil || r.HPAfter != 5 || r.Healing != 5 {
		t.Fatalf("over the maximum: %+v %v", r, err)
	}
	if _, err := ResolveDivineAid(foeProfile(t, FoeSkeleton), "Bones", "id", "Mira", "pc", 0, 40, &attackDice{values: []int{2, 3}}); err == nil {
		t.Fatal("a Skeleton cast Healing Word")
	}
}

func TestVenomousSnakeBiteBounds(t *testing.T) {
	p := foeProfile(t, FoeVenomousSnake)
	if reach, err := p.FoeReach(); err != nil || reach != 5 {
		t.Fatalf("Snake reach = %d, %v", reach, err)
	}
	if _, err := ResolveFoeAttack(p, "bite", 10, 6, IncomingAttack{}, &attackDice{values: []int{18, 3, 5}}); err == nil {
		t.Fatal("Bite reached six feet")
	}
	r, err := ResolveFoeAttack(p, "bite", 30, 5, IncomingAttack{}, &attackDice{values: []int{1}})
	if err != nil || r.Outcome != "miss" || r.Damage != 0 || len(r.FoeExtra) != 0 || r.SaveRider != nil {
		t.Fatalf("miss rolled damage or a save: %+v, %v", r, err)
	}
}
