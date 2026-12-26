package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// #1610: Hex lasts 1 hour, 4 hours with a level 2 slot, 8 hours with level 3 or
// 4 and 24 hours with level 5 or more; a higher slot adds no dice.
func TestHexDurationFollowsTheSlot(t *testing.T) {
	for slot, want := range map[int]int{1: 3600, 2: 4 * 3600, 3: 8 * 3600, 4: 8 * 3600, 5: 24 * 3600, 9: 24 * 3600} {
		if HexSeconds(slot) != want {
			t.Errorf("slot %d lasts %d", slot, HexSeconds(slot))
		}
	}
	if s, _ := CohortSpellByID(HexSpell); s.ConcentrationFor(3) != 8*3600 || s.ConcentrationFor(5) != 24*3600 {
		t.Fatal("concentration duration")
	}
	for _, outcome := range []string{"hit", "critical-hit"} {
		extra, err := RollHexOn(&Concentration{Spell: HexSpell, StartedAt: 0, ExpiresAt: 3600, RecipientIDs: []string{"owl"}, Choice: "wisdom"}, "owl", 10, outcome, cohortFace(4))
		want := map[string]int{"hit": 1, "critical-hit": 2}[outcome]
		if err != nil || len(extra.Dice) != want || extra.Damage != 4*want {
			t.Errorf("%s: %+v %v", outcome, extra, err)
		}
	}
}

// #1608: the curse names one creature, one ability and the rider's type.
func TestHexMarksOneCreatureAndRidesAsNecrotic(t *testing.T) {
	hex := &Concentration{ID: "c", Spell: HexSpell, StartedAt: 100, ExpiresAt: 100 + HexSeconds(1), RecipientIDs: []string{"owl"}, Choice: "strength"}
	if !HexMarks(hex, "owl", 100) || !HexMarks(hex, "owl", 3699) || HexMarks(hex, "owl", 3700) || HexMarks(hex, "owl", 99) || HexMarks(hex, "wolf", 100) || HexMarks(nil, "owl", 100) {
		t.Fatal("the curse's window and creature")
	}
	if rider, ok := MarkRiderOn(hex, "owl", 100); !ok || rider.DamageType != "necrotic" || rider.Label != "Hex" {
		t.Fatalf("rider: %+v", rider)
	}
	mark := &Concentration{ID: "c", Spell: HuntersMarkSpell, StartedAt: 0, ExpiresAt: 3600, RecipientIDs: []string{"owl"}}
	if rider, ok := MarkRiderOn(mark, "owl", 100); !ok || rider.DamageType != "force" {
		t.Fatalf("Hunter's Mark rider: %+v", rider)
	}
	if extra, err := RollHexOn(hex, "owl", 100, "miss", cohortFace(4)); err != nil || extra != nil {
		t.Fatalf("a miss: %+v %v", extra, err)
	}
	if extra, err := RollHexOn(mark, "owl", 100, "hit", cohortFace(4)); err != nil || extra != nil {
		t.Fatalf("Hunter's Mark is not a Hex: %+v %v", extra, err)
	}
	if HexCheckDisadvantage(hex, "owl", 100) != "strength" || HexCheckDisadvantage(hex, "wolf", 100) != "" || HexCheckDisadvantage(hex, "owl", 5000) != "" {
		t.Fatal("check Disadvantage")
	}
	spell, _ := CohortSpellByID(HexSpell)
	if !spell.ChoiceRequired() || len(spell.Choices()) != 7 {
		t.Fatalf("choices %v", spell.Choices())
	}
	for _, entry := range []string{"hex:strength", "hex:charisma", "hex:move"} {
		if _, _, ok := ParseCohortEntry(entry); !ok {
			t.Errorf("%s not accepted", entry)
		}
	}
	if _, _, ok := ParseCohortEntry("hex:fire"); ok {
		t.Fatal("a damage type chose the ability")
	}
}

// #1608, #1610: the saved Concentration holds at each duration with one
// creature and an ability, and at no other.
func TestHexConcentrationIsValidatedStrictly(t *testing.T) {
	for name, c := range map[string]struct {
		json string
		ok   bool
	}{
		"1 hour":     {`{"id":"c","spell":"hex","started_at":0,"expires_at":3600,"recipient_ids":["a"],"choice":"wisdom"}`, true},
		"4 hours":    {`{"id":"c","spell":"hex","started_at":0,"expires_at":14400,"recipient_ids":["a"],"choice":"wisdom"}`, true},
		"8 hours":    {`{"id":"c","spell":"hex","started_at":0,"expires_at":28800,"recipient_ids":["a"],"choice":"strength"}`, true},
		"24 hours":   {`{"id":"c","spell":"hex","started_at":0,"expires_at":86400,"recipient_ids":["a"],"choice":"charisma"}`, true},
		"2 hours":    {`{"id":"c","spell":"hex","started_at":0,"expires_at":7200,"recipient_ids":["a"],"choice":"wisdom"}`, false},
		"no ability": {`{"id":"c","spell":"hex","started_at":0,"expires_at":3600,"recipient_ids":["a"]}`, false},
		"not one":    {`{"id":"c","spell":"hex","started_at":0,"expires_at":3600,"recipient_ids":["a"],"choice":"necrotic"}`, false},
		"two":        {`{"id":"c","spell":"hex","started_at":0,"expires_at":3600,"recipient_ids":["a","b"],"choice":"wisdom"}`, false},
		"none":       {`{"id":"c","spell":"hex","started_at":0,"expires_at":3600,"choice":"wisdom"}`, false},
	} {
		var concentration Concentration
		if err := json.Unmarshal([]byte(c.json), &concentration); err != nil {
			t.Fatal(err)
		}
		if validCohortConcentration(&concentration) != c.ok {
			t.Errorf("%s", name)
		}
	}
}

// #1609: moving Hex is a follow-up of the live cast: no slot, the same cast,
// ability and duration, and only while the curse lives.
func TestHexMoveIsAFollowUp(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, HexSpell)
	sheet := g.sheet()
	if s := spellNamed(sheet, HexSpell); s == nil || !slices.Equal(s.SlotLevels, []int{3}) || !s.ChoiceRequired {
		t.Fatalf("Hex on the sheet: %+v", s)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, "hex:wisdom", 3, "cast-1", 100)
	if err != nil || r.After == nil || r.After.Choice != "wisdom" || r.After.ExpiresAt-r.After.StartedAt != 8*3600 || b.Features.PactSlotsSpent != 1 || r.Reason != "Hex (Bonus Action; one level 3 Pact Magic slot)." {
		t.Fatalf("cast: %+v %v", r, err)
	}
	b.Casting.Concentration.RecipientIDs = []string{"owl"}
	moved, err := BeginCohortCast(&b, sheet, "hex:move", 0, "move-1", 200)
	if err != nil || moved.SlotLevel != 0 || moved.After == nil || moved.After.ID != "cast-1" || moved.After.Choice != "wisdom" || b.Features.PactSlotsSpent != 1 {
		t.Fatalf("move: %+v %v", moved, err)
	}
	if _, err := BeginCohortCast(&b, sheet, "hex:move", 3, "move-2", 200); err == nil {
		t.Fatal("a slot was spent to move")
	}
	if _, err := BeginCohortCast(&b, sheet, "hex:move", 0, "move-3", 100+8*3600); err == nil {
		t.Fatal("an ended curse moved")
	}
	// Hunter's Mark's concentration can't be moved as a Hex.
	b.Casting.Concentration = &Concentration{ID: "c", Spell: HuntersMarkSpell, StartedAt: 0, ExpiresAt: 3600, RecipientIDs: []string{"owl"}}
	if _, err := BeginCohortCast(&b, sheet, "hex:move", 0, "move-4", 200); err == nil {
		t.Fatal("another spell's mark moved as a Hex")
	}
	b.Casting.Concentration = nil
	if _, err := BeginCohortCast(&b, sheet, "hex:move", 0, "move-5", 200); err == nil {
		t.Fatal("moved without a curse")
	}
}

// #1624: Mind Spike has a Somatic component only, 3d8 Psychic from a Wisdom save
// for half, and one more die for each slot level above 2.
func TestMindSpikeContract(t *testing.T) {
	spell, ok := CohortSpellByID(MindSpikeSpell)
	if !ok || spell.Level != 2 || spell.RangeFeet != 120 || spell.Concentration != 3600 || !spell.NoVerbal || !spell.Somatic || !IsCircleSpell(MindSpikeSpell) {
		t.Fatalf("%+v", spell)
	}
	area, _ := AreaSpellByID(MindSpikeSpell)
	if area.Ability != "wisdom" || !area.HalfOnSave || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"psychic", 3, 8}) {
		t.Fatalf("%+v", area)
	}
	rolls, err := RollAreaDamage(spell, 0, 5, cohortFace(4))
	if err != nil || len(rolls) != 1 || len(rolls[0].Dice) != 6 || rolls[0].Total != 24 {
		t.Fatalf("a level 5 slot: %+v %v", rolls, err)
	}
	// A gagged Warlock still casts it: it needs no voice.
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, MindSpikeSpell)
	g.build.Casting.Verbal = false
	sheet := g.sheet()
	if s := spellNamed(sheet, MindSpikeSpell); s == nil || !s.ComponentsAvailable || slices.Contains(s.Components, "verbal") || !slices.Contains(s.Components, "somatic") {
		t.Fatalf("on the sheet: %+v", s)
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, MindSpikeSpell, 3, "cast-1", 100); err != nil || r.After == nil || r.After.Spell != MindSpikeSpell || r.After.ExpiresAt-r.After.StartedAt != 3600 {
		t.Fatalf("cast: %+v %v", r, err)
	}
	// The creature that failed the save is the one its concentration names: one at most.
	c := b.Casting.Concentration
	if MindSpiked(c, 100) != "" {
		t.Fatal("tracked a creature that saved")
	}
	c.RecipientIDs = []string{"owl"}
	if !validCohortConcentration(c) {
		t.Fatal("one tracked creature was refused")
	}
	if MindSpiked(c, 3699) != "owl" || MindSpiked(c, 3700) != "" || MindSpiked(nil, 100) != "" {
		t.Fatal("tracked for another time than its concentration")
	}
	c.RecipientIDs = []string{"owl", "wolf"}
	if validCohortConcentration(c) {
		t.Fatal("two tracked creatures were accepted")
	}
}
