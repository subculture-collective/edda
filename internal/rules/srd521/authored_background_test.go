package srd521

import "testing"

func deckhand() AuthoredBackground {
	id := EquipmentIdentityForSlug
	return AuthoredBackground{Name: "Deckhand", Abilities: []string{"strength", "dexterity", "wisdom"}, Feat: "skilled", Skills: []string{"athletics", "perception"}, Tool: id("navigators-tools"), Items: []BackgroundItem{{id("navigators-tools"), 1}, {id("dagger"), 2}}, Gold: 21}
}

func TestAuthoredBackground(t *testing.T) {
	b := deckhand()
	p, err := b.equipment()
	if err != nil || len(p.Items) != 2 || p.Items[1].ID != "dagger" || p.Items[1].Quantity != 2 || p.Gold != 21 {
		t.Fatalf("%+v %v", p, err)
	}
	for _, change := range []func(*AuthoredBackground){
		func(b *AuthoredBackground) { b.Abilities = b.Abilities[:2] },
		func(b *AuthoredBackground) { b.Abilities = append(b.Abilities, "intelligence") },
		func(b *AuthoredBackground) { b.Abilities[1] = b.Abilities[0] },
		func(b *AuthoredBackground) { b.Skills[0] = b.Skills[1] },
		func(b *AuthoredBackground) { b.Skills = b.Skills[:1] },
		func(b *AuthoredBackground) { b.Skills = append(b.Skills, "survival") },
		func(b *AuthoredBackground) { b.Tool = "" },
		func(b *AuthoredBackground) { b.Tool = EquipmentIdentityForSlug("dagger") },
		func(b *AuthoredBackground) { b.Feat = "defense" },
		func(b *AuthoredBackground) { b.Gold-- },
		func(b *AuthoredBackground) { b.Gold++ },
		func(b *AuthoredBackground) { b.Items[0].Quantity = int(^uint(0) >> 1) },
		func(b *AuthoredBackground) { b.Items[0].Identity = "unknown" },
		func(b *AuthoredBackground) {
			b.Items = []BackgroundItem{{EquipmentIdentityForSlug("longsword"), 1}}
			b.Gold = 35
		},
		func(b *AuthoredBackground) {
			b.Items = []BackgroundItem{{EquipmentIdentityForSlug("shield"), 1}}
			b.Gold = 40
		},
	} {
		bad := deckhand()
		change(&bad)
		if bad.Validate() == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	a := AbilityRecord{Method: "standard", Base: map[string]int{"strength": 15, "dexterity": 14, "constitution": 13, "intelligence": 12, "wisdom": 10, "charisma": 8}, Increases: map[string]int{"strength": 2, "wisdom": 1}}
	scores, err := b.Scores(a)
	if err != nil || scores["strength"] != 17 || scores["wisdom"] != 11 {
		t.Fatal(scores, err)
	}
	a.Increases = map[string]int{"strength": 2, "constitution": 1}
	if _, err = b.Scores(a); err == nil {
		t.Fatal("accepted Soldier adjustment")
	}
}
