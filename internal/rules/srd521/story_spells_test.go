package srd521

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// storyRecords are the source records of the story spells.
func storyRecords(t *testing.T) map[string]SpellRecord {
	t.Helper()
	return spellRecords(t, IsStorySpell)
}

// spellRecords are the source records of the spells that wanted picks.
func spellRecords(t *testing.T, wanted func(string) bool) map[string]SpellRecord {
	t.Helper()
	paths, err := filepath.Glob("testdata/spells_*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no spell records: %v", err)
	}
	out := map[string]SpellRecord{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var file struct {
			Records []SpellRecord `json:"records"`
		}
		if json.Unmarshal(raw, &file) != nil && json.Unmarshal(raw, &file.Records) != nil {
			continue
		}
		for _, r := range file.Records {
			if id := strings.TrimPrefix(r.ID, "srd-5.2.1:content/spells/"); wanted(id) {
				out[id] = r
			}
		}
	}
	return out
}

func TestStorySpellContractsMatchTheSource(t *testing.T) {
	records := storyRecords(t)
	casting := map[string]string{CastingAction: "action", CastingMinute: "1-minute", CastingTenMinutes: "10-minutes", CastingHour: "1-hour", CastingEightHours: "8-hours", CastingTwelveHours: "12-hours", CastingDay: "24-hours"}
	for _, id := range StorySpellIDs() {
		s, _ := StorySpellByID(id)
		r, ok := records[id]
		if !ok {
			t.Errorf("%s has no source record", id)
			continue
		}
		if s.Label != r.Name || s.Level != r.Level || casting[s.Casting] != r.CastingTime && r.CastingTime != casting[s.Casting]+"-or-ritual" {
			t.Errorf("%s: %q level %d by %s, source %q level %d by %s", id, s.Label, s.Level, s.Casting, r.Name, r.Level, r.CastingTime)
		}
		if r.Ritual == nil || s.Ritual != *r.Ritual || r.Concentration == nil || (s.Concentration > 0) != *r.Concentration {
			t.Errorf("%s: ritual %v and concentration %d don't match the source", id, s.Ritual, s.Concentration)
		}
		feet := r.Range.Feet
		if r.Range.Kind == "touch" {
			feet = 5
		}
		if r.Range.Kind != "sight" && s.RangeFeet != feet {
			t.Errorf("%s reaches %d feet, source %s %d", id, s.RangeFeet, r.Range.Kind, r.Range.Feet)
		}
		if c := r.Components; c.Verbal == nil || c.Somatic == nil || s.NoVerbal == *c.Verbal || s.Somatic != *c.Somatic {
			t.Errorf("%s: its Verbal or Somatic component doesn't match the source", id)
		} else if (c.Material != nil) != (s.MaterialText != "") {
			t.Errorf("%s: its Material component %q doesn't match the source", id, s.MaterialText)
		} else if c.Material != nil {
			if priced := c.Material.CostCP != nil && *c.Material.CostCP > 0; priced != s.Costly {
				t.Errorf("%s: costly %v, source %s", id, s.Costly, s.MaterialText)
			}
			if consumed := strings.Contains(s.MaterialText, "consumed"); c.Material.Consumed != nil && consumed != *c.Material.Consumed {
				t.Errorf("%s: consumed %v doesn't match the source", id, consumed)
			}
		}
		lasting := s.Seconds + s.Concentration
		if id != AwakenSpell && lasting != r.DurationSeconds {
			t.Errorf("%s lasts %d seconds, source %d", id, lasting, r.DurationSeconds)
		}
		if dispelled := strings.Contains(r.Duration, "dispelled"); id != AwakenSpell && s.Dispelled != dispelled {
			t.Errorf("%s: until dispelled %v, source %q", id, s.Dispelled, r.Duration)
		}
		// What a ward does depends on what it holds, a wall and its question on its
		// shape, what Control Water needs on its effect, and the barriers in place, the
		// lift spells and Clone on how they are cast. A service has its texts in
		// servesEffect. A shape spell asks who becomes what,
		// and True Polymorph's effect depends on the answer.
		asks := s.Asks != ""
		if (s.Effect == "") != (s.Ward || s.Wall || s.Lift || s.Stays || s.Serves || s.Barrier && !BarrierFollows(s.ID) || s.ID == TruePolymorphSpell) || asks != (s.Check != "" || s.Wall || s.Lift || s.Shape || s.ID == ControlWaterSpell) {
			t.Errorf("%s doesn't say what it does or asks", id)
		}
	}
	if len(records) != len(storySpells) {
		t.Errorf("%d source records for %d spells", len(records), len(storySpells))
	}
}

func TestStorySpellSpans(t *testing.T) {
	for _, tc := range []struct {
		id, choice      string
		plain, extended int
	}{
		{UnseenServantSpell, "", 3600, 7200},
		{TinyHutSpell, "", 28800, 57600},
		{MagnificentMansion, "", 86400, 86400},
		{MirageArcaneSpell, "", 864000, 864000},
		{MoveEarthSpell, "", 7200, 14400},
		{CreationSpell, "vegetable", 86400, 86400},
		{CreationSpell, "stone", 43200, 86400},
		{CreationSpell, "precious-metal", 3600, 7200},
		{CreationSpell, "gem", 600, 1200},
		{CreationSpell, "adamantine", 60, 120},
		{MagicCircleSpell, CircleKeepsOut, 3600, 7200},
		{ArcaneLockSpell, "", 0, 0},
		{StoneShapeSpell, "", 0, 0},
	} {
		s, _ := StorySpellByID(tc.id)
		if plain, extended := s.Span(tc.choice, s.Level, false), s.Span(tc.choice, s.Level, true); plain != tc.plain || extended != tc.extended {
			t.Errorf("%s %s lasts %d and extended %d seconds, want %d and %d", tc.id, tc.choice, plain, extended, tc.plain, tc.extended)
		}
	}
}

func TestStorySpellsGrowWithTheirSlot(t *testing.T) {
	water, _ := StorySpellByID(CreateDestroyWater)
	creation, _ := StorySpellByID(CreationSpell)
	for _, tc := range []struct{ text, want string }{
		{water.EffectFor(WaterCreate, 1), "10 gallons"},
		{water.EffectFor(WaterDestroy, 3), "30 gallons"},
		{water.EffectFor(WaterRain, 1), "30-foot Cube"},
		{water.EffectFor(WaterFog, 4), "45-foot Cube"},
		{creation.EffectFor("stone", 5), "5-foot Cube"},
		{creation.CheckFor("", 8), "20-foot Cube"},
	} {
		if !strings.Contains(tc.text, tc.want) {
			t.Errorf("%q doesn't say %s", tc.text, tc.want)
		}
	}
}

func TestStoryUsesBelongToTheirSpell(t *testing.T) {
	ids := func(id string, hidden bool) (out []string) {
		s, _ := StorySpellByID(id)
		for _, use := range s.Uses(hidden) {
			out = append(out, use.ID)
			if !use.Slotless || !FollowUp(use.ID) {
				t.Errorf("%s: %s is no slotless follow-up", id, use.ID)
			}
			if _, choice, ok := ParseCohortEntry(id + ":" + use.ID); !ok || choice != use.ID {
				t.Errorf("%s refuses its use %s", id, use.ID)
			}
		}
		return out
	}
	for id, want := range map[string][]string{
		UnseenServantSpell:  {StoryCommand, StoryEnd},
		TinyHutSpell:        {StoryEnd},
		CreationSpell:       {StoryEnd},
		ControlWeatherSpell: {StoryWeather},
		MoveEarthSpell:      {StoryArea},
		SecretChestSpell:    {StoryHide},
		ArcaneLockSpell:     nil,
		StoneShapeSpell:     nil,
		AwakenSpell:         nil,
		FindThePathSpell:    nil,
	} {
		if got := ids(id, false); !slices.Equal(got, want) {
			t.Errorf("%s offers %v, want %v", id, got, want)
		}
	}
	if got := ids(SecretChestSpell, true); !slices.Equal(got, []string{StoryRecall}) {
		t.Errorf("a hidden chest offers %v", got)
	}
	for _, entry := range []string{StoneShapeSpell + ":" + StoryEnd, TinyHutSpell + ":" + StoryCommand, FireballSpell + ":" + StoryEnd, CreationSpell + ":" + "marble"} {
		if _, _, ok := ParseCohortEntry(entry); ok {
			t.Errorf("%s is accepted", entry)
		}
	}
	// A use isn't a way to cast the spell.
	for _, id := range StorySpellIDs() {
		spell, _ := CohortSpellByID(id)
		if slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return StoryUse(c.ID) }) {
			t.Errorf("%s lists a later use before it is cast", id)
		}
		if SpellNeedsVerbal(nil, id+":"+StoryEnd) && storyUseOf(id, StoryEnd) {
			t.Errorf("dismissing %s takes words", id)
		}
	}
	servant, _ := CohortSpellByID(UnseenServantSpell)
	chest, _ := CohortSpellByID(SecretChestSpell)
	if servant.CastingFor(StoryCommand) != CastingBonusAction || chest.CastingFor(StoryRecall) != CastingAction {
		t.Error("a use takes the wrong action")
	}
}

func TestAwakenTakesEightHours(t *testing.T) {
	spell, _ := CohortSpellByID(AwakenSpell)
	timing, err := spell.CastTiming("", 5)
	if err != nil || timing.Seconds != 8*3600 || timing.MagicActionTurns != 4800 {
		t.Fatalf("%+v %v", timing, err)
	}
}

func TestSecretChestEndsAfterSixtyDays(t *testing.T) {
	seconds, err := SecretChestEnds(&faceDice{faces: []int{99, 99, 14}})
	if err != nil || seconds != 63*86400 {
		t.Fatalf("ends after %d days, %v", seconds/86400, err)
	}
}
