package game

import "testing"

func TestPurchasedShieldActivationKey(t *testing.T) {
	const source = "srd-5.2.1:content/items/shield/variant/standard"
	const purchase = `{"kind":"purchase","receipt":"2b1dbb5a-0bb5-4156-9bc0-6a1a4998803b","price_cp":1000}`
	for raw, want := range map[string]string{
		`{"srd521_id":"shield"}`: "shield",
		`{"srd521_item":"` + source + `","srd521_acquisition":` + purchase + `}`:                                                                     "shield",
		`{"srd521_item":"` + source + `"}`:                                                                                                           "",
		`{"srd521_item":"` + source + `","srd521_id":"shield","srd521_acquisition":` + purchase + `}`:                                                "",
		`{"srd521_item":"` + source + `","srd521_acquisition":{"kind":"grant","receipt":"2b1dbb5a-0bb5-4156-9bc0-6a1a4998803b","price_cp":1000}}`:    "",
		`{"srd521_item":"` + source + `","srd521_acquisition":{"kind":"purchase","receipt":"00000000-0000-0000-0000-000000000000","price_cp":1000}}`: "",
		`{"srd521_item":"` + source + `","srd521_acquisition":` + purchase + `,"magic_bonus":1}`:                                                     "",
	} {
		if got := equipmentActivationKey([]byte(raw)); got != want {
			t.Errorf("%s: got %q, want %q", raw, got, want)
		}
	}
}
