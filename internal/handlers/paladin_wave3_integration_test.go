//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #953: Flame Strike deals Fire and Radiant dice that both grow with the slot,
// half of each on a success, to creatures only.
func TestIntegrationFlameStrike(t *testing.T) {
	e := newCircleEnv(t, "Flame Strike")
	b := e.creature("Ghoul B", 200, 40, "none")
	e.area("flame-strike", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{b}})
	e.unavailable("flame-strike", 4, "level 5")
	// Not a Sphere larger or farther than the source allows.
	for name, o := range map[string]areaOptions{
		"too far":   {distance: 61, size: 10, creatures: []uuid.UUID{b}},
		"too big":   {distance: 60, size: 20, creatures: []uuid.UUID{b}},
		"too small": {distance: 60, size: 5, creatures: []uuid.UUID{b}},
	} {
		e.area("flame-strike", o)
		if p := e.prepare(e.spell("flame-strike", 5)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	e.area("flame-strike", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{b}})
	// d20 3 + Dexterity 1 fails DC 15: all of 5d6 Fire and 5d6 Radiant (3 each).
	cast := e.cast("flame-strike", 5, e.mira)
	if len(cast.Dice) != 10 || cast.Total != 30 || e.hp(b) != "170" || !strings.Contains(cast.Results[0].Outcome, "15 fire and 15 radiant") {
		t.Fatalf("Flame Strike: %+v hp=%s", cast, e.hp(b))
	}
	// A level 6 slot adds 1d6 to each type.
	if up := e.cast("flame-strike", 6, e.mira); len(up.Dice) != 12 || up.Total != 36 || e.hp(b) != "134" {
		t.Fatalf("slot 6: %+v hp=%s", up, e.hp(b))
	}
	// A success takes half of each type; the d20 showing 20 makes every d6 a 6.
	e.refill()
	e.dice.face = 20
	if half := e.cast("flame-strike", 5, e.mira); half.Total != 60 || !strings.Contains(half.Results[0].Outcome, "15 fire and 15 radiant") || e.hp(b) != "104" {
		t.Fatalf("save: %+v hp=%s", half, e.hp(b))
	}
	e.dice.face = 3
	// A character in the area isn't supported (two damage types in one source).
	e.area("flame-strike", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{b, e.bram}})
	e.unavailable("flame-strike", 5, "creatures only")
}

func (e *circleEnv) rule(key string, value any) {
	e.t.Helper()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$2::text],$3::jsonb) WHERE id=$1`, e.mira, key, e.encode(value))
}

// #959: Thaumaturgy's options, a cap of three one-minute effects, and a voice
// that gives Advantage on Charisma (Intimidation) checks only.
func TestIntegrationThaumaturgy(t *testing.T) {
	e := newCircleEnv(t, "Thaumaturgy")
	e.unavailable("thaumaturgy", 0, "Choose")
	e.unavailable("thaumaturgy:invisible-hand", 0, "Choose")
	e.unavailable("thaumaturgy:voice", 1, "no slot")
	if before := e.checkOf(e.mira, "ability-check", "charisma", "intimidation"); before.Mode != "ordinary" {
		t.Fatalf("before: %+v", before)
	}
	// An instant option keeps nothing and a locked door stays locked.
	hand := e.cast("thaumaturgy:hand", 0, e.mira)
	if !strings.Contains(hand.Results[0].Outcome, "a locked one does not budge") || hand.SlotLevel != 0 {
		t.Fatalf("hand: %+v", hand)
	}
	voice := e.cast("thaumaturgy:voice", 0, e.mira)
	if !strings.Contains(voice.Results[0].Outcome, "Advantage on Charisma (Intimidation)") {
		t.Fatalf("voice: %+v", voice)
	}
	boosted := e.checkOf(e.mira, "ability-check", "charisma", "intimidation")
	if boosted.Mode != "advantage" || !slices.Contains(boosted.AdvantageFrom, srd521.BoomingVoiceAdvantage) {
		t.Fatalf("intimidation: %+v", boosted)
	}
	// No other Charisma check gets it.
	if other := e.checkOf(e.mira, "ability-check", "charisma", "persuasion"); other.Mode != "ordinary" {
		t.Fatalf("persuasion: %+v", other)
	}
	e.cast("thaumaturgy:eyes", 0, e.mira)
	e.cast("thaumaturgy:tremors", 0, e.mira)
	// A fourth one-minute effect is refused; an instant one is not.
	e.unavailable("thaumaturgy:fire", 0, "three one-minute effects")
	e.cast("thaumaturgy:sound", 0, e.mira)
	if p := e.prepare(e.spell("thaumaturgy:fire", 0)); p.Available {
		t.Fatalf("fourth offered: %+v", p)
	}
	// A minute later the effects have ended.
	e.setClock(28800 + 61)
	if ok := e.prepare(e.spell("thaumaturgy:fire", 0)); !ok.Available {
		t.Fatalf("after a minute: %+v", ok)
	}
	if after := e.checkOf(e.mira, "ability-check", "charisma", "intimidation"); after.Mode != "ordinary" {
		t.Fatalf("expired: %+v", after)
	}
}

// #952: Commune answers a casting's questions from the GM's ruling, as a Ritual
// or in a minute, and each casting after the first since a Long Rest risks none.
func TestIntegrationCommune(t *testing.T) {
	e := newCircleEnv(t, "Commune")
	e.unavailable("commune", 5, "answers the GM has ruled")
	e.rule("srd521_commune", map[string]any{"profile": "commune-v1", "location_id": e.location, "answers": []string{"Yes", "No", "Unclear: the omen is mixed"}})
	for name, answers := range map[string][]string{"none": {}, "four": {"Yes", "No", "Yes", "No"}, "long": {strings.Repeat("a", 81)}} {
		e.rule("srd521_commune", map[string]any{"profile": "commune-v1", "location_id": e.location, "answers": answers})
		if p := e.prepare(e.spell("commune", 5)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	e.rule("srd521_commune", map[string]any{"profile": "commune-v1", "location_id": e.location, "answers": []string{"Yes", "No", "Unclear: the omen is mixed"}})
	e.unavailable("commune", 4, "level 5")
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("commune", 5)); !p.Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before || strings.Contains(e.encode(p), "Unclear") {
		t.Fatalf("preview: %+v", p)
	}
	first := e.cast("commune", 5, e.mira)
	if len(first.Results) != 3 || first.Results[0].Outcome != "Yes" || first.Results[2].Outcome != "Unclear: the omen is mixed" || len(first.Dice) != 0 {
		t.Fatalf("first: %+v", first)
	}
	// The second casting since a Long Rest has a 25 percent chance of none: the
	// d100 shows 3, so no answer comes.
	second := e.cast("commune:ritual", 0, e.mira)
	if len(second.Results) != 1 || !strings.Contains(second.Results[0].Outcome, "no answer comes") || !strings.Contains(second.Results[0].Outcome, "25 percent") {
		t.Fatalf("second: %+v", second)
	}
	e.dice.face = 90
	third := e.cast("commune:ritual", 0, e.mira)
	if len(third.Results) != 3 || third.Results[0].Outcome != "Yes" {
		t.Fatalf("third: %+v", third)
	}
}
