package game

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestChestLoadSaysWhatItHolds(t *testing.T) {
	bag, rope, sword := uuid.New(), uuid.New(), uuid.New()
	load := ChestLoad{Items: []ChestItem{{ID: bag, Name: "Backpack"}, {ID: rope, Name: "Rope ×2", Bag: bag}, {ID: sword, Name: "Longsword"}}, Rest: "a dead crow"}
	if got, want := load.What(), "Backpack (with Rope ×2), Longsword; a dead crow"; got != want {
		t.Errorf("What() = %q, want %q", got, want)
	}
	if got := load.loose(); !slices.Equal(got, []uuid.UUID{bag, sword}) {
		t.Errorf("loose() = %v, want the bag and the sword", got)
	}
	if got := load.ids(); !slices.Equal(got, []uuid.UUID{bag, rope, sword}) {
		t.Errorf("ids() = %v, want all three", got)
	}
	leaves := "leaves it until you call the chest back"
	if got := load.rules(); !strings.Contains(got, leaves) {
		t.Errorf("rules() = %q, want %q in it", got, leaves)
	}
	if got := (&ChestLoad{Rest: "a dead crow"}).rules(); strings.Contains(got, leaves) || !strings.Contains(got, "a dead crow") {
		t.Errorf("rules() of words alone = %q", got)
	}
	if got := (&ChestLoad{}).rules(); got != " Nothing is in it." {
		t.Errorf("rules() of an empty chest = %q", got)
	}
	if got := (*ChestLoad)(nil).rules(); got != "" {
		t.Errorf("rules() without a chest = %q", got)
	}
}

func TestChestTakesAgainWhatIsStillThere(t *testing.T) {
	bag, rope, sword := uuid.New(), uuid.New(), uuid.New()
	// The rope is out of the Backpack by now, and the sword is gone.
	was := StoryMagic{Load: &ChestLoad{Items: []ChestItem{{ID: bag, Name: "Backpack"}, {ID: rope, Name: "Rope", Bag: bag}, {ID: sword, Name: "Longsword"}}, Rest: "a dead crow"}}
	free := []chestThing{{{ID: rope, Name: "Rope"}}, {{ID: bag, Name: "Backpack"}}}
	if got, want := was.sameAgain(free).What(), "Backpack; a dead crow"; got != want {
		t.Errorf("sameAgain = %q, want %q", got, want)
	}
	if got := (StoryMagic{What: "old coins"}).sameAgain(free).What(); got != "old coins" {
		t.Errorf("sameAgain of a chest from before = %q", got)
	}
	if _, all := chestLoad(free, []uuid.UUID{bag, sword}, ""); all {
		t.Error("chestLoad took a sword that isn't there")
	}
	if load, all := chestLoad(free, []uuid.UUID{bag, rope}, ""); !all || len(load.Items) != 2 {
		t.Errorf("chestLoad = %v, %v, want both things", load, all)
	}
}

func TestReadChestRuling(t *testing.T) {
	here, item := uuid.New(), uuid.New()
	stats := func(location uuid.UUID, choice, items, rest string) []byte {
		return []byte(`{"` + ChestRulingKey + `":{"profile":"secret-chest-v1","location_id":"` + location.String() + `","choice":"` + choice + `","items":[` + items + `],"rest":"` + rest + `","possible":true,"why":""}}`)
	}
	one := `"` + item.String() + `"`
	for _, tc := range []struct {
		name   string
		stats  []byte
		choice string
		counts bool
	}{
		{"an item", stats(here, "", one, ""), "", true},
		{"words", stats(here, "", "", "a dead crow"), "", true},
		{"for sending it away", stats(here, srd521.StoryHide, one, ""), srd521.StoryHide, true},
		{"nothing", stats(here, "", "", ""), "", false},
		{"one item twice", stats(here, "", one+","+one, ""), "", false},
		{"another place", stats(uuid.New(), "", one, ""), "", false},
		{"another use", stats(here, "", one, ""), srd521.StoryHide, false},
		{"none", []byte(`{}`), "", false},
	} {
		if got := readChestRuling(tc.stats, &here, tc.choice); (got != nil) != tc.counts {
			t.Errorf("%s: ruling = %v, want one: %v", tc.name, got, tc.counts)
		}
	}
	if readChestRuling(stats(here, "", one, ""), nil, "") != nil {
		t.Error("a ruling counts without a location")
	}
}
