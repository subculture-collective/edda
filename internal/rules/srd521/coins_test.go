package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Coin values and weight from SRD 5.2.1 p. 89 (#2083).
func TestCoinValuesAndWeight(t *testing.T) {
	for _, tc := range []struct {
		coins Coins
		cp    int64
	}{
		{Coins{CP: 1}, 1}, {Coins{SP: 1}, 10}, {Coins{EP: 1}, 50}, {Coins{GP: 1}, 100}, {Coins{PP: 1}, 1000},
		{Coins{EP: 3, SP: 5}, 200}, {Coins{GP: 2}, 200},
	} {
		if got, err := tc.coins.ValueCP(); err != nil || got != tc.cp {
			t.Fatalf("%v: %d %v", tc.coins, got, err)
		}
	}
	for _, tc := range []struct {
		coins    Coins
		num, den int64
	}{
		{Coins{}, 0, 1}, {Coins{CP: 100}, 2, 1}, {Coins{CP: 10, SP: 10, EP: 10, GP: 10, PP: 10}, 1, 1}, {Coins{GP: 49}, 49, 50}, {Coins{PP: 75}, 3, 2},
	} {
		if num, den := tc.coins.WeightPounds(); num != tc.num || den != tc.den {
			t.Fatalf("%v weighs %d/%d", tc.coins, num, den)
		}
	}
	most := Coins{CP: MaxCoinCount, SP: MaxCoinCount, EP: MaxCoinCount, GP: MaxCoinCount, PP: MaxCoinCount}
	if v, err := most.ValueCP(); err != nil || v != 1161*MaxCoinCount {
		t.Fatalf("largest holding: %d %v", v, err)
	}
}

func TestCoinPaymentAndCredit(t *testing.T) {
	holding := Coins{GP: 20, PP: 2}
	for name, tc := range map[string]struct {
		paid, change, after Coins
	}{
		"exact gold":        {paid: Coins{GP: 15}, after: Coins{GP: 5, PP: 2}},
		"platinum and gold": {paid: Coins{PP: 2}, change: Coins{GP: 5}, after: Coins{GP: 25}},
	} {
		if after, err := holding.Pay(1500, tc.paid, tc.change); err != nil || after != tc.after {
			t.Fatalf("%s: %v %v", name, after, err)
		}
	}
	for name, tc := range map[string]struct {
		price        int64
		paid, change Coins
	}{
		"short":                 {1500, Coins{GP: 14}, Coins{}},
		"platinum no change":    {1500, Coins{PP: 2}, Coins{}},
		"coins not held":        {1500, Coins{PP: 3}, Coins{GP: 15}},
		"implicit exchange":     {1500, Coins{SP: 150}, Coins{}},
		"wrong change":          {1500, Coins{PP: 2}, Coins{GP: 6}},
		"change exceeds paid":   {1500, Coins{}, Coins{GP: 15}},
		"free payment":          {0, Coins{}, Coins{}},
		"negative price":        {-1500, Coins{}, Coins{GP: 15}},
		"negative paid":         {1500, Coins{GP: 16, CP: -100}, Coins{}},
		"negative change":       {1500, Coins{GP: 14}, Coins{GP: -1}},
		"overflowing paid":      {1500, Coins{GP: MaxCoinCount + 1}, Coins{GP: MaxCoinCount - 14}},
		"overflowing change":    {1500, Coins{PP: 2}, Coins{CP: MaxCoinCount + 1}},
		"overflowing the price": {MaxCoinPriceCP + 1, Coins{GP: 15}, Coins{}},
	} {
		if after, err := holding.Pay(tc.price, tc.paid, tc.change); err == nil {
			t.Fatalf("%s accepted: %v", name, after)
		}
	}
	if _, err := (Coins{GP: 20, CP: MaxCoinCount}).Pay(1500, Coins{GP: 16}, Coins{CP: 100}); !errors.Is(err, ErrCoinCount) {
		t.Fatalf("change overflowing the holding: %v", err)
	}
	if holding != (Coins{GP: 20, PP: 2}) {
		t.Fatal("a payment must not change the holding it was given")
	}
	if after, err := holding.Credit(Coins{GP: 7, SP: 5}); err != nil || after != (Coins{GP: 27, SP: 5, PP: 2}) {
		t.Fatalf("credit: %v %v", after, err)
	}
	for _, bad := range []Coins{{}, {GP: -1}, {GP: MaxCoinCount}} {
		if _, err := holding.Credit(bad); err == nil {
			t.Fatalf("credit %v accepted", bad)
		}
	}
}

func TestCoinParsingRejectsInexactCounts(t *testing.T) {
	for text, want := range map[string]Coins{"": {}, "15gp": {GP: 15}, "2PP, 5gp": {PP: 2, GP: 5}, "0cp,1ep,2sp": {EP: 1, SP: 2}, "1000000000cp": {CP: MaxCoinCount}} {
		if got, err := ParseCoins(text); err != nil || got != want {
			t.Fatalf("%q: %v %v", text, got, err)
		}
	}
	for _, text := range []string{"gp", "15", "15 bp", "-1gp", "+1gp", "1.5gp", "1e2gp", "truegp", "015gp", "1gp,2gp", "1000000001cp", "99999999999999999999cp", "15gp,", "gp15"} {
		if got, err := ParseCoins(text); err == nil {
			t.Fatalf("%q accepted: %v", text, got)
		}
	}
	var c Coins
	if err := json.Unmarshal([]byte(`{"gp":15,"sp":3}`), &c); err != nil || c != (Coins{GP: 15, SP: 3}) {
		t.Fatalf("object: %v %v", c, err)
	}
	for _, text := range []string{`{"gp":-1}`, `{"gp":1.5}`, `{"gp":15.0}`, `{"gp":1e2}`, `{"gp":true}`, `{"gp":"15"}`, `{"gp":null}`, `{"gp":1000000001}`, `{"zz":1}`, `{"GP":1}`, `{"gp":1,"gp":2}`, `[15]`, `15`, `null`} {
		var got Coins
		if err := json.Unmarshal([]byte(text), &got); err == nil && text != `null` {
			t.Fatalf("%s accepted: %v", text, got)
		}
	}
	if s := (Coins{PP: 2, GP: 5, CP: 1}).String(); s != "2 PP, 5 GP, 1 CP" {
		t.Fatal(s)
	}
	if s := FormatCoinValue(750); s != "7 GP, 5 SP" {
		t.Fatal(s)
	}
}

// The seven lifestyles (p. 101) and the seventeen rows (pp. 101-102), #2086.
func TestLifestyleAndProvisionPrices(t *testing.T) {
	lifestyles := []string{}
	for _, l := range Lifestyles() {
		lifestyles = append(lifestyles, fmt.Sprintf("%s %s", l.Name, FormatCoinValue(l.DailyCP)))
	}
	if want := []string{"Wretched no coins", "Squalid 1 SP", "Poor 2 SP", "Modest 1 GP", "Comfortable 2 GP", "Wealthy 4 GP", "Aristocratic 10 GP"}; !slices.Equal(lifestyles, want) {
		t.Fatalf("lifestyles: %v", lifestyles)
	}
	rows, included := []string{}, []string{}
	for _, p := range Provisions() {
		rows = append(rows, fmt.Sprintf("%s %d", p.Name, p.PriceCP))
		if p.Inclusion {
			included = append(included, p.ID)
		}
	}
	want := []string{
		"Ale (mug) 4", "Bread (loaf) 2", "Cheese (wedge) 10",
		"Inn Stay per Day (Squalid) 7", "Inn Stay per Day (Poor) 10", "Inn Stay per Day (Modest) 50", "Inn Stay per Day (Comfortable) 80", "Inn Stay per Day (Wealthy) 200", "Inn Stay per Day (Aristocratic) 400",
		"Meal (Squalid) 1", "Meal (Poor) 2", "Meal (Modest) 10", "Meal (Comfortable) 20", "Meal (Wealthy) 30", "Meal (Aristocratic) 60",
		"Wine (bottle), Common 20", "Wine (bottle), Fine 1000",
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("rows:\n%s", strings.Join(rows, "\n"))
	}
	if len(included) != 12 || slices.ContainsFunc(included, func(id string) bool { return !strings.HasPrefix(id, "inn-stay-") && !strings.HasPrefix(id, "meal-") }) {
		t.Fatalf("only an Inn Stay or Meal can be included: %v", included)
	}
	for _, id := range []string{"inn-stay-wretched", "meal-wretched", "rations"} {
		if _, ok := ProvisionNamed(id); ok {
			t.Fatalf("invented row %s", id)
		}
	}
	if _, ok := LifestyleNamed("lavish"); ok {
		t.Fatal("a lifestyle outside the seven")
	}
}

// Purchase and half-cost sale read the catalogue's listed prices (#2084).
func TestEquipmentListingsAndSalePrice(t *testing.T) {
	const prefix = "srd-5.2.1:content/items/"
	for slug, want := range map[string]struct {
		name string
		cp   int64
		kind string
	}{
		"longsword": {"Longsword", 1500, "weapon"}, "chain-mail": {"Chain Mail", 7500, "armor"}, "shield": {"Shield", 1000, "armor"},
		"javelin": {"Javelin", 50, "weapon"}, "candle": {"Candle", 1, "misc"}, "dungeoneers-pack": {"Dungeoneer’s Pack", 1200, "misc"},
	} {
		l, err := EquipmentListingFor(EquipmentIdentityForSlug(slug))
		if err != nil || l.Identity != prefix+slug+"/variant/standard" || l.Name != want.name || l.PriceCP != want.cp || l.ItemType() != want.kind {
			t.Fatalf("%s: %+v %v", slug, l, err)
		}
	}
	sword, _ := EquipmentListingFor(prefix + "longsword/variant/standard")
	if half, err := sword.SalePriceCP(); err != nil || half != 750 {
		t.Fatalf("Longsword sale: %d %v", half, err)
	}
	candle, _ := EquipmentListingFor(prefix + "candle/variant/standard")
	if half, err := candle.SalePriceCP(); err == nil {
		t.Fatalf("a Candle has no half price: %d", half)
	}
	// Magic items, including the priced Potion of Healing, are not Equipment trades.
	for _, identity := range []string{prefix + "potion-of-healing/variant/basic", prefix + "spell-scroll/variant/cantrip", prefix + "amulet-of-health/variant/standard", prefix + "longsword", "longsword", EquipmentIdentityForSlug("potion-of-healing"), EquipmentIdentityForSlug("")} {
		if l, err := EquipmentListingFor(identity); !errors.Is(err, ErrNoEquipmentListing) {
			t.Fatalf("%q listed: %+v %v", identity, l, err)
		}
	}
}
