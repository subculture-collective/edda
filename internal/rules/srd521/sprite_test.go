package srd521

import "testing"

func TestSpriteNeedleSwordAndPinnedStatistics(t *testing.T) {
	m, v, err := FoeRecord(FoeSprite)
	if err != nil || !spriteShape(m) || m.Speeds["fly"] != 40 || m.Skills["stealth"] != 8 || len(m.Senses.Special) != 0 {
		t.Fatalf("Sprite stats %+v %v", m, err)
	}
	sprite := FoeStatBlock{Slug: FoeSprite, Version: v}
	a, err := ResolveFoeAttack(sprite, SpriteNeedleSword, 15, 5, IncomingAttack{}, &attackDice{values: []int{14, 3}})
	if err != nil || a.Damage != 8 || a.Modifier.Value != 6 || a.DamageType != "piercing" || a.SaveRider != nil {
		t.Fatalf("Needle Sword %+v %v", a, err)
	}
	if _, err := ResolveFoeAttack(sprite, SpriteNeedleSword, 15, 6, IncomingAttack{}, &attackDice{}); err == nil {
		t.Fatal("Needle Sword exceeded five feet")
	}
	for _, id := range []string{"enchanting-bow", "heart-sight", "invisibility"} {
		if _, _, err := sprite.FoeAttack(id); err == nil {
			t.Fatalf("unqualified action offered: %s", id)
		}
	}
	m.HP.Average = 2
	if spriteShape(m) {
		t.Fatal("prior-edition HP was accepted")
	}
}
