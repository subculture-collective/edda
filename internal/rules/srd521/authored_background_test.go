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
		func(b *AuthoredBackground) { b.Feat = "grappler" },
		func(b *AuthoredBackground) { b.Feat = "boon-of-fate" },
		func(b *AuthoredBackground) {
			b.Items = []BackgroundItem{{EquipmentIdentityForSlug("leather-armor"), 1}}
			b.Gold = 40
		},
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

func TestCampaignBackgroundCustomSoldier(t *testing.T) {
	d := deckhand()
	d.Name = "Soldier"
	d.Feat = "savage-attacker"
	d.Skills[1] = "survival"
	d.Abilities[2] = "constitution"
	base := map[string]int{"strength": 15, "dexterity": 13, "constitution": 14, "intelligence": 8, "wisdom": 12, "charisma": 10}
	pending := &CampaignBackground{Assignment: AbilityRecord{Base: base, Method: "standard"}}
	f := &FeatSelectionFixture{Entitled: true, Profile: FeatSelectionFixtureProfile, BackgroundChoice: &BackgroundChoice{Version: "5.2.1", Campaign: pending}}
	b := &Build{Abilities: base, FeatSelection: f}
	published := CampaignBackground{Version: "b90cdb50-ec1f-4001-86cc-53483fb94dcb", Definition: &d}
	entry := "background/gm/" + published.Version + "/b/102"
	for _, bad := range []string{"background/soldier/a/dice", entry + "0", "background/gm/" + published.Version + "/b/300"} {
		if _, _, err := b.SelectCampaignBackground(bad, published); err == nil {
			t.Fatal(bad)
		}
	}
	pack, delta, err := b.SelectCampaignBackground(entry, published)
	if err != nil || delta != 1 || b.Abilities["constitution"] != 16 || pack.Gold != 50 || len(pack.Items) != 0 || !f.backgroundValid(1) || len(f.Feats) != 1 || f.Feats[0].Feat != "savage-attacker" {
		t.Fatal(pack, delta, err)
	}
	if _, _, err = b.SelectCampaignBackground(entry, published); err == nil {
		t.Fatal("repeated grant")
	}
	if f.BackgroundChoice.Grants[1].ID != "survival" || f.BackgroundChoice.Grants[1].SourceID != published.source() || originBackgrounds["soldier"].skills[1] != "intimidation" {
		t.Fatal("provenance")
	}
	f.BackgroundChoice.Grants[1].SourceID = "other"
	if f.backgroundValid(1) {
		t.Fatal("forged provenance")
	}
}
