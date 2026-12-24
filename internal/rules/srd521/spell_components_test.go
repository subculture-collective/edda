package srd521

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Each priced Material component a playable spell names can be had: from the
// component goods, from the equipment list or as the coins themselves.
func TestPricedSpellComponentsAreGoods(t *testing.T) {
	elsewhere := map[string]string{
		ProtectionFromEvilAndGoodSpell: "Holy Water", IllusoryScriptSpell: "Ink",
		DetectThoughtsSpell: "", GentleReposeSpell: "", TrueStrikeSpell: "",
	}
	worth := regexp.MustCompile(`worth ([0-9,]+)\+ GP`)
	for _, spell := range cohortSpellContracts() {
		needs := spellComponentNeeds[spell.ID]
		name, other := elsewhere[spell.ID]
		if !spell.Costly {
			if len(needs) > 0 {
				t.Errorf("%s names no priced component", spell.ID)
			}
			continue
		}
		if (len(needs) > 0) == other {
			t.Errorf("%s: %d component goods, elsewhere %v", spell.ID, len(needs), other)
			continue
		}
		var asked []int
		for _, match := range worth.FindAllStringSubmatch(spell.MaterialText, -1) {
			gp, _ := strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
			asked = append(asked, gp)
		}
		if name != "" {
			listing, err := EquipmentNamed(name)
			if err != nil || len(asked) != 1 || listing.PriceCP < int64(asked[0])*GoldValueCP {
				t.Errorf("%s: %s at %d CP for %v GP, %v", spell.ID, name, listing.PriceCP, asked, err)
			}
			continue
		}
		var sold []int
		for _, need := range needs {
			if ComponentIdentity(need.id, need.gp) == "" {
				t.Errorf("%s: no %s worth %d GP is sold", spell.ID, need.id, need.gp)
			}
			if !slices.Contains(sold, need.gp) {
				sold = append(sold, need.gp)
			}
		}
		if !other && !slices.Equal(sold, asked) {
			t.Errorf("%s asks for %v GP and is sold %v", spell.ID, asked, sold)
		}
	}
}

func TestSpellComponentNames(t *testing.T) {
	for name, want := range map[string]string{
		"Diamond (300 GP)":                       "edda:component/diamond/300",
		"a diamond worth 1,000 gp":               "edda:component/diamond/1000",
		"Diamond":                                "edda:component/diamond/50",
		"diamonds worth 25,000+ GP":              "edda:component/diamond/25000",
		"100 GP pearl":                           "edda:component/pearl/100",
		"diamond dust worth at least 100 gold":   "edda:component/diamond-dust/100",
		"Powder of crushed black pearl (500 GP)": "edda:component/black-pearl-powder/500",
		"incense worth 10 gold pieces":           "edda:component/incense/10",
		"Divinatory token":                       "edda:component/divinatory-tokens/25",
		"Gem-encrusted bowl":                     "edda:component/gem-encrusted-bowl/1000",
		"Rare inks (75 GP)":                      "edda:component/rare-inks/75",
	} {
		listing, err := EquipmentNamed(name)
		if err != nil || listing.Identity != want {
			t.Errorf("%q: %s, %v", name, listing.Identity, err)
			continue
		}
		again, err := EquipmentListingFor(want)
		if err != nil || again.Name != listing.Name || again.PriceCP != listing.PriceCP {
			t.Errorf("%s: %+v, %v", want, again, err)
		}
		if weight, err := CargoWeight(CargoRecord{Identity: want, Quantity: 2}); err != nil || weight != WholePounds(0) {
			t.Errorf("%s weighs %s, %v", want, weight, err)
		}
	}
	for _, name := range []string{"Pearl (20 GP)", "Diamond (30,000 GP)"} {
		if _, err := EquipmentNamed(name); !errors.Is(err, ErrNoEquipmentListing) || !strings.Contains(err.Error(), "is a spell component worth") {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"Diamond ring (300 GP)", "2 pearls worth 100 GP", "The Pearl of Kesh"} {
		if _, err := EquipmentNamed(name); err == nil || strings.Contains(err.Error(), "spell component") {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, identity := range []string{"edda:component/diamond/49", "edda:component/diamond/0300", "edda:component/diamond", "edda:component/ruby/50", "edda:component/diamond/300/1"} {
		if _, err := EquipmentListingFor(identity); !errors.Is(err, ErrNoEquipmentListing) {
			t.Errorf("%s: %v", identity, err)
		}
	}
}

// No component takes the name of listed Equipment, except that a reliquary with
// no worth is the Holy Symbol. Each keeps its value or not as SRD 5.2.1 p. 89
// says.
func TestSpellComponentGoods(t *testing.T) {
	names, err := equipmentNames()
	if err != nil {
		t.Fatal(err)
	}
	for key, c := range componentNames() {
		if listing, taken := names[key]; taken && c.ID != HolyAuraReliquary {
			t.Errorf("%s and %s share the name %q", c.ID, listing.Identity, key)
		}
	}
	for name, want := range map[string]int64{"Diamond (300 GP)": 30000, "Reliquary (1,000 GP)": 100000, "Reliquary": 250, "Incense (25 GP)": 1250, "Rare inks": 2500} {
		listing, err := EquipmentNamed(name)
		if err != nil {
			t.Fatal(err)
		}
		if price, err := listing.SalePriceCP(); err != nil || price != want {
			t.Errorf("%s sells for %d, %v", name, price, err)
		}
	}
	gift, err := StoryGiftNamed("Sapphire")
	if err != nil || gift.ID != InstantSummonsSapphireID || gift.ComponentGP != 1000 || !gift.Single || gift.ItemType != "misc" || gift.PriceCP != 100000 {
		t.Errorf("sapphire: %+v, %v", gift, err)
	}
	if plain, err := StoryGiftNamed("Rope"); err != nil || plain.ComponentGP != 0 {
		t.Errorf("rope: %+v, %v", plain, err)
	}
	line := componentLine(&Spellcasting{Spells: []Spell{{ID: RevivifySpell, Label: "Revivify"}, {ID: LegendLoreSpell, Label: "Legend Lore"}, {ID: "bless", Label: "Bless"}, {ID: RevivifySpell, Label: "Revivify"}}})
	if line != "Diamond (300 GP) for Revivify; Incense (250 GP) for Legend Lore; 4 × Ivory strip (50 GP) for Legend Lore" {
		t.Error(line)
	}
}
