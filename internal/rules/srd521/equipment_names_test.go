package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEquipmentNamed(t *testing.T) {
	for name, identity := range map[string]string{
		"Longsword": "longsword/variant/standard", "a longsword": "longsword/variant/standard", "Thieves' Tools": "thieves-tools/variant/standard",
		"thieves’ tools": "thieves-tools/variant/standard", "Hooded Lantern": "lantern-hooded/variant/standard", "Lantern, Hooded": "lantern-hooded/variant/standard",
		"torches": "torch/variant/standard", "Ropes": "rope/variant/standard", "Crossbow bolts": "ammunition/variant/bolts", "sling bullets": "ammunition/variant/bullets-sling",
		"Holy Symbol": "holy-symbol/variant/amulet", "holy symbol (emblem)": "holy-symbol/variant/emblem", "Arcane Focus (crystal)": "arcane-focus/variant/crystal",
		"Arcane Focus (Quarterstaff)": "arcane-focus/variant/staff", "Quarterstaff": "quarterstaff/variant/standard", "Traveler's Clothes": "clothes-travelers/variant/standard",
		"Gaming Set (Dice)": "gaming-set/variant/dice", "lute": "musical-instrument/variant/lute", "Glass": "", "dragon scale": "", "": "",
	} {
		listing, err := EquipmentNamed(name)
		if identity == "" {
			if err == nil {
				t.Errorf("%q named %s", name, listing.Identity)
			}
			continue
		}
		if err != nil || listing.Identity != itemIdentityPrefix+identity {
			t.Errorf("%q: %s, %v", name, listing.Identity, err)
		}
	}
	if _, err := EquipmentNamed("rusty longsword"); err == nil || !strings.Contains(err.Error(), "the list has Longsword") {
		t.Fatalf("no hint: %v", err)
	}
	listings, err := equipmentListings()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range listings {
		if got, err := EquipmentNamed(want.Name); err != nil || got.Identity != want.Identity {
			t.Errorf("%s names %s, %v", want.Name, got.Identity, err)
		}
	}
}

// An item saved under its creation ID is the same item everywhere it is read.
func TestEquipmentCreationID(t *testing.T) {
	listings, err := equipmentListings()
	if err != nil {
		t.Fatal(err)
	}
	for _, listing := range listings {
		id := listing.CreationID()
		properties, _ := json.Marshal(map[string]string{"srd521_id": id})
		bought, _ := json.Marshal(map[string]string{"srd521_item": listing.Identity})
		if strings.HasSuffix(listing.Identity, "/variant/standard") && EquipmentIdentityForSlug(id) != listing.Identity {
			t.Errorf("%s: %q is %s", listing.Identity, id, EquipmentIdentityForSlug(id))
		}
		want, wanted := ReadHandItem(bought)
		if held, ok := ReadHandItem(properties); ok != wanted || held.Slug != want.Slug || held.SourceID != want.SourceID {
			t.Errorf("%s: %q is held as %+v, not %+v", listing.Identity, id, held, want)
		}
		if listing.tool != nil && toolListing(id).Identity != listing.Identity {
			t.Errorf("%s: %q is the tool %s", listing.Identity, id, toolListing(id).Identity)
		}
	}
	if arrows, _ := EquipmentNamed("Arrows"); arrows.CreationID() != "arrows" {
		t.Errorf("arrows are saved as %q", arrows.CreationID())
	}
}

func TestSuggestPayment(t *testing.T) {
	for name, tc := range map[string]struct {
		holding      Coins
		price        int64
		paid, change Coins
	}{
		"exact, largest first":     {Coins{GP: 20, PP: 2}, 1500, Coins{PP: 1, GP: 5}, Coins{}},
		"exact in small coins":     {Coins{SP: 12, GP: 1}, 70, Coins{SP: 7}, Coins{}},
		"exact past a larger coin": {Coins{GP: 1, EP: 1, SP: 4}, 90, Coins{EP: 1, SP: 4}, Coins{}},
		"change from one coin":     {Coins{GP: 3}, 4, Coins{GP: 1}, Coins{SP: 9, CP: 6}},
		"no coin given both ways":  {Coins{GP: 1, SP: 5}, 70, Coins{GP: 1}, Coins{SP: 3}},
		"smallest coin that works": {Coins{PP: 1, GP: 1, EP: 1}, 30, Coins{EP: 1}, Coins{SP: 2}},
		"everything":               {Coins{CP: 3, SP: 1}, 13, Coins{CP: 3, SP: 1}, Coins{}},
	} {
		paid, change, ok := tc.holding.SuggestPayment(tc.price)
		if !ok || paid != tc.paid || change != tc.change {
			t.Errorf("%s: paid %s, change %s, %v", name, paid, change, ok)
		}
		if _, err := tc.holding.Pay(tc.price, paid, change); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, ok := (Coins{GP: 1}).SuggestPayment(101); ok {
		t.Error("paid more than the purse holds")
	}
	for price := int64(1); price <= 1111; price++ {
		holding := Coins{PP: 1, GP: 1, EP: 0, SP: 1, CP: 1}
		paid, change, ok := holding.SuggestPayment(price)
		if _, err := holding.Pay(price, paid, change); !ok || err != nil {
			t.Fatalf("%d: %s, %s, %v", price, paid, change, err)
		}
	}
}

func TestStoryGiftNamed(t *testing.T) {
	for name, want := range map[string]StoryGift{
		"dagger":                 {ID: "dagger", Name: "Dagger", ItemType: "weapon", PriceCP: 200, Pieces: 1},
		"Healing Potion":         {ID: healingPotionSlug, Name: "Potion of Healing", ItemType: "consumable", PriceCP: 5000, Pieces: 1},
		"arrows":                 {ID: "arrows", Name: "Arrows", ItemType: "misc", PriceCP: 100, Pieces: 20},
		"Leather Armor":          {ID: "leather-armor", Name: "Leather Armor", ItemType: "armor", PriceCP: 1000, Pieces: 1, Single: true},
		"Waterskin":              {ID: "waterskin", Name: "Waterskin", ItemType: "misc", PriceCP: 20, Pieces: 1, Single: true},
		"Arcane Focus (crystal)": {ID: "arcane-focus-crystal", Name: "Arcane Focus (Crystal)", ItemType: "misc", PriceCP: 1000, Pieces: 1},
	} {
		if got, err := StoryGiftNamed(name); err != nil || got != want {
			t.Errorf("%q: %+v, %v", name, got, err)
		}
	}
	if _, err := StoryGiftNamed("Vorpal Sword"); err == nil {
		t.Error("a Vorpal Sword is on the equipment list")
	}
}
