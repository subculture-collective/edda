package srd521

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// catalogued is one variant of an item in the catalogue's data.
type catalogued struct {
	Attunement struct{ Mode string }
	Equip      struct{ Mode string }
	Charges    struct{ Maximum int }
	Details    map[string]json.RawMessage
}

// catalogue is every magic item of the catalogue by family, or by family and variant for a
// family of several.
func catalogue(t *testing.T) map[string]catalogued {
	t.Helper()
	paths, err := filepath.Glob("testdata/items_*.json")
	if err != nil || len(paths) == 0 {
		t.Fatal(paths, err)
	}
	out := map[string]catalogued{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var batch struct {
			Families []struct {
				ID       string
				Variants []struct {
					ID string
					catalogued
				}
			}
		}
		if err := json.Unmarshal(raw, &batch); err != nil {
			t.Fatal(path, err)
		}
		for _, f := range batch.Families {
			family := strings.TrimPrefix(f.ID, itemIdentityPrefix)
			for _, v := range f.Variants {
				id := family
				if _, variant, _ := strings.Cut(v.ID, "/variant/"); variant != "standard" {
					id += "/" + variant
				}
				out[id] = v.catalogued
			}
		}
	}
	return out
}

// Each wonder works for whoever its catalogue record says, and says what it does.
func TestWondersMatchTheCatalogue(t *testing.T) {
	records := catalogue(t)
	for id, item := range wonderItems {
		r, ok := records[id]
		if !ok {
			t.Errorf("%s: no record", id)
			continue
		}
		place := map[string]itemPlace{"none": placeTouched, "hold": placeHeld, "wear": placeWorn}[r.Equip.Mode]
		if item.open != (r.Attunement.Mode == "none") || item.place != place {
			t.Errorf("%s: open %v and place %d; printed %s and %s", id, item.open, item.place, r.Attunement.Mode, r.Equip.Mode)
		}
		family, variant, many := strings.Cut(id, "/")
		if !many {
			variant = "standard"
		}
		m, ok := ReadMagicItem([]byte(`{"srd521_item":"` + itemIdentityPrefix + family + "/variant/" + variant + `"}`))
		if gives := m.Gives(); !ok || !m.Playable() || !strings.Contains(gives, item.power) || strings.Contains(gives, "%!") {
			t.Errorf("%s gives %q", id, gives)
		}
		for _, s := range item.spells {
			if IsItemStrike(s.id) {
				continue
			}
			power, ok := wonderPowers[s.id]
			if !ok || power.Effect == "" || power.Label == "" || powerItem(s.id) != id {
				t.Errorf("%s: %s %+v of %s", id, s.id, power.StorySpell, powerItem(s.id))
			}
			if (s.dc > 0) != (power.Saves != "") || (s.check > 0) != (s.fails != "") {
				t.Errorf("%s: DC %d for a %q save, check %d", s.id, s.dc, power.Saves, s.check)
			}
			ends := false
			for _, use := range power.Uses {
				entry := s.id + ":" + use.ID
				spell, choice, ok := ParseCohortEntry(entry)
				takes, does, last, played := PowerUse(s.id, use.ID)
				if !ok || !played || spell.ID != s.id || !FollowUp(choice) || takes != use.Takes || does != use.Does || last != use.Ends {
					t.Errorf("%s: %v %v %q %q %v", entry, ok, played, takes, does, last)
				}
				if use.Quiet && use.Does == "" {
					t.Errorf("%s tells nothing", entry)
				}
				ends = ends || use.Ends
			}
			// Whatever stays until somebody ends it can be ended.
			if power.Open && !ends && !power.Once {
				t.Errorf("%s never ends", s.id)
			}
		}
	}
}

// The tables have a row for each face of their die, at the printed limits.
func TestWonderTables(t *testing.T) {
	records := catalogue(t)
	type row struct{ Min, Max int }
	limits := func(id, detail, key string) (out []int) {
		var fields map[string]json.RawMessage
		var rows []row
		if err := json.Unmarshal(records[id].Details[detail], &fields); err != nil {
			t.Fatal(id, err)
		}
		if err := json.Unmarshal(fields[key], &rows); err != nil {
			t.Fatal(id, key, err)
		}
		for _, r := range rows {
			out = append(out, r.Max)
		}
		return out
	}
	for power, printed := range map[string][]int{
		bagOfBeans:          limits("bag-of-beans", "beans", "effects"),
		deckOfThirteen:      limits("mysterious-deck", "mysterious_deck", "deck_13_cards"),
		deckOfTwentyTwo:     limits("mysterious-deck", "mysterious_deck", "deck_22_cards"),
		"deck-of-illusions": limits("deck-of-illusions", "illusions", "illusions"),
	} {
		var most []int
		for _, r := range toldItems[power].table {
			most = append(most, r.most)
		}
		if !slices.Equal(most, printed) {
			t.Errorf("%s: %v, printed %v", power, most, printed)
		}
		for face := 1; face <= 100; face++ {
			if got, err := RollTold(power, &seqDice{faces: []int{face}}); err != nil || got.Face != face || got.Text == "" {
				t.Fatalf("%s on %d: %+v %v", power, face, got, err)
			}
		}
	}
	if got, err := RollTold(immovableRod, &zeroFaces{}); got != nil || err != nil {
		t.Errorf("a power without a table: %+v %v", got, err)
	}
}

// What somebody finds of a supply is rolled, and so is the kind of a Mysterious Deck.
func TestWonderContents(t *testing.T) {
	for id, want := range map[string]struct {
		faces   []int
		charges int
		parts   map[string]int
	}{
		"sovereign-glue":      {faces: []int{4}, charges: 5},
		"universal-solvent":   {faces: []int{6}, charges: 7},
		"marvelous-pigments":  {faces: []int{3}, charges: 3},
		"dust-of-dryness":     {faces: []int{2}, charges: 6},
		"bag-of-beans":        {faces: []int{1, 2, 4}, charges: 7},
		"deck-of-illusions":   {faces: []int{20}, charges: 34},
		"mysterious-deck":     {faces: []int{75}, parts: map[string]int{smallDeck: 1, fullDeck: 0}},
		"mysterious-deck/two": {faces: []int{76}, parts: map[string]int{smallDeck: 0, fullDeck: 1}},
	} {
		family, _, _ := strings.Cut(id, "/")
		keys, err := RollContents(family, &seqDice{faces: want.faces})
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		raw, _ := json.Marshal(keys)
		facts := map[string]any{}
		_ = json.Unmarshal(raw, &facts)
		if want.parts == nil {
			if got := facts[ItemChargesKey]; got != float64(want.charges) {
				t.Errorf("%s: %s, want %d", id, raw, want.charges)
			}
			continue
		}
		for part, n := range want.parts {
			if got := facts[ItemPartsKey].(map[string]any)[part]; got != float64(n) {
				t.Errorf("%s: %s, want %s for %s", id, raw, strconv.Itoa(n), part)
			}
		}
	}
}
