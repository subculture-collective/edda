package game

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestWritingSupply(t *testing.T) {
	for slug, price := range map[string]int64{"ink": 1000, "ink-pen": 2, "parchment": 10} {
		id := srd521.EquipmentIdentityForSlug(slug)
		l, err := srd521.EquipmentListingFor(id)
		if err != nil || l.PriceCP != price {
			t.Fatal(slug, err, l.PriceCP)
		}
		got, _ := writingSupply([]byte(`{"srd521_item":"`+id+`"}`), "misc", "common", false)
		if got != id {
			t.Fatal(slug)
		}
	}
	for _, raw := range []string{`{"srd521_id":"ink","srd521_ink_pages":-1}`, `{"srd521_id":"ink","srd521_ink_pages":null}`, `{"srd521_id":"ink","srd521_ink_pages":1.5}`, `{"srd521_id":"ink","srd521_attuned":true}`, `{"srd521_id":"ink-pen","srd521_ink_pages":1}`, `{"srd521_id":"ink","srd521_item":"parchment"}`} {
		if id, _ := writingSupply([]byte(raw), "misc", "common", false); id != "" {
			t.Fatal(raw)
		}
	}
}
