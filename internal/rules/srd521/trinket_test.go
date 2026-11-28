package srd521

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

// reviewedTrinkets is the SHA-256 of trinkets.json as compared with the pinned
// PDF by scripts/verify_srd_trinkets.py. Rerun it before changing this.
const reviewedTrinkets = "b5bac4408cc489cc2c0e20df943b469e0a05d41fb34d387d3ac17fa35ebf746c"

type fixedDie struct{ face, sides, calls int }

func (d *fixedDie) Intn(n int) int { d.sides, d.calls = n, d.calls+1; return d.face - 1 }

func TestTrinketTable(t *testing.T) {
	if got := fmt.Sprintf("%x", sha256.Sum256(trinketsJSON)); got != reviewedTrinkets {
		t.Fatalf("trinkets.json changed (%s); compare it with the PDF before updating the pin", got)
	}
	register := loadRegister(t)
	if register.Source.SHA256 != TrinketSourcePin {
		t.Fatalf("trinket pin differs from the register's source")
	}
	rows, err := decodeTrinkets(trinketsJSON)
	if err != nil || len(rows) != 100 {
		t.Fatalf("rows: %v %d", err, len(rows))
	}
	seen := map[string]bool{}
	for i, row := range rows {
		if row.Roll != i+1 || seen[row.ID] || seen[row.Description] {
			t.Fatalf("row %d: %+v", i, row)
		}
		seen[row.ID], seen[row.Description] = true, true
	}
}

func TestTrinketRollFixtures(t *testing.T) {
	for die, want := range map[int][3]string{
		1:   {"01", "A mummified goblin hand", ""},
		50:  {"50", "A whistle made from gold-colored wood", ""},
		100: {"00", "A metal urn containing the ashes of a hero", ""},
		47:  {"47", "A metal can that has no opening but sounds as if it is filled with liquid, sand, spiders, or broken glass (your choice)", "spiders"},
	} {
		dice := &fixedDie{face: die}
		row, err := RollTrinket(dice)
		if err != nil || dice.sides != 100 || dice.calls != 1 || row.ValidateChoice(want[2]) != nil {
			t.Fatalf("%d: %v %+v", die, err, row)
		}
		r := row.Receipt(want[2])
		if r.Die != die || r.Printed != want[0] || r.ID != "srd-5.2.1:content/trinkets/"+want[0] || r.Description != want[1] || r.Choice != want[2] || r.Size != "Tiny" {
			t.Fatalf("%d receipt: %+v", die, r)
		}
	}
}

func TestTrinketRejections(t *testing.T) {
	for _, die := range []int{-1, 0, 101} {
		if _, err := TrinketForRoll(die); err == nil {
			t.Errorf("accepted die %d", die)
		}
	}
	for _, face := range []int{0, 101} {
		if _, err := RollTrinket(&fixedDie{face: face}); err == nil {
			t.Errorf("accepted rolled %d", face)
		}
	}
	can, err := TrinketForRoll(47)
	if err != nil {
		t.Fatal(err)
	}
	for _, choice := range []string{"", "water", "Spiders", "liquid,sand"} {
		if can.ValidateChoice(choice) == nil {
			t.Errorf("accepted can choice %q", choice)
		}
	}
	for _, choice := range can.Choices {
		if err := can.ValidateChoice(choice); err != nil {
			t.Errorf("rejected %q: %v", choice, err)
		}
	}
	key, err := TrinketForRoll(56)
	if err != nil || key.ValidateChoice("spiders") == nil || key.ValidateChoice("") != nil {
		t.Errorf("row 56 choice: %v", err)
	}
	// A row carrying an effect, price or weight does not load; nor does a
	// missing, moved or re-chosen row.
	table := string(trinketsJSON)
	for name, change := range map[string][2]string{
		"effect":         {`"description": "A weightless stone"`, `"description": "A weightless stone", "effect": "light"`},
		"price":          {`"description": "A weightless stone"`, `"description": "A weightless stone", "cost_gp": 1`},
		"weight":         {`"description": "A weightless stone"`, `"description": "A weightless stone", "weight_lb": 0`},
		"wrong roll":     {`"roll": 37,`, `"roll": 38,`},
		"empty row":      {`"description": "A weightless stone"`, `"description": ""`},
		"added choice":   {`"description": "A weightless stone"`, `"description": "A weightless stone", "choices": ["rock"]`},
		"dropped choice": {`, "choices": ["liquid", "sand", "spiders", "broken glass"]`, ``},
		"other source":   {TrinketSourcePin, strings.Repeat("0", 64)},
	} {
		edited := strings.Replace(table, change[0], change[1], 1)
		if edited == table {
			t.Fatalf("%s: nothing replaced", name)
		}
		if _, err := decodeTrinkets([]byte(edited)); err == nil {
			t.Errorf("%s loaded", name)
		}
	}
}
