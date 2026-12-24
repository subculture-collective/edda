package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// #1708 the pinned Rotting Fist and Multiattack of PDF p. 309.
func TestMummyRottingFist(t *testing.T) {
	p := foeProfile(t, FoeMummy)
	// Two Fists, never a Glare in place of one.
	if got := p.ActionSequence(MummyRottingFist, true); !slices.Equal(got, []string{MummyRottingFist, MummyRottingFist}) {
		t.Fatalf("Multiattack %v", got)
	}
	if _, _, err := p.FoeAttack("dreadful-glare"); err == nil {
		t.Fatal("Dreadful Glare is not an attack")
	}
	// +5 to hit, 1d10 + 3 Bludgeoning and 3d6 Necrotic. The test dice are
	// zero-based: a 10 and three 6s make 13 + 18 = 31.
	r, err := ResolveFoeAttack(p, MummyRottingFist, 16, 5, IncomingAttack{}, &attackDice{values: []int{10, 9, 5, 5, 5}})
	if err != nil || r.Outcome != "hit" || r.Total != 16 || r.Damage != 13 || r.DamageType != "bludgeoning" || len(r.FoeExtra) != 1 || r.FoeExtra[0].Damage != 18 || r.FoeExtra[0].DamageType != "necrotic" || r.SaveRider != nil {
		t.Fatalf("Fist %+v %v", r, err)
	}
	total, _, err := ApplyResistance(nil, DamagePart{Type: r.DamageType, Amount: r.Damage}, DamagePart{Type: r.FoeExtra[0].DamageType, Amount: r.FoeExtra[0].Damage})
	if err != nil || total != 31 {
		t.Fatalf("damage %d %v", total, err)
	}
	if miss, err := ResolveFoeAttack(p, MummyRottingFist, 17, 5, IncomingAttack{}, &attackDice{values: []int{10}}); err != nil || miss.Outcome != "miss" || miss.Damage != 0 || len(miss.FoeExtra) != 0 {
		t.Fatalf("miss %+v %v", miss, err)
	}
	if _, err := ResolveFoeAttack(p, MummyRottingFist, 10, 10, IncomingAttack{}, &attackDice{}); err == nil {
		t.Fatal("a Fist reached 10 feet")
	}
	if !p.TurnsToDust(MummyRottingFist) || p.TurnsToDust("slam") || (*FoeStatBlock)(nil).TurnsToDust(MummyRottingFist) {
		t.Fatal("only Rotting Fist turns its target to dust")
	}

	for name, alter := range map[string]func(*Monster){
		"Glare instead of one Fist": func(m *Monster) {
			m.Actions[0].Text = strings.Replace(m.Actions[0].Text, "makes two Rotting Fist attacks and uses", "makes one Rotting Fist attack and uses", 1)
		},
		"no Glare in Multiattack": func(m *Monster) { m.Actions[0].Effects = m.Actions[0].Effects[:1] },
		"attack bonus":            func(m *Monster) { a := *m.Actions[1].Attack; a.Bonus = 6; m.Actions[1].Attack = &a },
		"reach":                   func(m *Monster) { a := *m.Actions[1].Attack; a.Reach = 10; m.Actions[1].Attack = &a },
		"no Necrotic damage":      func(m *Monster) { m.Actions[1].Effects = slices.Delete(m.Actions[1].Effects, 1, 2) },
		"no curse":                func(m *Monster) { m.Actions[1].Effects = slices.Delete(m.Actions[1].Effects, 3, 4) },
		"no dust":                 func(m *Monster) { m.Actions[1].Effects = m.Actions[1].Effects[:7] },
	} {
		drift, _, _ := FoeRecord(FoeMummy)
		alter(&drift)
		if mummyShape(drift) {
			t.Fatal("accepted drift:", name)
		}
	}
}

// #1708: a creature Rotting Fist reduces to 0 Hit Points is dust. It makes no
// Death Saving Throws, and nothing Edda plays brings it back or questions it.
func TestDustDeath(t *testing.T) {
	for _, damage := range []int{31, 200} {
		_, drop, err := ResolvePlayerDamage(31, 60, damage, false, DeathSaves{})
		if err != nil {
			t.Fatal(err)
		}
		dust := DustDeath(drop)
		if dust.Event != ZeroHPDust || !dust.After.Dead || dust.HPAfter != 0 || dust.Damage != damage || !strings.Contains(dust.Reason, "turns to dust") || !slices.Contains(dust.SourceIDs, RottingFistSource) {
			t.Fatalf("%d damage: %+v", damage, dust)
		}
	}
	for cause, revivable := range map[string]bool{DeathByDamage: true, DeathByDust: false} {
		stats, err := json.Marshal(map[string]any{DeathRecordKey: NewDeathRecord(100, cause)})
		if err != nil {
			t.Fatal(err)
		}
		if _, speaks := SpeakDeadDeath(stats, 110); Revivable(stats, 110) != revivable || speaks != revivable || LeftNoBody(stats) == revivable {
			t.Fatalf("%s: revivable %t, speaks %t", cause, Revivable(stats, 110), speaks)
		}
	}
}
