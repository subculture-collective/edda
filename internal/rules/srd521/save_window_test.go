package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// answering is dice whose character answers each failed save with one choice,
// each missed attack with miss and each roll of another creature with nearby.
type answering struct {
	zeroFaces
	choice  SaveChoice
	asked   []FailedSaveFacts
	records []AnsweredSave

	miss   *TestAnswer
	missed []FailedTest
	spent  []*RollChoiceReceipt
	// nearby answers another creature's roll, for a character with Improve Fate
	// or, when bard is set, with that Bard's Cutting Words.
	nearby string
	bard   *CharacterSheet
	tests  []NearbyTest
}

var _ SaveWindow = (*answering)(nil)

func (a *answering) AnswerTest(m FailedTest) (*TestAnswer, error) {
	a.missed = append(a.missed, m)
	if a.miss == nil {
		return nil, nil
	}
	answer := *a.miss
	answer.Spend = func(r *RollChoiceReceipt) error { a.spent = append(a.spent, r); return nil }
	return &answer, nil
}

func (a *answering) AnswerNearby(t NearbyTest) (*SaveChoice, error) {
	cut := 0
	if a.bard != nil {
		cut = CuttingWordsDie(a.bard)
	}
	options := NearbyOptions(t, a.bard == nil, cut)
	if options == nil {
		return nil, nil
	}
	a.tests = append(a.tests, t)
	if !slices.Contains(options, a.nearby) {
		return nil, nil
	}
	return &SaveChoice{Option: a.nearby, Sheet: a.bard, Record: func(s AnsweredSave) { a.records = append(a.records, s) }}, nil
}

func (a *answering) AnswerSave(f FailedSaveFacts) (*SaveChoice, error) {
	a.asked = append(a.asked, f)
	if a.choice.Option == FailedSaveAccept {
		return nil, nil
	}
	c := a.choice
	c.Record = func(s AnsweredSave) { a.records = append(a.records, s) }
	return &c, nil
}

// Each feature changes a failed save as its own text says, on an area save and
// on a saving throw of the sheet alike.
func TestAnsweredSaves(t *testing.T) {
	_, fighter := fighterSheet(t, 9, 50, nil)
	ring := &RingSave{Item: "Ring of Evasion", Charge: ChargeSpend{Spent: 1}, Before: 3, After: 2}
	for name, tc := range map[string]struct {
		choice  SaveChoice
		faces   []int
		total   int
		success bool
		note    string
	}{
		"accept":       {SaveChoice{Option: FailedSaveAccept}, []int{5}, 5, false, ""},
		"indomitable":  {SaveChoice{Option: FailedSaveIndomitable, Sheet: fighter}, []int{5, 4}, 13, false, " Indomitable: the failed Dexterity saving throw (total 5) is rolled again; the new roll (total 13) still fails."},
		"survivor":     {SaveChoice{Option: FailedSaveSurvivor}, []int{5, 16}, 16, true, " Disciplined Survivor: the failed Dexterity saving throw (total 5) is rolled again; the new roll (total 16) succeeds."},
		"luck":         {SaveChoice{Option: FailedSaveLuck}, []int{5}, 20, true, " Stroke of Luck: the d20 of the failed Dexterity saving throw (total 5) becomes a 20; the total of 20 succeeds."},
		"heroic":       {SaveChoice{Option: FailedSaveHeroic, Sheet: fighter}, []int{5, 11}, 11, false, " Heroic Inspiration: the d20 of the failed Dexterity saving throw (total 5) is rolled again as 11; the total of 11 still fails."},
		"held die":     {SaveChoice{Option: FailedSaveInspiration, Held: &HeldInspiration{Die: 12}}, []int{5, 10}, 15, true, " Bardic Inspiration: 1d12 rolls 10; the failed Dexterity saving throw (total 5) becomes 15 and succeeds."},
		"own luck":     {SaveChoice{Option: FailedSaveOwnLuck}, []int{5, 9}, 14, false, " Dark One’s Own Luck: 1d10 rolls 9; the failed Dexterity saving throw (total 5) becomes 14 and still fails."},
		"improve fate": {SaveChoice{Option: FailedSaveFate}, []int{7, 4, 4}, 15, true, " Improve Fate: 2d4 rolls 4 and 4; the failed Dexterity saving throw (total 7) becomes 15 and succeeds."},
		"ring":         {SaveChoice{Option: FailedSaveRing, Ring: ring}, []int{5}, 5, true, ring.Note(5)},
	} {
		t.Run(name, func(t *testing.T) {
			dice := &answering{zeroFaces: slices.Clone(tc.faces), choice: tc.choice}
			r, err := AreaSave{DC: 15, Saver: "me", Ability: "dexterity", Against: "Ghast"}.Roll(dice)
			if err != nil || r.Total != tc.total || r.Success != tc.success || len(dice.zeroFaces) != 0 || len(dice.asked) != 1 {
				t.Fatalf("%v %+v, %d faces left, asked %+v", err, r, len(dice.zeroFaces), dice.asked)
			}
			if f := dice.asked[0]; f.Saver != "me" || f.Ability != "dexterity" || f.Against != "Ghast" || f.Total != tc.faces[0] || !f.Single || f.DC != nil {
				t.Errorf("facts: %+v", f)
			}
			if (r.Answered == nil) != (tc.note == "") || (r.Answered != nil && (r.Answered.Note() != tc.note || len(dice.records) != 1 || len(r.Answered.SourceIDs) == 0)) {
				t.Errorf("answered: %+v", r.Answered)
			}
			// The same save from the sheet, with its modifier and the known DC.
			modifier := fighter.Saves["dexterity"].Value
			dice = &answering{zeroFaces: slices.Clone(tc.faces), choice: tc.choice}
			c, err := ResolveCheck(fighter, Check{Kind: SavingThrow, Ability: "dexterity", Saver: "me"}, Difficulty{Value: 15 + modifier, PlayerKnown: true, OutcomeKnown: true}, dice)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.PlayerReceipt(); got.Total != tc.total+modifier || c.Success() != tc.success || (got.Outcome == "success") != tc.success || (got.Answered == nil) != (tc.note == "") {
				t.Errorf("check: %+v", got)
			}
			if f := dice.asked[0]; f.DC == nil || *f.DC != 15+modifier {
				t.Errorf("check facts: %+v", f)
			}
		})
	}

	// A success, an automatic failure and another creature's save ask nothing.
	dice := &answering{zeroFaces: zeroFaces{15, 3}, choice: SaveChoice{Option: FailedSaveSurvivor}}
	for _, s := range []AreaSave{{DC: 15, Saver: "me", Ability: "wisdom"}, {DC: 15, Saver: "me", Ability: "wisdom", AutoFail: true}, {DC: 15}} {
		if _, err := s.Roll(dice); err != nil || len(dice.asked) != 0 {
			t.Fatalf("%v: %+v asked %+v", err, s, dice.asked)
		}
	}
	// A reroll keeps the save's Advantage and is not offered again.
	dice = &answering{zeroFaces: zeroFaces{2, 5, 3, 6}, choice: SaveChoice{Option: FailedSaveSurvivor}}
	if r, err := (AreaSave{DC: 15, Saver: "me", Ability: "wisdom", Advantage: true}).Roll(dice); err != nil || r.Total != 6 || r.Success || len(dice.asked) != 1 || dice.asked[0].Single {
		t.Fatalf("%v %+v asked %+v", err, r, dice.asked)
	}
}

// A failed Death Saving Throw can be answered like any other: a rerolled or
// replaced d20 counts by its new number, and a 1 stays two failures whatever is
// added to it.
func TestAnsweredDeathSaves(t *testing.T) {
	_, monk := mustMonk(t, 14, 14, MonkFixture{})
	for name, tc := range map[string]struct {
		choice  SaveChoice
		faces   []int
		bless   string
		outcome string
		after   DeathSaves
		reason  string
	}{
		"accept":        {SaveChoice{Option: FailedSaveAccept}, []int{5}, "", "failure", DeathSaves{Failures: 1}, "d20 5, failure"},
		"reroll":        {SaveChoice{Option: FailedSaveSurvivor}, []int{5, 12}, "", "success", DeathSaves{Successes: 1}, "d20 12, success"},
		"reroll to 1":   {SaveChoice{Option: FailedSaveSurvivor}, []int{5, 1}, "", "two-failures", DeathSaves{Failures: 2}, "d20 1, a 1 counts as two failures"},
		"reroll to 20":  {SaveChoice{Option: FailedSaveSurvivor}, []int{1, 20}, "", "regain-1-hp", DeathSaves{}, "Regains 1 HP"},
		"luck":          {SaveChoice{Option: FailedSaveLuck}, []int{1}, "", "regain-1-hp", DeathSaves{}, "Regains 1 HP"},
		"added die":     {SaveChoice{Option: FailedSaveOwnLuck}, []int{5, 6}, "", "success", DeathSaves{Successes: 1}, "d20 5 + 6 = 11, success"},
		"blessed":       {SaveChoice{Option: FailedSaveOwnLuck}, []int{5, 2, 1}, "bless", "failure", DeathSaves{Failures: 1}, "d20 5 + Bless 2 + 1 = 8, failure"},
		"new Bless die": {SaveChoice{Option: FailedSaveSurvivor}, []int{5, 2, 7, 3}, "bless", "success", DeathSaves{Successes: 1}, "d20 7 + Bless 3 = 10, success"},
	} {
		t.Run(name, func(t *testing.T) {
			dice := &answering{zeroFaces: slices.Clone(tc.faces), choice: tc.choice}
			r, err := ResolveChampionDeathSave(monk, DeathSaves{}, 40, tc.bless, "me", dice)
			if err != nil || r.Outcome != tc.outcome || r.After != tc.after || !strings.Contains(r.Reason, tc.reason) || len(dice.zeroFaces) != 0 || len(dice.asked) != 1 {
				t.Fatalf("%v %+v, %d faces left", err, r, len(dice.zeroFaces))
			}
			if f := dice.asked[0]; f.Fixed != (tc.faces[0] == 1) || f.DC == nil || *f.DC != 10 || f.Ability != DeathSavingThrow {
				t.Errorf("facts: %+v", f)
			}
			if (r.Answered == nil) != (tc.choice.Option == FailedSaveAccept) {
				t.Errorf("answered: %+v", r.Answered)
			}
		})
	}
	// Without a saver nobody is asked.
	dice := &answering{zeroFaces: zeroFaces{5}, choice: SaveChoice{Option: FailedSaveSurvivor}}
	if r, err := ResolveChampionDeathSave(monk, DeathSaves{}, 40, "", "", dice); err != nil || r.Outcome != "failure" || len(dice.asked) != 0 {
		t.Fatalf("%v %+v", err, r)
	}
	if got := WithoutAddedDice([]string{FailedSaveIndomitable, FailedSaveInspiration, FailedSaveOwnLuck, FailedSaveFate, FailedSaveAccept}); !slices.Equal(got, []string{FailedSaveIndomitable, FailedSaveAccept}) {
		t.Errorf("a natural 1 offers %v", got)
	}
}

// The held action is read strictly, and its sentence tells the DC only when the
// player knows it.
func TestHeldSave(t *testing.T) {
	dc := 12
	for want, h := range map[string]HeldSave{
		"Your Wisdom saving throw against Mummy failed: total 9.":                                         {Ability: "wisdom", Total: 9, Against: "Mummy"},
		"Your Constitution saving throw against losing your Concentration failed: total 9 against DC 12.": {Ability: "constitution", Total: 9, DC: &dc, Against: "losing your Concentration"},
		"Your Death Saving Throw failed: total 4.":                                                        {Ability: DeathSavingThrow, Total: 4},
	} {
		if got := h.Failed(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	held := HeldSave{Ability: "wisdom", Total: 9, Options: []string{FailedSaveSurvivor, FailedSaveAccept}, Request: json.RawMessage(`{"action_id":"x"}`), Rolls: []HeldFace{{20, 8}}}
	raw, err := json.Marshal(map[string]any{HeldSaveKey: held})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeHeldSave(raw); err != nil || got == nil || got.Total != 9 || !slices.Equal(got.Rolls, held.Rolls) {
		t.Fatalf("%v %+v", err, got)
	}
	for _, stats := range []string{"", `{}`, `{"` + HeldSaveKey + `":null}`} {
		if got, err := DecodeHeldSave([]byte(stats)); got != nil || err != nil {
			t.Errorf("%s: %v %v", stats, got, err)
		}
	}
	for _, bad := range []string{`{}`, `{"ability":"wisdom","total":9,"options":["accept"]}`, `{"ability":"wisdom","total":9,"options":["accept"],"request":{},"rolls":[],"more":1}`} {
		if _, err := DecodeHeldSave([]byte(`{"` + HeldSaveKey + `":` + bad + `}`)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	answers := FailedSaveAnswers([]string{FailedSaveSurvivor, FailedSaveRing, FailedSaveAccept}, "Ring of Evasion")
	if len(answers) != 3 || answers[0].EntryID != FailedSaveSurvivor || answers[0].Kind != FailedSaveChoice || !strings.Contains(answers[1].Label, "Ring of Evasion") || answers[2].Label != "Accept the failure" {
		t.Errorf("answers: %+v", answers)
	}
}
