package srd521

import (
	"slices"
	"testing"
)

func TestPlantGrowthEnrich(t *testing.T) {
	crops, fresh := Enrich(nil, "one", "wheat", "farm", "Wheat", 300, 100)
	if !fresh || len(crops) != 1 || crops[0].HarvestPounds != 600 || crops[0].ExpiresAt != 100+365*86400 {
		t.Fatalf("first: %+v", crops)
	}
	// Within the year a second casting adds nothing; another crop gains.
	if again, fresh := Enrich(crops, "two", "wheat", "farm", "Wheat", 300, 100+365*86400-1); fresh || len(again) != 1 {
		t.Fatalf("within the year: %+v", again)
	}
	if other, fresh := Enrich(crops, "two", "beans", "farm", "Beans", 10, 200); !fresh || other[1].HarvestPounds != 20 {
		t.Fatalf("another crop: %+v", other)
	}
	if later, fresh := Enrich(crops, "three", "wheat", "farm", "Wheat", 300, 100+365*86400); !fresh || later[1].HarvestPounds != 600 {
		t.Fatalf("after the year: %+v", later)
	}
}

func TestPlantGrowthCastingTimes(t *testing.T) {
	spell, ok := CohortSpellByID(PlantGrowthSpell)
	if !ok || !IsRangerSpell(PlantGrowthSpell) || spell.Level != 3 || spell.RangeFeet != 150 {
		t.Fatalf("spell: %+v", spell)
	}
	overgrow, err := spell.CastTiming("", 3)
	enrich, err2 := spell.CastTiming(PlantEnrichment, 3)
	if err != nil || err2 != nil || overgrow.Seconds != 6 || overgrow.MagicActionTurns != 0 || enrich.Seconds != 8*3600 || enrich.MagicActionTurns != 4800 {
		t.Fatalf("timing: %+v %v %+v %v", overgrow, err, enrich, err2)
	}
}

func TestPlantGrowthCleared(t *testing.T) {
	casts := []Overgrowth{
		{CastID: "one", LocationID: "farm", Areas: []string{"a", "b"}, Names: []string{"The hedge", "The meadow"}},
		{CastID: "two", LocationID: "farm", Areas: []string{"a"}, Names: []string{"The hedge"}},
		{CastID: "three", LocationID: "wood", Areas: []string{"c"}, Names: []string{"The hedge"}},
	}
	left, cleared := Cleared(casts, "farm", "the hedge")
	if !cleared || len(left) != 2 || !slices.Equal(left[0].Areas, []string{"b"}) || !slices.Equal(left[0].Names, []string{"The meadow"}) || left[1].LocationID != "wood" {
		t.Fatalf("%+v", left)
	}
	if again, cleared := Cleared(left, "farm", "The hedge"); cleared || len(again) != 2 {
		t.Fatalf("again: %+v", again)
	}
	if len(casts[0].Areas) != 2 {
		t.Fatalf("the casts it read changed: %+v", casts)
	}
}
