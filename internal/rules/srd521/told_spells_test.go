package srd521

import (
	"slices"
	"strings"
	"testing"
)

// A told spell lasts as long as the source says and asks for what its effect needs.
func TestToldSpellsMatchTheSource(t *testing.T) {
	records := spellRecords(t, IsToldSpell)
	if len(records) != len(toldSpells)-len(toldItems) {
		t.Errorf("%d source records for %d spells", len(records), len(toldSpells)-len(toldItems))
	}
	for id := range toldSpells {
		if IsToldItem(id) {
			continue // TestToldItems
		}
		s, ok := told(id)
		if !ok || !s.Told {
			t.Errorf("%s has no contract", id)
			continue
		}
		if IsStorySpell(id) {
			t.Errorf("%s is a story spell already", id)
		}
		r := records[id]
		// The answers to a Message and to Contact Other Plane come at once, so nothing is left of their time.
		if lasting := s.Span("", s.Level, false); lasting != r.DurationSeconds && id != MessageSpell && id != ContactOtherPlaneSpell {
			t.Errorf("%s lasts %d seconds, source %d", id, lasting, r.DurationSeconds)
		}
		if dispelled := strings.Contains(r.Duration, "dispelled"); s.Dispelled != dispelled {
			t.Errorf("%s: until dispelled %v, source %q", id, s.Dispelled, r.Duration)
		}
		// The save decides whether Contact Other Plane reaches anyone, so the storyteller confirms nothing first.
		if s.Effect == "" || (s.Asks == "") != (s.Check == "") && id != ContactOtherPlaneSpell {
			t.Errorf("%s doesn't say what it does or asks", id)
		}
		if lasts := slices.ContainsFunc(s.Uses(false), func(c SpellChoice) bool { return c.ID == FoesNotice }); lasts != s.Illusion {
			t.Errorf("%s: enemies can notice it %v, illusion %v", id, lasts, s.Illusion)
		}
	}
}

func TestToldSpellSpans(t *testing.T) {
	const day = 24 * 60 * 60
	for _, tc := range []struct {
		id             string
		slot           int
		plain, doubled int
	}{
		{MajorImageSpell, 3, 600, 1200},
		{MajorImageSpell, 4, 0, 0},
		{AnimalMessengerSpell, 2, day, day},
		{AnimalMessengerSpell, 3, 3 * day, 3 * day},
		{AnimalMessengerSpell, 5, 7 * day, 7 * day},
		{MagicMouthSpell, 2, 0, 0},
		{SendingSpell, 3, 0, 0},
	} {
		s, _ := told(tc.id)
		if plain, doubled := s.Span("", tc.slot, false), s.Span("", tc.slot, true); plain != tc.plain || doubled != tc.doubled {
			t.Errorf("%s with a level %d slot lasts %d and extended %d seconds, want %d and %d", tc.id, tc.slot, plain, doubled, tc.plain, tc.doubled)
		}
	}
}

// Every casting a caster can choose is one the storyteller can play, and no other.
func TestToldSpellChoices(t *testing.T) {
	for id := range toldSpells {
		s, _ := told(id)
		for _, c := range s.Choices() {
			// Later uses that only the form ruled by hand has stay with it.
			want := !c.Slotless || FreeCast(c.ID) || strings.HasPrefix(c.ID, CohortRitual) || ToldUse(id, c.ID)
			if _, ok := ToldSpell(id, c.ID); ok != want {
				t.Errorf("%s:%s can be told: %v", id, c.ID, ok)
			}
		}
		if _, ok := ToldSpell(id, "marble"); ok {
			t.Errorf("%s: any choice can be told", id)
		}
	}
	for _, tc := range []struct{ id, choice, says string }{
		{LocateObjectSpell, "nearest-weapon", "the nearest weapon"},
		{CommuneNatureSpell, "settlements,beast,water", "settlements, the most common Beast and bodies of water"},
		{CommuneNatureSpell, CohortRitualPrefix + "portals,creature,plant", "portals to other planes, a powerful Celestial, Elemental, Fey, Fiend or Undead and the most common plant"},
		{SilentImageSpell, "", ""},
	} {
		s, _ := told(tc.id)
		if got := s.Says(tc.choice); got != tc.says {
			t.Errorf("%s:%s says %q, want %q", tc.id, tc.choice, got, tc.says)
		}
	}
	for entry, want := range map[string]bool{
		CommuneNatureSpell + ":settlements,beast": false,
		CommuneNatureSpell:                        false,
		LegendLoreSpell:                           true,
		LocateObjectSpell:                         false,
	} {
		id, choice, _ := strings.Cut(entry, ":")
		if _, ok := ToldSpell(id, choice); ok != want {
			t.Errorf("%s can be told: %v", entry, ok)
		}
	}
}

// What asks the storyteller, what an enemy can touch, and what Truesight sees through.
func TestToldSpellQuestions(t *testing.T) {
	for _, tc := range []struct {
		id, choice          string
		asks, looks         bool
		label, check, saved string
	}{
		{DancingLightsSpell, "lights", false, false, "", "", "Up to four lights"},
		{DancingLightsSpell, "form", false, false, "", "", "one glowing shape of Medium size"},
		{DancingLightsSpell, DancingLightsMove, false, false, "", "", ""},
		{MageHandSpell, MageHandManifest, false, false, "What the hand does", "10 pounds", "spectral hand"},
		{MageHandSpell, "use", true, false, "What the hand does", "10 pounds", "spectral hand"},
		{MageHandSpell, MageHandControl, true, false, "What the hand does now", "10 pounds", ""},
		{MinorIllusionSpell, MinorIllusionSound, true, false, "The sound", "scream", "A sound comes"},
		{MinorIllusionSpell, MinorIllusionImage, true, false, "The object", "5-foot Cube", "The image of an object"},
		{LocateObjectSpell, "nearest-weapon", true, false, "", "", "1,000 feet"},
		{LocateObjectSpell, "specific", true, false, "The object", "at least once", "1,000 feet"},
		{LocateObjectSpell, CohortSense, true, true, "", "", ""},
		{ClairvoyanceSpell, ClairvoyanceSeeing, true, false, "The place", "1 mile", "The caster sees through it"},
		{ClairvoyanceSpell, ClairvoyanceHearing, true, false, "The place", "1 mile", "The caster hears through it"},
		{ClairvoyanceSpell, ClairvoyanceSwitch, true, true, "", "", ""},
		{SilentImageSpell, SilentImageMove, true, false, "Where the image goes", "60 feet", ""},
	} {
		s, _ := told(tc.id)
		if s.StoryAsks(tc.choice) != tc.asks || s.Looks(tc.choice) != tc.looks {
			t.Errorf("%s:%s asks %v and looks %v", tc.id, tc.choice, s.StoryAsks(tc.choice), s.Looks(tc.choice))
		}
		if got := s.AsksFor(tc.choice); !strings.Contains(got, tc.label) || tc.label == "" && got != "" && tc.asks && tc.id != LocateObjectSpell {
			t.Errorf("%s:%s puts %q", tc.id, tc.choice, got)
		}
		if got := s.CheckFor(tc.choice, s.Level); !strings.Contains(got, tc.check) || tc.check == "" && got != "" {
			t.Errorf("%s:%s checks %q", tc.id, tc.choice, got)
		}
		if got := s.EffectFor(tc.choice, s.Level); !strings.Contains(got, tc.saved) {
			t.Errorf("%s:%s does %q", tc.id, tc.choice, got)
		}
	}
	for _, tc := range []struct {
		id, choice  string
		solid, sees bool
	}{
		{MinorIllusionSpell, MinorIllusionSound, false, false},
		{MinorIllusionSpell, MinorIllusionImage, true, true},
		{MajorImageSpell, "", true, true},
		{DisguiseSelfSpell, "", false, true},
		{SeemingSpell, "", false, true},
		{SendingSpell, "", false, false},
	} {
		if s, _ := told(tc.id); s.Solid(tc.choice) != tc.solid || s.Sees(tc.choice) != tc.sees {
			t.Errorf("%s:%s can be touched %v and is to be seen %v", tc.id, tc.choice, s.Solid(tc.choice), s.Sees(tc.choice))
		}
	}
}

func TestTinyBeasts(t *testing.T) {
	const day = 24 * 60 * 60
	beasts, err := TinyBeasts()
	if err != nil || len(beasts) != 16 {
		t.Fatalf("%d Tiny Beasts, %v", len(beasts), err)
	}
	var fly, refuse []string
	for _, b := range beasts {
		if b.Flies {
			fly = append(fly, b.Slug)
		}
		if b.Refuses {
			refuse = append(refuse, b.Slug)
		}
	}
	if !slices.Equal(fly, []string{"bat", "hawk", "owl", "raven"}) || !slices.Equal(refuse, []string{"venomous-snake"}) {
		t.Errorf("fly %v, refuse %v", fly, refuse)
	}
	rat, raven := TinyBeastNamed("rat"), TinyBeastNamed("raven")
	if rat == nil || raven == nil || rat.Travels(25) != day || raven.Travels(25) != day/2 {
		t.Errorf("rat %+v and raven %+v", rat, raven)
	}
	if TinyBeastNamed("cat-lord") != nil || TinyBeastNamed("brown-bear") != nil {
		t.Error("a beast that isn't Tiny carries messages")
	}
}
