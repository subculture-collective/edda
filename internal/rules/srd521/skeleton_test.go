package srd521

import "testing"

func skeletonProfile(t *testing.T, action string) SkeletonProfile {
	t.Helper()
	_, version, err := SkeletonRecord()
	if err != nil {
		t.Fatal(err)
	}
	return SkeletonProfile{Version: version, ActionID: action}
}

// The exact stat block of PDF p. 325 (#1684): Bludgeoning 5 becomes 10, Poison
// is ignored, and the Skeleton can't speak.
func TestSkeletonStatistics(t *testing.T) {
	m, _, err := SkeletonRecord()
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Skeleton" || m.Type != "undead" || m.AC != 14 || m.HP.Average != 13 || m.Speeds["walk"] != 30 || m.Initiative.Modifier != 3 || m.Abilities["dex"].Score != 16 || m.Senses.PassivePerception != 9 || m.Senses.Special["darkvision"] != 60 || m.CR != "1/4" || m.ProficiencyBonus != 2 {
		t.Fatalf("record: %+v", m)
	}
	if SkeletonDamage("bludgeoning", 5) != 10 || SkeletonDamage("poison", 7) != 0 || SkeletonDamage("piercing", 5) != 5 || SkeletonDamage("necrotic", 4) != 4 {
		t.Fatal("Skeleton damage defenses")
	}
	if !SkeletonImmuneTo("exhaustion") || !SkeletonImmuneTo(ConditionPoisoned) || SkeletonImmuneTo(ConditionFrightened) || SkeletonCanSpeak() {
		t.Fatal("Skeleton condition immunities or speech")
	}
	// A drifted record fails closed: a Necrotic Immunity, or a spell list.
	for name, mutate := range map[string]func(*Monster){
		"necrotic immunity": func(m *Monster) { m.Immunities = append(m.Immunities, "necrotic") },
		"verbal casting":    func(m *Monster) { m.Languages = []string{"Common"} },
		"multiattack":       func(m *Monster) { m.Actions = append([]MonsterAction{{ID: "multiattack"}}, m.Actions...) },
		"hit points":        func(m *Monster) { m.HP.Average = 14 },
	} {
		drifted := m
		drifted.Actions = append([]MonsterAction(nil), m.Actions...)
		drifted.Immunities = append([]string(nil), m.Immunities...)
		mutate(&drifted)
		if skeletonShape(drifted) {
			t.Errorf("%s: drifted record accepted", name)
		}
	}
}

// The Shortsword and Shortbow of PDF p. 326 (#1685): +5 and 1d6 + 3 Piercing,
// so a d6 of 6 deals 9; the bow reaches 320 feet with Disadvantage beyond 80.
func TestSkeletonAttacks(t *testing.T) {
	sword, err := ResolveSkeletonAttack(skeletonProfile(t, SkeletonShortsword), 14, 5, IncomingAttack{}, &zombieDice{values: []int{8, 5}})
	if err != nil {
		t.Fatal(err)
	}
	if sword.Outcome != "hit" || sword.Weapon != "Shortsword" || sword.Total != 14 || sword.Damage != 9 || sword.DamageType != "piercing" || len(sword.Disadvantage) != 0 {
		t.Fatalf("shortsword: %+v", sword)
	}
	if _, err := ResolveSkeletonAttack(skeletonProfile(t, SkeletonShortsword), 14, 10, IncomingAttack{}, &zombieDice{}); err == nil {
		t.Fatal("Shortsword at 10 feet")
	}
	near, err := ResolveSkeletonAttack(skeletonProfile(t, SkeletonShortbow), 12, 80, IncomingAttack{}, &zombieDice{values: []int{9, 5}})
	if err != nil || near.Outcome != "hit" || near.Damage != 9 || len(near.Disadvantage) != 0 {
		t.Fatalf("shortbow at 80 feet: %+v %v", near, err)
	}
	// Beyond 80 feet the roll has Disadvantage: the lower of 18 and 3 misses.
	far, err := ResolveSkeletonAttack(skeletonProfile(t, SkeletonShortbow), 12, 81, IncomingAttack{}, &zombieDice{values: []int{17, 2}})
	if err != nil || far.Outcome != "miss" || len(far.Disadvantage) != 1 || far.Disadvantage[0] != SkeletonLongRange {
		t.Fatalf("shortbow at 81 feet: %+v %v", far, err)
	}
	if _, err := ResolveSkeletonAttack(skeletonProfile(t, SkeletonShortbow), 12, 321, IncomingAttack{}, &zombieDice{}); err == nil {
		t.Fatal("Shortbow at 321 feet")
	}
	// No other action, revision or dice-less roll is accepted.
	for _, p := range []SkeletonProfile{{Version: skeletonProfile(t, "").Version, ActionID: "multiattack"}, {Version: "skeleton-v1:stale", ActionID: SkeletonShortsword}} {
		if _, err := ResolveSkeletonAttack(p, 12, 5, IncomingAttack{}, &zombieDice{}); err == nil {
			t.Fatalf("profile %+v accepted", p)
		}
	}
	if _, err := ResolveSkeletonAttack(skeletonProfile(t, SkeletonShortsword), 12, 5, IncomingAttack{}, nil); err == nil {
		t.Fatal("no dice")
	}
}
