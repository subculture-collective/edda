package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMagicAmmunitionNames(t *testing.T) {
	for name, want := range map[string]MagicShot{
		"+1 Arrows":                    {Item: "+1 Arrows", Slug: "arrows", Bonus: 1},
		"+3 Bolts":                     {Item: "+3 Bolts", Slug: "bolts", Bonus: 3},
		"+2 Arrow":                     {Item: "+2 Arrows", Slug: "arrows", Bonus: 2},
		"Arrows of Dragon Slaying":     {Item: "Arrows of Dragon Slaying", Slug: "arrows", Slays: "dragon"},
		"Arrow of Undead Slaying":      {Item: "Arrows of Undead Slaying", Slug: "arrows", Slays: "undead"},
		"Bolts of Monstrosity Slaying": {Item: "Bolts of Monstrosity Slaying", Slug: "bolts", Slays: "monstrosity"},
		"Bolts of Slaying (fey)":       {Item: "Bolts of Fey Slaying", Slug: "bolts", Slays: "fey"},
	} {
		gift, found, err := MagicGiftNamed(name)
		if err != nil || !found {
			t.Errorf("%s: %v, %v", name, found, err)
			continue
		}
		if gift.Permanent() || gift.Item.Listing.ItemType() != "misc" {
			t.Errorf("%s is a lasting %s item", name, gift.Item.Listing.ItemType())
		}
		raw, err := json.Marshal(gift.Properties)
		if err != nil {
			t.Fatal(err)
		}
		shot, ok := ReadShot(raw)
		if !ok || shot != want {
			t.Errorf("%s reads as %+v, want %+v", name, shot, want)
		}
		if weight, known := gift.Item.Weight(20); !known || weight != WholePounds(1) && want.Slug == "arrows" {
			t.Errorf("20 %s weigh %v", name, weight)
		}
	}
	for name, want := range map[string]string{
		"Ammunition, +1":        "+1 Arrows",
		"Ammunition of Slaying": "Arrows of Dragon Slaying",
	} {
		if _, found, err := MagicGiftNamed(name); !found || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, %v", name, found, err)
		}
	}
	if len(slainTypes()) != 14 {
		t.Errorf("creature types %v", slainTypes())
	}
}

func TestMagicAmmunitionAttack(t *testing.T) {
	_, sheet := fighterSheet(t, 5, 16, nil)
	bow := mustWeapon(t, "shortbow")
	plain, err := ResolveWeaponAttack(sheet, bow, 10, IncomingAttack{}, &seqDice{faces: []int{12, 4}})
	if err != nil {
		t.Fatal(err)
	}
	shot := MagicShot{Item: "+2 Arrows", Slug: "arrows", Bonus: 2}
	magic, err := ResolveWeaponAttack(sheet, bow, 10, IncomingAttack{Shot: &shot}, &seqDice{faces: []int{12, 4}})
	if err != nil {
		t.Fatal(err)
	}
	if magic.Total != plain.Total+2 || magic.Damage != plain.Damage+2 || magic.Shot == &shot || magic.Shot.Item != shot.Item {
		t.Fatalf("plain %+v, magic %+v", plain, magic)
	}
	// It stacks with a magic bow, and a hit made later from a miss counts it too.
	facts := IncomingAttack{Shot: &shot, MagicWeapon: 1}
	if both := WeaponDamageModifier(sheet, bow, facts, false); both != WeaponDamageModifier(sheet, bow, IncomingAttack{}, false)+3 {
		t.Fatalf("damage modifier %d", both)
	}
	slay := MagicShot{Slays: "dragon"}
	if err := slay.Slay(true, &seqDice{faces: []int{1, 2, 3, 4, 5, 6}}); err != nil || slay.Damage.Damage != 10 || slay.Damage.DamageType != "force" {
		t.Fatalf("%+v, %v", slay.Damage, err)
	}
}

func TestShotOption(t *testing.T) {
	item, options, ok := ParseWeaponEntry("bow+shot-7b1f+reckless")
	if !ok || item != "bow" || options.Shot != "7b1f" || !options.Reckless {
		t.Fatalf("%s %+v %v", item, options, ok)
	}
	if _, _, ok := ParseWeaponEntry("bow+shot-"); ok {
		t.Fatal("an empty choice of ammunition was accepted")
	}
	if _, options, ok := ParseWeaponEntry("bow+true-strike-radiant+shot-7b1f"); !ok || options.Shot != "7b1f" {
		t.Fatalf("%+v %v", options, ok)
	}
}

func TestBoughtItemsRollTheirType(t *testing.T) {
	for _, c := range []struct {
		identity string
		face     int
		key      string
		want     string
	}{
		{RingOfResistanceID, 3, ItemResistanceKey, "fire"},
		{ArmorOfResistanceID, 10, ItemResistanceKey, "thunder"},
		{AmmunitionOfSlayingID, 26, ItemSlaysKey, "dragon"},
		{AmmunitionOfSlayingID, 100, ItemSlaysKey, "undead"},
	} {
		listing, err := MagicListingFor(itemIdentityPrefix + c.identity + "/variant/standard")
		if err != nil {
			t.Fatal(err)
		}
		rolled, err := listing.RollType(&seqDice{faces: []int{c.face}})
		if err != nil || listing.RollsType() == "" || rolled[c.key] != c.want {
			t.Errorf("%s on %d: %v %v", c.identity, c.face, rolled, err)
		}
	}
	bonus, err := MagicListingFor(itemIdentityPrefix + AmmunitionBonusID + "/variant/plus-1")
	if err != nil || bonus.RollsType() != "" || bonus.Pieces() != 10 {
		t.Errorf("+1 ammunition: %+v %v", bonus, err)
	}
}
