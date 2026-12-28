package srd521

import (
	"slices"
	"strings"
	"testing"
)

// Every use belongs to an item of the equipment list and says what it does.
func TestGearTable(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range gearUses {
		if key := a.Slug + ":" + a.Use; seen[key] || a.Label == "" || a.Deed == "" || a.Cost == "" {
			t.Errorf("%s: %+v", key, a)
		} else {
			seen[key] = true
		}
		if _, err := EquipmentListingFor(a.SourceID()); err != nil {
			t.Errorf("%s is no equipment", a.Slug)
		}
		if got, ok := GearActionOf(a.Slug, a.Use); !ok || got.Label != a.Label || GearRank(a) < 0 || len(GearActionsOf(a.Slug)) == 0 {
			t.Errorf("%s:%s isn't found again", a.Slug, a.Use)
		}
		id, use, fast, ok := ParseGearEntry(a.Entry("item") + ":" + FastHandsEntry)
		if id != "item" || use != a.Use || !fast || !ok {
			t.Errorf("entry of %s:%s: %s %s %t %t", a.Slug, a.Use, id, use, fast, ok)
		}
		if (a.DC > 0) != (a.Ability != "") {
			t.Errorf("%s:%s: a check needs both an ability and a DC", a.Slug, a.Use)
		}
	}
	if _, _, _, ok := ParseGearEntry("item:throw:again"); ok {
		t.Error("parsed a third part")
	}
}

func TestThrownGearRules(t *testing.T) {
	water, _ := ThrownGearOf("holy-water")
	acid, _ := ThrownGearOf("acid")
	if !water.Hurts("Undead") || !water.Hurts("fiend") || water.Hurts("Beast") || !acid.Hurts("Beast") {
		t.Error("Holy Water hurts Fiends and Undead only")
	}
	if ThrownGearDC(3, 2) != 13 {
		t.Error("8 + Dexterity modifier + Proficiency Bonus")
	}
	for slug, want := range map[string]string{"alchemists-fire": "start burning", "net": "Huge or larger", "holy-water": "a Fiend or an Undead", "acid": "2d6 Acid"} {
		if g, ok := ThrownGearOf(slug); !ok || !strings.Contains(g.Text(), want) {
			t.Errorf("%s: %q", slug, g.Text())
		}
	}
}

func TestGearHolds(t *testing.T) {
	for _, h := range gearHolds {
		i := h.Instance("one")
		if err := (Conditions{Instances: []ConditionInstance{i}}).Validate(); err != nil {
			t.Errorf("%s: %v", h.Slug, err)
		}
		if HeldGear(i) != "one" || HeldGear(h.Fixed("one")) != "one" || !IsGearHold(i.ID) {
			t.Errorf("%s: whose is %+v", h.Slug, i)
		}
		if from, ok := GearHoldFrom(i.Source); !ok || from.Slug != h.Slug {
			t.Errorf("%s: from %+v", h.Slug, from)
		}
		for _, e := range h.Escapes {
			if got, ok := EscapeWith(i, e.Skill); !ok || got.DC != e.DC {
				t.Errorf("%s: escape with %s: %+v", h.Slug, e.Skill, got)
			}
		}
	}
	if HeldGear(ConditionInstance{ID: "gear:one", Condition: ConditionRestrained, Source: SourceID("web")}) != "" {
		t.Error("a Web is no gear")
	}
}

func TestBasicPoison(t *testing.T) {
	for slug, want := range map[string][2]bool{"dagger": {true, false}, "longbow": {}, "mace": {}, "arrows": {false, true}, "bullets-sling": {}, "greataxe": {true, false}} {
		if weapon, ammunition := PoisonFits(slug); weapon != want[0] || ammunition != want[1] {
			t.Errorf("%s: %t %t", slug, weapon, ammunition)
		}
	}
	if p := CoatWith("a", "arrows", 20, 100); p.Left != 3 || !p.Live(159) || p.Live(160) || p.Live(99) {
		t.Errorf("arrows: %+v", p)
	}
	if p := CoatWith("a", "arrows", 2, 0); p.Left != 2 {
		t.Errorf("two arrows: %+v", p)
	}
	p := CoatWith("a", "dagger", 1, 0)
	if p.Left != 1 {
		t.Errorf("a dagger: %+v", p)
	}
	if rolled, amount, err := p.Damage(&zeroFaces{3}); err != nil || amount != 3 || !slices.Equal(rolled, []int{3}) {
		t.Errorf("damage: %v %d %v", rolled, amount, err)
	}
	if kept, err := DecodeWeaponPoison([]byte(`{"srd521_poison":{"id":"a","started_at":0,"expires_at":60,"left":1}}`)); err != nil || !kept.Live(5) {
		t.Errorf("kept: %+v, %v", kept, err)
	}
	if kept, err := DecodeWeaponPoison([]byte(`{}`)); err != nil || kept.Live(5) {
		t.Errorf("none: %+v, %v", kept, err)
	}
}

func TestBluntAndHoist(t *testing.T) {
	for slug, want := range map[string]bool{"light-hammer": true, "club": true, "dagger": false, "sling": false, "smiths-tools": true, "rope": false} {
		if Blunt(slug) != want {
			t.Errorf("%s: %t", slug, !want)
		}
	}
	if sheet := resourceBuild(t, "fighter", 5, 10).sheet(); HoistPounds(sheet) != 4*30*16 {
		t.Errorf("hoists %d pounds", HoistPounds(sheet))
	}
}

// A lit Torch is a weapon that deals 1 Fire damage, whatever the attacker's Strength.
func TestTorchAttack(t *testing.T) {
	sheet, torch := resourceBuild(t, "fighter", 5, 10).sheet(), mustWeapon(t, Torch)
	for _, dice := range [][]int{{10}, {20}} {
		if r, err := ResolveWeaponAttack(sheet, torch, 5, IncomingAttack{}, &zeroFaces{dice[0]}); err != nil || r.Damage != 1 || r.DamageType != "fire" {
			t.Errorf("a d20 of %d: %+v, %v", dice[0], r, err)
		}
	}
}

func TestChangeFlame(t *testing.T) {
	lit, err := ChangeFlame(LampFuel{}, 100, true)
	if err != nil || lit.Remaining != FlameSeconds || *lit.LitAt != 100 {
		t.Fatalf("a new torch: %+v, %v", lit, err)
	}
	if _, err := ChangeFlame(lit, 200, true); err == nil {
		t.Error("lit twice")
	}
	out, err := ChangeFlame(lit, 700, false)
	if err != nil || out.Remaining != FlameSeconds-600 || out.LitAt != nil {
		t.Fatalf("put out: %+v, %v", out, err)
	}
	if _, err := ChangeFlame(out, 700, false); err == nil {
		t.Error("put out twice")
	}
	if again, err := ChangeFlame(out, 5000, true); err != nil || again.Remaining != FlameSeconds-600 {
		t.Errorf("lit again: %+v, %v", again, err)
	}
	if _, err := ChangeFlame(lit, 100+FlameSeconds, true); err == nil || err.Error() != "It has burnt out." {
		t.Errorf("burnt out: %v", err)
	}
}

func TestCarriedFocus(t *testing.T) {
	item := func(slug, variant string) string { return itemIdentityPrefix + slug + "/variant/" + variant }
	for _, tc := range []struct {
		class, identity string
		want            bool
	}{
		{"bard", item("musical-instrument", "lute"), true}, {"bard", item("lute", "standard"), true}, {"bard", item("holy-symbol", "amulet"), false},
		{"cleric", item("holy-symbol", "emblem"), true}, {"paladin", item("holy-symbol", "standard"), true}, {"cleric", item("arcane-focus", "orb"), false},
		{"ranger", item("druidic-focus", "yew-wand"), true}, {"ranger", item("druidic-focus-quarterstaff", "standard"), true},
		{"sorcerer", item("arcane-focus", "crystal"), true}, {"sorcerer", item("arcane-focus-crystal", "standard"), true},
		{"druid", item("druidic-focus", "yew-wand"), false}, {"wizard", item("arcane-focus", "orb"), false},
	} {
		if CarriedFocus(tc.class, tc.identity) != tc.want {
			t.Errorf("%s with %s: %t", tc.class, tc.identity, !tc.want)
		}
	}
	if !IsComponentPouch(item("component-pouch", "standard")) || IsComponentPouch(item("pouch", "standard")) {
		t.Error("the Component Pouch")
	}
}
